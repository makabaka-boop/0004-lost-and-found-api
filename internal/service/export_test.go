package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"lostfound/internal/model"
)

func TestExportLogsCSVKeepsMultilineReasonOnSinglePhysicalLine(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	email := fmt.Sprintf("export-csv-%d@example.com", time.Now().UnixNano())
	adminID, err := svc.EnsureUser(ctx, model.RoleAdmin, nil, strPtr(email))
	if err != nil {
		t.Fatalf("ensure admin: %v", err)
	}

	item, err := svc.CreateItem(ctx, CreateItemInput{
		Type:        model.TypeFound,
		Title:       "蓝色水杯",
		Description: "带贴纸的水杯",
		Category:    "其他",
		Location:    "一楼前台",
		EventTime:   time.Now().Add(-time.Hour),
		Contact:     "13800007777",
		PublisherID: adminID,
		Role:        model.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	reason := "第一行说明\n第二行说明"
	if err := svc.ChangeStatus(ctx, item.ID, model.StatusClosed, Identity{ID: adminID, Role: model.RoleAdmin}, reason); err != nil {
		t.Fatalf("change status: %v", err)
	}

	exported, err := svc.ExportLogsCSV(ctx, QueryLogsInput{ItemID: item.ID})
	if err != nil {
		t.Fatalf("export logs csv: %v", err)
	}

	physicalLines := strings.Split(strings.TrimSuffix(string(exported), "\n"), "\n")
	if got, want := len(physicalLines), 3; got != want {
		t.Fatalf("assertion failed: exported CSV should keep one physical line per log entry; got %d physical lines, want %d\n%s", got, want, string(exported))
	}
}
