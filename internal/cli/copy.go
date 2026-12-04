package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"

	"github.com/spf13/cobra"
)

var copyCmd = &cobra.Command{
	Use:   "copy <id>",
	Short: "Copy a screenshot to the clipboard",
	Args:  cobra.ExactArgs(1),
	RunE:  runCopy,
}

func init() {
	rootCmd.AddCommand(copyCmd)
}

func runCopy(cmd *cobra.Command, args []string) error {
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

	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("file no longer exists: %s (run orego cleanup)", path)
		}
		return fmt.Errorf("opening file: %w", err)
	}
	defer file.Close()

	copyCmd := exec.Command("wl-copy", "--type", "image/png")
	copyCmd.Stdin = file
	if err := copyCmd.Run(); err != nil {
		return fmt.Errorf("copying to clipboard: %w", err)
	}

	fmt.Println("Copied screenshot to clipboard.")
	return nil
}
