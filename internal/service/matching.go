package service

import (
	"context"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// MatchInput requests suggestions for a single item.
type MatchInput struct {
	ItemID int64
	Limit  int
}

// SuggestMatches finds opposite-type items sharing the same category.
func (s *Service) SuggestMatches(ctx context.Context, in MatchInput) ([]model.MatchSuggestion, error) {
	if in.Limit < 1 {
		in.Limit = 10
	}
	if in.Limit > 50 {
		in.Limit = 50
	}
	var out []model.MatchSuggestion
	err := s.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		itemRepo := repository.NewItemRepo(tx)
		it, err := itemRepo.GetByID(ctx, in.ItemID)
		if err != nil {
			if isNoRows(err) {
				return errs.NotFound("物品不存在")
			}
			return err
		}
		matches, err := repository.NewMatchRepo(tx).FindMatches(ctx, in.ItemID, it.Type, it.Category, in.Limit)
		if err != nil {
			return err
		}
		out = matches
		return nil
	})
	return out, err
}
