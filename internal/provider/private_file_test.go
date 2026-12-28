package provider

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/testenv"
)

// Exported sign-ins are their user's alone to read, in a folder that was
// there (Downloads moved to another drive) and in one made for them.
func TestExportedSignInsAreTheUsersAlone(t *testing.T) {
	d := testenv.OtherDrive(t)
	res := ExportResult{Files: []ExportFile{{Name: "a.json", Data: []byte("{}")}}}
	for _, dir := range []string{d, d, filepath.Join(d, "cliproxyapi")} {
		paths, err := WriteExport(res, dir)
		if err != nil || len(paths) != 1 {
			t.Fatalf("%v %v", paths, err)
		}
		testenv.OnlyMine(t, paths...)
	}
	if _, err := os.Stat(filepath.Join(d, "a-2.json")); err != nil {
		t.Errorf("the second export isn't beside the first: %v", err)
	}
	testenv.OnlyMine(t, filepath.Join(d, "cliproxyapi"))
}

// Claude Code's settings.json is its user's alone before a long-lived token
// goes in: one magpie makes, and one that was there.
func TestClaudeSettingsAreTheUsersAloneBeforeAToken(t *testing.T) {
	d := testenv.OtherDrive(t)
	made, there := filepath.Join(d, "settings.json"), filepath.Join(d, "there.json")
	if err := os.WriteFile(there, []byte(`{"model":"m"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{made, there} {
		if err := claudeSettingsPrivate(p); err != nil {
			t.Fatal(err)
		}
		testenv.OnlyMine(t, p)
	}
	if b, _ := os.ReadFile(there); string(b) != `{"model":"m"}` {
		t.Errorf("changed: %s", b)
	}
}

// The WorkBuddy app's sign-in file, new or put back, is its user's alone.
func TestAppSignInFileIsTheUsersAlone(t *testing.T) {
	p := filepath.Join(testenv.OtherDrive(t), "workbuddy-desktop.info")
	for _, s := range []string{"one", "two"} {
		if err := wbWriteLikeApp(p, []byte(s)); err != nil {
			t.Fatal(err)
		}
		testenv.OnlyMine(t, p)
		if b, _ := os.ReadFile(p); string(b) != s {
			t.Errorf("holds %q", b)
		}
	}
	if es, _ := os.ReadDir(filepath.Dir(p)); len(es) != 1 {
		t.Errorf("left beside it: %v", es)
	}
}
