package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/testenv"
)

// A chat, a request or the words to mask saved to Downloads is the user's
// alone to read, on another drive too, and never saved over an earlier one.
func TestSavedDownloadIsTheUsersAlone(t *testing.T) {
	d := testenv.OtherDrive(t)
	for _, want := range []string{"chat.md", "chat-2.md"} {
		p, err := saveDownload(d, "chat", ".md", strings.NewReader(want))
		if err != nil || p != filepath.Join(d, want) {
			t.Fatalf("saved at %s: %v", p, err)
		}
		if b, _ := os.ReadFile(p); string(b) != want {
			t.Errorf("%s holds %q", want, b)
		}
		testenv.OnlyMine(t, p)
	}
	if es, _ := os.ReadDir(d); len(es) != 2 {
		t.Errorf("left beside them: %v", es)
	}
}
