# OreGo

Context-Aware Screenshot Tool for Hyprland.

**OreGo** is a CLI tool I wrote to make screenshots a bit smarter on Hyprland. Instead of just dumping files into a folder, it captures metadata like the window title, class, and workspace info and saves it to a local SQLite database. This makes it easier to find old screenshots later without scrolling through thousands of files named `screenshot_123.png`.

## Core Purpose

I wanted a way to search my screenshots.
By storing metadata alongside the file path, you can:
- **Search** for screenshots by app name (e.g., all "Firefox" screenshots).
- **Filter** by window title.
- Keep track of context that is usually lost when you save an image.

## Architecture

It's a Go binary using Cobra for the CLI and SQLite for storage.

*   **Language:** Go
*   **Database:** SQLite
*   **Tools Used:**
    *   `grim` (for capturing)
    *   `satty` (for editing/annotation) (configurable)
    *   `hyprctl` (to get window info)
    *   `tesseract` (Optional, only for OCR)
    *   `wl-copy` (for clipboard support)

## Features

### Context-Aware Capture
Fetches the active window's class and title before taking the shot.

### Searchable Database
Everything goes into `~/.local/share/orego/orego.db`.
*   **List:** See recent captures.
*   **Filter:** `orego list --filter-by app firefox`

### OCR (Optional)

```sh
orego capture --index-ocr                        # save the screenshot and index its text
orego list --filter-by ocr 'connection refused'  # find it later
orego capture --ocr                              # copy the text to the clipboard; nothing is saved
```

Search matches the words as one phrase. Recognized text stays in the local database until the screenshot is deleted. Captures taken without `--index-ocr` become searchable after a backfill.

### Index existing screenshots

`orego ocr backfill` scans every saved image that has no completed scan, using the configured OCR command. Images without text count as done, and failed images are retried on the next run. It is safe to interrupt, and a second run started while one is active exits immediately.

To run it every 15 minutes, install the example user units. They expect `/usr/local/bin/orego`, so adjust `ExecStart` if yours is elsewhere. The first run indexes all existing screenshots.

```sh
mkdir -p ~/.config/systemd/user
cp contrib/systemd/orego-ocr.{service,timer} ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now orego-ocr.timer
systemctl --user list-timers orego-ocr.timer   # status
journalctl --user -u orego-ocr.service         # logs
```

Disable it with `systemctl --user disable --now orego-ocr.timer`.

Or use cron instead (`crontab -e`, remove the line to disable):

```cron
*/15 * * * * /usr/local/bin/orego ocr backfill >> "$HOME/.orego-ocr.log" 2>&1
```

### Cleanup
`orego cleanup` checks if the files still exist and removes dead rows from the database.

## Installation

### Prerequisites
You'll need `grim`, `satty`, `wl-clipboard`, and `go`. `tesseract` is optional if you want OCR.
```bash
pacman -S grim satty wl-clipboard go
# Optional for OCR:
pacman -S tesseract tesseract-data-eng tesseract-data-ces
```

### Build
```bash
git clone https://github.com/iMithrellas/OreGo.git
cd OreGo
go build -o orego cmd/orego/main.go
sudo mv orego /usr/local/bin/
```

## Usage

### Capture
Takes a screenshot and opens `satty`. The database entry is created only after you save the file.
```bash
# Standard capture
orego capture

# Capture all visible workspaces
orego capture --all

# OCR (Copy text to clipboard)
orego capture --ocr
```

### List & Search
```bash
# List recent
orego list

# Interactive TUI
orego list --tui

# TUI keys
# ? = help, g = open folder, C/Y = copy path, c/y = copy image, d = delete

# Filter
orego list --filter-by app firefox
orego list --filter-by title "GitHub"
```

### View
View a screenshot by ID with kitty icat. Use `--icat=false` to open the default viewer.
```bash
orego view 42
```

### Copy
Copy a screenshot to the clipboard by ID.
```bash
orego copy 42
```

### Path
Print the full path to a screenshot.
```bash
orego path 42
```

### Cleanup
```bash
orego cleanup
```

### Tarragon Integration

OreGo exposes a read-only manifest command used by Tarragon's system-plugin flow:

```bash
orego tarragon manifest
```

This command prints a stable TOML manifest to stdout with no side effects.
`tarragon enable orego` uses this output as the integration contract,
then rewrites `entrypoint` to OreGo's resolved absolute binary path.

The manifest uses `orego` as the stable plugin ID and `OreGo` as the display
name. Its `prefix` is the bare token `orego`; Tarragon applies the configured
global prefix symbol when routing queries (for example, `@orego`).

Tarragon then uses these on-call commands against the same entrypoint:

```bash
orego tarragon query "<text>"
orego tarragon select <result-id> [action]
```

- `query` prints one JSON payload with screenshot results.
  It matches the window title, app and file name of the 250 newest screenshots,
  plus the OCR text of any indexed screenshot as a whole-word phrase.
- `select` executes against `result-id` directly (no prior query state required).
- Supported actions are `open` (default) and `delete`.

On-call invocations receive `TARRAGON_PLUGIN_ID`, `TARRAGON_PLUGIN_NAME`,
`TARRAGON_PLUGIN_DISPLAY_NAME`, `TARRAGON_PLUGIN_PREFIX`, and
`TARRAGON_PREFIX_SYMBOL` from Tarragon. OreGo does not maintain a persistent
plugin connection, so the persistent-plugin `hello` handshake does not apply.

## Configuration (Hyprland)

Put this in your `hyprland.conf`:

```conf
bind = $mainMod, S, exec, orego capture
bind = $mainMod SHIFT, S, exec, orego capture --ocr
bind = $mainMod CTRL, S, exec, orego capture --all
```

## Command Overrides

Use `~/.config/orego/config.json` to override commands and argument patterns.

```json
{
  "capture": {
    "grim": {
      "cmd": "grim",
      "args_all": ["{{.Output}}"],
      "args_single": ["-o", "{{.Monitor}}", "{{.Output}}"]
    },
    "editor": {
      "cmd": "satty",
      "args": ["-f", "{{.Input}}", "--output-filename", "{{.Output}}"],
      "args_ocr": ["-f", "{{.Input}}", "-d", "--disable-notifications", "--output-filename", "{{.Output}}"]
    },
    "ocr": {
      "cmd": "tesseract",
      "args": ["{{.Input}}", "stdout", "-l", "eng+ces", "--psm", "6"]
    },
    "clipboard": {
      "cmd": "wl-copy",
      "args": []
    },
    "notify": {
      "cmd": "notify-send",
      "args": ["{{.Title}}", "{{.Body}}"]
    }
  }
}
```

Template fields:

- Grim: `{{.Output}}`, `{{.Monitor}}`
- Editor: `{{.Input}}`, `{{.Output}}`
- OCR: `{{.Input}}`
- Notify: `{{.Title}}`, `{{.Body}}`
- Clipboard: no template fields (stdin only)

You can still override just the command binaries per-run:

```bash
orego capture --grim-cmd grim --editor-cmd satty
```
