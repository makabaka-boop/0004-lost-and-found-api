package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// ClaimMaterialRepo persists supplementary claim materials.
type ClaimMaterialRepo struct {
	tx pgx.Tx
}

func NewClaimMaterialRepo(tx pgx.Tx) *ClaimMaterialRepo { return &ClaimMaterialRepo{tx: tx} }

// Create inserts a supplementary claim material.
func (r *ClaimMaterialRepo) Create(ctx context.Context, m *model.ClaimMaterial) error {
	return r.tx.QueryRow(ctx,
		`INSERT INTO claim_materials (claim_id, content, object_key) VALUES ($1,$2,$3) RETURNING id, created_at`,
		m.ClaimID, m.Content, m.ObjectKey,
	).Scan(&m.ID, &m.CreatedAt)
}

// ListByClaim returns all materials for a claim application.
func (r *ClaimMaterialRepo) ListByClaim(ctx context.Context, claimID int64) ([]model.ClaimMaterial, error) {
	rows, err := r.tx.Query(ctx,
		`SELECT id, claim_id, content, object_key, created_at
		 FROM claim_materials WHERE claim_id = $1 ORDER BY created_at ASC`, claimID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.ClaimMaterial{}
	for rows.Next() {
		var m model.ClaimMaterial
		if err := rows.Scan(&m.ID, &m.ClaimID, &m.Content, &m.ObjectKey, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
