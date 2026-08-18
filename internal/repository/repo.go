package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// TxFunc executes work inside a single transaction.
type TxFunc func(ctx context.Context, tx pgx.Tx) error

// Store owns the connection pool and provides transactional access.
type Store struct {
	pg PgxPool
}

// PgxPool is the subset of pgxpool.Pool needed by the repository layer.
type PgxPool interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// NewStore builds a Store over the given pool.
func NewStore(pg PgxPool) *Store { return &Store{pg: pg} }

// WithTx runs fn inside a transaction, committing or rolling back as appropriate.
func (s *Store) WithTx(ctx context.Context, fn TxFunc) error {
	tx, err := s.pg.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := fn(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// Tx provides repos bound to an active transaction.
type Tx struct {
	pgx.Tx
}

func (t Tx) Users() *UserRepo                 { return NewUserRepo(t.Tx) }
func (t Tx) Items() *ItemRepo                 { return NewItemRepo(t.Tx) }
func (t Tx) Claims() *ClaimRepo               { return NewClaimRepo(t.Tx) }
func (t Tx) Logs() *LogRepo                   { return NewLogRepo(t.Tx) }
func (t Tx) Notifications() *NotificationRepo { return NewNotificationRepo(t.Tx) }
func (t Tx) Outbox() *OutboxRepo              { return NewOutboxRepo(t.Tx) }
func (t Tx) Attachments() *AttachmentRepo     { return NewAttachmentRepo(t.Tx) }
func (t Tx) Materials() *ClaimMaterialRepo    { return NewClaimMaterialRepo(t.Tx) }
func (t Tx) Stats() *StatsRepo                { return NewStatsRepo(t.Tx) }
func (t Tx) Matches() *MatchRepo              { return NewMatchRepo(t.Tx) }
func (t Tx) LogQuery() *LogQueryRepo          { return NewLogQueryRepo(t.Tx) }
