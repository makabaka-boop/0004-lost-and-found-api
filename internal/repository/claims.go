package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// ClaimRepo persists and retrieves claim applications.
type ClaimRepo struct {
	tx pgx.Tx
}

func NewClaimRepo(tx pgx.Tx) *ClaimRepo { return &ClaimRepo{tx: tx} }

// Create inserts a claim application.
func (r *ClaimRepo) Create(ctx context.Context, c *model.ClaimApplication) error {
	return r.tx.QueryRow(ctx,
		`INSERT INTO claim_applications (item_id, applicant_id, contact, description, status)
		 VALUES ($1,$2,$3,$4,$5) RETURNING id, created_at, updated_at`,
		c.ItemID, c.ApplicantID, c.Contact, c.Description, string(c.Status),
	).Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt)
}

// ListByItem returns all claim applications for an item.
func (r *ClaimRepo) ListByItem(ctx context.Context, itemID int64) ([]model.ClaimApplication, error) {
	rows, err := r.tx.Query(ctx,
		`SELECT id, item_id, applicant_id, contact, description, status, review_comment, reviewed_by, reviewed_at, created_at, updated_at
		 FROM claim_applications WHERE item_id = $1 ORDER BY created_at DESC`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	claims := []model.ClaimApplication{}
	for rows.Next() {
		var c model.ClaimApplication
		if err := rows.Scan(&c.ID, &c.ItemID, &c.ApplicantID, &c.Contact, &c.Description,
			&c.Status, &c.ReviewComment, &c.ReviewedBy, &c.ReviewedAt,
			&c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		claims = append(claims, c)
	}
	return claims, rows.Err()
}

// GetByID fetches one claim application.
func (r *ClaimRepo) GetByID(ctx context.Context, id int64) (*model.ClaimApplication, error) {
	c := &model.ClaimApplication{}
	err := r.tx.QueryRow(ctx,
		`SELECT id, item_id, applicant_id, contact, description, status, review_comment, reviewed_by, reviewed_at, created_at, updated_at
		 FROM claim_applications WHERE id = $1`, id,
	).Scan(&c.ID, &c.ItemID, &c.ApplicantID, &c.Contact, &c.Description,
		&c.Status, &c.ReviewComment, &c.ReviewedBy, &c.ReviewedAt,
		&c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// UpdateStatus updates the claim status guarded by a where clause enforcing the transition.
func (r *ClaimRepo) UpdateStatus(ctx context.Context, id int64, from, to model.ClaimStatus, comment *string, reviewer int64) error {
	tag, err := r.tx.Exec(ctx,
		`UPDATE claim_applications SET status=$1, review_comment=$2, reviewed_by=$3, reviewed_at=now(), updated_at=now()
		 WHERE id=$4 AND status=$5`,
		string(to), comment, reviewer, id, string(from),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
