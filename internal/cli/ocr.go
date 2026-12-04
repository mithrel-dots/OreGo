package cli

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"
	"orego/internal/config"
	ocrscan "orego/internal/ocr"
)

func init() {
	group := &cobra.Command{Use: "ocr", Short: "Manage searchable screenshot text"}
	group.AddCommand(&cobra.Command{Use: "backfill", Short: "Scan saved screenshots without completed OCR", Args: cobra.NoArgs, RunE: runBackfill})
	rootCmd.AddCommand(group)
}

func runBackfill(cmd *cobra.Command, args []string) error {
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("locate screenshot library: %w", err)
	}
	if cfg.Capture.OCR.Cmd == "" {
		cfg.Capture.OCR.Cmd = "tesseract"
	}
	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return ocrscan.Backfill(ctx, filepath.Join(home, ".local/share/orego/orego.db"), cfg.Capture.OCR, cmd.OutOrStdout(), cmd.ErrOrStderr())
}
