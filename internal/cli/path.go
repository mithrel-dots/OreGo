package cli

import (
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"
)

var pathCmd = &cobra.Command{
	Use:   "path <id>",
	Short: "Print the full path to a screenshot",
	Args:  cobra.ExactArgs(1),
	RunE:  runPath,
}

func init() {
	rootCmd.AddCommand(pathCmd)
}

func runPath(cmd *cobra.Command, args []string) error {
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid screenshot ID: %w", err)
	}

	store, err := openLibrary()
	if err != nil {
		return fmt.Errorf("open screenshot library: %w", err)
	}
	defer store.Close()

	path, err := store.GetScreenshotPath(id)
	if err != nil {
		return err
	}

	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("file no longer exists: %s (run orego cleanup)", path)
		}
		return fmt.Errorf("reading file: %w", err)
	}

	fmt.Println(path)
	return nil
}
