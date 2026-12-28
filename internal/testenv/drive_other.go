//go:build !windows

package testenv

import (
	"os"
	"path/filepath"
	"testing"
)

// OtherDrive is a new folder; on Windows, one as open as a drive other than
// the profile's (drive_windows.go).
func OtherDrive(t testing.TB) string {
	t.Helper()
	return t.TempDir()
}

// OnlyMine fails the test for each of ps that another account may open.
func OnlyMine(t testing.TB, ps ...string) {
	t.Helper()
	for _, p := range ps {
		fi, err := os.Stat(p)
		if err != nil {
			t.Error(err)
		} else if fi.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s is %v, open to other accounts", filepath.Base(p), fi.Mode().Perm())
		}
	}
}
