package service

import (
	"context"
	"os"
	"testing"
	"time"

	"lostfound/internal/model"
	"lostfound/internal/postgres"
	"lostfound/internal/repository"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, url, 4, 1)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return New(repository.NewStore(pool))
}

func TestClaimLifecycle(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	adminID, err := svc.EnsureUser(ctx, model.RoleAdmin, nil, strPtr("admin@example.com"))
	if err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	userID, err := svc.EnsureUser(ctx, model.RoleUser, strPtr("13800001111"), nil)
	if err != nil {
		t.Fatalf("ensure user: %v", err)
	}

	item, err := svc.CreateItem(ctx, CreateItemInput{
		Type:        model.TypeFound,
		Title:       "黑色钱包",
		Description: "内有身份证与银行卡",
		Category:    "箱包",
		Location:    "3号楼大厅",
		EventTime:   time.Now().Add(-time.Hour),
		Contact:     "13800001111",
		PublisherID: adminID,
		Role:        model.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	if item.Status != model.StatusOpen {
		t.Fatalf("item status = %s, want OPEN", item.Status)
	}

	// Submit claim moves item to CLAIM_PENDING.
	claim, err := svc.SubmitClaim(ctx, SubmitClaimInput{
		ItemID:      item.ID,
		ApplicantID: userID,
		Role:        model.RoleUser,
		Contact:     "13800001111",
		Description: "我是失主，钱包特征描述",
	})
	if err != nil {
		t.Fatalf("submit claim: %v", err)
	}
	if claim.Status != model.ClaimPending {
		t.Fatalf("claim status = %s, want PENDING", claim.Status)
	}

	detail, _ := svc.ItemDetail(ctx, item.ID)
	if detail.Status != model.StatusClaimPending {
		t.Fatalf("item status = %s, want CLAIM_PENDING", detail.Status)
	}

	// Approve -> item CLAIMED, claim APPROVED.
	reviewed, err := svc.ReviewClaim(ctx, ReviewClaimInput{
		ClaimID:  claim.ID,
		Operator: Identity{ID: adminID, Role: model.RoleAdmin},
		Approve:  true,
		Comment:  "确认无误",
	})
	if err != nil {
		t.Fatalf("review claim: %v", err)
	}
	if reviewed.Status != model.ClaimApproved {
		t.Fatalf("claim status = %s, want APPROVED", reviewed.Status)
	}
	detail, _ = svc.ItemDetail(ctx, item.ID)
	if detail.Status != model.StatusClaimed {
		t.Fatalf("item status = %s, want CLAIMED", detail.Status)
	}

	// Further status change on CLAIMED must be blocked.
	err = svc.ChangeStatus(ctx, item.ID, model.StatusOpen, Identity{ID: adminID, Role: model.RoleAdmin}, "try reopen")
	if err == nil {
		t.Fatal("expected illegal transition error from CLAIMED")
	}

	// Re-review must fail.
	_, err = svc.ReviewClaim(ctx, ReviewClaimInput{
		ClaimID:  claim.ID,
		Operator: Identity{ID: adminID, Role: model.RoleAdmin},
		Approve:  true,
	})
	if err == nil {
		t.Fatal("expected error re-reviewing a processed claim")
	}
}

func TestIllegalTransitionLogged(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	adminID, _ := svc.EnsureUser(ctx, model.RoleAdmin, nil, strPtr("admin2@example.com"))
	item, err := svc.CreateItem(ctx, CreateItemInput{
		Type:        model.TypeLost,
		Title:       "钥匙",
		Description: "一串钥匙",
		Category:    "钥匙",
		Location:    "食堂",
		EventTime:   time.Now().Add(-time.Hour),
		Contact:     "13800002222",
		PublisherID: adminID,
		Role:        model.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	// OPEN -> CLAIMED is illegal and should be blocked with a log.
	err = svc.ChangeStatus(ctx, item.ID, model.StatusClaimed, Identity{ID: adminID, Role: model.RoleAdmin}, "bypass")
	if err == nil {
		t.Fatal("expected error for OPEN -> CLAIMED")
	}

	logs, err := svc.ListLogs(ctx, item.ID)
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	foundBlocked := false
	for _, l := range logs {
		if l.Result == model.ResultBlocked {
			foundBlocked = true
		}
	}
	if !foundBlocked {
		t.Fatal("expected a BLOCKED log entry for illegal transition")
	}
}

func strPtr(s string) *string { return &s }
