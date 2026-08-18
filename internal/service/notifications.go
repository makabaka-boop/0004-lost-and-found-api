package service

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// NotificationEvent is the durable payload written to the outbox alongside
// the in-app notification.
type NotificationEvent struct {
	Type   model.NotificationType `json:"type"`
	UserID int64                  `json:"user_id"`
	ItemID *int64                 `json:"item_id,omitempty"`
	Title  string                 `json:"title"`
	Body   string                 `json:"body"`
}

// notify writes an in-app notification and a durable outbox message atomically.
func (s *Service) notify(ctx context.Context, tx pgx.Tx, event NotificationEvent) error {
	n := &model.Notification{
		UserID: event.UserID,
		ItemID: event.ItemID,
		Type:   event.Type,
		Title:  event.Title,
		Body:   event.Body,
	}
	if err := repository.NewNotificationRepo(tx).Create(ctx, n); err != nil {
		return err
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return repository.NewOutboxRepo(tx).Create(ctx, &model.OutboxMessage{
		EventType: string(event.Type),
		Payload:   string(payload),
		Status:    model.OutboxPending,
	})
}

// ListNotifications returns a page of the caller's in-app notifications.
func (s *Service) ListNotifications(ctx context.Context, userID int64, onlyUnread bool, page, pageSize int) ([]model.Notification, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	var out []model.Notification
	var total int64
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, total, err = repository.NewNotificationRepo(tx).ListByUser(ctx, userID, onlyUnread, pageSize, (page-1)*pageSize)
		return err
	})
	return out, total, err
}

// MarkNotificationRead marks a caller's notification as read.
func (s *Service) MarkNotificationRead(ctx context.Context, userID, notifID int64) error {
	return s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := repository.NewNotificationRepo(tx).MarkRead(ctx, notifID, userID); err != nil {
			if isNoRows(err) {
				return errs.NotFound("通知不存在")
			}
			return err
		}
		return nil
	})
}
