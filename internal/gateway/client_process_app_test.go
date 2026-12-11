package gateway

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/clientapp"
)

// installed is this test binary installed as "Local Notes" the way this
// system registers one: inside a Mac app bundle, or started by a Linux
// desktop entry in the user's applications folder. Windows reads a
// Start menu shortcut and the program's version information
// (clientapp's TestStartMenu and TestExeApp); its CI only compiles the
// tests. A copied system curl can be killed by macOS even after codesign
// succeeds (macos-15 CI); our own executable needs no platform signature.
func installed(t *testing.T) string {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var exe string
	switch runtime.GOOS {
	case "darwin":
		app := filepath.Join(dir, "Local Notes.app", "Contents")
		exe = filepath.Join(app, "MacOS", "localnotes")
		writeAt(t, filepath.Join(app, "Info.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>localnotes</string><key>CFBundleName</key><string>Local Notes</string></dict></plist>`)
	case "linux":
		exe = filepath.Join(dir, "opt", "localnotes", "localnotes")
		data := filepath.Join(dir, "share")
		t.Setenv("XDG_DATA_HOME", data)
		writeAt(t, filepath.Join(data, "applications", "localnotes.desktop"), "[Desktop Entry]\nType=Application\nName=Local Notes\nExec="+exe+" %U\n")
	default:
		t.Skipf("on %s, the app is read from a Start menu shortcut, tested in clientapp", runtime.GOOS)
	}
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, b, 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

// The installed copy makes the request itself, so the gateway still
// resolves a real connection's process and its registered app.
func TestInstalledAppClient(t *testing.T) {
	url := os.Getenv("MAGPIE_GATEWAY_INSTALLED_CLIENT")
	if url == "" {
		return
	}
	req, err := http.NewRequest(http.MethodPost, url+"/v1/chat/completions", strings.NewReader(chatReq))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "python-httpx/0.28.1")
	client := &http.Client{Timeout: 10 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("installed app's request: %s", res.Status)
	}
	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		t.Fatal(err)
	}
}

func writeAt(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The whole way, with nothing faked but the app being installed: the
// process holding the connection is found from its port, its app read
// from what the system registered, the call recorded by the app's name,
// and the name kept as the client's look.
func TestInstalledAppNamesItsCalls(t *testing.T) {
	fresh(t)
	exe := installed(t)
	url := processServerOf(t, clientapp.Of) // the real app, not the test's
	cmd := exec.Command(exe, "-test.run=^TestInstalledAppClient$")
	cmd.Env = append(os.Environ(), "MAGPIE_GATEWAY_INSTALLED_CLIENT="+url)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v %s", exe, err, out)
	}
	if got := agents(0); !slices.Equal(got, []string{"Local-Notes"}) {
		t.Fatalf("recorded as %q, want [Local-Notes]", got)
	}
	if got := clientapp.Found()["Local-Notes"]; got.Name != "Local Notes" {
		t.Errorf("kept as %v, want the name Local Notes", got)
	}
}
