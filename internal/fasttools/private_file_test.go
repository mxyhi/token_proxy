package fasttools

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/testenv"
)

// A file only its user could read is no more open once an edit has written
// it, on another drive of a Windows computer too.
func TestEditedFileStaysTheUsersAlone(t *testing.T) {
	p := filepath.Join(testenv.OtherDrive(t), ".env")
	if err := appdir.WriteNew(p, []byte("KEY=one\n")); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(p, "KEY=two\n", 0o600); err != nil {
		t.Fatal(err)
	}
	testenv.OnlyMine(t, p)
	if b, _ := os.ReadFile(p); string(b) != "KEY=two\n" {
		t.Errorf("holds %q", b)
	}
}
