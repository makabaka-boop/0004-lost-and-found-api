package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
)

// StatsRepo runs aggregation queries for the statistics endpoints.
type StatsRepo struct {
	tx pgx.Tx
}

func NewStatsRepo(tx pgx.Tx) *StatsRepo { return &StatsRepo{tx: tx} }

// StatsTimeRange bounds aggregation queries by event_time.
type StatsTimeRange struct {
	From string
	To   string
}

// ItemStats aggregates item counts across type, category, status and day.
func (r *StatsRepo) ItemStats(ctx context.Context, tr StatsTimeRange) (*model.ItemStats, error) {
	where, args := timeClause(tr, 0)

	var total int64
	if err := r.tx.QueryRow(ctx, "SELECT count(*) FROM items"+where, args...).Scan(&total); err != nil {
		return nil, err
	}

	byType, err := r.bucket(ctx, "type", where, args)
	if err != nil {
		return nil, err
	}
	byCategory, err := r.bucket(ctx, "category", where, args)
	if err != nil {
		return nil, err
	}
	byStatus, err := r.bucket(ctx, "status", where, args)
	if err != nil {
		return nil, err
	}
	byDay, err := r.daySeries(ctx, where, args)
	if err != nil {
		return nil, err
	}

	return &model.ItemStats{
		Total:      total,
		ByType:     byType,
		ByCategory: byCategory,
		ByStatus:   byStatus,
		ByDay:      byDay,
	}, nil
}

func (r *StatsRepo) bucket(ctx context.Context, col, where string, args []any) ([]model.StatsBucket, error) {
	rows, err := r.tx.Query(ctx, "SELECT "+col+" AS k, count(*) FROM items"+where+" GROUP BY "+col+" ORDER BY count(*) DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.StatsBucket{}
	for rows.Next() {
		var b model.StatsBucket
		if err := rows.Scan(&b.Key, &b.Count); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *StatsRepo) daySeries(ctx context.Context, where string, args []any) ([]model.DayBucket, error) {
	rows, err := r.tx.Query(ctx,
		"SELECT to_char(event_time, 'YYYY-MM-DD') AS d, count(*) FROM items"+where+" GROUP BY d ORDER BY d ASC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.DayBucket{}
	for rows.Next() {
		var b model.DayBucket
		if err := rows.Scan(&b.Day, &b.Count); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// timeClause builds an optional event_time range predicate starting args at offset.
func timeClause(tr StatsTimeRange, offset int) (string, []any) {
	var clauses []string
	args := []any{}
	idx := offset + 1
	if tr.From != "" {
		args = append(args, tr.From)
		clauses = append(clauses, "created_at >= $"+itoa(idx))
		idx++
	}
	if tr.To != "" {
		args = append(args, tr.To)
		clauses = append(clauses, "created_at <= $"+itoa(idx))
	}
	where := ""
	if len(clauses) > 0 {
		where = " WHERE " + joinAnd(clauses)
	}
	return where, args
}

func itoa(i int) string {
	return fmtInt(i)
}
