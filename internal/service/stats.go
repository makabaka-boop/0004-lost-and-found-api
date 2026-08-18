package service

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// StatsInput carries the time range for item statistics.
type StatsInput struct {
	TimeFrom string
	TimeTo   string
}

// ItemStatistics aggregates item counts by type, category, status and day.
func (s *Service) ItemStatistics(ctx context.Context, in StatsInput) (*model.ItemStats, error) {
	var out *model.ItemStats
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		stats, err := repository.NewStatsRepo(tx).ItemStats(ctx, repository.StatsTimeRange{From: in.TimeFrom, To: in.TimeTo})
		if err != nil {
			return err
		}
		out = stats
		return nil
	})
	return out, err
}
