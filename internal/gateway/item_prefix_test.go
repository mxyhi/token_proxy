package gateway

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// The message ID is from the interrupted turn that cgaz refused on replay.
const genericItemReplay = `[
  {"type":"message","role":"user","content":[{"type":"input_text","text":"fix the login bug"}]},
  {"type":"message","id":"item_3edaede5fd17f42192119bc1","role":"assistant","phase":"commentary","status":"completed","content":[{"type":"output_text","text":"I will check the login flow."}]},
  {"type":"function_call","id":"item_58900f901aa4d24548ad0c66","call_id":"call_original","name":"shell","arguments":"{\"cmd\":\"ls\"}"},
  {"type":"function_call_output","call_id":"call_original","output":"main.go"},
  {"type":"message","id":"msg_keep","role":"assistant","content":[{"type":"output_text","text":"I found main.go"}]}]`

func checkPrefixReplay(t *testing.T, input []map[string]any) {
	t.Helper()
	var message, call, result, kept bool
	for _, it := range input {
		switch it["type"] {
		case "message":
			if it["id"] == "msg_keep" {
				kept = true
			}
			b, _ := json.Marshal(it["content"])
			if bytes.Contains(b, []byte("I will check the login flow.")) {
				message = true
				if _, has := it["id"]; has {
					t.Errorf("message still carries its foreign ID: %v", it["id"])
				}
				if it["phase"] != "commentary" {
					t.Errorf("message lost its phase: %v", it["phase"])
				}
			}
		case "function_call":
			call = true
			if _, has := it["id"]; has {
				t.Errorf("call still carries its foreign ID: %v", it["id"])
			}
			if it["call_id"] != "call_original" || it["arguments"] != `{"cmd":"ls"}` || it["name"] != "shell" {
				t.Errorf("call changed: %v", it)
			}
		case "function_call_output":
			result = true
			if it["call_id"] != "call_original" || it["output"] != "main.go" {
				t.Errorf("call's result changed: %v", it)
			}
		}
	}
	if !message || !call || !result || !kept {
		t.Errorf("replay lost items: message=%v call=%v result=%v valid-id=%v", message, call, result, kept)
	}
}

func TestResponsesLearnsItemIDPrefixes(t *testing.T) {
	for _, client := range []struct{ name, path string }{
		{"passthrough", "/v1/responses"},
		{"codex", CodexPath + "/responses"},
	} {
		t.Run(client.name, func(t *testing.T) {
			fresh(t)
			up := &idChecker{check: true, prefix: true}
			api := httptest.NewServer(up)
			t.Cleanup(api.Close)
			for _, id := range []string{"relay", "other"} {
				if err := provider.Save(provider.Provider{ID: id, Name: id, Key: "k", Models: []string{"gpt-6.1", "gpt-6.2"}, Responses: api.URL + "/v1"}); err != nil {
					t.Fatal(err)
				}
			}
			s := New()
			for _, model := range []string{"relay/gpt-6.1", "relay/gpt-6.1", "relay/gpt-6.2", "other/gpt-6.1", "relay/gpt-6.1"} {
				body := `{"model":"` + model + `","stream":true,"store":false,"input":` + genericItemReplay + `}`
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, client.path, strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer chatgpt-token")
				s.Handler().ServeHTTP(rec, req)
				if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "DONE") {
					t.Fatalf("%s: %d %s", model, rec.Code, rec.Body.String())
				}
			}
			asked := up.asked()
			if len(asked) != 8 {
				t.Fatalf("upstream asks = %d, want five turns plus one retry per provider/model", len(asked))
			}
			for _, i := range []int{0, 3, 5} {
				b, _ := json.Marshal(asked[i])
				if !bytes.Contains(b, []byte("item_3edaede5fd17f42192119bc1")) {
					t.Errorf("ask %d changed an unknown provider/model's ID before refusal", i)
				}
			}
			for _, i := range []int{1, 2, 4, 6, 7} {
				checkPrefixReplay(t, asked[i])
			}
		})
	}
}

func TestResponsesKnownItemIDPrefixes(t *testing.T) {
	fresh(t)
	up := &idChecker{check: true, prefix: true}
	api := httptest.NewServer(up)
	t.Cleanup(api.Close)
	if err := provider.Save(provider.Provider{ID: "azure", Name: "Azure", Key: "k", Preset: provider.AzurePreset, Models: []string{"gpt-6.1"}, Responses: api.URL + "/openai/v1"}); err != nil {
		t.Fatal(err)
	}
	rec := codexPostTo(New(), `{"model":"azure/gpt-6.1","stream":true,"store":false,"input":`+genericItemReplay+`}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "DONE") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	asked := up.asked()
	if len(asked) != 1 {
		t.Fatalf("known validator asked %d times, want one", len(asked))
	}
	checkPrefixReplay(t, asked[0])
}

func TestCodexOwnModelItemIDPrefixes(t *testing.T) {
	setup(t, provider.Chat, &fake{t: t})
	up := &idChecker{check: true, prefix: true}
	chatgpt(t, up.ServeHTTP)
	code, body := codexPost(t, `{"model":"gpt-6-luna","stream":true,"store":false,"input":`+genericItemReplay+`}`)
	if code != http.StatusOK || !strings.Contains(body, "DONE") {
		t.Fatalf("%d %s", code, body)
	}
	asked := up.asked()
	if len(asked) != 1 {
		t.Fatalf("backend asked %d times, want one", len(asked))
	}
	checkPrefixReplay(t, asked[0])
}

func TestTranslatedResponsesGenericItemIDs(t *testing.T) {
	fresh(t)
	up := &idChecker{check: true, prefix: true}
	api := httptest.NewServer(up)
	t.Cleanup(api.Close)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Models: []string{"gpt-6.1"}, Responses: api.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	// Web search forces translation here. That path rebuilds message and
	// function-call items without their old IDs, and needs no refusal retry.
	body := `{"model":"relay/gpt-6.1","stream":true,"store":false,"tools":[{"type":"web_search"}],"input":` + genericItemReplay + `}`
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "DONE") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	asked := up.asked()
	if len(asked) != 1 {
		t.Fatalf("translated request asked %d times, want one", len(asked))
	}
	b, _ := json.Marshal(asked[0])
	if bytes.Contains(b, []byte("item_")) || bytes.Count(b, []byte("call_original")) != 2 ||
		!bytes.Contains(b, []byte("I will check the login flow.")) || !bytes.Contains(b, []byte("main.go")) {
		t.Fatalf("translated history changed content or pairing: %s", b)
	}
}

func TestResponsesAcceptingForeignIDsKeepsThem(t *testing.T) {
	fresh(t)
	up := &idChecker{check: true}
	api := httptest.NewServer(up)
	t.Cleanup(api.Close)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Models: []string{"gpt-6.1"}, Responses: api.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	rec := codexPostTo(New(), `{"model":"relay/gpt-6.1","stream":true,"store":false,"input":`+genericItemReplay+`}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	asked := up.asked()
	if len(asked) != 1 {
		t.Fatalf("accepting relay asked %d times", len(asked))
	}
	b, _ := json.Marshal(asked[0])
	if !bytes.Contains(b, []byte("item_3edaede5fd17f42192119bc1")) ||
		!bytes.Contains(b, []byte("item_58900f901aa4d24548ad0c66")) {
		t.Fatalf("accepting relay's IDs changed: %s", b)
	}
}

func TestResponsesItemIDPrefixesAfterFallback(t *testing.T) {
	fresh(t)
	fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
	}))
	t.Cleanup(fail.Close)
	up := &idChecker{check: true, prefix: true}
	api := httptest.NewServer(up)
	t.Cleanup(api.Close)
	for id, url := range map[string]string{"first": fail.URL, "relay": api.URL} {
		if err := provider.Save(provider.Provider{ID: id, Name: id, Key: "k", Models: []string{"gpt-6.1"}, Responses: url + "/v1"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SaveGroup(provider.Group{Name: "Prefix fallback", Members: []string{"first/gpt-6.1", "relay/gpt-6.1"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	rec := codexPostTo(New(), `{"model":"group/prefix-fallback","stream":true,"store":false,"input":`+genericItemReplay+`}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "DONE") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	asked := up.asked()
	if len(asked) != 2 {
		t.Fatalf("fallback asked %d times, want original plus repaired replay", len(asked))
	}
	checkPrefixReplay(t, asked[1])
}

func TestResponsesItemIDPrefixNoRetry(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		passErrors  bool
	}{
		{"pass errors", genericItemReplay, true},
		{"referenced message", `[{"type":"message","id":"item_stored","role":"assistant","content":"kept"},{"type":"item_reference","id":"item_stored"}]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fresh(t)
			up := &idChecker{check: true, prefix: true}
			api := httptest.NewServer(up)
			t.Cleanup(api.Close)
			if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Models: []string{"gpt-6.1"}, Responses: api.URL + "/v1", PassErrors: tc.passErrors}); err != nil {
				t.Fatal(err)
			}
			rec := codexPostTo(New(), `{"model":"relay/gpt-6.1","stream":true,"store":false,"input":`+tc.input+`}`)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d want=400: %s", rec.Code, rec.Body.String())
			}
			if asked := up.asked(); len(asked) != 1 {
				t.Fatalf("unrepairable or pass-errors request tried %d times", len(asked))
			}
		})
	}
}

func TestPlainItemIDPrefixBoundaries(t *testing.T) {
	body := []byte(`{"input":` + genericItemReplay + `}`)
	got := plainItemIDs(body)
	var q struct {
		Input []map[string]any `json:"input"`
	}
	if err := json.Unmarshal(got, &q); err != nil {
		t.Fatal(err)
	}
	checkPrefixReplay(t, q.Input)
	if again := plainItemIDs(got); !bytes.Equal(again, got) {
		t.Fatal("a repaired replay changed again")
	}
	for _, input := range []string{
		`[{"type":"message","id":"msg_valid","role":"assistant","content":"kept"}]`,
		`[{"type":"reasoning","id":"item_sealed","summary":[],"encrypted_content":"kept"}]`,
		`[{"type":"item_reference","id":"item_stored"}]`,
		`[{"type":"message","id":"item_stored","role":"assistant","content":"kept"},{"type":"item_reference","id":"item_stored"}]`,
		`[{"type":"message","id":"item_stored","role":"assistant","content":"kept"},{"id":"item_stored"}]`,
		`[{"type":"future_kind","id":"item_opaque"}]`,
		`[{"type":"message","id":"item_stored"}]`,
		`[{"type":7,"id":"item_bad_type","content":"kept"}]`,
		`[{"type":"function_call","id":"item_stored","call_id":"call_kept","name":"shell","arguments":"{}"},{"type":"item_reference","id":"item_stored"}]`,
	} {
		body := []byte(`{"input":` + input + `}`)
		if got := plainItemIDs(body); !bytes.Equal(got, body) {
			t.Errorf("unrelated or referenced item changed: %s", got)
		}
	}
}

func TestItemIDRefusalPrefix(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{`Invalid 'input[189].id': 'item_3edaede5fd17f42192119bc1'. Expected an ID that begins with 'msg'.`, true},
		{`Invalid 'input[87].id': 'item_58900f901aa4d24548ad0c66'. Expected an ID that begins with 'fc'.`, true},
		{`Invalid 'input[0].content': Expected an ID that begins with 'msg'.`, false},
		{`Expected an ID that begins with 'msg'.`, false},
		{`Invalid 'input[0].id'` + strings.Repeat("x", 1001) + ` Expected an ID that begins with 'msg'.`, false},
	} {
		if got := itemIDRefusal([]byte(tc.text)); got != tc.want {
			t.Errorf("refusal=%v want=%v: %s", got, tc.want, tc.text)
		}
	}
}

func BenchmarkPlainItemIDPrefixes(b *testing.B) {
	for _, tc := range []struct {
		name  string
		turns int
	}{{"243KB", 60}, {"8MB", 2000}} {
		body := codexSession(tc.turns, func(int, map[string]any) {})
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				plainItemIDs(body)
			}
		})
	}
}
