package ocr

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"orego/internal/config"
	"orego/internal/db"
	"orego/pkg/models"
)

func TestBackfillResumeAndOverlap(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "orego.db")
	store, err := db.New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	empty := filepath.Join(dir, "empty")
	missing := filepath.Join(dir, "missing")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{missing, empty} {
		if err := store.Save(&models.Screenshot{FilePath: file}); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.CommandConfig{Cmd: "cat", Args: []string{"{{.Input}}"}}
	run := func() error { return Backfill(context.Background(), path, cfg) }
	pending := func() int {
		images, err := store.PendingOCR()
		if err != nil {
			t.Fatal(err)
		}
		return len(images)
	}
	lock, err := os.Create(path + ".ocr.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil || pending() != 2 {
		t.Fatalf("overlap: pending=%d, err=%v", pending(), err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	// The empty image completes; the missing one fails and stays pending.
	if err := run(); err == nil || pending() != 1 {
		t.Fatalf("first pass: pending=%d, err=%v", pending(), err)
	}
	// Removing the completed image makes any rescan of it fail the later passes.
	if err := os.Remove(empty); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(missing, []byte("connection refused"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil || pending() != 0 {
		t.Fatalf("retry: pending=%d, err=%v", pending(), err)
	}
	if err := run(); err != nil {
		t.Fatalf("resume: %v", err)
	}
	hits, err := store.ListScreenshots(0, "ocr", "connection refused")
	if err != nil || len(hits) != 1 || hits[0].FilePath != missing {
		t.Fatalf("search: %v %v", hits, err)
	}
}
