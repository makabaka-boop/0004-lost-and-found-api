package service

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// RegisterInput is the payload for creating a new account.
type RegisterInput struct {
	Phone    string
	Email    string
	Password string
	Role     model.UserRole
}

// AuthResult is the token plus user returned on register/login.
type AuthResult struct {
	Token string      `json:"token"`
	User  *model.User `json:"user"`
}

// Register creates a user with a hashed password and returns a signed token.
func (s *Service) Register(ctx context.Context, in RegisterInput) (*AuthResult, error) {
	ve := &model.ValidatableError{}
	if in.Phone == "" && in.Email == "" {
		ve.Add("identifier", "手机号或邮箱至少填一个")
	} else {
		if in.Phone != "" && !model.ValidContact(in.Phone) {
			ve.Add("phone", "手机号必须为合法手机号")
		}
		if in.Email != "" && !model.ValidContact(in.Email) {
			ve.Add("email", "邮箱格式非法")
		}
	}
	if len(in.Password) < 6 {
		ve.Add("password", "密码至少 6 位")
	}
	if !model.ValidUserRole(in.Role) {
		ve.Add("role", "角色必须是 USER 或 ADMIN")
	}
	if ve.HasErrors() {
		return nil, errs.Validation("参数校验失败", ve.Fields)
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return nil, errs.Internal("密码加密失败")
	}

	u := &model.User{
		Phone:        strPtrOrNil(in.Phone),
		Email:        strPtrOrNil(in.Email),
		Role:         in.Role,
		PasswordHash: hash,
	}

	var result *AuthResult
	err = s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		id, err := repository.NewUserRepo(tx).CreateWithPassword(ctx, u)
		if err != nil {
			if isUniqueViolation(err) {
				return errs.Conflict("手机号或邮箱已注册")
			}
			return err
		}
		u.ID = id
		token, err := s.tokens.Sign(id, in.Role)
		if err != nil {
			return err
		}
		result = &AuthResult{Token: token, User: u}
		return nil
	})
	return result, err
}

// LoginInput identifies a user and supplies the password.
type LoginInput struct {
	Identifier string
	Password   string
}

// Login verifies credentials and returns a signed token.
func (s *Service) Login(ctx context.Context, in LoginInput) (*AuthResult, error) {
	if strings.TrimSpace(in.Identifier) == "" || in.Password == "" {
		return nil, errs.Validation("标识与密码不能为空", nil)
	}

	var result *AuthResult
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		u, err := repository.NewUserRepo(tx).FindByIdentity(ctx, in.Identifier)
		if err != nil {
			if isNoRows(err) {
				return errs.Unauthorized()
			}
			return err
		}
		if u.PasswordHash == "" || !s.hasher.Verify(u.PasswordHash, in.Password) {
			return errs.Unauthorized()
		}
		token, err := s.tokens.Sign(u.ID, u.Role)
		if err != nil {
			return err
		}
		result = &AuthResult{Token: token, User: u}
		return nil
	})
	if err != nil {
		if _, ok := errs.As(err); !ok {
			return nil, err
		}
		return nil, err
	}
	return result, nil
}

// ValidateToken verifies a raw JWT and maps it back to an identity.
func (s *Service) ValidateToken(raw string) (*model.User, error) {
	claims, err := s.tokens.Verify(raw)
	if err != nil {
		return nil, nil
	}
	var u *model.User
	err = s.store.WithTx(context.Background(), func(ctx context.Context, tx pgx.Tx) error {
		user, err := repository.NewUserRepo(tx).GetByID(ctx, claims.UserID)
		if err != nil {
			if isNoRows(err) {
				return errs.Unauthorized()
			}
			return err
		}
		u = user
		return nil
	})
	if err != nil {
		return nil, err
	}
	return u, nil
}

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
