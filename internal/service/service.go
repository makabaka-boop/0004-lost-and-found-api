package service

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"lostfound/internal/auth"
	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// Store is the persistence boundary consumed by services.
type Store interface {
	WithTx(ctx context.Context, fn repository.TxFunc) error
}

// Service aggregates all business use cases.
type Service struct {
	store  Store
	tokens *auth.TokenManager
	hasher *auth.PasswordHasher
}

// New assembles the service layer over a store using a default token manager.
func New(store Store) *Service {
	return NewWithAuth(store, auth.NewTokenManager("dev-insecure-secret-change-me", 24*time.Hour), auth.NewPasswordHasher())
}

// NewWithAuth assembles the service with explicit token management and hashing.
func NewWithAuth(store Store, tokens *auth.TokenManager, hasher *auth.PasswordHasher) *Service {
	return &Service{store: store, tokens: tokens, hasher: hasher}
}

// Identity carries the authenticated caller details resolved by middleware.
type Identity struct {
	ID   int64
	Role model.UserRole
}

// LogEntry is a lightweight input for the status-change log.
type LogEntry struct {
	OperatorID   int64
	OperatorRole model.UserRole
	Reason       *string
}

// writeLog records a status transition attempt and returns the constructed log.
func writeLog(ctx context.Context, l *repository.LogRepo, itemID int64, from, to model.ItemStatus, op LogEntry, result model.LogResult) (*model.StatusChangeLog, error) {
	lg := &model.StatusChangeLog{
		ItemID:       itemID,
		FromStatus:   from,
		ToStatus:     to,
		OperatorID:   op.OperatorID,
		OperatorRole: op.OperatorRole,
		Reason:       op.Reason,
		Result:       result,
	}
	if err := l.Create(ctx, lg); err != nil {
		return nil, err
	}
	return lg, nil
}

// isNoRows reports whether an error is a pgx no-rows condition.
func isNoRows(err error) bool { return err == pgx.ErrNoRows }

// isUniqueViolation reports whether err is a PostgreSQL unique constraint violation.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
