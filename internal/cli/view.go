package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"

	"github.com/spf13/cobra"
)

var (
	useIcat bool
)

var viewCmd = &cobra.Command{
	Use:   "view <id>",
	Short: "View a screenshot with kitty icat (use --icat=false for the default viewer)",
	Args:  cobra.ExactArgs(1),
	RunE:  runView,
}

func init() {
	viewCmd.Flags().BoolVarP(&useIcat, "icat", "i", true, "Render image in terminal using kitty icat")
	rootCmd.AddCommand(viewCmd)
}

func runView(cmd *cobra.Command, args []string) error {
	store, err := openLibrary()
	if err != nil {
		return fmt.Errorf("open screenshot library: %w", err)
	}
	defer store.Close()

	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid screenshot ID: %w", err)
	}

	path, err := store.GetScreenshotPath(id)
	if err != nil {
		return err
	}

	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("inspect screenshot: %w", err)
	}

	if useIcat {
		fmt.Printf("Rendering %s with icat...\n", path)

		// Open the file to pipe it into stdin
		file, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("opening file: %w", err)
		}
		defer file.Close()

		// Use stream transfer mode and pipe content via stdin
		icatCmd := exec.Command("kitty", "+kitten", "icat", "--transfer-mode=stream")
		icatCmd.Stdin = file
		icatCmd.Stdout = os.Stdout
		icatCmd.Stderr = os.Stderr

		if err := icatCmd.Run(); err != nil {
			return fmt.Errorf("running icat: %w", err)
		}
		return nil
	}

	fmt.Printf("Opening %s...\n", path)
	if err := exec.Command("xdg-open", path).Start(); err != nil {
		return fmt.Errorf("opening viewer: %w", err)
	}
	return nil
}
