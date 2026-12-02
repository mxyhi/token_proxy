package gui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/update"
)

func TestTokenProxyUpdaterHasAnInstallTarget(t *testing.T) {
	oldFork, oldBundle, oldExe := update.TokenProxy, bundleOf, executable
	update.TokenProxy = true
	t.Cleanup(func() { update.TokenProxy, bundleOf, executable = oldFork, oldBundle, oldExe })
	dir := t.TempDir()
	exe := filepath.Join(dir, "token-proxy")
	if err := os.WriteFile(exe, []byte("old executable"), 0o755); err != nil {
		t.Fatal(err)
	}
	executable = func() (string, error) { return exe, nil }
	bundleOf = func() string { return filepath.Join(dir, "Token Proxy.app") }
	u := &updater{}
	u.place("darwin", true)
	if u.bundle != bundleOf() || !update.Released("0.2.4") {
		t.Fatalf("fork would still offer the release page: %+v", u)
	}
	bundleOf = func() string { return "" }
	for _, platform := range []string{"linux", "windows"} {
		u = &updater{}
		u.place(platform, true)
		if u.exe != exe {
			t.Fatalf("%s fork has no automatic update target: %+v", platform, u)
		}
	}
	if !settingsState().TokenProxyUpdates {
		t.Fatal("settings do not identify the fork's actual update source")
	}
}
