package db

import (
	"path/filepath"
	"testing"

	"orego/pkg/models"
)

func TestUpgradeAndSearchOCR(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orego.db")
	store, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	old := &models.Screenshot{FilePath: filepath.Join(t.TempDir(), "old.png")}
	if err := store.Save(old); err != nil {
		t.Fatal(err)
	}
	// Recreate the pre-OCR database with one existing history entry.
	if _, err := store.db.Exec("DROP TRIGGER delete_screenshot_ocr; DROP TABLE screenshot_ocr"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	sc := &models.Screenshot{FilePath: filepath.Join(t.TempDir(), "new.png"), Clients: []models.Client{{Class: "kitty"}}}
	if err := store.Save(sc); err != nil {
		t.Fatal(err)
	}
	// Capture and a backfill pass may both record the same scan.
	for range 2 {
		if err := store.RecordOCR(sc.ID, `Server: "Connection refused" (E-42)`); err != nil {
			t.Fatal(err)
		}
	}
	all, err := store.ListScreenshots(0, "", "")
	if err != nil || len(all) != 2 || all[1].ID != old.ID {
		t.Fatalf("history after upgrade: %v, %v", all, err)
	}
	for _, query := range []string{"connection refused", `"connection refused" (E-42)`} {
		rows, err := store.ListScreenshots(50, "ocr", query)
		if err != nil || len(rows) != 1 || rows[0].ID != sc.ID {
			t.Fatalf("search %q: %v, %v", query, rows, err)
		}
	}
	for _, query := range []string{"", "?", "connection OR timeout"} {
		rows, err := store.ListScreenshots(50, "ocr", query)
		if err != nil || len(rows) != 0 {
			t.Fatalf("search %q: %v, %v", query, rows, err)
		}
	}
	if err := store.DeleteScreenshot(sc.ID); err != nil {
		t.Fatal(err)
	}
	// A scan that finishes after its screenshot was deleted must not be indexed.
	if err := store.RecordOCR(sc.ID, "connection"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.db.QueryRow("SELECT (SELECT count(*) FROM screenshot_ocr WHERE screenshot_ocr MATCH 'connection') + (SELECT count(*) FROM clients)").Scan(&count); err != nil || count != 0 {
		t.Fatalf("rows left after delete: %d, %v", count, err)
	}
}
