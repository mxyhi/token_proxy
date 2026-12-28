package gateway

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// typedRelay is a relay whose /v1/models names each model's
// supported_endpoint_types, asked at one /v1 for both of OpenAI's APIs.
// Its Chat API refuses a GPT's tools as OpenAI's does; chatOff is New API's
// Codex channel, which serves no Chat at all, and noResponses a channel, or
// a relay, that serves no Responses, in the words given.
type typedRelay struct {
	list        string
	chatOff     string
	noResponses string
	status      int // noResponses' and chatOff's; 500 when unset

	mu    sync.Mutex
	calls []string
}

func (f *typedRelay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/models") {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, f.list)
		return
	}
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.calls = append(f.calls, strings.TrimPrefix(r.URL.Path, "/v1"))
	f.mu.Unlock()
	refuse := func(status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, body)
	}
	off := f.status
	if off == 0 {
		off = 500
	}
	switch r.URL.Path {
	case "/v1/responses":
		if f.noResponses != "" {
			refuse(off, f.noResponses)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(
			"event: response.created\n"+`data: {"type":"response.created","response":{"id":"r1","model":"m"}}`,
			"event: response.output_text.delta\n"+`data: {"type":"response.output_text.delta","delta":"ok from responses"}`,
			"event: response.completed\n"+`data: {"type":"response.completed","response":{"id":"r1","status":"completed","usage":{"input_tokens":1,"output_tokens":1}}}`))
	case "/v1/chat/completions":
		switch {
		case f.chatOff != "":
			refuse(off, f.chatOff)
			return
		case strings.Contains(string(body), `"gpt-`) && strings.Contains(string(body), `"tools"`):
			refuse(400, toolsConflictRefusal("high"))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(
			`data: {"id":"c1","model":"m","choices":[{"delta":{"role":"assistant","content":"ok from chat"}}]}`,
			`data: {"id":"c1","choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`,
			`data: [DONE]`))
	default:
		http.NotFound(w, r)
	}
}

// took returns the APIs asked since the last call, and forgets them.
func (f *typedRelay) took() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.calls
	f.calls = nil
	return out
}

// typedRelayOn saves f as provider "relay" with its Chat URL alone, and
// reads its list as magpie does.
func typedRelayOn(t *testing.T, f *typedRelay, set func(*provider.Provider)) {
	t.Helper()
	fresh(t)
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	p := provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: up.URL + "/v1"}
	if set != nil {
		set(&p)
	}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	saved, err := provider.Find("relay")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := saved.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func typedList(models ...string) string {
	var rows []string
	for i := 0; i < len(models); i += 2 {
		rows = append(rows, `{"id":"`+models[i]+`","object":"model","supported_endpoint_types":`+models[i+1]+`}`)
	}
	return `{"object":"list","data":[` + strings.Join(rows, ",") + `]}`
}

// JJ-Lin's relay (#2822), its three GPTs in the words its list used: only
// the Chat URL was filled in, and every Codex turn with tools was OpenAI's
// 400 of tools on Chat. A Codex turn is relayed on Responses, at the same
// /v1, from the first try; a Chat and a Claude Code client's reach it too.
func TestListedResponsesAskedAtTheChatURL(t *testing.T) {
	f := &typedRelay{list: typedList(
		"gpt-6.1-sol", `["openai","chat","responses"]`,
		"gpt-6-astra", `["openai","openai-chat","openai-response"]`,
		"gpt-6.3-astra", `["openai-response-compact","openai-response","openai","anthropic","image-generation"]`)}
	typedRelayOn(t, f, nil)
	s := New()
	for _, m := range []string{"gpt-6.1-sol", "gpt-6-astra", "gpt-6.3-astra"} {
		for _, x := range []struct{ path, body string }{
			{"/v1/responses", fmt.Sprintf(codexToolsBody, "relay/"+m)},
			{"/v1/chat/completions", fmt.Sprintf(chatToolsBody, "relay/"+m)},
			{"/v1/messages", `{"model":"relay/` + m + `","max_tokens":100,"stream":true,"tools":[{"name":"shell","input_schema":{"type":"object","properties":{}}}],"messages":[{"role":"user","content":"hi"}]}`},
		} {
			code, body := postTo(t, s, x.path, x.body)
			if code != 200 || !strings.Contains(body, "ok from responses") {
				t.Errorf("%s %s: %d %s", m, x.path, code, body)
			}
			got := f.took()
			if len(got) == 0 || got[len(got)-1] != "/responses" {
				t.Errorf("%s %s asked %v, want /responses last", m, x.path, got)
			}
			if x.path == "/v1/responses" && !slices.Equal(got, []string{"/responses"}) {
				t.Errorf("%s: Codex's turn asked %v, want /responses alone", m, got)
			}
		}
	}
}

// What a relay lists bars no model from the API it was asked on before: a
// Claude listed "anthropic", and a DeepSeek listed "openai-response" too,
// answer on the Chat URL the user gave, as does a GPT listed on Chat alone.
func TestListedTypesKeepTheRestOnChat(t *testing.T) {
	f := &typedRelay{list: typedList(
		"claude-sonnet-5", `["anthropic","openai"]`,
		"claude-opus-5", `["anthropic"]`,
		"deepseek-v4.1", `["openai","openai-response","anthropic"]`,
		"grok-5", `["openai","openai-response"]`,
		"glm-5.3", `"openai-response"`,
		"kimi-k3", `null`)}
	typedRelayOn(t, f, nil)
	s := New()
	p, err := provider.Find("relay")
	if err != nil {
		t.Fatal(err)
	}
	noAPI := p.NoAPI()
	for _, m := range []string{"claude-sonnet-5", "claude-opus-5", "deepseek-v4.1", "grok-5", "glm-5.3", "kimi-k3"} {
		if noAPI(m) {
			t.Errorf("%s isn't offered", m)
		}
		code, body := postTo(t, s, "/v1/responses", fmt.Sprintf(codexToolsBody, "relay/"+m))
		if got := f.took(); code != 200 || !strings.Contains(body, "ok from chat") || !slices.Equal(got, []string{"/chat/completions"}) {
			t.Errorf("%s: %d, asked %v: %s", m, code, got, body)
		}
	}
}

// New API's Codex channel lists Responses and not Chat, and answers Chat
// with a 500: a Chat client's request is translated onto Responses, asked
// there first.
func TestListedOnResponsesAlone(t *testing.T) {
	f := &typedRelay{
		list:    typedList("gpt-6.1-sol", `["openai-response","openai-response-compact"]`),
		chatOff: `{"error":{"message":"codex channel: /v1/chat/completions endpoint not supported","type":"new_api_error","param":"","code":"convert_request_failed"}}`,
	}
	typedRelayOn(t, f, nil)
	s := New()
	for _, x := range []struct{ path, body string }{
		{"/v1/chat/completions", fmt.Sprintf(chatToolsBody, "relay/gpt-6.1-sol")},
		{"/v1/responses", fmt.Sprintf(codexToolsBody, "relay/gpt-6.1-sol")},
		{"/v1/messages", `{"model":"relay/gpt-6.1-sol","max_tokens":100,"stream":true,"messages":[{"role":"user","content":"hi"}]}`},
	} {
		code, body := postTo(t, s, x.path, x.body)
		if got := f.took(); code != 200 || !strings.Contains(body, "ok from responses") || !slices.Equal(got, []string{"/responses"}) {
			t.Errorf("%s: %d, asked %v: %s", x.path, code, got, body)
		}
	}
}

// A list that promises more than the relay, or the channel it picked,
// serves: a Codex turn turned away on Responses is asked on Chat, as before
// the list was read, and the next goes straight there. One with no tools,
// which OpenAI's Chat takes.
func TestListedResponsesNotServed(t *testing.T) {
	plain := `{"model":"relay/gpt-6.1-sol","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"hi"}]}]}`
	for _, x := range []struct {
		name, says string
		status     int
	}{
		{"bedrock channel", `{"error":{"message":"not implemented (request id: 1)","type":"new_api_error","param":"","code":"convert_request_failed"}}`, 500},
		{"no such route", `{"error":{"message":"Invalid URL (POST /v1/responses)","type":"invalid_request_error","param":"","code":""}}`, 404},
		{"bare 404", `404 page not found`, 404},
		{"bare 405", `Method Not Allowed`, 405},
	} {
		t.Run(x.name, func(t *testing.T) {
			f := &typedRelay{list: typedList("gpt-6.1-sol", `["openai","openai-response"]`), noResponses: x.says, status: x.status}
			typedRelayOn(t, f, nil)
			s := New()
			for i, want := range [][]string{{"/responses", "/chat/completions"}, {"/chat/completions"}} {
				code, body := postTo(t, s, "/v1/responses", plain)
				if got := f.took(); code != 200 || !strings.Contains(body, "ok from chat") || !slices.Equal(got, want) {
					t.Fatalf("turn %d: %d, asked %v, want %v: %s", i+1, code, got, want, body)
				}
			}
		})
	}
	// the user's own Responses URL is asked as it is: its 404 is the answer
	f := &typedRelay{list: typedList("gpt-6.1-sol", `["openai","openai-response"]`), noResponses: `404 page not found`, status: 404}
	typedRelayOn(t, f, func(p *provider.Provider) { p.Responses = p.Chat })
	code, body := postTo(t, New(), "/v1/responses", plain)
	if got := f.took(); code == 200 || slices.Contains(got, "/chat/completions") {
		t.Errorf("a Responses URL given: %d, asked %v: %s", code, got, body)
	}
}

// The API the user set for the model wins over the relay's list.
func TestListedResponsesLeavesTheUsersPick(t *testing.T) {
	f := &typedRelay{list: typedList("gpt-6.1-sol", `["openai","openai-response"]`)}
	typedRelayOn(t, f, nil)
	if err := provider.SetModelAPI("relay/gpt-6.1-sol", "chat"); err != nil {
		t.Fatal(err)
	}
	code, body := postTo(t, New(), "/v1/responses", `{"model":"relay/gpt-6.1-sol","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	if got := f.took(); code != 200 || !strings.Contains(body, "ok from chat") || !slices.Equal(got, []string{"/chat/completions"}) {
		t.Errorf("%d, asked %v: %s", code, got, body)
	}
}
