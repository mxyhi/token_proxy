package mtls

import (
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/testenv"
)

// A device's certificate exported to Downloads has its key with it: the
// folder and the key are the user's alone, on another drive too.
func TestExportIsTheUsersAlone(t *testing.T) {
	iss, err := Store{Dir: filepath.Join(t.TempDir(), "mtls")}.Issue("laptop")
	if err != nil {
		t.Fatal(err)
	}
	d := testenv.OtherDrive(t)
	for _, want := range []string{"magpie-laptop", "magpie-laptop-2"} {
		out, err := Export(iss, d)
		if err != nil || out != filepath.Join(d, want) {
			t.Fatalf("exported to %s: %v", out, err)
		}
		testenv.OnlyMine(t, out, filepath.Join(out, "client-key.pem"))
	}
	// a key written on its own, in a folder that is open
	key := filepath.Join(d, "client-key.pem")
	if err := WriteFile(key, iss.Key, 0o600); err != nil {
		t.Fatal(err)
	}
	testenv.OnlyMine(t, key)
}
