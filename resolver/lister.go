package resolver

/*
Lister.go holds the logic for listing the applications rmapp is able to remove
*/

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/alewtschuk/pfmt"
	"github.com/alewtschuk/rmapp/darwin"
	"github.com/alewtschuk/rmapp/finder"
	"github.com/alewtschuk/rmapp/options"
)

// Directory rmapp resolves application names against
const applicationsDir = "/Applications"

// Holds the listing metadata of an application
type App struct {
	Name     string    // app name without the .app suffix
	Path     string    // full path to the .app bundle
	BundleID string    // bundle identifier, empty if the bundle has none
	Version  string    // user facing version, empty if the bundle has none
	Size     int64     // size of the bundle in bytes, logical or on disk depending on opts
	LastUsed time.Time // last time the app was opened, zero if never
}

// Returns all removable applications sorted by size, largest first
//
// Only top level .app bundles in /Applications are listed as
// /System/Applications is protected and cannot be removed
func ListApps(opts options.Options) ([]App, error) {
	return listApps(applicationsDir, opts)
}

// Returns the .app bundles directly within dir with their metadata, sorted by
// size from largest to smallest. Bundles of equal size stay sorted by name
func listApps(dir string, opts options.Options) ([]App, error) {
	apps, err := listAppsIn(dir)
	if err != nil {
		return nil, err
	}

	// Bundles are sized concurrently, bounded by CPU count to limit disk contention
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i := range apps {
		wg.Add(1)
		sem <- struct{}{}
		go func(app *App) {
			defer wg.Done()
			defer func() { <-sem }()
			app.Size = finder.GetSize(app.Path, opts)
			app.LastUsed = getLastUsed(app.Path)
			app.BundleID, _ = darwin.GetBundleIdentifier(app.Path)
			app.Version, _ = darwin.GetBundleVersion(app.Path)
		}(&apps[i])
	}
	wg.Wait()

	sort.SliceStable(apps, func(i, j int) bool {
		return apps[i].Size > apps[j].Size
	})

	return apps, nil
}

// Returns the .app bundles directly within dir sorted by name
func listAppsIn(dir string) ([]App, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var apps []App
	for _, entry := range entries {
		if name, ok := strings.CutSuffix(entry.Name(), ".app"); ok {
			apps = append(apps, App{Name: name, Path: filepath.Join(dir, entry.Name())})
		}
	}

	sort.Slice(apps, func(i, j int) bool {
		return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name)
	})

	return apps, nil
}

// Retrieves the last time the app was opened, zero if never
//
// Uses Spotlight's kMDItemLastUsedDate as bundle access times are
// updated by any read of the bundle, not just by launching the app.
// Read natively rather than by spawning mdls for every app
func getLastUsed(path string) time.Time {
	lastUsed, ok := darwin.GetLastUsedDate(path)
	if !ok {
		return time.Time{}
	}
	return lastUsed
}

// Writes the application listing as an aligned table followed by a total
func ReportApps(w io.Writer, apps []App, opts options.Options) {
	if len(apps) == 0 {
		fmt.Fprintf(w, "No applications found in %s\n", applicationsDir)
		return
	}

	sizeHeader := "SIZE"
	if opts.Logical {
		sizeHeader = "SIZE (LOGICAL)"
	}

	header := []string{"NAME", "VERSION", sizeHeader, "LAST USED"}
	rows := make([][]string, 0, len(apps))
	var totalSize int64
	for _, app := range apps {
		totalSize += app.Size
		rows = append(rows, []string{
			pfmt.ApplyColor(app.Name, 2),
			orDash(app.Version),
			finder.FormatSize(app.Size),
			formatLastUsed(app.LastUsed),
		})
	}

	// Column widths are measured without color codes so colored cells align
	widths := make([]int, len(header))
	for _, row := range append([][]string{header}, rows...) {
		for i, cell := range row {
			widths[i] = max(widths[i], visibleWidth(cell))
		}
	}

	writeRow := func(row []string) {
		var b strings.Builder
		for i, cell := range row {
			b.WriteString(cell)
			if i < len(row)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-visibleWidth(cell)+2))
			}
		}
		fmt.Fprintln(w, b.String())
	}

	writeRow(header)
	for _, row := range rows {
		writeRow(row)
	}

	fmt.Fprintf(w, "\n→ %s applications using %s\n",
		pfmt.ApplyColor(fmt.Sprintf("%d", len(apps)), 3), finder.FormatSize(totalSize))
}

// Formats the last used date, or "Never" if the app has not been opened
func formatLastUsed(t time.Time) string {
	if t.IsZero() {
		return "Never"
	}
	return t.Local().Format("2006-01-02")
}

// Returns s, or a dash placeholder if s is empty
func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// Returns the number of characters s occupies once color codes are stripped
func visibleWidth(s string) int {
	return utf8.RuneCountInString(finder.StripColor(s))
}
