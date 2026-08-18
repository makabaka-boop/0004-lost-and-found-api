package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// AttachmentRepo persists and lists item attachments.
type AttachmentRepo struct {
	tx pgx.Tx
}

func NewAttachmentRepo(tx pgx.Tx) *AttachmentRepo { return &AttachmentRepo{tx: tx} }

// Create inserts an attachment reference.
func (r *AttachmentRepo) Create(ctx context.Context, a *model.Attachment) error {
	return r.tx.QueryRow(ctx,
		`INSERT INTO attachments (item_id, object_key, url, mime_type, size)
		 VALUES ($1,$2,$3,$4,$5) RETURNING id, created_at`,
		a.ItemID, a.ObjectKey, a.URL, a.MimeType, a.Size,
	).Scan(&a.ID, &a.CreatedAt)
}

// ListByItem returns all attachments for an item.
func (r *AttachmentRepo) ListByItem(ctx context.Context, itemID int64) ([]model.Attachment, error) {
	rows, err := r.tx.Query(ctx,
		`SELECT id, item_id, object_key, url, mime_type, size, created_at
		 FROM attachments WHERE item_id = $1 ORDER BY created_at ASC`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.Attachment{}
	for rows.Next() {
		var a model.Attachment
		if err := rows.Scan(&a.ID, &a.ItemID, &a.ObjectKey, &a.URL, &a.MimeType, &a.Size, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteByID removes an attachment by id, returning an error if not found.
func (r *AttachmentRepo) DeleteByID(ctx context.Context, id, itemID int64) error {
	tag, err := r.tx.Exec(ctx, `DELETE FROM attachments WHERE id = $1 AND item_id = $2`, id, itemID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
