package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"lostfound/internal/model"
)

// Claims is the payload carried inside a signed JWT.
type Claims struct {
	UserID int64          `json:"uid"`
	Role   model.UserRole `json:"role"`
	Exp    int64          `json:"exp"`
	Iat    int64          `json:"iat"`
}

// TokenManager signs and verifies HS256 JWTs.
type TokenManager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewTokenManager builds a manager over the given secret and token TTL.
func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), ttl: ttl, now: time.Now}
}

// Sign encodes, signs and returns a JWT for the given user identity.
func (m *TokenManager) Sign(userID int64, role model.UserRole) (string, error) {
	now := m.now().UTC()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

	payload, err := json.Marshal(Claims{UserID: userID, Role: role, Exp: now.Add(m.ttl).Unix(), Iat: now.Unix()})
	if err != nil {
		return "", err
	}
	payloadEnc := base64.RawURLEncoding.EncodeToString(payload)

	signingInput := header + "." + payloadEnc
	sig := m.sign(signingInput)

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Verify validates the token signature and expiry and returns its claims.
func (m *TokenManager) Verify(token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed token")
	}

	signingInput := parts[0] + "." + parts[1]
	expected := m.sign(signingInput)
	actual, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid signature encoding")
	}
	if !hmac.Equal(expected, actual) {
		return nil, errors.New("invalid signature")
	}

	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid payload encoding")
	}
	var claims Claims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, errors.New("invalid payload")
	}
	if claims.Exp < m.now().Unix() {
		return nil, errors.New("token expired")
	}
	return &claims, nil
}

func (m *TokenManager) sign(input string) []byte {
	h := hmac.New(sha256.New, m.secret)
	h.Write([]byte(input))
	return h.Sum(nil)
}
