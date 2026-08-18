package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"lostfound/internal/model"
	"lostfound/internal/postgres"
	"lostfound/internal/repository"
	"lostfound/internal/service"
)

func TestItemStatsPassesTimeToAndBuildsEventTimeBounds(t *testing.T) {
	svc := service.New(statsCaptureStore{})
	handler := NewRouter(svc, fakePinger{up: true}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/stats/items?time_from=2025-01-02T12%3A00%3A00Z&time_to=2025-01-02T12%3A00%3A01Z", nil)
	req.Header.Set("X-User-Id", "1")
	req.Header.Set("X-User-Role", string(model.RoleAdmin))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("assertion failed: stats endpoint did not pass a complete event_time range; status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestItemStatsUsesEventTimeRangeAndInclusiveTimeTo(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}

	ctx := context.Background()
	pool, err := postgres.Connect(ctx, dbURL, 4, 1)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	var itemIDs []int64
	var userIDs []int64
	t.Cleanup(func() {
		for _, id := range itemIDs {
			_, _ = pool.Exec(ctx, "DELETE FROM status_change_logs WHERE item_id=$1", id)
			_, _ = pool.Exec(ctx, "DELETE FROM notifications WHERE item_id=$1", id)
			_, _ = pool.Exec(ctx, "DELETE FROM attachments WHERE item_id=$1", id)
			_, _ = pool.Exec(ctx, "DELETE FROM claim_applications WHERE item_id=$1", id)
			_, _ = pool.Exec(ctx, "DELETE FROM items WHERE id=$1", id)
		}
		for _, id := range userIDs {
			_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id=$1", id)
		}
		pool.Close()
	})

	svc := service.New(repository.NewStore(pool))
	handler := NewRouter(svc, fakePinger{up: true}, nil)

	runID := time.Now().UTC().UnixNano()
	adminBaseID := int64(900000000000 + runID%100000000)
	anchor := time.Now().UTC().Add(-30 * 24 * time.Hour)
	from := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 12, 0, 0, 0, time.UTC).
		Add(time.Duration(runID%3600) * time.Second)
	to := from.Add(time.Second)
	afterTo := to.Add(time.Second)

	openID := createStatsItem(t, handler, adminBaseID, model.TypeFound, "stats-range-open", "电子产品", from)
	itemIDs = append(itemIDs, openID)
	userIDs = append(userIDs, adminBaseID)

	closedPublisherID := adminBaseID + 1
	closedID := createStatsItem(t, handler, closedPublisherID, model.TypeLost, "stats-range-closed-boundary", "证件", to)
	itemIDs = append(itemIDs, closedID)
	userIDs = append(userIDs, closedPublisherID)
	closeStatsItem(t, handler, adminBaseID, closedID)

	outsidePublisherID := adminBaseID + 2
	outsideID := createStatsItem(t, handler, outsidePublisherID, model.TypeFound, "stats-range-outside", "钥匙", afterTo)
	itemIDs = append(itemIDs, outsideID)
	userIDs = append(userIDs, outsidePublisherID)

	statsPath := "/api/v1/stats/items?time_from=" + url.QueryEscape(from.Format(time.RFC3339Nano)) +
		"&time_to=" + url.QueryEscape(to.Format(time.RFC3339Nano))
	req := httptest.NewRequest(http.MethodGet, statsPath, nil)
	req.Header.Set("X-User-Id", fmt.Sprint(adminBaseID))
	req.Header.Set("X-User-Role", string(model.RoleAdmin))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("stats status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	var response struct {
		Data model.ItemStats `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode stats response: %v; body=%s", err, rec.Body.String())
	}
	stats := response.Data

	if stats.Total != 2 {
		t.Fatalf("stats total = %d, want 2 for event_time closed range [%s, %s]", stats.Total, from.Format(time.RFC3339Nano), to.Format(time.RFC3339Nano))
	}
	assertBucketCount(t, "by_type", stats.ByType, string(model.TypeFound), 1)
	assertBucketCount(t, "by_type", stats.ByType, string(model.TypeLost), 1)
	assertBucketCount(t, "by_category", stats.ByCategory, "电子产品", 1)
	assertBucketCount(t, "by_category", stats.ByCategory, "证件", 1)
	assertBucketCount(t, "by_category", stats.ByCategory, "钥匙", 0)
	assertBucketCount(t, "by_status", stats.ByStatus, string(model.StatusOpen), 1)
	assertBucketCount(t, "by_status", stats.ByStatus, string(model.StatusClosed), 1)
	if len(stats.ByDay) != 1 || stats.ByDay[0].Count != 2 {
		t.Fatalf("by_day = %+v, want exactly one day bucket with count 2", stats.ByDay)
	}
}

func createStatsItem(t *testing.T, handler http.Handler, publisherID int64, typ model.ItemType, title, category string, eventTime time.Time) int64 {
	t.Helper()
	body, err := json.Marshal(struct {
		Type        model.ItemType `json:"type"`
		Title       string         `json:"title"`
		Description string         `json:"description"`
		Category    string         `json:"category"`
		Location    string         `json:"location"`
		EventTime   time.Time      `json:"event_time"`
		Contact     string         `json:"contact"`
	}{
		Type:        typ,
		Title:       title,
		Description: "range regression fixture",
		Category:    category,
		Location:    "stats test location",
		EventTime:   eventTime,
		Contact:     "13800009999",
	})
	if err != nil {
		t.Fatalf("marshal item body: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/items", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-Id", fmt.Sprint(publisherID))
	req.Header.Set("X-User-Role", string(model.RoleAdmin))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create item status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}

	var response struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode create response: %v; body=%s", err, rec.Body.String())
	}
	if response.Data.ID == 0 {
		t.Fatalf("created item id = 0; body=%s", rec.Body.String())
	}
	return response.Data.ID
}

func closeStatsItem(t *testing.T, handler http.Handler, adminID, itemID int64) {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/items/%d", itemID), nil)
	req.Header.Set("X-User-Id", fmt.Sprint(adminID))
	req.Header.Set("X-User-Role", string(model.RoleAdmin))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("close item status = %d, want 204; body=%s", rec.Code, rec.Body.String())
	}
}

func assertBucketCount(t *testing.T, name string, buckets []model.StatsBucket, key string, want int64) {
	t.Helper()
	var got int64
	for _, bucket := range buckets {
		if bucket.Key == key {
			got = bucket.Count
			break
		}
	}
	if got != want {
		t.Fatalf("%s[%q] = %d, want %d; buckets=%+v", name, key, got, want, buckets)
	}
}

type statsCaptureStore struct{}

func (statsCaptureStore) WithTx(ctx context.Context, fn repository.TxFunc) error {
	return fn(ctx, statsCaptureTx{})
}

type statsCaptureTx struct{}

func (statsCaptureTx) Begin(ctx context.Context) (pgx.Tx, error) { return nil, errors.New("unused") }
func (statsCaptureTx) Commit(ctx context.Context) error          { return nil }
func (statsCaptureTx) Rollback(ctx context.Context) error        { return nil }
func (statsCaptureTx) CopyFrom(ctx context.Context, tableName pgx.Identifier, columnNames []string, rowSrc pgx.CopyFromSource) (int64, error) {
	return 0, errors.New("unused")
}
func (statsCaptureTx) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults { return nil }
func (statsCaptureTx) LargeObjects() pgx.LargeObjects                               { return pgx.LargeObjects{} }
func (statsCaptureTx) Prepare(ctx context.Context, name, sql string) (*pgconn.StatementDescription, error) {
	return nil, errors.New("unused")
}
func (statsCaptureTx) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unused")
}
func (statsCaptureTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := assertStatsEventTimeBounds(sql, args); err != nil {
		return nil, err
	}
	return &statsRows{}, nil
}
func (statsCaptureTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := assertStatsEventTimeBounds(sql, args); err != nil {
		return statsRow{err: err}
	}
	return statsRow{values: []any{int64(2)}}
}
func (statsCaptureTx) Conn() *pgx.Conn { return nil }

func assertStatsEventTimeBounds(sql string, args []any) error {
	if strings.Contains(sql, "created_at") {
		return errors.New("assertion failed: stats range SQL must not filter by created_at")
	}
	if !strings.Contains(sql, "event_time >= $1") {
		return errors.New("assertion failed: stats range SQL missing event_time lower bound")
	}
	if !strings.Contains(sql, "event_time <= $2") {
		return errors.New("assertion failed: stats range SQL missing inclusive event_time upper bound")
	}
	if len(args) != 2 {
		return fmt.Errorf("assertion failed: stats range received %d args, want 2", len(args))
	}
	if args[0] != "2025-01-02T12:00:00Z" || args[1] != "2025-01-02T12:00:01Z" {
		return fmt.Errorf("assertion failed: stats range args = %#v, want time_from then time_to", args)
	}
	return nil
}

type statsRow struct {
	values []any
	err    error
}

func (r statsRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != len(r.values) {
		return fmt.Errorf("scan dest len = %d, want %d", len(dest), len(r.values))
	}
	for i := range dest {
		switch d := dest[i].(type) {
		case *int64:
			v, ok := r.values[i].(int64)
			if !ok {
				return fmt.Errorf("scan value %d has type %T, want int64", i, r.values[i])
			}
			*d = v
		default:
			return fmt.Errorf("unsupported scan dest type %T", dest[i])
		}
	}
	return nil
}

type statsRows struct {
	idx  int
	rows [][]any
}

func (r *statsRows) Close()                                       {}
func (r *statsRows) Err() error                                   { return nil }
func (r *statsRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *statsRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *statsRows) Next() bool {
	if r.idx >= len(r.rows) {
		return false
	}
	r.idx++
	return true
}
func (r *statsRows) Scan(dest ...any) error {
	if r.idx == 0 || r.idx > len(r.rows) {
		return errors.New("scan called without current row")
	}
	row := r.rows[r.idx-1]
	if len(dest) != len(row) {
		return fmt.Errorf("scan dest len = %d, want %d", len(dest), len(row))
	}
	for i := range dest {
		switch d := dest[i].(type) {
		case *string:
			v, ok := row[i].(string)
			if !ok {
				return fmt.Errorf("scan value %d has type %T, want string", i, row[i])
			}
			*d = v
		case *int64:
			v, ok := row[i].(int64)
			if !ok {
				return fmt.Errorf("scan value %d has type %T, want int64", i, row[i])
			}
			*d = v
		default:
			return fmt.Errorf("unsupported scan dest type %T", dest[i])
		}
	}
	return nil
}
func (r *statsRows) Values() ([]any, error) {
	if r.idx == 0 || r.idx > len(r.rows) {
		return nil, errors.New("values called without current row")
	}
	return r.rows[r.idx-1], nil
}
func (r *statsRows) RawValues() [][]byte { return nil }
func (r *statsRows) Conn() *pgx.Conn     { return nil }
