package resolver

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/alewtschuk/rmapp/deleter"
	"github.com/alewtschuk/rmapp/finder"
	"github.com/alewtschuk/rmapp/internal/testapp"
	"github.com/alewtschuk/rmapp/options"
)

// --- Test Helpers ---

// assertSlicesEqual checks if two string slices are equal, ignoring order.
func assertSlicesEqual(t *testing.T, expected, actual []string) {
	t.Helper()
	sort.Strings(expected)
	sort.Strings(actual)

	if len(expected) != len(actual) {
		t.Fatalf("Expected %d paths, but got %d.\nExpected: %v\nActual:   %v", len(expected), len(actual), expected, actual)
	}

	for i := range expected {
		if expected[i] != actual[i] {
			t.Fatalf("Mismatched paths.\nExpected: %v\nActual:   %v", expected, actual)
		}
	}
}

// setupTestFileSystem creates a temporary directory structure to simulate a user's home directory.
// It returns the path to the fake home directory and a slice of all created file/dir paths that should be found.
func setupTestFileSystem(t *testing.T, appName, bundleID string) (string, []string) {
	t.Helper()
	homeDir := t.TempDir()

	// NOTE: We are not creating a fake .app bundle in /Applications because tests
	// should not write outside their temporary directory. This test assumes the
	// application bundle itself has been found and focuses on finding related files
	// within the user's home directory.
	pathsToCreate := map[string]string{
		"appSupport":  filepath.Join(homeDir, "Library", "Application Support", appName),
		"caches":      filepath.Join(homeDir, "Library", "Caches", bundleID),
		"logs":        filepath.Join(homeDir, "Library", "Logs", appName),
		"preferences": filepath.Join(homeDir, "Library", "Preferences", bundleID+".plist"),
	}

	var expectedPaths []string
	for key, path := range pathsToCreate {
		// Create parent dirs and the file/dir itself
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("Failed to create parent dir for %s: %v", path, err)
		}

		if key == "preferences" || key == "randomFile" {
			f, err := os.Create(path)
			if err != nil {
				t.Fatalf("Failed to create file %s: %v", path, err)
			}
			f.Close()
		} else {
			if err := os.Mkdir(path, 0755); err != nil {
				t.Fatalf("Failed to create dir %s: %v", path, err)
			}
		}
		expectedPaths = append(expectedPaths, path)
	}

	return homeDir, expectedPaths
}

// --- Unit Tests ---

func TestGetDotApp(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Blender", "Blender.app"},
		{"Blender.app", "Blender.app"},
		{"Some App Name", "Some App Name.app"},
		{"App.With.Dots", "App.With.Dots.app"},
		{"", ".app"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			result := getDotApp(test.input)
			if result != test.expected {
				t.Errorf("getDotApp(%q) = %q, want %q", test.input, result, test.expected)
			}
		})
	}
}

// makeTestBundle creates a fake .app bundle whose Info.plist holds the given contents.
// No Info.plist is written if plist is empty.
func makeTestBundle(t *testing.T, name, plist string) string {
	t.Helper()
	appPath := filepath.Join(t.TempDir(), name)
	contents := filepath.Join(appPath, "Contents")
	if err := os.MkdirAll(contents, 0755); err != nil {
		t.Fatalf("Failed to create bundle dir: %v", err)
	}
	if plist != "" {
		if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0644); err != nil {
			t.Fatalf("Failed to write Info.plist: %v", err)
		}
	}
	return appPath
}

func TestLookupBundleID(t *testing.T) {
	const plistWithID = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.acme.studio</string></dict></plist>`
	const plistWithoutID = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleName</key><string>Acme Studio</string></dict></plist>`

	tests := []struct {
		name     string
		appPath  string
		expected string
		err      error
	}{
		{"BundleWithID", makeTestBundle(t, "Acme Studio.app", plistWithID), "com.acme.studio", nil},
		{"BundleWithoutID", makeTestBundle(t, "Acme Studio.app", plistWithoutID), "", errNoBundleID},
		{"BundleWithoutInfoPlist", makeTestBundle(t, "Acme Studio.app", ""), "", errNoBundleID},
		{"MissingApp", filepath.Join(t.TempDir(), "Missing.app"), "", errAppNotFound},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := lookupBundleID(test.appPath)
			if err != test.err {
				t.Errorf("lookupBundleID(%q) returned error %v, want %v", test.appPath, err, test.err)
			}
			if result != test.expected {
				t.Errorf("lookupBundleID(%q) = %q, want %q", test.appPath, result, test.expected)
			}
		})
	}
}

// --- Component Tests ---

// TestFinder_FindsHomeDirFiles tests the finder's ability to discover files in a controlled environment.
func TestFinder_FindsHomeDirFiles(t *testing.T) {
	// --- Test Setup ---
	appName := "MyTestApp"
	bundleID := "com.gemini.test"

	// 1. Create a fake file system layout in a temporary directory.
	fakeHome, expectedPaths := setupTestFileSystem(t, appName, bundleID)

	// 2. Point the HOME environment variable to our fake home directory.
	// This redirects file searches in `~/Library` to our safe temp directory.
	t.Setenv("HOME", fakeHome)

	// --- Test Execution ---
	// We test the finder directly to avoid calling the real getBundleID, which is not easily mockable.
	opts := options.Options{}
	finder := finder.NewFinder(appName, bundleID, opts)

	// --- Assertions ---
	// The main check: did we find all the files we created in our fake home directory?
	assertSlicesEqual(t, expectedPaths, finder.MatchedPaths)
}

func TestFinder_SizeFlag(t *testing.T) {
	appName := "MyTestApp"
	bundleID := "com.gemini.test"
	fakeHome, expectedPaths := setupTestFileSystem(t, appName, bundleID)
	t.Setenv("HOME", fakeHome)

	opts := options.Options{Size: true}
	finder := finder.NewFinder(appName, bundleID, opts)

	assertSlicesEqual(t, expectedPaths, finder.MatchedPaths)
	if !finder.Reported {
		t.Errorf("Expected finder.Reported to be true with --size flag, but got false")
	}
}

func TestFinder_BundleOnlyFlag(t *testing.T) {
	appName := "MyTestApp"
	bundleID := "com.gemini.test"
	fakeHome, _ := setupTestFileSystem(t, appName, bundleID)
	t.Setenv("HOME", fakeHome)

	// Create a fake .app bundle in the fake /Applications directory
	appPath := filepath.Join(fakeHome, "Applications", appName+".app")
	if err := os.MkdirAll(appPath, 0755); err != nil {
		t.Fatalf("Failed to create fake app bundle: %v", err)
	}

	// With BundleOnly, we only expect to find the .app bundle.
	expectedPaths := []string{appPath}

	opts := options.Options{BundleOnly: true}
	finder := finder.NewFinder(appName, bundleID, opts)

	assertSlicesEqual(t, expectedPaths, finder.MatchedPaths)
}

// Finds and removes a simulated app end to end, in both trash and force modes
//
// HOME points at the simulated app's isolated dir so every match is created
// there. Every match is checked to be inside that dir before anything is
// removed, and anything trashed is removed from the Trash when the test ends
func TestRemoveSimulatedApp(t *testing.T) {
	tests := []struct {
		name  string
		force bool
	}{
		{"Trash", false},
		{"Force", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := testapp.New(t, "Remove")
			t.Setenv("HOME", app.Dir)

			support := filepath.Join(app.Dir, "Library", "Application Support", app.Name, "state.json")
			caches := filepath.Join(app.Dir, "Library", "Caches", app.BundleID, "cache.db")
			prefs := filepath.Join(app.Dir, "Library", "Preferences", app.BundleID+".plist")
			for _, path := range []string{support, caches, prefs} {
				testapp.WriteFile(t, path, "data")
			}
			want := []string{
				app.Path,
				filepath.Dir(support),
				filepath.Dir(caches),
				prefs,
			}

			opts := options.Options{Mode: tc.force}
			f := finder.NewFinder(app.Name, app.BundleID, opts)
			assertSlicesEqual(t, want, f.MatchedPaths)
			app.RequireIsolated(t, f.MatchedPaths)

			d := deleter.NewDeleter(f.MatchedPaths, f.MatchedSizes, opts)
			err := d.Delete()
			app.CleanupTrash(t, d.TrashedPaths())
			if err != nil {
				t.Fatalf("Delete failed: %v", err)
			}

			for _, path := range want {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Errorf("%s still exists after Delete", path)
				}
			}
			if trashed := len(d.TrashedPaths()); tc.force && trashed != 0 {
				t.Errorf("force mode trashed %d paths, want 0", trashed)
			} else if !tc.force && trashed != len(want) {
				t.Errorf("trash mode trashed %d paths, want %d", trashed, len(want))
			}
		})
	}
}
