package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// ItemFilter carries all supported search constraints.
type ItemFilter struct {
	Keyword  string
	Category string
	Location string
	Type     model.ItemType
	Status   model.ItemStatus
	TimeFrom *string
	TimeTo   *string
	Page     int
	PageSize int
}

// ItemRepo persists and retrieves items.
type ItemRepo struct {
	tx pgx.Tx
}

func NewItemRepo(tx pgx.Tx) *ItemRepo { return &ItemRepo{tx: tx} }

// Create inserts a new item and returns its assigned id and record number.
func (r *ItemRepo) Create(ctx context.Context, it *model.Item) error {
	return r.tx.QueryRow(ctx,
		`INSERT INTO items (record_no, type, title, description, category, location, event_time, contact, status, publisher_id, image_url, version)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		 RETURNING id, created_at, updated_at`,
		it.RecordNo, string(it.Type), it.Title, it.Description, it.Category, it.Location,
		it.EventTime, it.Contact, string(it.Status), it.PublisherID, it.ImageURL, it.Version,
	).Scan(&it.ID, &it.CreatedAt, &it.UpdatedAt)
}

// ListExpiredOpen returns OPEN items whose event_time is before cutoff.
func (r *ItemRepo) ListExpiredOpen(ctx context.Context, cutoff time.Time) ([]model.Item, error) {
	rows, err := r.tx.Query(ctx,
		`SELECT id, record_no, type, title, description, category, location, event_time, contact, status, publisher_id, image_url, version, created_at, updated_at
		 FROM items WHERE status IN ('OPEN','CLAIM_PENDING') AND event_time < $1 ORDER BY event_time ASC`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []model.Item{}
	for rows.Next() {
		var it model.Item
		if err := rows.Scan(&it.ID, &it.RecordNo, &it.Type, &it.Title, &it.Description, &it.Category,
			&it.Location, &it.EventTime, &it.Contact, &it.Status, &it.PublisherID,
			&it.ImageURL, &it.Version, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// GetByID fetches a single item.
func (r *ItemRepo) GetByID(ctx context.Context, id int64) (*model.Item, error) {
	it := &model.Item{}
	err := r.tx.QueryRow(ctx,
		`SELECT id, record_no, type, title, description, category, location, event_time, contact, status, publisher_id, image_url, version, created_at, updated_at
		 FROM items WHERE id = $1`, id,
	).Scan(&it.ID, &it.RecordNo, &it.Type, &it.Title, &it.Description, &it.Category,
		&it.Location, &it.EventTime, &it.Contact, &it.Status, &it.PublisherID,
		&it.ImageURL, &it.Version, &it.CreatedAt, &it.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return it, nil
}

// Update applies business-field changes guarded by optimistic locking.
func (r *ItemRepo) Update(ctx context.Context, it *model.Item) error {
	tag, err := r.tx.Exec(ctx,
		`UPDATE items SET title=$1, description=$2, category=$3, location=$4, event_time=$5, contact=$6, image_url=$7, version=version+1, updated_at=now()
		 WHERE id=$8 AND version=$9`,
		it.Title, it.Description, it.Category, it.Location, it.EventTime, it.Contact,
		it.ImageURL, it.ID, it.Version,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// UpdateStatus changes only the status column with optimistic locking.
func (r *ItemRepo) UpdateStatus(ctx context.Context, id int64, status model.ItemStatus, version int32) error {
	tag, err := r.tx.Exec(ctx,
		`UPDATE items SET status=$1, version=version+1, updated_at=now() WHERE id=$2 AND version=$3`,
		string(status), id, version,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// Search queries items by combined filters and returns the matching page plus total count.
func (r *ItemRepo) Search(ctx context.Context, f ItemFilter) ([]model.Item, int64, error) {
	var clauses []string
	var args []any
	argIdx := 1

	if f.Keyword != "" {
		args = append(args, "%"+f.Keyword+"%")
		clauses = append(clauses, fmt.Sprintf("(title ILIKE $%d OR description ILIKE $%d)", argIdx, argIdx))
		argIdx++
	}
	if f.Category != "" {
		args = append(args, f.Category)
		clauses = append(clauses, fmt.Sprintf("category = $%d", argIdx))
		argIdx++
	}
	if f.Location != "" {
		args = append(args, "%"+f.Location+"%")
		clauses = append(clauses, fmt.Sprintf("location ILIKE $%d", argIdx))
		argIdx++
	}
	if f.Type != "" {
		args = append(args, string(f.Type))
		clauses = append(clauses, fmt.Sprintf("type = $%d", argIdx))
		argIdx++
	}
	if f.Status != "" {
		args = append(args, string(f.Status))
		clauses = append(clauses, fmt.Sprintf("status = $%d", argIdx))
		argIdx++
	}
	if f.TimeFrom != nil {
		args = append(args, *f.TimeFrom)
		clauses = append(clauses, fmt.Sprintf("event_time >= $%d", argIdx))
		argIdx++
	}
	if f.TimeTo != nil {
		args = append(args, *f.TimeTo)
		clauses = append(clauses, fmt.Sprintf("event_time <= $%d", argIdx))
		argIdx++
	}

	where := ""
	if len(clauses) > 0 {
		where = " WHERE " + strings.Join(clauses, " AND ")
	}

	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	if f.PageSize > 100 {
		f.PageSize = 100
	}

	var total int64
	countSQL := "SELECT count(*) FROM items" + where
	if err := r.tx.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	args = append(args, f.PageSize, offset)
	selectSQL := fmt.Sprintf(
		`SELECT id, record_no, type, title, description, category, location, event_time, contact, status, publisher_id, image_url, version, created_at, updated_at
		 FROM items%s ORDER BY created_at DESC LIMIT $%d OFFSET $%d`,
		where, argIdx, argIdx+1,
	)

	rows, err := r.tx.Query(ctx, selectSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []model.Item{}
	for rows.Next() {
		var it model.Item
		if err := rows.Scan(&it.ID, &it.RecordNo, &it.Type, &it.Title, &it.Description, &it.Category,
			&it.Location, &it.EventTime, &it.Contact, &it.Status, &it.PublisherID,
			&it.ImageURL, &it.Version, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}
