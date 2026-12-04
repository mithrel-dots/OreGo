package cli

import (
	"fmt"

	"strconv"

	"github.com/spf13/cobra"
)

var deleteCmd = &cobra.Command{
	Use:   "delete <id>",
	Short: "Delete a screenshot by ID",
	Args:  cobra.ExactArgs(1),
	RunE:  runDelete,
}

func init() {
	rootCmd.AddCommand(deleteCmd)
}

func runDelete(cmd *cobra.Command, args []string) error {
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid screenshot ID: %w", err)
	}

	store, err := openLibrary()
	if err != nil {
		return fmt.Errorf("open screenshot library: %w", err)
	}
	defer store.Close()

	if err := store.DeleteScreenshot(id); err != nil {
		return fmt.Errorf("deleting record: %w", err)
	}

	fmt.Printf("Deleted screenshot %d\n", id)
	return nil
}
