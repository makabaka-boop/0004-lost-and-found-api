package service

import (
	"bytes"
	"context"
	"testing"
	"time"

	"lostfound/internal/model"
	"lostfound/internal/storage"
)

func TestAuthRegisterLogin(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	res, err := svc.Register(ctx, RegisterInput{
		Email:    "user1@example.com",
		Password: "secret123",
		Role:     model.RoleUser,
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if res.Token == "" || res.User.ID == 0 {
		t.Fatalf("expected token and user id, got %+v", res)
	}

	login, err := svc.Login(ctx, LoginInput{Identifier: "user1@example.com", Password: "secret123"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if login.User.ID != res.User.ID {
		t.Fatalf("login user id = %d, want %d", login.User.ID, res.User.ID)
	}

	if _, err := svc.Login(ctx, LoginInput{Identifier: "user1@example.com", Password: "wrong"}); err == nil {
		t.Fatal("expected error for wrong password")
	}
}

func TestNotificationAndStatsOnClaimFlow(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	adminRes, _ := svc.Register(ctx, RegisterInput{Email: "admin-notify@example.com", Password: "secret123", Role: model.RoleAdmin})
	userRes, _ := svc.Register(ctx, RegisterInput{Phone: "13800003333", Password: "secret123", Role: model.RoleUser})

	item, err := svc.CreateItem(ctx, CreateItemInput{
		Type:        model.TypeFound,
		Title:       "笔记本电脑",
		Description: "银色联想笔记本",
		Category:    "电子产品",
		Location:    "图书馆",
		EventTime:   time.Now().Add(-time.Hour),
		Contact:     "13800003333",
		PublisherID: adminRes.User.ID,
		Role:        model.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	claim, err := svc.SubmitClaim(ctx, SubmitClaimInput{
		ItemID:      item.ID,
		ApplicantID: userRes.User.ID,
		Role:        model.RoleUser,
		Contact:     "13800003333",
		Description: "我的电脑",
	})
	if err != nil {
		t.Fatalf("submit claim: %v", err)
	}

	// Publisher should have received a claim-submitted notification.
	notes, total, err := svc.ListNotifications(ctx, adminRes.User.ID, false, 1, 20)
	if err != nil {
		t.Fatalf("list notifications: %v", err)
	}
	if total == 0 {
		t.Fatal("expected at least one notification for the publisher")
	}
	found := false
	for _, n := range notes {
		if n.Type == model.NotifyClaimSubmitted {
			found = true
		}
	}
	if !found {
		t.Fatal("expected CLAIM_SUBMITTED notification")
	}

	// Statistics should reflect the item.
	stats, err := svc.ItemStatistics(ctx, StatsInput{})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.Total < 1 {
		t.Fatalf("stats total = %d, want >= 1", stats.Total)
	}

	// Matching: a LOST item in the same category should match this FOUND item.
	lost, err := svc.CreateItem(ctx, CreateItemInput{
		Type:        model.TypeLost,
		Title:       "丢失的电脑",
		Description: "银色联想笔记本",
		Category:    "电子产品",
		Location:    "图书馆",
		EventTime:   time.Now().Add(-2 * time.Hour),
		Contact:     "13800003333",
		PublisherID: userRes.User.ID,
		Role:        model.RoleUser,
	})
	if err != nil {
		t.Fatalf("create lost item: %v", err)
	}
	matches, err := svc.SuggestMatches(ctx, MatchInput{ItemID: lost.ID, Limit: 10})
	if err != nil {
		t.Fatalf("matches: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("expected at least one match suggestion")
	}

	_ = claim
}

func TestCancelClaimAndMaterials(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	adminRes, _ := svc.Register(ctx, RegisterInput{Email: "admin-cancel@example.com", Password: "secret123", Role: model.RoleAdmin})
	userRes, _ := svc.Register(ctx, RegisterInput{Phone: "13800004444", Password: "secret123", Role: model.RoleUser})

	item, err := svc.CreateItem(ctx, CreateItemInput{
		Type:        model.TypeFound,
		Title:       "公交卡",
		Description: "一张蓝色公交卡",
		Category:    "其他",
		Location:    "地铁站",
		EventTime:   time.Now().Add(-time.Hour),
		Contact:     "13800004444",
		PublisherID: adminRes.User.ID,
		Role:        model.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	claim, err := svc.SubmitClaim(ctx, SubmitClaimInput{
		ItemID:      item.ID,
		ApplicantID: userRes.User.ID,
		Role:        model.RoleUser,
		Contact:     "13800004444",
		Description: "我的卡",
	})
	if err != nil {
		t.Fatalf("submit claim: %v", err)
	}

	if _, err := svc.AddClaimMaterial(ctx, AddMaterialInput{
		ClaimID:   claim.ID,
		Applicant: Identity{ID: userRes.User.ID, Role: model.RoleUser},
		Content:   "卡号后四位 1234",
	}); err != nil {
		t.Fatalf("add material: %v", err)
	}

	mats, err := svc.ListClaimMaterials(ctx, claim.ID)
	if err != nil {
		t.Fatalf("list materials: %v", err)
	}
	if len(mats) != 1 {
		t.Fatalf("materials = %d, want 1", len(mats))
	}

	cancelled, err := svc.CancelClaim(ctx, claim.ID, Identity{ID: userRes.User.ID, Role: model.RoleUser})
	if err != nil {
		t.Fatalf("cancel claim: %v", err)
	}
	if cancelled.Status != model.ClaimCancelled {
		t.Fatalf("claim status = %s, want CANCELLED", cancelled.Status)
	}

	detail, _ := svc.ItemDetail(ctx, item.ID)
	if detail.Status != model.StatusOpen {
		t.Fatalf("item status = %s, want OPEN after cancel", detail.Status)
	}
}

func TestAttachmentUploadAndDelete(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	adminRes, _ := svc.Register(ctx, RegisterInput{Email: "admin-attach@example.com", Password: "secret123", Role: model.RoleAdmin})
	item, err := svc.CreateItem(ctx, CreateItemInput{
		Type:        model.TypeFound,
		Title:       "雨伞",
		Description: "黑色折叠伞",
		Category:    "其他",
		Location:    "门卫室",
		EventTime:   time.Now().Add(-time.Hour),
		Contact:     "13800005555",
		PublisherID: adminRes.User.ID,
		Role:        model.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	dir := t.TempDir()
	st := storage.NewLocal(dir)

	att, err := svc.AddAttachment(ctx, st, AttachmentInput{
		ItemID:    item.ID,
		ObjectKey: "umbrella.jpg",
		MimeType:  "image/jpeg",
		Reader:    bytes.NewReader([]byte("fake-image-bytes")),
	})
	if err != nil {
		t.Fatalf("add attachment: %v", err)
	}
	if att.Size != int64(len("fake-image-bytes")) {
		t.Fatalf("attachment size = %d", att.Size)
	}

	atts, err := svc.ListAttachments(ctx, item.ID)
	if err != nil {
		t.Fatalf("list attachments: %v", err)
	}
	if len(atts) != 1 {
		t.Fatalf("attachments = %d, want 1", len(atts))
	}

	if err := svc.DeleteAttachment(ctx, st, item.ID, att.ID); err != nil {
		t.Fatalf("delete attachment: %v", err)
	}
	atts, _ = svc.ListAttachments(ctx, item.ID)
	if len(atts) != 0 {
		t.Fatalf("attachments after delete = %d, want 0", len(atts))
	}
}

func TestCloseExpiredItems(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	adminRes, _ := svc.Register(ctx, RegisterInput{Email: "admin-expiry@example.com", Password: "secret123", Role: model.RoleAdmin})
	item, err := svc.CreateItem(ctx, CreateItemInput{
		Type:        model.TypeFound,
		Title:       "旧手表",
		Description: "很久以前的表",
		Category:    "其他",
		Location:    "公园",
		EventTime:   time.Now().Add(-100 * 24 * time.Hour), // far in the past
		Contact:     "13800006666",
		PublisherID: adminRes.User.ID,
		Role:        model.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	res, err := svc.CloseExpiredItems(ctx, 24*time.Hour, adminRes.User.ID)
	if err != nil {
		t.Fatalf("close expired: %v", err)
	}
	if res.Closed < 1 {
		t.Fatalf("closed = %d, want >= 1", res.Closed)
	}

	detail, _ := svc.ItemDetail(ctx, item.ID)
	if detail.Status != model.StatusClosed {
		t.Fatalf("item status = %s, want CLOSED", detail.Status)
	}
}
