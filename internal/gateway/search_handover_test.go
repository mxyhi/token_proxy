package gateway

import (
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/provider"
)

const searchOverloaded = `{"type":"response.failed","response":{"id":"resp_search","status":"failed","error":{"type":"service_unavailable_error","code":"server_error","headers":{"retry-after":"369","retry-after-ms":"369000"},"message":"Our servers are currently overloaded. Please try again later."}}}`

// A native Responses search, before any answer or client-side tool call.
func searchPrelude(done bool) []string {
	events := []string{
		`{"type":"response.created","response":{"id":"resp_search","status":"in_progress","output":[]}}`,
		`{"type":"response.output_item.added","output_index":0,"item":{"id":"rs_search","type":"reasoning","summary":[]}}`,
		`{"type":"response.reasoning_summary_text.delta","output_index":0,"item_id":"rs_search","summary_index":0,"delta":"Looking it up."}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"id":"rs_search","type":"reasoning","summary":[{"type":"summary_text","text":"Looking it up."}]}}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"id":"ws_search","type":"web_search_call","status":"in_progress","action":{"type":"search","query":"release notes"}}}`,
		`{"type":"response.web_search_call.in_progress","output_index":1,"item_id":"ws_search"}`,
		`{"type":"response.web_search_call.searching","output_index":1,"item_id":"ws_search"}`,
	}
	if done {
		events = append(events,
			`{"type":"response.web_search_call.completed","output_index":1,"item_id":"ws_search"}`,
			`{"type":"response.output_item.done","output_index":1,"item":{"id":"ws_search","type":"web_search_call","status":"completed","action":{"type":"search","query":"release notes"}}}`)
	}
	return events
}

func searchEvents(events ...string) string {
	var out strings.Builder
	for i, ev := range events {
		fmt.Fprintf(&out, "event: %s\ndata: {\"sequence_number\":%d,%s\n\n", gjson.Get(ev, "type").String(), i, ev[1:])
	}
	return out.String()
}

var searchBackup = searchEvents(
	`{"type":"response.created","response":{"id":"resp_backup","status":"in_progress","output":[]}}`,
	`{"type":"response.output_item.added","output_index":0,"item":{"id":"msg_backup","type":"message","role":"assistant","content":[]}}`,
	`{"type":"response.output_text.delta","output_index":0,"item_id":"msg_backup","content_index":0,"delta":"from backup"}`,
	`{"type":"response.output_item.done","output_index":0,"item":{"id":"msg_backup","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"from backup","annotations":[]}]}}`,
	`{"type":"response.completed","response":{"id":"resp_backup","status":"completed","output":[],"usage":{"input_tokens":9,"output_tokens":2}}}`,
)

// The reported path: a native Responses group sent searches but no text,
// then overloaded. Search progress must not leave Codex with the error
// and a six-minute retry delay while another member could answer.
func TestResponsesSearchOverloadFailsOver(t *testing.T) {
	for _, trusted := range []bool{false, true} {
		for _, done := range []bool{false, true} {
			t.Run(fmt.Sprintf("trusted=%t/completed=%t", trusted, done), func(t *testing.T) {
				fresh(t)
				events := searchPrelude(done)
				events = append(events,
					`{"type":"response.output_item.added","output_index":2,"item":{"id":"rs_after_search","type":"reasoning","summary":[]}}`,
					`{"type":"response.reasoning_summary_text.delta","output_index":2,"item_id":"rs_after_search","summary_index":0,"delta":"After the search."}`,
					searchOverloaded)
				a := &scripted{}
				warm := searchEvents(append(searchPrelude(true),
					`{"type":"response.output_text.delta","output_index":2,"delta":"from a"}`,
					`{"type":"response.completed","response":{"id":"resp_search","status":"completed","output":[],"usage":{"input_tokens":9,"output_tokens":2}}}`)...)
				if trusted {
					for range thoughtCleanMost {
						a.replies = append(a.replies, reply{200, "text/event-stream", warm})
					}
				}
				a.replies = append(a.replies, reply{200, "text/event-stream", searchEvents(events...)})
				b := &scripted{replies: []reply{{200, "text/event-stream", searchBackup}}}
				responsesOn(t, "a", a)
				responsesOn(t, "b", b)
				pa, err := provider.Find("a")
				if err != nil {
					t.Fatal(err)
				}
				pa.Models = []string{"gpt-6-astra"}
				if err := provider.Save(*pa); err != nil {
					t.Fatal(err)
				}
				refusalGroup(t, "a/gpt-6-astra", "b/m")
				s := New()
				if trusted {
					for range thoughtCleanMost {
						if code, body := sendTo(s, "/v1/responses", codexAsk); code != 200 || !strings.Contains(body, "from a") || !strings.Contains(body, "web_search_call") {
							t.Fatalf("successful search lost: %d %s", code, body)
						}
					}
				}
				code, body := sendTo(s, "/v1/responses", codexAsk)
				if code != 200 || b.n != 1 || !strings.Contains(body, "from backup") {
					t.Fatalf("backup not used: %d (a %d, b %d): %s", code, a.n, b.n, body)
				}
				for _, unwanted := range []string{"overloaded", "retry-after", "web_search_call", "After the search."} {
					if strings.Contains(body, unwanted) {
						t.Fatalf("failed search leaked %q: %s", unwanted, body)
					}
				}
				checkResponsesSpliced(t, body)
				if route := lastRoute(s); len(route.Tries) != 2 || route.Tries[0].Status != 529 || route.Tries[1].Status != 200 {
					t.Fatalf("failure and recovery not recorded: %+v", route.Tries)
				}
			})
		}
	}
}

// Searches do not make a client-side tool safe to replay. Once text or
// any other call is sent, the original stream and its error must stay.
func TestResponsesSearchHandoverStopsAtAnswer(t *testing.T) {
	for name, ev := range map[string]string{
		"text":     `{"type":"response.output_text.delta","output_index":2,"delta":"answer begun"}`,
		"function": `{"type":"response.output_item.added","output_index":2,"item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"write_file","arguments":""}}`,
		"custom":   `{"type":"response.output_item.added","output_index":2,"item":{"id":"ct_1","type":"custom_tool_call","call_id":"call_1","name":"patch","input":""}}`,
		"computer": `{"type":"response.output_item.added","output_index":2,"item":{"id":"cc_1","type":"computer_call","call_id":"call_1","action":{"type":"click","x":1,"y":1,"button":"left"}}}`,
		"mcp":      `{"type":"response.mcp_call.in_progress","output_index":2,"item_id":"mcp_1"}`,
		"invalid":  `{"type":"error","error":{"type":"invalid_request_error","message":"invalid tool schema"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			fresh(t)
			events := append(searchPrelude(true), ev, searchOverloaded)
			a := &scripted{replies: []reply{{200, "text/event-stream", searchEvents(events...)}}}
			b := &scripted{replies: []reply{{200, "text/event-stream", searchBackup}}}
			responsesOn(t, "a", a)
			responsesOn(t, "b", b)
			refusalGroup(t, "a/m", "b/m")
			code, body := sendTo(New(), "/v1/responses", codexAsk)
			if code != 200 || a.n != 1 || b.n != 0 || !strings.Contains(body, "web_search_call") || !strings.Contains(body, "overloaded") {
				t.Fatalf("committed reply replayed or lost: %d (a %d, b %d): %s", code, a.n, b.n, body)
			}
		})
	}
}

func TestResponsesSearchHandoverFrames(t *testing.T) {
	for _, ev := range searchPrelude(true)[4:] {
		t.Run(gjson.Get(ev, "type").String(), func(t *testing.T) {
			rec := httptest.NewRecorder()
			h := newHoldWriter(rec, true)
			h.over = &refusalHandover{proto: provider.Responses, seq: -1}
			h.Header().Set("Content-Type", "text/event-stream")
			// Exercise handover after reasoning or a hold timeout already
			// released the headers, including events split across writes.
			h.WriteHeader(200)
			h.flow()
			wire := searchEvents(ev, searchOverloaded)
			for i := 0; i < len(wire); i += 7 {
				if _, err := io.WriteString(h, wire[i:min(i+7, len(wire))]); err != nil {
					break
				}
			}
			if !h.handedOver || h.code() != 529 || rec.Body.Len() != 0 {
				t.Fatalf("search frame prevented recovery: %d %s", h.code(), rec.Body.String())
			}
		})
	}
}

// Keep the existing memory and client-idle bounds even while an upstream
// sends only search/reasoning events, or goes entirely quiet mid-search.
func TestResponsesSearchHandoverLimits(t *testing.T) {
	for _, bound := range []string{"bytes", "idle with events", "idle while quiet", "idle with comments"} {
		t.Run(bound, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h := newHoldWriter(rec, true)
			h.over = &refusalHandover{proto: provider.Responses, seq: -1}
			h.alive = &keptAlive{proto: provider.Responses, streams: true, told: time.Now()}
			h.thinkingShown = true
			h.Header().Set("Content-Type", "text/event-stream")
			h.WriteHeader(200)
			io.WriteString(h, searchEvents(searchPrelude(true)...))
			if strings.Contains(rec.Body.String(), "web_search_call") {
				t.Fatal("search sent before an answer")
			}
			told := h.alive.told
			io.WriteString(h, ": upstream ping\n\n")
			if h.alive.told != told {
				t.Fatal("a comment reset the event-idle clock")
			}
			switch bound {
			case "bytes":
				io.WriteString(h, searchEvents(fmt.Sprintf(`{"type":"response.reasoning_summary_text.delta","delta":%q}`, strings.Repeat("x", holdMost))))
			case "idle with events":
				h.alive.told = time.Now().Add(-agentQuietMost - time.Second)
				io.WriteString(h, searchEvents(`{"type":"response.reasoning_summary_text.delta","delta":"Still thinking."}`))
			case "idle while quiet":
				h.alive.told = time.Now().Add(-agentQuietMost - time.Second)
				h.keepQuiet()
			case "idle with comments":
				h.alive.told = time.Now().Add(-agentQuietMost - time.Second)
				io.WriteString(h, ": upstream ping\n\n")
			}
			io.WriteString(h, searchEvents(searchOverloaded))
			if h.handedOver || !strings.Contains(rec.Body.String(), "web_search_call") || !strings.Contains(rec.Body.String(), "overloaded") {
				t.Fatalf("search held beyond %s: handed over %t, sent %d bytes", bound, h.handedOver, rec.Body.Len())
			}
		})
	}
}

func TestResponsesSearchHandoverSuccessAndOptOut(t *testing.T) {
	for _, mode := range []string{"success", "search only", "no backup", "pass errors"} {
		t.Run(mode, func(t *testing.T) {
			fresh(t)
			end := searchOverloaded
			events := searchPrelude(true)
			if mode == "success" || mode == "search only" {
				if mode == "success" {
					events = append(events, `{"type":"response.output_text.delta","output_index":2,"delta":"from a"}`)
				}
				end = `{"type":"response.completed","response":{"id":"resp_search","status":"completed","output":[],"usage":{"input_tokens":9,"output_tokens":2}}}`
			}
			a := &scripted{replies: []reply{{200, "text/event-stream", searchEvents(append(events, end)...)}}}
			b := &scripted{replies: []reply{{200, "text/event-stream", searchBackup}}}
			responsesOn(t, "a", a)
			responsesOn(t, "b", b)
			refusalGroup(t, "a/m", "b/m")
			if mode == "no backup" {
				refusalGroup(t, "a/m")
			}
			if mode == "pass errors" {
				pa, err := provider.Find("a")
				if err != nil {
					t.Fatal(err)
				}
				pa.PassErrors = true
				if err := provider.Save(*pa); err != nil {
					t.Fatal(err)
				}
			}
			code, body := sendTo(New(), "/v1/responses", codexAsk)
			if code != 200 || a.n != 1 || b.n != 0 {
				t.Fatalf("unexpected retry: %d (a %d, b %d): %s", code, a.n, b.n, body)
			}
			last, searches, done := int64(-1), 0, 0
			for _, d := range dataOf(t, body) {
				if seq := gjson.Get(d, "sequence_number"); seq.Exists() {
					if seq.Int() != last+1 {
						t.Fatalf("event sequence broken: %s", d)
					}
					last = seq.Int()
				}
				if gjson.Get(d, "type").String() == "response.output_item.added" && gjson.Get(d, "item.type").String() == "web_search_call" {
					searches++
				}
				if gjson.Get(d, "type").String() == "response.output_item.done" && gjson.Get(d, "item.type").String() == "web_search_call" {
					done++
				}
			}
			if searches != 1 || done != 1 || !strings.Contains(body, gjson.Get(end, "type").String()) {
				t.Fatalf("search or terminal event lost: %s", body)
			}
		})
	}
}
