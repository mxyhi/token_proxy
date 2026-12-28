package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// #11452: a plugin's model declared on Responses is on DeepSeek Harness's
// Responses route, and stays there when the plugin says its vendor serves
// it on Chat Completions too.
func TestPluginModelKeepsItsRouteWithAlso(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)
	t.Cleanup(func() { plugin.UseCached(nil) })
	write := func(name string, v any) {
		t.Helper()
		b, _ := json.Marshal(v)
		if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(settings.Dir(), name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	spec := "@example/declared-route-auth"
	write("plugins.json", map[string]any{"plugins": []map[string]any{{"spec": spec}}})
	write("plugin-auth.json", map[string]map[string]any{"declared-route": {"type": "api", "key": "k"}})
	for _, also := range [][]string{nil, {"@ai-sdk/openai-compatible"}} {
		plugin.UseCached([]plugin.Provider{{ID: "declared-route", Spec: spec, Name: "Declared Route",
			Models:   []plugin.Model{{ID: "example-model", NPM: "@ai-sdk/openai", Also: also}},
			Accounts: []plugin.Account{{Key: "declared-route", Type: "api"}}}})
		provider.ForgetAccounts()
		p, err := provider.Find("declared-route")
		if err != nil {
			t.Fatal(err)
		}
		m := catalog.Model{ID: "declared-route/example-model", APIs: modelAPIs(p, "example-model")}
		if got, want := dshRouteOf(m), dshKinds[1].key; got != want {
			t.Errorf("also %v: on route %q (APIs %v), want %q", also, got, m.APIs, want)
		}
	}
}
