package service

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// EnsureUser creates or returns an existing user matching the given identity.
func (s *Service) EnsureUser(ctx context.Context, role model.UserRole, phone, email *string) (int64, error) {
	var id int64
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		u := &model.User{Role: role, Phone: phone, Email: email}
		repoID, err := repository.NewUserRepo(tx).EnsureUser(ctx, u)
		if err != nil {
			return err
		}
		id = repoID
		return nil
	})
	return id, err
}

// EnsureUserByID materializes a header-identity user inside the given transaction
// so that foreign keys on items and claim applications remain satisfied.
func ensureUserByID(ctx context.Context, tx pgx.Tx, id int64, role model.UserRole) error {
	return repository.NewUserRepo(tx).UpsertByID(ctx, id, role)
}
