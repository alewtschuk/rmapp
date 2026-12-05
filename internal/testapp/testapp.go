// Package testapp builds simulated applications for tests that trash or delete files.
//
// Any test exercising removal must act only on a simulated app inside its own
// isolated directory, never on a real installed application. The isolated
// directory comes from t.TempDir and is removed when the test ends, and
// anything moved to the Trash is removed from it by CleanupTrash.
package testapp

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A simulated application living in an isolated directory
type App struct {
	Dir      string // isolated directory holding everything the test creates
	Name     string // unique app name without the .app suffix
	Path     string // path to the simulated .app bundle
	BundleID string // bundle identifier written to the bundle's Info.plist
}

// Creates a uniquely named simulated .app bundle at <isolated dir>/Applications
//
// The name carries a random suffix so it can never resolve to a real app and
// so its Trash entry keeps a predictable, collision free name
func New(t testing.TB, base string) App {
	t.Helper()
	dir := t.TempDir()

	suffix := randomSuffix(t)
	app := App{
		Dir:      dir,
		Name:     fmt.Sprintf("%sRmappTest%s", base, suffix),
		BundleID: fmt.Sprintf("dev.rmapp.test.%s", strings.ToLower(suffix)),
	}
	app.Path = filepath.Join(dir, "Applications", app.Name+".app")

	contents := filepath.Join(app.Path, "Contents")
	files := map[string]string{
		filepath.Join(contents, "Info.plist"): fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>%s</string>
<key>CFBundleName</key><string>%s</string>
<key>CFBundleShortVersionString</key><string>1.2.3</string>
</dict></plist>`, app.BundleID, app.Name),
		filepath.Join(contents, "MacOS", app.Name):          "#!/bin/sh\n",
		filepath.Join(contents, "Resources", "payload.bin"): strings.Repeat("x", 8192),
	}
	for path, data := range files {
		WriteFile(t, path, data)
	}

	return app
}

// Creates a file at path with data, creating parent directories as needed
func WriteFile(t testing.TB, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

// Fails the test immediately if any path lies outside the app's isolated directory
//
// Call before handing paths to anything that trashes or deletes them
func (a App) RequireIsolated(t testing.TB, paths []string) {
	t.Helper()
	if len(paths) == 0 {
		t.Fatal("refusing to remove: no paths given")
	}
	for _, path := range paths {
		if !within(a.Dir, path) {
			t.Fatalf("refusing to remove %q: outside isolated test dir %q", path, a.Dir)
		}
	}
}

// Registers removal of trashed simulated app files from the Trash when the test ends
//
// trashed maps each original path to its location in the Trash. Only entries
// whose original path is inside the isolated directory, and whose Trash path
// is inside a Trash folder and named after the simulated app's name or bundle
// ID, are removed. Name every simulated file after one of them
func (a App) CleanupTrash(t testing.TB, trashed map[string]string) {
	t.Helper()
	t.Cleanup(func() {
		for original, trashPath := range trashed {
			if !within(a.Dir, original) {
				t.Errorf("not cleaning Trash entry for %q: outside isolated test dir", original)
				continue
			}
			if !isTrashEntry(trashPath) || !a.owns(filepath.Base(trashPath)) {
				t.Errorf("not cleaning %q: not a Trash entry of simulated app %q", trashPath, a.Name)
				continue
			}
			if err := os.RemoveAll(trashPath); err != nil {
				t.Errorf("cleaning Trash entry %q: %v", trashPath, err)
			}
		}
	})
}

// Reports whether a file name carries the simulated app's unique name or bundle ID
func (a App) owns(name string) bool {
	return strings.Contains(name, a.Name) || strings.Contains(name, a.BundleID)
}

// Reports whether path is dir or lies beneath it
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// Reports whether path is directly inside a user (.Trash) or volume (.Trashes/<uid>) Trash folder
func isTrashEntry(path string) bool {
	parent := filepath.Dir(path)
	return filepath.Base(parent) == ".Trash" || filepath.Base(filepath.Dir(parent)) == ".Trashes"
}

// Returns a random suffix of letters
//
// Letters only, as the finder trims trailing digits from file names before matching
func randomSuffix(t testing.TB) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	for i := range b {
		b[i] = 'A' + b[i]%26
	}
	return string(b)
}
