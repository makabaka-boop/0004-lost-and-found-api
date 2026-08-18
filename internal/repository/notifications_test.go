package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"lostfound/internal/model"
)

func TestListByUserUnreadTotalMatchesUnreadRows(t *testing.T) {
	ctx := context.Background()
	itemID := int64(9001)
	createdAt := time.Date(2026, 8, 19, 9, 30, 0, 0, time.UTC)

	tx := &notificationListTx{
		totalNotifications: 2,
		unreadRows: []model.Notification{
			{
				ID:        101,
				UserID:    7,
				ItemID:    &itemID,
				Type:      model.NotifyClaimSubmitted,
				Title:     "new claim",
				Body:      "claim body",
				Read:      false,
				CreatedAt: createdAt,
			},
		},
	}

	notifications, total, err := NewNotificationRepo(tx).ListByUser(ctx, 7, true, 20, 0)
	if err != nil {
		t.Fatalf("ListByUser returned error: %v", err)
	}
	if len(notifications) != 1 {
		t.Fatalf("unread notifications length = %d, want 1", len(notifications))
	}
	if notifications[0].Read {
		t.Fatal("expected unread notification in filtered list")
	}
	if total != int64(len(notifications)) {
		t.Fatalf("assertion failed: unread total = %d, want %d", total, len(notifications))
	}
}

type notificationListTx struct {
	totalNotifications int64
	unreadRows         []model.Notification
}

func (tx *notificationListTx) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin call")
}

func (tx *notificationListTx) Commit(context.Context) error {
	return errors.New("unexpected Commit call")
}

func (tx *notificationListTx) Rollback(context.Context) error {
	return errors.New("unexpected Rollback call")
}

func (tx *notificationListTx) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	return 0, errors.New("unexpected CopyFrom call")
}

func (tx *notificationListTx) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults {
	return notificationBatchResults{}
}

func (tx *notificationListTx) LargeObjects() pgx.LargeObjects {
	return pgx.LargeObjects{}
}

func (tx *notificationListTx) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	return nil, errors.New("unexpected Prepare call")
}

func (tx *notificationListTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec call")
}

func (tx *notificationListTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if !strings.Contains(sql, "FROM notifications") {
		return nil, fmt.Errorf("unexpected query: %s", sql)
	}
	if !strings.Contains(sql, "read = false") {
		return nil, fmt.Errorf("expected unread list query, got: %s", sql)
	}
	return &notificationRows{rows: tx.unreadRows}, nil
}

func (tx *notificationListTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if !strings.Contains(sql, "SELECT count(*) FROM notifications") {
		return notificationRow{err: fmt.Errorf("unexpected query row: %s", sql)}
	}
	if strings.Contains(sql, "read = false") {
		return notificationRow{value: int64(len(tx.unreadRows))}
	}
	return notificationRow{value: tx.totalNotifications}
}

func (tx *notificationListTx) Conn() *pgx.Conn {
	return nil
}

type notificationBatchResults struct{}

func (notificationBatchResults) Exec() (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected batch Exec call")
}

func (notificationBatchResults) Query() (pgx.Rows, error) {
	return nil, errors.New("unexpected batch Query call")
}

func (notificationBatchResults) QueryRow() pgx.Row {
	return notificationRow{err: errors.New("unexpected batch QueryRow call")}
}

func (notificationBatchResults) Close() error {
	return nil
}

type notificationRow struct {
	value int64
	err   error
}

func (r notificationRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != 1 {
		return fmt.Errorf("count scan destinations = %d, want 1", len(dest))
	}
	total, ok := dest[0].(*int64)
	if !ok {
		return fmt.Errorf("count destination has type %T", dest[0])
	}
	*total = r.value
	return nil
}

type notificationRows struct {
	rows   []model.Notification
	index  int
	closed bool
}

func (r *notificationRows) Close() {
	r.closed = true
}

func (r *notificationRows) Err() error {
	return nil
}

func (r *notificationRows) CommandTag() pgconn.CommandTag {
	return pgconn.CommandTag{}
}

func (r *notificationRows) FieldDescriptions() []pgconn.FieldDescription {
	return nil
}

func (r *notificationRows) Next() bool {
	if r.index >= len(r.rows) {
		r.Close()
		return false
	}
	r.index++
	return true
}

func (r *notificationRows) Scan(dest ...any) error {
	if r.index == 0 || r.index > len(r.rows) {
		return errors.New("Scan called without current row")
	}
	if len(dest) != 8 {
		return fmt.Errorf("notification scan destinations = %d, want 8", len(dest))
	}
	row := r.rows[r.index-1]
	assignments := []func() error{
		func() error { return scanInt64(dest[0], row.ID) },
		func() error { return scanInt64(dest[1], row.UserID) },
		func() error { return scanInt64Ptr(dest[2], row.ItemID) },
		func() error { return scanNotificationType(dest[3], row.Type) },
		func() error { return scanString(dest[4], row.Title) },
		func() error { return scanString(dest[5], row.Body) },
		func() error { return scanBool(dest[6], row.Read) },
		func() error { return scanTime(dest[7], row.CreatedAt) },
	}
	for _, assign := range assignments {
		if err := assign(); err != nil {
			return err
		}
	}
	return nil
}

func (r *notificationRows) Values() ([]any, error) {
	if r.index == 0 || r.index > len(r.rows) {
		return nil, errors.New("Values called without current row")
	}
	row := r.rows[r.index-1]
	return []any{row.ID, row.UserID, row.ItemID, row.Type, row.Title, row.Body, row.Read, row.CreatedAt}, nil
}

func (r *notificationRows) RawValues() [][]byte {
	return nil
}

func (r *notificationRows) Conn() *pgx.Conn {
	return nil
}

func scanInt64(dest any, value int64) error {
	ptr, ok := dest.(*int64)
	if !ok {
		return fmt.Errorf("destination has type %T, want *int64", dest)
	}
	*ptr = value
	return nil
}

func scanInt64Ptr(dest any, value *int64) error {
	ptr, ok := dest.(**int64)
	if !ok {
		return fmt.Errorf("destination has type %T, want **int64", dest)
	}
	*ptr = value
	return nil
}

func scanNotificationType(dest any, value model.NotificationType) error {
	ptr, ok := dest.(*model.NotificationType)
	if !ok {
		return fmt.Errorf("destination has type %T, want *model.NotificationType", dest)
	}
	*ptr = value
	return nil
}

func scanString(dest any, value string) error {
	ptr, ok := dest.(*string)
	if !ok {
		return fmt.Errorf("destination has type %T, want *string", dest)
	}
	*ptr = value
	return nil
}

func scanBool(dest any, value bool) error {
	ptr, ok := dest.(*bool)
	if !ok {
		return fmt.Errorf("destination has type %T, want *bool", dest)
	}
	*ptr = value
	return nil
}

func scanTime(dest any, value time.Time) error {
	ptr, ok := dest.(*time.Time)
	if !ok {
		return fmt.Errorf("destination has type %T, want *time.Time", dest)
	}
	*ptr = value
	return nil
}
