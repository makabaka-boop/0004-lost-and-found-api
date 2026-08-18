package service

import (
	"context"
	"io"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/repository"
	"lostfound/internal/storage"
)

// AttachmentInput defines an uploaded attachment before persistence.
type AttachmentInput struct {
	ItemID    int64
	ObjectKey string
	MimeType  string
	Reader    io.Reader
}

// AddAttachment persists an attachment for an item via object storage.
func (s *Service) AddAttachment(ctx context.Context, st storage.Store, in AttachmentInput) (*model.Attachment, error) {
	if in.ObjectKey == "" || in.Reader == nil {
		return nil, errs.Validation("object_key 与文件内容不能为空", nil)
	}

	var a *model.Attachment
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		itemRepo := repository.NewItemRepo(tx)
		if _, err := itemRepo.GetByID(ctx, in.ItemID); err != nil {
			if isNoRows(err) {
				return errs.NotFound("物品不存在")
			}
			return err
		}

		url, size, err := st.Put(ctx, in.ObjectKey, in.Reader)
		if err != nil {
			return err
		}
		att := &model.Attachment{
			ItemID:    in.ItemID,
			ObjectKey: in.ObjectKey,
			URL:       url,
			MimeType:  in.MimeType,
			Size:      size,
		}
		if err := repository.NewAttachmentRepo(tx).Create(ctx, att); err != nil {
			return err
		}
		a = att
		return nil
	})
	return a, err
}

// ListAttachments returns all attachments for an item.
func (s *Service) ListAttachments(ctx context.Context, itemID int64) ([]model.Attachment, error) {
	var out []model.Attachment
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = repository.NewAttachmentRepo(tx).ListByItem(ctx, itemID)
		return err
	})
	return out, err
}

// DeleteAttachment removes an attachment reference and its stored object.
func (s *Service) DeleteAttachment(ctx context.Context, st storage.Store, itemID, attachmentID int64) error {
	return s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		attRepo := repository.NewAttachmentRepo(tx)
		atts, err := attRepo.ListByItem(ctx, itemID)
		if err != nil {
			return err
		}
		var target *model.Attachment
		for i := range atts {
			if atts[i].ID == attachmentID {
				target = &atts[i]
				break
			}
		}
		if target == nil {
			return errs.NotFound("附件不存在")
		}
		if err := attRepo.DeleteByID(ctx, attachmentID, itemID); err != nil {
			return err
		}
		return st.Delete(ctx, target.ObjectKey)
	})
}
