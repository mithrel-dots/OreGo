package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"orego/internal/config"
	"orego/internal/db"
	"orego/pkg/hyprland"
)

var (
	timeout      time.Duration
	ocr          bool
	indexOCR     bool
	all          bool
	grimCmd      string
	editorCmd    string
	ocrCmd       string
	clipboardCmd string
	notifyCmd    string
)

var captureCmd = &cobra.Command{
	Use:   "capture",
	Short: "Capture a screenshot with metadata",
	RunE:  runCapture,
}

func init() {
	captureCmd.Flags().DurationVar(&timeout, "timeout", 5*time.Second, "Max time to wait for file creation after editor closes")
	captureCmd.Flags().BoolVar(&ocr, "ocr", false, "Perform OCR and copy to clipboard (no DB save)")
	captureCmd.Flags().BoolVar(&indexOCR, "index-ocr", false, "Index text from the saved screenshot for search")
	captureCmd.MarkFlagsMutuallyExclusive("ocr", "index-ocr")
	captureCmd.Flags().BoolVar(&all, "all", false, "Capture all visible workspaces")
	captureCmd.Flags().StringVar(&grimCmd, "grim-cmd", "grim", "Command used to capture screenshots")
	captureCmd.Flags().StringVar(&editorCmd, "editor-cmd", "satty", "Command used to edit/annotate screenshots")
	captureCmd.Flags().StringVar(&ocrCmd, "ocr-cmd", "tesseract", "Command used to perform OCR")
	captureCmd.Flags().StringVar(&clipboardCmd, "clipboard-cmd", "wl-copy", "Command used to copy OCR text to clipboard")
	captureCmd.Flags().StringVar(&notifyCmd, "notify-cmd", "notify-send", "Command used to send OCR notifications")
	rootCmd.AddCommand(captureCmd)
}

func runOCRFlow(cmd *cobra.Command, tmpPath string, cfg config.Config) error {
	ocrPath := filepath.Join(
		os.TempDir(),
		fmt.Sprintf("orego-ocr-%d.png", time.Now().UnixNano()),
	)

	fmt.Println("Opening editor for OCR... (Crop if needed, then click Save)")

	editorCmdToUse := editorCmd
	if !cmd.Flags().Changed("editor-cmd") && cfg.Capture.Editor.Cmd != "" {
		editorCmdToUse = cfg.Capture.Editor.Cmd
	}

	ocrEditorArgs, err := config.RenderArgs(cfg.Capture.Editor.ArgsOCR, map[string]string{
		"Input":  tmpPath,
		"Output": ocrPath,
	})
	if err != nil {
		return err
	}

	if err := exec.Command(editorCmdToUse, ocrEditorArgs...).Run(); err != nil {
		return fmt.Errorf("editor exited: %w", err)
	}

	if _, err := os.Stat(ocrPath); err != nil {
		return nil // user cancelled, not an error
	}
	defer os.Remove(ocrPath)

	text, err := recognizeText(cmd, cfg, ocrPath)
	if err != nil {
		return err
	}

	clipboardCmdToUse := clipboardCmd
	if !cmd.Flags().Changed("clipboard-cmd") && cfg.Capture.Clipboard.Cmd != "" {
		clipboardCmdToUse = cfg.Capture.Clipboard.Cmd
	}

	clipboardArgs, err := config.RenderArgs(cfg.Capture.Clipboard.Args, map[string]string{})
	if err != nil {
		return err
	}

	wl := exec.Command(clipboardCmdToUse, clipboardArgs...)
	wl.Stdin = bytes.NewReader(text)
	if err := wl.Run(); err != nil {
		return fmt.Errorf("clipboard command failed: %w", err)
	}

	notifyCmdToUse := notifyCmd
	if !cmd.Flags().Changed("notify-cmd") && cfg.Capture.Notify.Cmd != "" {
		notifyCmdToUse = cfg.Capture.Notify.Cmd
	}

	notifyArgs, err := config.RenderArgs(cfg.Capture.Notify.Args, map[string]string{
		"Title": "OCR",
		"Body":  "Text copied to clipboard",
	})
	if err != nil {
		return err
	}

	exec.Command(notifyCmdToUse, notifyArgs...).Run()
	return nil
}

func recognizeText(cmd *cobra.Command, cfg config.Config, path string) ([]byte, error) {
	ocrCmdToUse := ocrCmd
	if !cmd.Flags().Changed("ocr-cmd") && cfg.Capture.OCR.Cmd != "" {
		ocrCmdToUse = cfg.Capture.OCR.Cmd
	}

	ocrArgs, err := config.RenderArgs(cfg.Capture.OCR.Args, map[string]string{
		"Input": path,
	})
	if err != nil {
		return nil, fmt.Errorf("render OCR arguments: %w", err)
	}

	ocrCommand := exec.Command(ocrCmdToUse, ocrArgs...)
	text, err := ocrCommand.Output()
	if err != nil {
		return nil, fmt.Errorf("ocr command failed: %w", err)
	}

	return text, nil
}

func runCapture(cmd *cobra.Command, args []string) error {
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("error getting home dir: %w", err)
	}

	data, err := hyprland.GetScreenshotData(all)
	if err != nil {
		return fmt.Errorf("error fetching data: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("error loading config: %w", err)
	}

	tmpFile, err := os.CreateTemp("", "orego-raw-*.png")
	if err != nil {
		return fmt.Errorf("error creating temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	monitor := data.Workspace.Monitor

	grimCmdToUse := grimCmd
	if !cmd.Flags().Changed("grim-cmd") && cfg.Capture.Grim.Cmd != "" {
		grimCmdToUse = cfg.Capture.Grim.Cmd
	}

	grimArgsTemplate := cfg.Capture.Grim.ArgsAll
	if !all && monitor != "" && monitor != "all-visible" {
		grimArgsTemplate = cfg.Capture.Grim.ArgsSingle
	}

	grimArgs, err := config.RenderArgs(grimArgsTemplate, map[string]string{
		"Monitor": monitor,
		"Output":  tmpPath,
	})
	if err != nil {
		return fmt.Errorf("error rendering grim args: %w", err)
	}

	if err := exec.Command(grimCmdToUse, grimArgs...).Run(); err != nil {
		return fmt.Errorf("error running grim: %w", err)
	}

	if ocr {
		if err := runOCRFlow(cmd, tmpPath, cfg); err != nil {
			return fmt.Errorf("oCR failed: %w", err)
		}
		return nil // Exit without saving to DB
	}

	dbPath := filepath.Join(homeDir, ".local/share/orego/orego.db")
	store, err := db.New(dbPath)
	if err != nil {
		return fmt.Errorf("error initializing DB: %w", err)
	}
	defer store.Close()

	screenshotsDir := filepath.Join(homeDir, "Pictures", "Screenshots")
	if err := os.MkdirAll(screenshotsDir, 0755); err != nil {
		return fmt.Errorf("error creating screenshots dir: %w", err)
	}

	timestamp := time.Now().Format("2006-01-02_15-04-05.000000000")
	targetFilename := fmt.Sprintf("%s_orego.png", timestamp)
	targetPath := filepath.Join(screenshotsDir, targetFilename)

	fmt.Println("Opening editor... (Waiting for you to save and close the window)")
	editorCmdToUse := editorCmd
	if !cmd.Flags().Changed("editor-cmd") && cfg.Capture.Editor.Cmd != "" {
		editorCmdToUse = cfg.Capture.Editor.Cmd
	}

	editorArgs, err := config.RenderArgs(cfg.Capture.Editor.Args, map[string]string{
		"Input":  tmpPath,
		"Output": targetPath,
	})
	if err != nil {
		return fmt.Errorf("error rendering editor args: %w", err)
	}

	sattyCmd := exec.Command(editorCmdToUse, editorArgs...)
	sattyCmd.Stdin = os.Stdin
	sattyCmd.Stdout = os.Stdout
	sattyCmd.Stderr = os.Stderr

	if err := sattyCmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Editor exited with: %v\n", err)
	}

	start := time.Now()
	found := false
	for {
		if _, err := os.Stat(targetPath); err == nil {
			found = true
			break
		}
		if time.Since(start) > timeout {
			break
		}
		time.Sleep(500 * time.Millisecond)
		fmt.Print(".") // Feedback dot
	}
	if !found {
		fmt.Println()
		fmt.Fprintln(os.Stderr, "Screenshot discarded (not saved within timeout).")
		return nil
	}
	fmt.Println()

	data.FilePath = targetPath
	var text []byte
	var ocrErr error
	if indexOCR {
		text, ocrErr = recognizeText(cmd, cfg, targetPath)
	}
	if err := store.Save(data, string(text)); err != nil {
		return fmt.Errorf("image saved to %s, but saving history failed: %w", targetPath, err)
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	encoder.Encode(data)
	if ocrErr != nil {
		return fmt.Errorf("screenshot saved to %s and recorded in history, but OCR indexing failed: %w", targetPath, ocrErr)
	}
	return nil
}
