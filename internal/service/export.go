package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// QueryLogsInput carries global log search constraints.
type QueryLogsInput struct {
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

// QueryLogs returns a filtered page of status-change logs plus the total.
func (s *Service) QueryLogs(ctx context.Context, in QueryLogsInput) ([]model.StatusChangeLog, int64, error) {
	var out []model.StatusChangeLog
	var total int64
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		logs, n, err := repository.NewLogQueryRepo(tx).Search(ctx, repository.LogFilter{
			ItemID:     in.ItemID,
			FromStatus: in.FromStatus,
			ToStatus:   in.ToStatus,
			Result:     in.Result,
			OperatorID: in.OperatorID,
			TimeFrom:   in.TimeFrom,
			TimeTo:     in.TimeTo,
			Page:       in.Page,
			PageSize:   in.PageSize,
		})
		if err != nil {
			return err
		}
		out, total = logs, n
		return nil
	})
	return out, total, err
}

// ExportLogsCSV renders matching logs into a CSV byte slice.
func (s *Service) ExportLogsCSV(ctx context.Context, in QueryLogsInput) ([]byte, error) {
	var buf bytes.Buffer
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		logs, err := repository.NewLogQueryRepo(tx).All(ctx, repository.LogFilter{
			ItemID:     in.ItemID,
			FromStatus: in.FromStatus,
			ToStatus:   in.ToStatus,
			Result:     in.Result,
			OperatorID: in.OperatorID,
			TimeFrom:   in.TimeFrom,
			TimeTo:     in.TimeTo,
		})
		if err != nil {
			return err
		}
		w := csv.NewWriter(&buf)
		if err := w.Write([]string{"id", "item_id", "from_status", "to_status", "operator_id", "operator_role", "reason", "result", "created_at"}); err != nil {
			return err
		}
		for _, l := range logs {
			row := []string{
				strconv.FormatInt(l.ID, 10),
				strconv.FormatInt(l.ItemID, 10),
				string(l.FromStatus),
				string(l.ToStatus),
				strconv.FormatInt(l.OperatorID, 10),
				string(l.OperatorRole),
				strings.ReplaceAll(derefString(l.Reason), "\n", " "),
				string(l.Result),
				l.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			}
			if err := w.Write(row); err != nil {
				return err
			}
		}
		w.Flush()
		return w.Error()
	})
	return buf.Bytes(), err
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
