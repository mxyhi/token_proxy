package agent

import (
	"testing"

	"github.com/yetone/magpie/internal/testenv"
)

// The key magpie keeps the way PI-Desktop does is its user's alone, on
// another drive too.
func TestPIDesktopKeyIsTheUsersAlone(t *testing.T) {
	dir := testenv.OtherDrive(t)
	piDesktopMake(t, dir)
	e := &piDesktopTx{dir: dir, key: piDesktopFixtureKey()}
	for _, k := range []string{"one", "two"} {
		if changed, err := piDesktopPutKey(e, k); err != nil || !changed {
			t.Fatalf("put: %v %v", changed, err)
		}
		testenv.OnlyMine(t, piDesktopSecretPath(dir, piDesktopSecretRef))
	}
}
