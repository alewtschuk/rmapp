package deleter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alewtschuk/rmapp/internal/testapp"
	"github.com/alewtschuk/rmapp/options"
)

// Removes a simulated app and its support files in both trash and force modes
//
// Only ever acts on a simulated app in an isolated temp dir. Anything trashed
// is removed from the Trash when the test ends
func TestDeleteSimulatedApp(t *testing.T) {
	tests := []struct {
		name  string
		force bool
	}{
		{"Trash", false},
		{"Force", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := testapp.New(t, "Deleter")
			prefs := filepath.Join(app.Dir, "Library", "Preferences", app.BundleID+".plist")
			testapp.WriteFile(t, prefs, "prefs")

			matches := []string{app.Path, prefs}
			app.RequireIsolated(t, matches)

			d := NewDeleter(matches, nil, options.Options{Mode: tc.force})
			err := d.Delete()
			trashed := d.TrashedPaths()
			app.CleanupTrash(t, trashed)
			if err != nil {
				t.Fatalf("Delete failed: %v", err)
			}

			for _, path := range matches {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Errorf("%s still exists after Delete", path)
				}
			}

			if tc.force {
				if len(trashed) != 0 {
					t.Errorf("force mode trashed %v, want nothing trashed", trashed)
				}
				return
			}

			// Trash mode must leave each match recoverable in the Trash
			for _, path := range matches {
				trashPath, ok := trashed[path]
				if !ok || trashPath == "" {
					t.Errorf("no Trash location recorded for %s", path)
					continue
				}
				if _, err := os.Lstat(trashPath); err != nil {
					t.Errorf("%s not found in the Trash at %s: %v", path, trashPath, err)
				}
			}
		})
	}
}
