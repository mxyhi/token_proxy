//go:build !windows

package appdir

import (
	"os"
	"path/filepath"
)

// CreatePrivate makes the file path, never over one there, for its user
// alone to open: 0600 says it here. On Windows a mode says nothing, and who
// may open a new file is what its folder says (file_windows.go).
func CreatePrivate(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
}

// CreateBeside is os.CreateTemp for a file that is going to be renamed over
// path; its mode is the caller's to set.
func CreateBeside(path, pattern string, _ bool) (*os.File, error) {
	return os.CreateTemp(filepath.Dir(path), pattern)
}

// KeepFile makes the file at path its user's alone on Windows; here its
// mode does.
func KeepFile(string) {}

// MkdirPrivate makes the folder dir for its user alone, and what it is in.
func MkdirPrivate(dir string) error { return os.MkdirAll(dir, 0o700) }
