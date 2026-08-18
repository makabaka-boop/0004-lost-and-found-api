package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// LogRepo persists and retrieves status change logs.
type LogRepo struct {
	tx pgx.Tx
}

func NewLogRepo(tx pgx.Tx) *LogRepo { return &LogRepo{tx: tx} }

// Create inserts a status change log entry.
func (r *LogRepo) Create(ctx context.Context, l *model.StatusChangeLog) error {
	return r.tx.QueryRow(ctx,
		`INSERT INTO status_change_logs (item_id, from_status, to_status, operator_id, operator_role, reason, result)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at`,
		l.ItemID, string(l.FromStatus), string(l.ToStatus), l.OperatorID,
		string(l.OperatorRole), l.Reason, string(l.Result),
	).Scan(&l.ID, &l.CreatedAt)
}

// ListByItem returns all status change logs for an item in chronological order.
func (r *LogRepo) ListByItem(ctx context.Context, itemID int64) ([]model.StatusChangeLog, error) {
	rows, err := r.tx.Query(ctx,
		`SELECT id, item_id, from_status, to_status, operator_id, operator_role, reason, result, created_at
		 FROM status_change_logs WHERE item_id = $1 ORDER BY created_at ASC`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := []model.StatusChangeLog{}
	for rows.Next() {
		var l model.StatusChangeLog
		if err := rows.Scan(&l.ID, &l.ItemID, &l.FromStatus, &l.ToStatus,
			&l.OperatorID, &l.OperatorRole, &l.Reason, &l.Result, &l.CreatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}
