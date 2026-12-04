// Package ocr runs the configured recognizer for capture and historical scans.
package ocr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"orego/internal/config"
	"orego/internal/db"
)

// Recognize returns text from the configured command's standard output.
func Recognize(ctx context.Context, cfg config.CommandConfig, path string) ([]byte, error) {
	args, err := config.RenderArgs(cfg.Args, map[string]string{"Input": path})
	if err != nil {
		return nil, fmt.Errorf("render OCR arguments: %w", err)
	}
	cmd := exec.CommandContext(ctx, cfg.Cmd, args...)
	// A configured shell wrapper may start children that inherit its output pipes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, fmt.Errorf("%s: %w: %s", cfg.Cmd, err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("run %s: %w", cfg.Cmd, err)
	}
	return out, nil
}

// Backfill runs at most one pass over the library and reports retryable failures.
func Backfill(ctx context.Context, path string, cfg config.CommandConfig, out, diagnostics io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	lock, err := os.OpenFile(path+".ocr.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return fmt.Errorf("open OCR lock: %w", err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			fmt.Fprintln(out, "OCR backfill already running")
			return nil
		}
		return fmt.Errorf("lock OCR library: %w", err)
	}
	store, err := db.New(path)
	if err != nil {
		return err
	}
	defer store.Close()
	images, err := store.PendingOCR(ctx)
	if err != nil {
		return err
	}
	if len(images) > 0 {
		executable, err := exec.LookPath(cfg.Cmd)
		if err != nil {
			return fmt.Errorf("locate OCR command: %w", err)
		}
		cfg.Cmd = executable
	}
	var completed, failed, deleted int
	for _, image := range images {
		if err := ctx.Err(); err != nil {
			return err
		}
		text, scanErr := Recognize(ctx, cfg, image.Path)
		if err := ctx.Err(); err != nil {
			return err
		}
		if errors.Is(scanErr, os.ErrNotExist) {
			return scanErr
		}
		saved, err := store.RecordOCR(ctx, image.ID, db.OCRResult{Text: string(text), Failed: scanErr != nil})
		if err != nil {
			return fmt.Errorf("record OCR for screenshot %d: %w", image.ID, err)
		}
		switch {
		case !saved:
			deleted++
		case scanErr != nil:
			failed++
			fmt.Fprintf(diagnostics, "Screenshot %d (%s): %v\n", image.ID, image.Path, scanErr)
		default:
			completed++
		}
	}
	fmt.Fprintf(out, "OCR backfill: %d completed, %d failed, %d deleted\n", completed, failed, deleted)
	if failed > 0 {
		return fmt.Errorf("%d screenshot(s) need another OCR attempt", failed)
	}
	return nil
}
