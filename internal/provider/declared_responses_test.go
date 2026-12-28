package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
)

// Where a GPT the relay lists on Responses is asked there: at the Chat URL
// when it is the plain /v1 both of OpenAI's APIs are asked under, a whole
// chat endpoint pasted included, and nowhere the user, or the key, said
// something else.
func TestAskResponsesAtChatBase(t *testing.T) {
	oneHome(t)
	ms := []catalog.Model{
		{ID: "gpt-6.1-sol", Types: []string{"chat", "responses"}},
		{ID: "openai/gpt-6-luna", APIs: []string{"responses"}},
		{ID: "gpt-6-chat"},
		{ID: "deepseek-v4.1", Types: []string{"chat", "responses"}},
	}
	for _, c := range []struct {
		name  string
		p     Provider
		model string
		want  string
	}{
		{"plain", Provider{Chat: "https://relay.example/v1"}, "gpt-6.1-sol", "https://relay.example/v1"},
		{"slash", Provider{Chat: "https://relay.example/v1/"}, "gpt-6.1-sol", "https://relay.example/v1"},
		{"endpoint", Provider{Chat: "https://relay.example/v1/chat/completions"}, "gpt-6.1-sol", "https://relay.example/v1"},
		{"under a path", Provider{Chat: "https://relay.example/openai/v1"}, "gpt-6.1-sol", "https://relay.example/openai/v1"},
		{"supported_endpoints", Provider{Chat: "https://relay.example/v1"}, "openai/gpt-6-luna", "https://relay.example/v1"},
		{"not listed on it", Provider{Chat: "https://relay.example/v1"}, "gpt-6-chat", ""},
		{"not in the list", Provider{Chat: "https://relay.example/v1"}, "gpt-9", ""},
		{"not OpenAI's", Provider{Chat: "https://relay.example/v1"}, "deepseek-v4.1", ""},
		{"no /v1", Provider{Chat: "https://relay.example"}, "gpt-6.1-sol", ""},
		{"another path", Provider{Chat: "https://relay.example/compatible"}, "gpt-6.1-sol", ""},
		{"query", Provider{Chat: "https://relay.example/v1?route=chat"}, "gpt-6.1-sol", ""},
		{"bare query", Provider{Chat: "https://relay.example/v1?"}, "gpt-6.1-sol", ""},
		{"fragment", Provider{Chat: "https://relay.example/v1#chat"}, "gpt-6.1-sol", ""},
		{"chat key", Provider{Chat: "https://relay.example/v1", KeyProtocol: Chat}, "gpt-6.1-sol", ""},
		{"no chat", Provider{Anthropic: "https://relay.example"}, "gpt-6.1-sol", ""},
		{"own Responses", Provider{Chat: "https://relay.example/v1", Responses: "https://other.example/v1"}, "gpt-6.1-sol", "https://other.example/v1"},
	} {
		c.p.ID, c.p.Name, c.p.Key = "respbase", "Relay", "k"
		at := c.p.Chat
		if at == "" {
			at = c.p.Anthropic
		}
		if err := catalog.SaveLive("respbase", at, ms); err != nil {
			t.Fatal(err)
		}
		q := c.p
		q.AskResponsesAtChatBase(c.model)
		if q.Responses != c.want {
			t.Errorf("%s: Responses %q, want %q", c.name, q.Responses, c.want)
		}
		if q.declaredResponses != (c.want != "" && c.p.Responses == "") {
			t.Errorf("%s: declaredResponses %v", c.name, q.declaredResponses)
		}
		if q.declaredResponses && q.CarriesCompaction() {
			t.Errorf("%s: a native compaction would go to a URL the user didn't give", c.name)
		}
	}
}

// A GPT listed on Responses alone, by supported_endpoints, is offered at a
// provider with the Chat URL that serves it, not hidden as one no URL
// reaches; both ways of asking say so.
func TestResponsesOnlyGPTIsOfferedAtTheChatURL(t *testing.T) {
	oneHome(t)
	p := Provider{ID: "chatonly", Name: "Chat only", Key: "k", Chat: "http://127.0.0.1:1/v1"}
	ms := []catalog.Model{{ID: "gpt-6.1-sol", APIs: []string{"responses"}}, {ID: "qwen4-max", APIs: []string{"responses"}}, {ID: "gpt-6-luna", APIs: []string{"anthropic"}}}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive(p.ID, p.Chat, ms); err != nil {
		t.Fatal(err)
	}
	f := p.NoAPIListed()
	for model, want := range map[string]bool{"gpt-6.1-sol": false, "qwen4-max": true, "gpt-6-luna": true} {
		if got := p.NoAPIFor(model); got != want {
			t.Errorf("%s: NoAPIFor %v, want %v", model, got, want)
		}
		if got := f(model, p.ListedAPIs(model)); got != want {
			t.Errorf("%s: NoAPIListed %v, want %v", model, got, want)
		}
	}
}

// Test models asks such a model where the gateway does: Chat first and
// Responses when OpenAI turns it away there, Responses first where the list
// names it alone, and Chat again where the relay doesn't serve what its
// list says.
func TestTestModelsOnListedResponses(t *testing.T) {
	oneHome(t)
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Model string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		switch in.Model + " " + r.URL.Path {
		case "gpt-refused /v1/chat/completions":
			rw.WriteHeader(400)
			_, _ = rw.Write([]byte(`{"error":{"message":"This model is not supported in the v1/chat/completions endpoint. Use v1/responses."}}`))
		case "gpt-codex /v1/chat/completions":
			rw.WriteHeader(500)
			_, _ = rw.Write([]byte(`{"error":{"message":"codex channel: /v1/chat/completions endpoint not supported"}}`))
		case "gpt-union /v1/responses":
			rw.WriteHeader(500)
			_, _ = rw.Write([]byte(`{"error":{"message":"not implemented"}}`))
		default:
			_, _ = rw.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	p := Provider{ID: "relay", Name: "Relay", Key: "k", Chat: srv.URL + "/v1"}
	if err := catalog.SaveLive(p.ID, p.Chat, []catalog.Model{
		{ID: "gpt-refused", Types: []string{"chat", "responses"}},
		{ID: "gpt-codex", Types: []string{"responses"}},
		{ID: "gpt-union", Types: []string{"responses"}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		model string
		on    Protocol
		want  []string
	}{
		{"gpt-refused", Responses, []string{"/v1/chat/completions", "/v1/responses"}},
		{"gpt-codex", Responses, []string{"/v1/responses"}},
		{"gpt-union", Chat, []string{"/v1/responses", "/v1/chat/completions"}},
	} {
		rs := p.TestModels(context.Background(), []string{c.model})
		if len(rs) != 1 || !rs[0].OK || rs[0].Protocol != c.on {
			t.Errorf("%s: %+v", c.model, rs)
		}
		mu.Lock()
		if !slices.Equal(asked, c.want) {
			t.Errorf("%s: asked %v, want %v", c.model, asked, c.want)
		}
		asked = nil
		mu.Unlock()
	}
}

// A list saved before magpie kept its types is fetched again once after the
// update, with its schedule off, where a GPT in it may be asked on
// Responses: the user presses nothing. A list with none, and one whose
// provider has its own Responses URL, wait for their schedule.
func TestUntypedListFetchedOnce(t *testing.T) {
	autolistHome(t)
	t.Cleanup(forgetListsTried)
	for id, p := range map[string]Provider{
		"gpt":   {Models: []string{"gpt-6.1-sol"}},
		"other": {Models: []string{"qwen4-max"}},
		"own":   {Models: []string{"gpt-6.1-sol"}},
	} {
		r := newRelayList(t, p.Models[0])
		p.ID, p.Name, p.Key, p.Chat, p.RefreshEvery = id, id, "k", r.srv.URL+"/v1", "off"
		if id == "own" {
			p.Responses = p.Chat
		}
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
		found, _ := Find(id)
		if _, err := found.Fetch(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !catalog.LiveTyped(id) {
			t.Fatalf("%s: a list fetched now isn't typed", id)
		}
		path := catalog.LivePath(id)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		old := strings.Replace(string(b), "\n  \"typed\": true,", "", 1)
		if old == string(b) {
			t.Fatalf("no typed mark in %s", b)
		}
		if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	forgetListsTried()
	now := time.Now()
	if got := refreshDueLists(context.Background(), now); !slices.Equal(got, []string{"gpt"}) {
		t.Fatalf("asked %v, want [gpt]", got)
	}
	forgetListsTried()
	if got := refreshDueLists(context.Background(), now.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("asked %v again", got)
	}
}
