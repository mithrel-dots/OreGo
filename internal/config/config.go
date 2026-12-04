package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"text/template"
)

// CommandConfig specifies an executable and its argument templates.
type CommandConfig struct {
	Cmd  string   `json:"cmd"`
	Args []string `json:"args"`
}

// GrimConfig selects capture arguments for one monitor or all outputs.
type GrimConfig struct {
	Cmd        string   `json:"cmd"`
	ArgsAll    []string `json:"args_all"`
	ArgsSingle []string `json:"args_single"`
}

// EditorConfig specifies the editor for saved and clipboard-only captures.
type EditorConfig struct {
	Cmd     string   `json:"cmd"`
	Args    []string `json:"args"`
	ArgsOCR []string `json:"args_ocr"`
}

// CaptureConfig describes the external commands used during capture.
type CaptureConfig struct {
	Grim      GrimConfig    `json:"grim"`
	Editor    EditorConfig  `json:"editor"`
	OCR       CommandConfig `json:"ocr"`
	Clipboard CommandConfig `json:"clipboard"`
	Notify    CommandConfig `json:"notify"`
}

// Config contains user overrides for OreGo.
type Config struct {
	Capture CaptureConfig `json:"capture"`
}

// Default returns the built-in capture commands and argument templates.
func Default() Config {
	return Config{
		Capture: CaptureConfig{
			Grim: GrimConfig{
				Cmd:        "grim",
				ArgsAll:    []string{"{{.Output}}"},
				ArgsSingle: []string{"-o", "{{.Monitor}}", "{{.Output}}"},
			},
			Editor: EditorConfig{
				Cmd:     "satty",
				Args:    []string{"-f", "{{.Input}}", "--output-filename", "{{.Output}}"},
				ArgsOCR: []string{"-f", "{{.Input}}", "-d", "--disable-notifications", "--output-filename", "{{.Output}}"},
			},
			OCR: CommandConfig{
				Cmd:  "tesseract",
				Args: []string{"{{.Input}}", "stdout", "-l", "eng+ces", "--psm", "6"},
			},
			Clipboard: CommandConfig{
				Cmd:  "wl-copy",
				Args: []string{},
			},
			Notify: CommandConfig{
				Cmd:  "notify-send",
				Args: []string{"{{.Title}}", "{{.Body}}"},
			},
		},
	}
}

// Path resolves the configuration file in the user configuration directory.
func Path() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to find config dir: %w", err)
	}

	return filepath.Join(configDir, "orego", "config.json"), nil
}

// Load applies user overrides to the defaults when a config file exists.
func Load() (Config, error) {
	cfg := Default()

	configPath, err := Path()
	if err != nil {
		return cfg, err
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("failed to read config: %w", err)
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", configPath, err)
	}

	return cfg, nil
}

// RenderArgs expands each template into a separate command argument.
func RenderArgs(args []string, data map[string]string) ([]string, error) {
	rendered := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" {
			rendered = append(rendered, arg)
			continue
		}
		tmpl, err := template.New("arg").Option("missingkey=error").Parse(arg)
		if err != nil {
			return nil, fmt.Errorf("parse argument template %q: %w", arg, err)
		}

		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, data); err != nil {
			return nil, fmt.Errorf("render argument template %q: %w", arg, err)
		}
		rendered = append(rendered, buf.String())
	}

	return rendered, nil
}
