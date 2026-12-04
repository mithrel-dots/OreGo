// Package ocr runs the configured recognizer for capture and historical scans.
package ocr

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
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
	out, err := exec.CommandContext(ctx, cfg.Cmd, args...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, fmt.Errorf("%s: %w: %s", cfg.Cmd, err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("run %s: %w", cfg.Cmd, err)
	}
	return out, nil
}

// Backfill scans every saved image without a completed scan. Failed images
// stay pending for the next pass; a pass already running on the library wins.
func Backfill(ctx context.Context, path string, cfg config.CommandConfig) error {
	store, err := db.New(path)
	if err != nil {
		return err
	}
	defer store.Close()
	lock, err := os.OpenFile(path+".ocr.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return fmt.Errorf("open OCR lock: %w", err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			fmt.Println("OCR backfill already running")
			return nil
		}
		return fmt.Errorf("lock OCR library: %w", err)
	}
	images, err := store.PendingOCR()
	if err != nil || len(images) == 0 {
		return err
	}
	if _, err := exec.LookPath(cfg.Cmd); err != nil {
		return fmt.Errorf("locate OCR command: %w", err)
	}
	done, failed := 0, 0
	for id, image := range images {
		done++
		fmt.Printf("[%d/%d] %s\n", done, len(images), image)
		text, err := Recognize(ctx, cfg, image)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "Screenshot %d (%s): %v\n", id, image, err)
			continue
		}
		if err := store.RecordOCR(id, string(text)); err != nil {
			return err
		}
	}
	fmt.Printf("OCR backfill: %d indexed, %d failed\n", len(images)-failed, failed)
	if failed > 0 {
		return fmt.Errorf("%d screenshot(s) need another OCR attempt", failed)
	}
	return nil
}
