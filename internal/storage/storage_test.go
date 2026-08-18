package storage

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalPutDelete(t *testing.T) {
	dir := t.TempDir()
	l := NewLocal(dir)
	ctx := context.Background()

	url, size, err := l.Put(ctx, "a/b/file.txt", bytes.NewReader([]byte("hello")))
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	if url != "/uploads/a/b/file.txt" {
		t.Fatalf("url = %s", url)
	}
	if size != 5 {
		t.Fatalf("size = %d, want 5", size)
	}
	if _, err := os.Stat(filepath.Join(dir, "a/b/file.txt")); err != nil {
		t.Fatalf("expected file on disk: %v", err)
	}

	if err := l.Delete(ctx, "a/b/file.txt"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a/b/file.txt")); !os.IsNotExist(err) {
		t.Fatal("expected file removed")
	}
	// Deleting a missing key must not error.
	if err := l.Delete(ctx, "missing.txt"); err != nil {
		t.Fatalf("delete missing: %v", err)
	}
}
