package darwin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Spotlight's reported last used date for path via mdls, the lookup GetLastUsedDate replaced
func mdlsLastUsed(t *testing.T, path string) (time.Time, bool) {
	t.Helper()
	out, err := exec.Command("mdls", "-raw", "-name", "kMDItemLastUsedDate", path).Output()
	if err != nil {
		return time.Time{}, false
	}
	ts, err := time.Parse("2006-01-02 15:04:05 -0700", strings.TrimSpace(string(out)))
	if err != nil {
		return time.Time{}, false
	}
	return ts, true
}

// The native lookup must agree with mdls, including Spotlight's quirks for unindexed paths
func TestGetLastUsedDateMatchesMdls(t *testing.T) {
	if _, err := exec.LookPath("mdls"); err != nil {
		t.Skip("mdls not available")
	}

	dir := t.TempDir()
	bundle := filepath.Join(dir, "Fake.app")
	if err := os.MkdirAll(filepath.Join(bundle, "Contents"), 0755); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{bundle, filepath.Join(dir, "Missing.app")} {
		want, wantOK := mdlsLastUsed(t, path)
		got, ok := GetLastUsedDate(path)
		if ok != wantOK || (ok && !got.Truncate(time.Second).Equal(want)) {
			t.Errorf("GetLastUsedDate(%q) = %v, %v; mdls reports %v, %v", path, got, ok, want, wantOK)
		}
	}
}
