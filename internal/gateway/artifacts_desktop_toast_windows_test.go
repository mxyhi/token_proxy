package gateway

import (
	"os"
	"path/filepath"
	"testing"

	"git.sr.ht/~jackmordaunt/go-toast/v2/wintoast"
)

// go-toast, which shows magpie's own notifications, put their words in a
// PowerShell script and ran it when Windows refused the toast. Here it is
// told to take that way at once.
func TestDesktopNotificationToastRunsNothing(t *testing.T) {
	made := filepath.Join(t.TempDir(), "made")
	t.Setenv("MAGPIE_TEST_MADE", made)
	xml := `<toast><visual><binding template="ToastGeneric"><text>$(New-Item -ItemType File -Path $env:MAGPIE_TEST_MADE)</text></binding></visual></toast>`
	err := wintoast.Push("magpie-test", xml, wintoast.PreferPowershell)
	t.Logf("push: %v", err)
	if _, serr := os.Stat(made); serr == nil {
		t.Fatal("PowerShell ran the notification's words")
	}
	if err == nil {
		t.Error("a toast that wasn't shown is no error: the caller wouldn't show it another way")
	}
}
