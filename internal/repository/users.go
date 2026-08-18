package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// UserRepo persists and retrieves users.
type UserRepo struct {
	tx pgx.Tx
}

func NewUserRepo(tx pgx.Tx) *UserRepo { return &UserRepo{tx: tx} }

// EnsureUser creates a user when no user with the given phone/email exists, otherwise returns it.
func (r *UserRepo) EnsureUser(ctx context.Context, u *model.User) (int64, error) {
	var id int64
	var existing bool
	err := r.tx.QueryRow(ctx,
		`SELECT id FROM users WHERE (phone IS NOT NULL AND phone = $1) OR (email IS NOT NULL AND email = $2)`,
		u.Phone, u.Email,
	).Scan(&id)
	if err == nil {
		existing = true
	} else if err != pgx.ErrNoRows {
		return 0, err
	}
	if existing {
		return id, nil
	}

	err = r.tx.QueryRow(ctx,
		`INSERT INTO users (phone, email, role, password_hash) VALUES ($1, $2, $3, $4) RETURNING id`,
		u.Phone, u.Email, string(u.Role), nullIfEmpty(u.PasswordHash),
	).Scan(&id)
	return id, err
}

// CreateWithPassword inserts a brand-new user with a password hash.
func (r *UserRepo) CreateWithPassword(ctx context.Context, u *model.User) (int64, error) {
	var id int64
	err := r.tx.QueryRow(ctx,
		`INSERT INTO users (phone, email, role, password_hash) VALUES ($1, $2, $3, $4) RETURNING id`,
		u.Phone, u.Email, string(u.Role), u.PasswordHash,
	).Scan(&id)
	return id, err
}

// FindByIdentity loads a user by its phone or email identifier (including hash).
func (r *UserRepo) FindByIdentity(ctx context.Context, identifier string) (*model.User, error) {
	u := &model.User{}
	err := r.tx.QueryRow(ctx,
		`SELECT id, phone, email, role, coalesce(password_hash,''), created_at
		 FROM users WHERE phone = $1 OR email = $1`, identifier,
	).Scan(&u.ID, &u.Phone, &u.Email, &u.Role, &u.PasswordHash, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// GetByID loads a user by id.
func (r *UserRepo) GetByID(ctx context.Context, id int64) (*model.User, error) {
	u := &model.User{}
	err := r.tx.QueryRow(ctx,
		`SELECT id, phone, email, role, coalesce(password_hash,''), created_at
		 FROM users WHERE id = $1`, id,
	).Scan(&u.ID, &u.Phone, &u.Email, &u.Role, &u.PasswordHash, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// UpsertByID ensures a user with the given id exists, creating or updating its role as needed.
// This backs header-based identity where callers may not have been materialized as rows yet.
func (r *UserRepo) UpsertByID(ctx context.Context, id int64, role model.UserRole) error {
	_, err := r.tx.Exec(ctx,
		`INSERT INTO users (id, role) VALUES ($1, $2)
		 ON CONFLICT (id) DO UPDATE SET role = EXCLUDED.role`,
		id, string(role),
	)
	return err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
