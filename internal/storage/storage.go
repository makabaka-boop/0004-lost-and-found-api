package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Store abstracts object storage so attachments can reference a pluggable
// backend (local filesystem today, S3 later) without leaking details upward.
type Store interface {
	Put(ctx context.Context, key string, r io.Reader) (url string, size int64, err error)
	Delete(ctx context.Context, key string) error
}

// Local stores uploaded files on the local filesystem under a root directory.
type Local struct {
	root string
}

// NewLocal builds a Local store rooted at dir (created on first use).
func NewLocal(root string) *Local { return &Local{root: root} }

// Put writes r to root/key and returns a public-facing relative URL.
func (l *Local) Put(ctx context.Context, key string, r io.Reader) (string, int64, error) {
	full := filepath.Join(l.root, key)
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, fmt.Errorf("create dir: %w", err)
	}
	f, err := os.Create(full)
	if err != nil {
		return "", 0, fmt.Errorf("create file: %w", err)
	}
	defer f.Close()

	n, err := io.Copy(f, r)
	if err != nil {
		return "", 0, fmt.Errorf("write file: %w", err)
	}
	return "/uploads/" + strings.TrimPrefix(key, "/"), n, nil
}

// Delete removes the stored object, ignoring missing files.
func (l *Local) Delete(ctx context.Context, key string) error {
	full := filepath.Join(l.root, key)
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
