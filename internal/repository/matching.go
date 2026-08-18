package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// MatchRepo finds similar opposite-type items for suggestions.
type MatchRepo struct {
	tx pgx.Tx
}

func NewMatchRepo(tx pgx.Tx) *MatchRepo { return &MatchRepo{tx: tx} }

// FindMatches returns opposite-type items sharing a category, ranked by location
// similarity (exact location match scores highest). The item is excluded.
func (r *MatchRepo) FindMatches(ctx context.Context, itemID int64, itemType model.ItemType, category string, limit int) ([]model.MatchSuggestion, error) {
	opposite := model.TypeFound
	if itemType == model.TypeFound {
		opposite = model.TypeLost
	}

	rows, err := r.tx.Query(ctx,
		`SELECT i.id, i.record_no, i.type, i.title, i.category, i.location,
		        CASE WHEN i.location = src.location THEN 1.0 ELSE 0.5 END AS score
		 FROM items i
		 JOIN items src ON src.id = $3
		 WHERE i.type = $1 AND i.category = $2 AND i.id <> $3 AND i.status = 'OPEN'
		 ORDER BY score DESC, i.created_at DESC
		 LIMIT $4`,
		string(opposite), category, itemID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.MatchSuggestion{}
	for rows.Next() {
		var m model.MatchSuggestion
		if err := rows.Scan(&m.MatchedID, &m.RecordNo, &m.Type, &m.Title, &m.Category, &m.Location, &m.Score); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
