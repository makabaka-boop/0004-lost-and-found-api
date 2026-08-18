package service

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// CreateItemInput is the validated payload for creating an item.
type CreateItemInput struct {
	Type        model.ItemType
	Title       string
	Description string
	Category    string
	Location    string
	EventTime   time.Time
	Contact     string
	ImageURL    *string
	PublisherID int64
	Role        model.UserRole
}

// CreateItem validates and persists a new item.
func (s *Service) CreateItem(ctx context.Context, in CreateItemInput) (*model.Item, error) {
	if err := validateItemFields(in.Type, in.Title, in.Description, in.Category, in.Location, in.EventTime, in.Contact); err != nil {
		return nil, err
	}

	item := &model.Item{
		RecordNo:    fmt.Sprintf("LF%s", time.Now().Format("20060102150405")+fmt.Sprintf("%06d", in.PublisherID%1000000)),
		Type:        in.Type,
		Title:       in.Title,
		Description: in.Description,
		Category:    in.Category,
		Location:    in.Location,
		EventTime:   in.EventTime,
		Contact:     in.Contact,
		Status:      model.StatusOpen,
		PublisherID: in.PublisherID,
		ImageURL:    in.ImageURL,
		Version:     0,
	}

	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := ensureUserByID(ctx, tx, in.PublisherID, in.Role); err != nil {
			return err
		}
		if err := repository.NewItemRepo(tx).Create(ctx, item); err != nil {
			return err
		}
		_, err := writeLog(ctx, repository.NewLogRepo(tx), item.ID, "", model.StatusOpen, LogEntry{OperatorID: in.PublisherID, OperatorRole: in.Role}, model.ResultSuccess)
		return err
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

// ItemDetail returns a single item by id.
func (s *Service) ItemDetail(ctx context.Context, id int64) (*model.Item, error) {
	var item *model.Item
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		it, err := repository.NewItemRepo(tx).GetByID(ctx, id)
		if err != nil {
			if isNoRows(err) {
				return errs.NotFound("物品不存在")
			}
			return err
		}
		item = it
		return nil
	})
	return item, err
}

// ListItems returns a page of items matching the filter.
func (s *Service) ListItems(ctx context.Context, f repository.ItemFilter) ([]model.Item, int64, error) {
	var items []model.Item
	var total int64
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		items, total, err = repository.NewItemRepo(tx).Search(ctx, f)
		return err
	})
	return items, total, err
}

// UpdateItemInput carries editable fields plus caller identity.
type UpdateItemInput struct {
	ID          int64
	Title       string
	Description string
	Category    string
	Location    string
	EventTime   time.Time
	Contact     string
	ImageURL    *string
	Operator    Identity
}

// UpdateItem validates and updates an item's business fields (only for publisher/admin, non-terminal states).
func (s *Service) UpdateItem(ctx context.Context, in UpdateItemInput) (*model.Item, error) {
	if err := validateItemFields(model.TypeLost, in.Title, in.Description, in.Category, in.Location, in.EventTime, in.Contact); err != nil {
		return nil, err
	}

	var updated *model.Item
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		repo := repository.NewItemRepo(tx)
		it, err := repo.GetByID(ctx, in.ID)
		if err != nil {
			if isNoRows(err) {
				return errs.NotFound("物品不存在")
			}
			return err
		}
		if it.PublisherID != in.Operator.ID && in.Operator.Role != model.RoleAdmin {
			return errs.Forbidden()
		}
		if it.Status == model.StatusClaimed || it.Status == model.StatusClosed {
			return errs.Conflict("终态记录不可修改业务字段")
		}

		it.Title = in.Title
		it.Description = in.Description
		it.Category = in.Category
		it.Location = in.Location
		it.EventTime = in.EventTime
		it.Contact = in.Contact
		it.ImageURL = in.ImageURL

		if err := repo.Update(ctx, it); err != nil {
			if isNoRows(err) {
				return errs.Conflict("记录已被并发修改，请重试")
			}
			return err
		}
		it.Version++
		updated = it
		return nil
	})
	return updated, err
}

// SoftClose marks an item CLOSED (soft delete) and logs the transition.
func (s *Service) SoftClose(ctx context.Context, id int64, op Identity, reason string) error {
	return s.changeStatus(ctx, id, model.StatusClosed, op, &reason)
}

// ChangeStatus applies a manual status change, blocking illegal transitions.
func (s *Service) ChangeStatus(ctx context.Context, id int64, target model.ItemStatus, op Identity, reason string) error {
	return s.changeStatus(ctx, id, target, op, &reason)
}

func (s *Service) changeStatus(ctx context.Context, id int64, target model.ItemStatus, op Identity, reason *string) error {
	return s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		repo := repository.NewItemRepo(tx)
		logRepo := repository.NewLogRepo(tx)

		it, err := repo.GetByID(ctx, id)
		if err != nil {
			if isNoRows(err) {
				return errs.NotFound("物品不存在")
			}
			return err
		}

		if it.PublisherID != op.ID && op.Role != model.RoleAdmin {
			return errs.Forbidden()
		}

		if !model.CanTransition(it.Status, target) {
			_, _ = writeLog(ctx, logRepo, it.ID, it.Status, target, LogEntry{OperatorID: op.ID, OperatorRole: op.Role, Reason: reason}, model.ResultBlocked)
			return errs.Conflict(fmt.Sprintf("非法状态流转: %s -> %s", it.Status, target))
		}

		if err := repo.UpdateStatus(ctx, id, target, it.Version); err != nil {
			if isNoRows(err) {
				return errs.Conflict("记录已被并发修改，请重试")
			}
			return err
		}

		if target == model.StatusClosed {
			if err := rejectPendingClaims(ctx, tx, it.ID, op.ID, "该物品已关闭"); err != nil {
				return err
			}
		}

		_, err = writeLog(ctx, logRepo, it.ID, it.Status, target, LogEntry{OperatorID: op.ID, OperatorRole: op.Role, Reason: reason}, model.ResultSuccess)
		return err
	})
}

func validateItemFields(t model.ItemType, title, description, category, location string, eventTime time.Time, contact string) error {
	ve := &model.ValidatableError{}

	if !model.ValidItemType(t) {
		ve.Add("type", "类型必须为 FOUND 或 LOST")
	}
	if title == "" {
		ve.Add("title", "标题不能为空")
	} else if len([]rune(title)) > model.MaxTitleLen {
		ve.Add("title", "标题不能超过 64 字")
	}
	if description == "" {
		ve.Add("description", "描述不能为空")
	} else if len([]rune(description)) > model.MaxDescriptionLen {
		ve.Add("description", "描述不能超过 1000 字")
	}
	if !model.ValidCategory(category) {
		ve.Add("category", "分类必须是预定义枚举之一")
	}
	if location == "" {
		ve.Add("location", "地点不能为空")
	} else if len([]rune(location)) > model.MaxLocationLen {
		ve.Add("location", "地点不能超过 128 字")
	}
	if !model.NotFutureTime(eventTime) {
		ve.Add("event_time", "遗失/拾获时间不得晚于当前时间")
	}
	if msg := model.ValidateContact(contact); msg != "" {
		ve.Add("contact", msg)
	}

	if ve.HasErrors() {
		return errs.Validation("参数校验失败", ve.Fields)
	}
	return nil
}
