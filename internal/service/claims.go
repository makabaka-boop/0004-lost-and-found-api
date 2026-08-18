package service

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// SubmitClaimInput is the payload for submitting a claim application.
type SubmitClaimInput struct {
	ItemID      int64
	ApplicantID int64
	Role        model.UserRole
	Contact     string
	Description string
}

// SubmitClaim creates a claim application and moves the item to CLAIM_PENDING atomically.
func (s *Service) SubmitClaim(ctx context.Context, in SubmitClaimInput) (*model.ClaimApplication, error) {
	ve := &model.ValidatableError{}
	if msg := model.ValidateContact(in.Contact); msg != "" {
		ve.Add("contact", msg)
	}
	if strings.TrimSpace(in.Description) == "" {
		ve.Add("description", "认领说明不能为空")
	} else if len([]rune(in.Description)) > model.MaxDescriptionLen {
		ve.Add("description", "认领说明不能超过 1000 字")
	}
	if ve.HasErrors() {
		return nil, errs.Validation("参数校验失败", ve.Fields)
	}

	var claim *model.ClaimApplication
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		itemRepo := repository.NewItemRepo(tx)
		claimRepo := repository.NewClaimRepo(tx)
		logRepo := repository.NewLogRepo(tx)

		if err := ensureUserByID(ctx, tx, in.ApplicantID, in.Role); err != nil {
			return err
		}

		it, err := itemRepo.GetByID(ctx, in.ItemID)
		if err != nil {
			if isNoRows(err) {
				return errs.NotFound("物品不存在")
			}
			return err
		}
		if it.Status != model.StatusOpen {
			_, _ = writeLog(ctx, logRepo, it.ID, it.Status, model.StatusClaimPending, LogEntry{OperatorID: in.ApplicantID, OperatorRole: in.Role}, model.ResultBlocked)
			return errs.Conflict("当前状态不可提交认领申请")
		}

		c := &model.ClaimApplication{
			ItemID:      in.ItemID,
			ApplicantID: in.ApplicantID,
			Contact:     in.Contact,
			Description: in.Description,
			Status:      model.ClaimPending,
		}
		if err := claimRepo.Create(ctx, c); err != nil {
			return err
		}

		if err := itemRepo.UpdateStatus(ctx, it.ID, model.StatusClaimPending, it.Version); err != nil {
			if isNoRows(err) {
				return errs.Conflict("物品已被并发修改，请重试")
			}
			return err
		}

		_, err = writeLog(ctx, logRepo, it.ID, it.Status, model.StatusClaimPending, LogEntry{OperatorID: in.ApplicantID, OperatorRole: in.Role}, model.ResultSuccess)
		if err != nil {
			return err
		}
		if notifyErr := s.notify(ctx, tx, NotificationEvent{
			Type:   model.NotifyClaimSubmitted,
			UserID: it.PublisherID,
			ItemID: &it.ID,
			Title:  "收到新的认领申请",
			Body:   "您的物品 " + it.Title + " 收到一条认领申请，请及时审核。",
		}); notifyErr != nil {
			return notifyErr
		}
		claim = c
		return nil
	})
	return claim, err
}

// ListClaims returns all claim applications for an item (admin only enforced at handler).
func (s *Service) ListClaims(ctx context.Context, itemID int64) ([]model.ClaimApplication, error) {
	var claims []model.ClaimApplication
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		claims, err = repository.NewClaimRepo(tx).ListByItem(ctx, itemID)
		return err
	})
	return claims, err
}

// ReviewClaimInput carries the review decision.
type ReviewClaimInput struct {
	ClaimID  int64
	Operator Identity
	Approve  bool
	Comment  string
}

// ReviewClaim approves or rejects a claim application, atomically updating item status.
func (s *Service) ReviewClaim(ctx context.Context, in ReviewClaimInput) (*model.ClaimApplication, error) {
	if in.Operator.Role != model.RoleAdmin {
		return nil, errs.Forbidden()
	}

	var claim *model.ClaimApplication
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		claimRepo := repository.NewClaimRepo(tx)
		itemRepo := repository.NewItemRepo(tx)
		logRepo := repository.NewLogRepo(tx)

		c, err := claimRepo.GetByID(ctx, in.ClaimID)
		if err != nil {
			if isNoRows(err) {
				return errs.NotFound("认领申请不存在")
			}
			return err
		}
		if c.Status != model.ClaimPending {
			return errs.Conflict("该认领申请已处理，不可重复审核")
		}

		it, err := itemRepo.GetByID(ctx, c.ItemID)
		if err != nil {
			if isNoRows(err) {
				return errs.NotFound("物品不存在")
			}
			return err
		}

		comment := &in.Comment

		if in.Approve {
			if it.Status != model.StatusClaimPending {
				_, _ = writeLog(ctx, logRepo, it.ID, it.Status, model.StatusClaimed, LogEntry{OperatorID: in.Operator.ID, OperatorRole: in.Operator.Role}, model.ResultBlocked)
				return errs.Conflict("物品当前状态不可被认领")
			}
			if err := itemRepo.UpdateStatus(ctx, it.ID, model.StatusClaimed, it.Version); err != nil {
				if isNoRows(err) {
					return errs.Conflict("物品已被并发修改，请重试")
				}
				return err
			}
			if err := claimRepo.UpdateStatus(ctx, c.ID, model.ClaimPending, model.ClaimApproved, comment, in.Operator.ID); err != nil {
				if isNoRows(err) {
					return errs.Conflict("申请已被并发处理")
				}
				return err
			}
			_, err = writeLog(ctx, logRepo, it.ID, it.Status, model.StatusClaimed, LogEntry{OperatorID: in.Operator.ID, OperatorRole: in.Operator.Role}, model.ResultSuccess)
			if err != nil {
				return err
			}
			if notifyErr := s.notify(ctx, tx, NotificationEvent{
				Type:   model.NotifyClaimApproved,
				UserID: c.ApplicantID,
				ItemID: &it.ID,
				Title:  "认领申请已通过",
				Body:   "您对 " + it.Title + " 的认领申请已审核通过。",
			}); notifyErr != nil {
				return notifyErr
			}
		} else {
			if it.Status != model.StatusClaimPending {
				_, _ = writeLog(ctx, logRepo, it.ID, it.Status, model.StatusOpen, LogEntry{OperatorID: in.Operator.ID, OperatorRole: in.Operator.Role}, model.ResultBlocked)
				return errs.Conflict("物品当前状态不可驳回")
			}
			if err := itemRepo.UpdateStatus(ctx, it.ID, model.StatusOpen, it.Version); err != nil {
				if isNoRows(err) {
					return errs.Conflict("物品已被并发修改，请重试")
				}
				return err
			}
			if err := claimRepo.UpdateStatus(ctx, c.ID, model.ClaimPending, model.ClaimRejected, comment, in.Operator.ID); err != nil {
				if isNoRows(err) {
					return errs.Conflict("申请已被并发处理")
				}
				return err
			}
			_, err = writeLog(ctx, logRepo, it.ID, it.Status, model.StatusOpen, LogEntry{OperatorID: in.Operator.ID, OperatorRole: in.Operator.Role}, model.ResultSuccess)
			if err != nil {
				return err
			}
			if notifyErr := s.notify(ctx, tx, NotificationEvent{
				Type:   model.NotifyClaimRejected,
				UserID: c.ApplicantID,
				ItemID: &it.ID,
				Title:  "认领申请被驳回",
				Body:   "您对 " + it.Title + " 的认领申请已被驳回。",
			}); notifyErr != nil {
				return notifyErr
			}
		}

		updatedClaim, err := claimRepo.GetByID(ctx, c.ID)
		if err != nil {
			return err
		}
		claim = updatedClaim
		return nil
	})
	return claim, err
}

// ListLogs returns the status change log for an item.
func (s *Service) ListLogs(ctx context.Context, itemID int64) ([]model.StatusChangeLog, error) {
	var logs []model.StatusChangeLog
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		logs, err = repository.NewLogRepo(tx).ListByItem(ctx, itemID)
		return err
	})
	return logs, err
}

// CancelClaim lets an applicant withdraw their own pending claim, returning the
// item to OPEN and recording the change in the audit log.
func (s *Service) CancelClaim(ctx context.Context, claimID int64, op Identity) (*model.ClaimApplication, error) {
	var claim *model.ClaimApplication
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		claimRepo := repository.NewClaimRepo(tx)
		itemRepo := repository.NewItemRepo(tx)
		logRepo := repository.NewLogRepo(tx)

		c, err := claimRepo.GetByID(ctx, claimID)
		if err != nil {
			if isNoRows(err) {
				return errs.NotFound("认领申请不存在")
			}
			return err
		}
		if c.ApplicantID != op.ID && op.Role != model.RoleAdmin {
			return errs.Forbidden()
		}
		if c.Status != model.ClaimPending {
			return errs.Conflict("仅待审核的申请可撤回")
		}

		it, err := itemRepo.GetByID(ctx, c.ItemID)
		if err != nil {
			return err
		}
		if it.Status != model.StatusClaimPending {
			return errs.Conflict("物品当前状态不可撤回")
		}
		if err := itemRepo.UpdateStatus(ctx, it.ID, model.StatusOpen, it.Version); err != nil {
			if isNoRows(err) {
				return errs.Conflict("物品已被并发修改，请重试")
			}
			return err
		}
		if err := claimRepo.UpdateStatus(ctx, c.ID, model.ClaimPending, model.ClaimCancelled, nil, op.ID); err != nil {
			return err
		}
		if _, err := writeLog(ctx, logRepo, it.ID, it.Status, model.StatusOpen, LogEntry{OperatorID: op.ID, OperatorRole: op.Role}, model.ResultSuccess); err != nil {
			return err
		}
		updated, err := claimRepo.GetByID(ctx, c.ID)
		if err != nil {
			return err
		}
		claim = updated
		return nil
	})
	return claim, err
}

// AddMaterialInput carries supplementary evidence for a claim.
type AddMaterialInput struct {
	ClaimID   int64
	Applicant Identity
	Content   string
	ObjectKey string
}

// AddClaimMaterial appends supplementary material to a pending claim.
func (s *Service) AddClaimMaterial(ctx context.Context, in AddMaterialInput) (*model.ClaimMaterial, error) {
	if out := model.ValidateMaterial(in.Content); out != "" {
		return nil, errs.Validation("参数校验失败", map[string]string{"content": out})
	}
	var m *model.ClaimMaterial
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		claimRepo := repository.NewClaimRepo(tx)
		c, err := claimRepo.GetByID(ctx, in.ClaimID)
		if err != nil {
			if isNoRows(err) {
				return errs.NotFound("认领申请不存在")
			}
			return err
		}
		if c.ApplicantID != in.Applicant.ID && in.Applicant.Role != model.RoleAdmin {
			return errs.Forbidden()
		}
		if c.Status != model.ClaimPending {
			return errs.Conflict("仅待审核的申请可补充材料")
		}
		mat := &model.ClaimMaterial{ClaimID: in.ClaimID, Content: in.Content, ObjectKey: in.ObjectKey}
		if err := repository.NewClaimMaterialRepo(tx).Create(ctx, mat); err != nil {
			return err
		}
		m = mat
		return nil
	})
	return m, err
}

// ListClaimMaterials returns all supplementary materials for a claim.
func (s *Service) ListClaimMaterials(ctx context.Context, claimID int64) ([]model.ClaimMaterial, error) {
	var out []model.ClaimMaterial
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = repository.NewClaimMaterialRepo(tx).ListByClaim(ctx, claimID)
		return err
	})
	return out, err
}

// rejectPendingClaims rejects all pending claims (used when an item is closed).
func rejectPendingClaims(ctx context.Context, tx pgx.Tx, itemID, reviewer int64, comment string) error {
	claimRepo := repository.NewClaimRepo(tx)
	claims, err := claimRepo.ListByItem(ctx, itemID)
	if err != nil {
		return err
	}
	for _, c := range claims {
		if c.Status == model.ClaimPending {
			if err := claimRepo.UpdateStatus(ctx, c.ID, model.ClaimPending, model.ClaimCancelled, &comment, reviewer); err != nil {
				if !isNoRows(err) {
					return err
				}
			}
		}
	}
	return nil
}
