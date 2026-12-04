package cli

import (
	"testing"

	"orego/pkg/models"
)

func TestSearchScreenshotsIncludesOCRHits(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	store, err := openLibrary()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	save := func(title, text string) int64 {
		sc := &models.Screenshot{FilePath: "/shots/" + title + ".png", ActiveWindow: models.ActiveWindow{Title: title}}
		if err := store.Save(sc); err != nil {
			t.Fatal(err)
		}
		if err := store.RecordOCR(sc.ID, text); err != nil {
			t.Fatal(err)
		}
		return sc.ID
	}
	textOnly := save("terminal", "dial tcp: connection refused")
	both := save("connection refused log", "connection refused")
	save("browser", "nothing relevant")

	hits, err := searchScreenshots("connection refused")
	if err != nil || len(hits) != 2 || hits[0].ID != both || hits[1].ID != textOnly {
		t.Fatalf("text search: %+v, %v", hits, err)
	}
	if all, err := searchScreenshots(""); err != nil || len(all) != 3 {
		t.Fatalf("empty query: %+v, %v", all, err)
	}
}
