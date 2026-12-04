package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"orego/internal/db"
)

func libraryPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate screenshot library: %w", err)
	}
	return filepath.Join(home, ".local/share/orego/orego.db"), nil
}

func openLibrary() (*db.Store, error) {
	path, err := libraryPath()
	if err != nil {
		return nil, err
	}
	return db.New(path)
}
