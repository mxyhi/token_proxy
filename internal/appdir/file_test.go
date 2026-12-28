package appdir

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/testenv"
)

// A new file with something of the user's in it is theirs alone wherever it
// is made, another drive of a Windows computer included, and never made
// over one there.
func TestNewFileIsTheUsersAlone(t *testing.T) {
	d := testenv.OtherDrive(t)
	p := filepath.Join(d, "token")
	if err := WriteNew(p, []byte("one")); err != nil {
		t.Fatal(err)
	}
	testenv.OnlyMine(t, p)
	if err := WriteNew(p, []byte("two")); !errors.Is(err, os.ErrExist) {
		t.Errorf("over one there: %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "one" {
		t.Errorf("holds %q", b)
	}
	if err := WriteNew(filepath.Join(d, "none", "token"), nil); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("in no folder: %v", err)
	}
	f, err := CreateBeside(filepath.Join(d, "a.json"), ".a.json.*", true)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	testenv.OnlyMine(t, f.Name())
	if filepath.Dir(f.Name()) != d {
		t.Errorf("made at %s", f.Name())
	}
}
