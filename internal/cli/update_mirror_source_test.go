package cli

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/update"
)

func TestTokenProxyMirrorNamesItsReleaseSource(t *testing.T) {
	groupsHome(t)
	old := update.TokenProxy
	update.TokenProxy = true
	t.Cleanup(func() { update.TokenProxy = old })
	s := settings.Load()
	s.UpdateSource, s.UpdateMirror = settings.UpdateSourceSite, "https://mirror.example/"
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	out, err := stdoutOf(t, func() error { return updateMirrorCmd(nil) })
	if err != nil || !strings.Contains(out, "GitHub") || !strings.Contains(out, s.UpdateMirror) || strings.Contains(out, "usemagpie.ai") {
		t.Fatalf("wrong source: %q, %v", out, err)
	}
}

// magpie update mirror says where updates come from as Settings' update
// source has it: on GitHub only it never names usemagpie.ai (coldin04 on
// X), on usemagpie.ai only it says no mirror is used.
func TestUpdateMirrorSaysTheSource(t *testing.T) {
	groupsHome(t)
	for _, c := range []struct {
		source, mirror string
		want, never    string
	}{
		{"", "", "usemagpie.ai, and from GitHub when that fails", "GitHub alone"},
		{settings.UpdateSourceGitHub, "", "from GitHub alone", "usemagpie.ai"},
		{settings.UpdateSourceGitHub, "https://mirror.example/", "through https://mirror.example/", "usemagpie.ai"},
		{settings.UpdateSourceSite, "https://mirror.example/", "no mirror is used", "mirror.example"},
	} {
		s := settings.Load()
		s.UpdateSource, s.UpdateMirror = c.source, c.mirror
		if err := settings.Save(s); err != nil {
			t.Fatal(err)
		}
		out, err := stdoutOf(t, func() error { return updateCmd([]string{"update", "mirror"}) })
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, c.want) || strings.Contains(out, c.never) {
			t.Errorf("source %q mirror %q: %q", c.source, c.mirror, out)
		}
	}
}
