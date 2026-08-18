package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"lostfound/internal/errs"
	"lostfound/internal/repository"
	"lostfound/internal/storage"
)

func TestAddAttachmentMissingItemDoesNotTouchStorage(t *testing.T) {
	ctx := context.Background()
	svc := New(missingItemStore{})
	const missingItemID int64 = 987654321

	t.Run("local object is not created", func(t *testing.T) {
		dir := t.TempDir()
		objectKey := "orphan/ghost.jpg"

		_, err := svc.AddAttachment(ctx, storage.NewLocal(dir), AttachmentInput{
			ItemID:    missingItemID,
			ObjectKey: objectKey,
			MimeType:  "image/jpeg",
			Reader:    bytes.NewReader([]byte("valid image bytes")),
		})
		assertNotFound(t, err)

		if _, statErr := os.Stat(filepath.Join(dir, objectKey)); statErr == nil {
			t.Fatalf("assertion failed: local object %q was written for a missing item", objectKey)
		} else if !os.IsNotExist(statErr) {
			t.Fatalf("stat local object: %v", statErr)
		}
	})

	t.Run("storage failure is not exposed", func(t *testing.T) {
		st := &failingAttachmentStore{err: errors.New("storage backend unavailable")}

		_, err := svc.AddAttachment(ctx, st, AttachmentInput{
			ItemID:    missingItemID,
			ObjectKey: "ghost.jpg",
			MimeType:  "image/jpeg",
			Reader:    bytes.NewReader([]byte("valid image bytes")),
		})
		assertNotFound(t, err)

		if st.puts != 0 {
			t.Fatalf("assertion failed: storage Put was called %d time(s) for a missing item", st.puts)
		}
	})
}

func assertNotFound(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("assertion failed: expected missing item error")
	}
	apiErr, ok := errs.As(err)
	if !ok || apiErr.Code != errs.CodeNotFound {
		t.Fatalf("assertion failed: error = %v, want NOT_FOUND", err)
	}
}

type missingItemStore struct{}

func (missingItemStore) WithTx(ctx context.Context, fn repository.TxFunc) error {
	return fn(ctx, missingItemTx{})
}

type missingItemTx struct{}

func (missingItemTx) Begin(ctx context.Context) (pgx.Tx, error) { return missingItemTx{}, nil }
func (missingItemTx) Commit(ctx context.Context) error          { return nil }
func (missingItemTx) Rollback(ctx context.Context) error        { return nil }
func (missingItemTx) CopyFrom(ctx context.Context, tableName pgx.Identifier, columnNames []string, rowSrc pgx.CopyFromSource) (int64, error) {
	return 0, nil
}
func (missingItemTx) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults { return nil }
func (missingItemTx) LargeObjects() pgx.LargeObjects                               { return pgx.LargeObjects{} }
func (missingItemTx) Prepare(ctx context.Context, name, sql string) (*pgconn.StatementDescription, error) {
	return nil, nil
}
func (missingItemTx) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (missingItemTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return nil, nil
}
func (missingItemTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return missingItemRow{}
}
func (missingItemTx) Conn() *pgx.Conn { return nil }

type missingItemRow struct{}

func (missingItemRow) Scan(dest ...any) error { return pgx.ErrNoRows }

type failingAttachmentStore struct {
	err  error
	puts int
}

func (s *failingAttachmentStore) Put(ctx context.Context, key string, r io.Reader) (string, int64, error) {
	s.puts++
	return "", 0, s.err
}

func (s *failingAttachmentStore) Delete(ctx context.Context, key string) error {
	return nil
}
