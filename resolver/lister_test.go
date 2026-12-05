package resolver

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alewtschuk/rmapp/finder"
	"github.com/alewtschuk/rmapp/internal/testapp"
	"github.com/alewtschuk/rmapp/options"
)

// Benchmarks listing a fake Applications directory of bundles
//
// Runs entirely against a temp dir, never the real /Applications
//
// Run with: go test ./resolver -run '^$' -bench ListApps
const (
	benchListApps        = 50  // bundles in the fake Applications dir
	benchListFilesPerApp = 200 // files inside each bundle
)

func BenchmarkListApps(b *testing.B) {
	dir := buildListFixture(b, benchListApps, benchListFilesPerApp)

	apps, err := listApps(dir, options.Options{})
	if err != nil {
		b.Fatal(err)
	}
	if len(apps) != benchListApps {
		b.Fatalf("listed %d apps, expected %d", len(apps), benchListApps)
	}

	for b.Loop() {
		listApps(dir, options.Options{})
	}
}

// Builds a fake Applications dir holding n bundles of filesPerApp files each
func buildListFixture(tb testing.TB, n, filesPerApp int) string {
	tb.Helper()
	dir := tb.TempDir()
	payload := make([]byte, 4096)

	for i := range n {
		contents := filepath.Join(dir, fmt.Sprintf("App %02d.app", i), "Contents")
		for j := range filesPerApp {
			sub := filepath.Join(contents, "Resources", fmt.Sprintf("d%02d", j%10))
			if err := os.MkdirAll(sub, 0755); err != nil {
				tb.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sub, fmt.Sprintf("f%03d", j)), payload, 0644); err != nil {
				tb.Fatal(err)
			}
		}
	}

	// Non-bundle entries that must be skipped
	os.MkdirAll(filepath.Join(dir, "Utilities"), 0755)
	os.WriteFile(filepath.Join(dir, "notes.txt"), payload, 0644)

	return dir
}

// Lists a fake Applications dir, never the real /Applications
func TestListApps(t *testing.T) {
	dir := buildListFixture(t, 3, 5)

	apps, err := listApps(dir, options.Options{})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"App 00", "App 01", "App 02"}
	if len(apps) != len(want) {
		t.Fatalf("listed %d apps, want %d: %v", len(apps), len(want), apps)
	}
	for i, app := range apps {
		if app.Name != want[i] {
			t.Errorf("apps[%d].Name = %q, want %q", i, app.Name, want[i])
		}
		if app.Path != filepath.Join(dir, want[i]+".app") {
			t.Errorf("apps[%d].Path = %q", i, app.Path)
		}
		if app.Size <= 0 {
			t.Errorf("apps[%d].Size = %d, want > 0", i, app.Size)
		}
	}
}

func TestListAppsMissingDir(t *testing.T) {
	if _, err := listApps(filepath.Join(t.TempDir(), "missing"), options.Options{}); err == nil {
		t.Fatal("expected an error listing a missing dir")
	}
}

// Reads version and bundle ID from a simulated app, and sizes it logically with --logical
func TestListAppsMetadata(t *testing.T) {
	app := testapp.New(t, "Lister")
	dir := filepath.Dir(app.Path)

	apps, err := listApps(dir, options.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 {
		t.Fatalf("listed %d apps, want 1", len(apps))
	}
	got := apps[0]
	if got.Name != app.Name || got.BundleID != app.BundleID || got.Version != "1.2.3" {
		t.Errorf("got %+v, want name %q, bundle ID %q, version 1.2.3", got, app.Name, app.BundleID)
	}
	if got.Size != finder.GetDiskSize(app.Path) {
		t.Errorf("Size = %d, want disk usage %d", got.Size, finder.GetDiskSize(app.Path))
	}

	logical, err := listApps(dir, options.Options{Logical: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := finder.GetLogicalSize(app.Path); logical[0].Size != want {
		t.Errorf("logical Size = %d, want %d", logical[0].Size, want)
	}
}

func TestReportApps(t *testing.T) {
	apps := []App{
		{Name: "Alpha", Version: "1.0", Size: 2048, LastUsed: time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local)},
		{Name: "Beta Long Name", Size: 512},
	}

	var buf bytes.Buffer
	ReportApps(&buf, apps, options.Options{Logical: true})
	lines := strings.Split(finder.StripColor(buf.String()), "\n")

	for _, want := range []string{"SIZE (LOGICAL)", "Alpha", "1.0", "2026-03-04", "Beta Long Name", "Never", "2 applications"} {
		if !strings.Contains(buf.String(), want) && !strings.Contains(finder.StripColor(buf.String()), want) {
			t.Errorf("report missing %q:\n%s", want, buf.String())
		}
	}

	// Columns align once color codes are stripped
	col := strings.Index(lines[0], "VERSION")
	for _, line := range lines[1:3] {
		if len(line) <= col || line[col-1] != ' ' || line[col] == ' ' {
			t.Errorf("VERSION column misaligned at %d in %q", col, line)
		}
	}
}

func TestReportAppsEmpty(t *testing.T) {
	var buf bytes.Buffer
	ReportApps(&buf, nil, options.Options{})
	if !strings.Contains(buf.String(), "No applications found") {
		t.Errorf("got %q", buf.String())
	}
}

// Lists bundles largest first, with equal sized bundles kept in name order
func TestListAppsSortedBySize(t *testing.T) {
	dir := t.TempDir()
	sizes := map[string]int{"Alpha": 4096, "Bravo": 64 * 1024, "Charlie": 4096, "Delta": 512 * 1024}
	for name, n := range sizes {
		testapp.WriteFile(t, filepath.Join(dir, name+".app", "Contents", "payload"), strings.Repeat("x", n))
	}

	apps, err := listApps(dir, options.Options{Logical: true})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"Delta", "Bravo", "Alpha", "Charlie"}
	var got []string
	for _, app := range apps {
		got = append(got, app.Name)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("listed %v, want %v", got, want)
	}
}
