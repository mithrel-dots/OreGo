package ocr

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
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
		if err := store.Save(&models.Screenshot{FilePath: file}, nil); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.CommandConfig{Cmd: "cat", Args: []string{"{{.Input}}"}}
	var log bytes.Buffer
	run := func() error { log.Reset(); return Backfill(context.Background(), path, cfg, &log, &log) }
	lock, err := os.Create(path + ".ocr.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil || !strings.Contains(log.String(), "already running") {
		t.Fatalf("overlap: %s %v", log.String(), err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := run(); err == nil || !strings.Contains(log.String(), "1 completed, 1 failed") {
		t.Fatalf("first pass: %s %v", log.String(), err)
	}
	if err := os.Remove(empty); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(missing, []byte("connection refused"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil || !strings.Contains(log.String(), "1 completed, 0 failed") {
		t.Fatalf("retry: %s %v", log.String(), err)
	}
	if err := run(); err != nil || !strings.Contains(log.String(), "0 completed, 0 failed") {
		t.Fatalf("resume: %s %v", log.String(), err)
	}
	hits, err := store.ListScreenshots(0, "ocr", "connection refused")
	if err != nil || len(hits) != 1 || hits[0].FilePath != missing {
		t.Fatalf("search: %v %v", hits, err)
	}
	if err := store.DeleteScreenshot(hits[0].ID); err != nil {
		t.Fatal(err)
	}
	saved, err := store.RecordOCR(context.Background(), hits[0].ID, db.OCRResult{Text: "stale"})
	if err != nil || saved {
		t.Fatalf("deleted during scan: saved=%v, err=%v", saved, err)
	}
}
