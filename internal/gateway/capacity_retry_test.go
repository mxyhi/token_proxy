package gateway

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

const capacityFailed = `{"type":"response.failed","response":{"id":"resp_search","status":"failed","error":{"type":"service_unavailable_error","code":"server_is_overloaded","message":"Selected model is at capacity. Please try a different model."}}}`

// Only reasoning has gone out. The one remaining candidate can still
// answer in the same stream, including on Codex's own sign-in.
func TestCapacityAfterReasoningRetries(t *testing.T) {
	for _, path := range []string{"group", "provider", "codex"} {
		t.Run(path, func(t *testing.T) {
			failed := searchEvents(append(searchPrelude(false)[:4], capacityFailed)...)
			replies := []reply{{200, "text/event-stream", failed}, {200, "text/event-stream", searchBackup}}
			var code, asks int
			var body string
			if path == "codex" {
				o := &overloadedBackend{replies: replies}
				oneCodexAccount(t, o)
				code, body = codexPost(t, oneAccountTurn)
				asks = o.asked()
			} else {
				fresh(t)
				a := &scripted{replies: replies}
				responsesOn(t, "a", a)
				ask := strings.Replace(codexAsk, "group/g", "a/m", 1)
				if path == "group" {
					refusalGroup(t, "a/m")
					ask = codexAsk
				}
				s := New()
				code, body = sendTo(s, "/v1/responses", ask)
				asks = a.n
				if tries := lastRoute(s).Tries; len(tries) != 2 || tries[0].Status != 529 || tries[0].Again <= 0 || tries[1].Status != 200 {
					t.Fatalf("expected 529 then success, got %d attempts, last status %d", len(tries), lastRoute(s).Status)
				}
			}
			if code != 200 || asks != 2 || !strings.Contains(body, "from backup") || strings.Contains(body, "response.failed") {
				t.Fatalf("%d after %d attempts: %s", code, asks, body)
			}
			checkResponsesSpliced(t, body)
		})
	}
}

func TestCapacityAfterReasoningStops(t *testing.T) {
	for _, tc := range []struct {
		name, event string
		asks        int
	}{
		{"still overloaded", "", overloadAsks},
		{"patience off", "", 1},
		{"retry off", "", 1},
		{"pass errors", "", 1},
		{"long retry-after", "", 1},
		{"text", `{"type":"response.output_text.delta","output_index":1,"delta":"answer begun"}`, 1},
		{"tool", `{"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","call_id":"call_1","name":"save"}}`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fresh(t)
			events := searchPrelude(false)[:4]
			if tc.event != "" {
				events = append(events, tc.event)
			}
			end := capacityFailed
			if tc.name == "long retry-after" {
				end = strings.Replace(end, `"code":`, `"headers":{"retry-after-ms":"369000"},"code":`, 1)
			}
			a := &scripted{replies: []reply{{200, "text/event-stream", searchEvents(append(events, end)...)}}}
			responsesOn(t, "a", a)
			if tc.name == "retry off" || tc.name == "pass errors" {
				p, err := provider.Find("a")
				if err != nil {
					t.Fatal(err)
				}
				p.RetryInPlaceOff, p.PassErrors = tc.name == "retry off", tc.name == "pass errors"
				if err := provider.Save(*p); err != nil {
					t.Fatal(err)
				}
			}
			g := provider.Group{Name: "G", Members: []string{"a/m"}}
			if tc.name == "patience off" {
				g.Patience = provider.PatienceOff
			}
			if err := provider.SaveGroup(g); err != nil {
				t.Fatal(err)
			}
			code, body := sendTo(New(), "/v1/responses", codexAsk)
			if code != 200 || a.n != tc.asks || strings.Count(body, "server_is_overloaded") != 1 || strings.Count(body, `"type":"response.created"`) != 1 {
				t.Fatalf("%d after %d attempts, want %d: %s", code, a.n, tc.asks, body)
			}
		})
	}
}

func TestCodexCapacityAfterReasoningFallsBack(t *testing.T) {
	failed := searchEvents(append(searchPrelude(false)[:4], capacityFailed)...)
	o := &overloadedBackend{replies: []reply{{200, "", failed}}}
	oneCodexAccount(t, o)
	fb := &scripted{replies: []reply{{200, "text/event-stream", searchBackup}}}
	responsesOn(t, "fb", fb)
	if err := provider.Save(provider.Provider{ID: "codex", Fallback: []string{"fb/m"}}); err != nil {
		t.Fatal(err)
	}
	code, body := codexPost(t, oneAccountTurn)
	if code != 200 || o.asked() != 1+lastRetries || fb.n != 1 || strings.Contains(body, "response.failed") || !strings.Contains(body, "from backup") {
		t.Fatalf("%d, upstream %d, fallback %d: %s", code, o.asked(), fb.n, body)
	}
	checkResponsesSpliced(t, body)
}
