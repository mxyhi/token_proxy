package provider

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/settings"
)

// faketrader (#11452): a plugin model declares Responses as its own
// protocol (npm @ai-sdk/openai) and chat completions only as another it
// also speaks (Also @ai-sdk/openai-compatible). Native asked it on the
// order Speaks lists, Chat first, so the model's first automatic route
// went on Chat: turning the compatibility on changed the API the client's
// request went on. It goes on the protocol the plugin names for the model
// first, as it does with no Also said.
func TestPluginNativeDeclaredProtocolFirst(t *testing.T) {
	claudeHome(t)
	t.Setenv("MAGPIE_BUN", "") // nothing here runs a plugin
	t.Cleanup(func() { plugin.UseCached(nil) })
	t.Cleanup(ForgetAccounts)

	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings.Dir(), "plugins.json"), []byte(`{"plugins":[{"spec":"@example/declared-first-auth"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin.AuthPath(), []byte(`{"declared-first": {"type": "api", "key": "sk-test"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeLogins([]savedLogin{
		{Agent: "plugin:declared-first", User: "API key", Home: "declared-first", On: true, First: true},
	}); err != nil {
		t.Fatal(err)
	}
	model := func(npm string, also []string) []plugin.Provider {
		return []plugin.Provider{{
			ID:       "declared-first",
			Name:     "Declared First",
			Spec:     "@example/declared-first-auth",
			Methods:  []plugin.Method{{Type: "api", Label: "API key"}},
			Accounts: []plugin.Account{{Key: "declared-first", Type: "api"}},
			Models:   []plugin.Model{{ID: "example-model", NPM: npm, Also: also}},
		}}
	}
	plugin.UseCached(model("@ai-sdk/openai", []string{"@ai-sdk/openai-compatible"}))

	var p Provider
	for _, q := range All() {
		if q.ID == "declared-first" {
			p = q
			break
		}
	}
	if !p.IsPlugin() {
		t.Fatalf("declared-first not listed as a plugin")
	}
	apis := p.APIs("example-model")
	if len(apis) != 2 || apis[0] != Responses || apis[1] != Chat {
		t.Fatalf("APIs = %v, want [responses chat] (declared first)", apis)
	}
	if n := p.Native("example-model"); n != Responses {
		t.Errorf("Native = %s, want responses: the plugin's own protocol stays first beside Also", n)
	}
	// without Also, the same model goes on Responses as it did
	plugin.UseCached(model("@ai-sdk/openai", nil))
	found := false
	for _, q := range All() {
		if q.ID == "declared-first" {
			p, found = q, true
			break
		}
	}
	if !found {
		t.Fatalf("declared-first not listed after the plugins changed")
	}
	if n := p.Native("example-model"); n != Responses {
		t.Errorf("Native without Also = %s, want responses", n)
	}
}

// The same for every order a plugin lists a model's APIs in: its own one
// first, whichever it is, the first of the others where its own is none a
// client asks on, and the one the user set over them all.
func TestPluginNativeInTheOrderDeclared(t *testing.T) {
	claudeHome(t)
	t.Setenv("MAGPIE_BUN", "") // nothing here runs a plugin
	t.Cleanup(func() { plugin.UseCached(nil) })
	t.Cleanup(ForgetAccounts)
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings.Dir(), "plugins.json"), []byte(`{"plugins":[{"spec":"@example/declared-order-auth"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin.AuthPath(), []byte(`{"declared-order": {"type": "api", "key": "sk-test"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	const (
		chat      = "@ai-sdk/openai-compatible"
		responses = "@ai-sdk/openai"
		messages  = "@ai-sdk/anthropic"
		google    = "@ai-sdk/google"
	)
	for _, c := range []struct {
		id, npm string
		also    []string
		want    Protocol
	}{
		{"on-responses", responses, []string{chat, messages}, Responses},
		{"on-messages", messages, []string{responses, chat}, Anthropic},
		{"on-chat", chat, []string{responses, messages}, Chat},
		{"gpt-6-luna", messages, []string{responses, chat}, Anthropic},
		{"claude-opus-5-5", responses, []string{messages, chat}, Responses},
		{"on-google", google, []string{responses, chat}, Responses},
		{"on-messages-alone", messages, nil, Anthropic},
	} {
		plugin.UseCached([]plugin.Provider{{
			ID: "declared-order", Name: "Declared Order", Spec: "@example/declared-order-auth",
			Methods:  []plugin.Method{{Type: "api", Label: "API key"}},
			Accounts: []plugin.Account{{Key: "declared-order", Type: "api"}},
			Models:   []plugin.Model{{ID: c.id, NPM: c.npm, Also: c.also}},
		}})
		ForgetAccounts()
		p, err := Find("declared-order")
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Native(c.id); got != c.want {
			t.Errorf("%s (%s, also %v): asked on %q, want %q", c.id, c.npm, c.also, got, c.want)
		}
		if len(c.also) == 0 {
			continue
		}
		// the user's own choice for the model stays over what is declared
		if err := SetModelAPI("declared-order/"+c.id, string(Chat)); err != nil {
			t.Fatal(err)
		}
		if got := p.Native(c.id); got != Chat {
			t.Errorf("%s set to Chat by the user: asked on %q", c.id, got)
		}
		if err := SetModelAPI("declared-order/"+c.id, ""); err != nil {
			t.Fatal(err)
		}
	}
}
