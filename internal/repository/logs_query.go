package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// LogFilter carries search constraints for querying status-change logs globally.
type LogFilter struct {
	ItemID     int64
	FromStatus model.ItemStatus
	ToStatus   model.ItemStatus
	Result     model.LogResult
	OperatorID int64
	TimeFrom   *string
	TimeTo     *string
	Page       int
	PageSize   int
}

// LogQueryRepo provides global query/export over status change logs.
type LogQueryRepo struct {
	tx pgx.Tx
}

func NewLogQueryRepo(tx pgx.Tx) *LogQueryRepo { return &LogQueryRepo{tx: tx} }

// Search returns a filtered page of logs plus the total count.
func (r *LogQueryRepo) Search(ctx context.Context, f LogFilter) ([]model.StatusChangeLog, int64, error) {
	where, args := r.buildWhere(f)

	var total int64
	if err := r.tx.QueryRow(ctx, "SELECT count(*) FROM status_change_logs"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	if f.PageSize > 200 {
		f.PageSize = 200
	}
	offset := (f.Page - 1) * f.PageSize
	args = append(args, f.PageSize, offset)

	rows, err := r.tx.Query(ctx,
		`SELECT id, item_id, from_status, to_status, operator_id, operator_role, reason, result, created_at
		 FROM status_change_logs`+where+` ORDER BY created_at DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []model.StatusChangeLog{}
	for rows.Next() {
		var l model.StatusChangeLog
		if err := rows.Scan(&l.ID, &l.ItemID, &l.FromStatus, &l.ToStatus, &l.OperatorID, &l.OperatorRole, &l.Reason, &l.Result, &l.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

// All returns every matching log row (no pagination) for CSV export.
func (r *LogQueryRepo) All(ctx context.Context, f LogFilter) ([]model.StatusChangeLog, error) {
	where, args := r.buildWhere(f)
	rows, err := r.tx.Query(ctx,
		`SELECT id, item_id, from_status, to_status, operator_id, operator_role, reason, result, created_at
		 FROM status_change_logs`+where+` ORDER BY created_at ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.StatusChangeLog{}
	for rows.Next() {
		var l model.StatusChangeLog
		if err := rows.Scan(&l.ID, &l.ItemID, &l.FromStatus, &l.ToStatus, &l.OperatorID, &l.OperatorRole, &l.Reason, &l.Result, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *LogQueryRepo) buildWhere(f LogFilter) (string, []any) {
	var clauses []string
	args := []any{}
	idx := 1
	add := func(val any, cond string) {
		args = append(args, val)
		clauses = append(clauses, " "+cond+" $"+itoa(idx))
		idx++
	}
	if f.ItemID > 0 {
		add(f.ItemID, "item_id =")
	}
	if f.FromStatus != "" {
		add(string(f.FromStatus), "from_status =")
	}
	if f.ToStatus != "" {
		add(string(f.ToStatus), "to_status =")
	}
	if f.Result != "" {
		add(string(f.Result), "result =")
	}
	if f.OperatorID > 0 {
		add(f.OperatorID, "operator_id =")
	}
	if f.TimeFrom != nil {
		add(*f.TimeFrom, "created_at >=")
	}
	if f.TimeTo != nil {
		add(*f.TimeTo, "created_at <=")
	}
	where := ""
	if len(clauses) > 0 {
		where = " WHERE" + joinAnd(clauses)
	}
	return where, args
}
