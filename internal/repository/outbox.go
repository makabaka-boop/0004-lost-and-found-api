package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// OutboxRepo persists and consumes durable outbox messages.
type OutboxRepo struct {
	tx pgx.Tx
}

func NewOutboxRepo(tx pgx.Tx) *OutboxRepo { return &OutboxRepo{tx: tx} }

// Create enqueues an outbox message.
func (r *OutboxRepo) Create(ctx context.Context, m *model.OutboxMessage) error {
	return r.tx.QueryRow(ctx,
		`INSERT INTO outbox_messages (event_type, payload) VALUES ($1,$2) RETURNING id, created_at`,
		m.EventType, m.Payload,
	).Scan(&m.ID, &m.CreatedAt)
}

// ListPending returns up to limit pending outbox messages for delivery.
func (r *OutboxRepo) ListPending(ctx context.Context, limit int) ([]model.OutboxMessage, error) {
	rows, err := r.tx.Query(ctx,
		`SELECT id, event_type, payload, status, attempts, created_at, sent_at
		 FROM outbox_messages WHERE status = $1 ORDER BY created_at ASC LIMIT $2`,
		string(model.OutboxPending), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.OutboxMessage{}
	for rows.Next() {
		var m model.OutboxMessage
		if err := rows.Scan(&m.ID, &m.EventType, &m.Payload, &m.Status, &m.Attempts, &m.CreatedAt, &m.SentAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MarkSent marks an outbox message as delivered.
func (r *OutboxRepo) MarkSent(ctx context.Context, id int64) error {
	_, err := r.tx.Exec(ctx,
		`UPDATE outbox_messages SET status = $1, attempts = attempts + 1, sent_at = now() WHERE id = $2`,
		string(model.OutboxSent), id)
	return err
}

// MarkFailed increments attempts and marks a message failed.
func (r *OutboxRepo) MarkFailed(ctx context.Context, id int64) error {
	_, err := r.tx.Exec(ctx,
		`UPDATE outbox_messages SET status = $1, attempts = attempts + 1 WHERE id = $2`,
		string(model.OutboxFailed), id)
	return err
}
