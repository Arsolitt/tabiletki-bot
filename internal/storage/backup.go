package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	snapPrefix = "tabiletki-bot-"
	snapSuffix = ".db"
	snapLayout = "20060102T150405.000000000Z"
)

func (s *Store) Snapshot(ctx context.Context, destDir string, keep int) (string, error) {
	if keep < 1 {
		return "", fmt.Errorf("snapshot retention %d must be at least one", keep)
	}
	if err := os.MkdirAll(destDir, dbDirPerm); err != nil {
		return "", fmt.Errorf("create snapshot directory: %w", err)
	}
	target := filepath.Join(destDir, snapPrefix+time.Now().UTC().Format(snapLayout)+snapSuffix)
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", target); err != nil {
		return "", fmt.Errorf("vacuum into %q: %w", target, err)
	}
	if err := os.Chmod(target, dbFilePerm); err != nil {
		return "", fmt.Errorf("restrict snapshot %q: %w", target, err)
	}
	if err := snapPrune(destDir, keep); err != nil {
		return "", err
	}
	return target, nil
}

func snapPrune(destDir string, keep int) error {
	entries, err := os.ReadDir(destDir)
	if err != nil {
		return fmt.Errorf("list snapshot directory: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasPrefix(name, snapPrefix) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	stale := len(names) - keep
	if stale <= 0 {
		return nil
	}
	for _, name := range names[:stale] {
		if err := os.Remove(filepath.Join(destDir, name)); err != nil {
			return fmt.Errorf("remove old snapshot %q: %w", name, err)
		}
	}
	return nil
}
