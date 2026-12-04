package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var cleanupCmd = &cobra.Command{
	Use:   "cleanup",
	Short: "Remove database records for missing files",
	RunE:  runCleanup,
}

func init() {
	rootCmd.AddCommand(cleanupCmd)
}

func runCleanup(cmd *cobra.Command, args []string) error {
	store, err := openLibrary()
	if err != nil {
		return fmt.Errorf("open screenshot library: %w", err)
	}
	defer store.Close()

	paths, err := store.ListAllPaths()
	if err != nil {
		return fmt.Errorf("listing paths: %w", err)
	}

	failed := 0
	deletedCount := 0
	for id, path := range paths {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			// File is missing, delete record
			fmt.Printf("Removing record for missing file: %s (ID: %d)\n", path, id)
			if err := store.DeleteScreenshot(id); err != nil {
				failed++
				fmt.Fprintf(os.Stderr, "Error deleting record %d: %v\n", id, err)
			} else {
				deletedCount++
			}
		} else if err != nil {
			failed++
			fmt.Fprintln(os.Stderr, err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("cleaned up %d records, %d errors", deletedCount, failed)
	}

	if deletedCount == 0 {
		fmt.Println("Database is clean. No missing files found.")
	} else {
		fmt.Printf("Cleaned up %d records.\n", deletedCount)
	}
	return nil
}
