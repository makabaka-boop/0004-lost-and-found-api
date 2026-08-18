package service

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// ExpiryResult summarizes one auto-close pass.
type ExpiryResult struct {
	Closed int `json:"closed"`
	Failed int `json:"failed"`
}

// CloseExpiredItems closes OPEN items whose event_time is older than the
// retention window, logging each transition and notifying publishers.
func (s *Service) CloseExpiredItems(ctx context.Context, retention time.Duration, operatorID int64) (ExpiryResult, error) {
	res := ExpiryResult{}
	cutoff := time.Now().Add(-retention)

	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		itemRepo := repository.NewItemRepo(tx)
		logRepo := repository.NewLogRepo(tx)

		items, err := itemRepo.ListExpiredOpen(ctx, cutoff)
		if err != nil {
			return err
		}
		for _, it := range items {
			if !model.CanTransition(it.Status, model.StatusClosed) {
				res.Failed++
				continue
			}
			if err := itemRepo.UpdateStatus(ctx, it.ID, model.StatusClosed, it.Version); err != nil {
				if isNoRows(err) {
					res.Failed++
					continue
				}
				return err
			}
			reason := "过期自动关闭"
			if _, err := writeLog(ctx, logRepo, it.ID, it.Status, model.StatusClosed, LogEntry{OperatorID: operatorID, OperatorRole: model.RoleAdmin, Reason: &reason}, model.ResultSuccess); err != nil {
				return err
			}
			if err := s.notify(ctx, tx, NotificationEvent{
				Type:   model.NotifyItemClosed,
				UserID: it.PublisherID,
				ItemID: &it.ID,
				Title:  "物品已自动关闭",
				Body:   "您的物品 " + it.Title + " 因超过保留期限已自动关闭。",
			}); err != nil {
				return err
			}
			res.Closed++
		}
		return nil
	})
	return res, err
}
