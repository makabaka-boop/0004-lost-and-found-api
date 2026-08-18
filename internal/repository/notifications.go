package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// NotificationRepo persists and retrieves in-app notifications.
type NotificationRepo struct {
	tx pgx.Tx
}

func NewNotificationRepo(tx pgx.Tx) *NotificationRepo { return &NotificationRepo{tx: tx} }

// Create inserts a notification.
func (r *NotificationRepo) Create(ctx context.Context, n *model.Notification) error {
	return r.tx.QueryRow(ctx,
		`INSERT INTO notifications (user_id, item_id, type, title, body)
		 VALUES ($1,$2,$3,$4,$5) RETURNING id, created_at`,
		n.UserID, n.ItemID, string(n.Type), n.Title, n.Body,
	).Scan(&n.ID, &n.CreatedAt)
}

// ListByUser returns a user's notifications, newest first, with pagination.
func (r *NotificationRepo) ListByUser(ctx context.Context, userID int64, onlyUnread bool, limit, offset int) ([]model.Notification, int64, error) {
	where := " WHERE user_id = $1"
	listWhere := where
	args := []any{userID}
	if onlyUnread {
		listWhere += " AND read = false"
	}
	var total int64
	if err := r.tx.QueryRow(ctx, "SELECT count(*) FROM notifications"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, limit, offset)
	rows, err := r.tx.Query(ctx,
		`SELECT id, user_id, item_id, type, title, body, read, created_at
		 FROM notifications`+listWhere+` ORDER BY created_at DESC LIMIT $2 OFFSET $3`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []model.Notification{}
	for rows.Next() {
		var n model.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.ItemID, &n.Type, &n.Title, &n.Body, &n.Read, &n.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, n)
	}
	return out, total, rows.Err()
}

// MarkRead marks a single notification as read for the given owner.
func (r *NotificationRepo) MarkRead(ctx context.Context, id, userID int64) error {
	tag, err := r.tx.Exec(ctx,
		`UPDATE notifications SET read = true WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
