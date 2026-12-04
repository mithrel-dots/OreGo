package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"orego/internal/tui"
)

var (
	filterField string
	filterValue string
	useTui      bool
	useTv       bool
)

var listCmd = &cobra.Command{
	Use:   "list [value]",
	Args:  cobra.MaximumNArgs(1),
	Short: "List recent screenshots or open TUI",
	RunE:  runList,
}

func init() {
	listCmd.Flags().StringVar(&filterField, "filter-by", "", "Field to filter by (app, title, ocr)")
	listCmd.Flags().StringVar(&filterValue, "value", "", "Value to search for")
	listCmd.Flags().BoolVar(&useTui, "tui", false, "Open interactive TUI")
	listCmd.Flags().BoolVar(&useTv, "tv", false, "Output tab-separated rows for television")
	listCmd.MarkFlagsMutuallyExclusive("tui", "tv")
	rootCmd.AddCommand(listCmd)
}

func runList(cmd *cobra.Command, args []string) error {
	if filterValue == "" && len(args) > 0 {
		filterValue = args[0]
	}

	store, err := openLibrary()
	if err != nil {
		return fmt.Errorf("open screenshot library: %w", err)
	}
	defer store.Close()

	if useTv {
		screenshots, err := store.ListScreenshots(0, filterField, filterValue)
		if err != nil {
			return fmt.Errorf("listing screenshots: %w", err)
		}
		clean := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")
		for _, sc := range screenshots {
			_, err := fmt.Fprintf(os.Stdout, "%d\t%s\t%s\t%s\t%s\n",
				sc.ID,
				sc.Capture.Ts.Local().Format("2006-01-02 15:04"),
				clean.Replace(sc.ActiveWindow.Class),
				clean.Replace(sc.ActiveWindow.Title),
				clean.Replace(sc.FilePath),
			)
			if err != nil {
				return fmt.Errorf("write television row: %w", err)
			}
		}
		return nil
	}

	if useTui {
		if err := tui.RenderTable(store, filterField, filterValue); err != nil {
			return fmt.Errorf("run TUI: %w", err)
		}
		return nil
	}

	screenshots, err := store.ListScreenshots(50, filterField, filterValue)
	if err != nil {
		return fmt.Errorf("listing screenshots: %w", err)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "ID\tTIME\tAPP\tTITLE\tFILE")
	for _, sc := range screenshots {
		fmt.Fprintf(w, "%d\t%s\t%s\t%.30s\t%s\n",
			sc.ID,
			sc.Capture.Ts.Local().Format("2006-01-02 15:04"),
			sc.ActiveWindow.Class,
			sc.ActiveWindow.Title,
			filepath.Base(sc.FilePath),
		)
	}
	return w.Flush()
}
