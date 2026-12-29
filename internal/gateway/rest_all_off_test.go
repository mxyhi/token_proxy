package gateway

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// All rests off keeps failures from changing later requests' candidates,
// including failures excluded by the older unknown-failure-only switch.
func TestRestAllOffFailures(t *testing.T) {
	fresh(t)
	forgetSinks(t) // a 429 in an earlier test can outlive its rest
	s := New()
	c := candidate{p: provider.Provider{ID: "relay", Key: "k", RestCap: provider.RestCapAllOff}, model: "m", rest: "relay"}
	for _, tc := range []struct {
		status int
		body   string
	}{
		{400, `{"error":{"message":"upstream request failed for model m","type":"invalid_request_error"}}`},
		{404, `{"error":{"message":"The model m does not exist","code":"model_not_found"}}`},
		{401, `{"error":{"message":"invalid api key"}}`},
		{403, `{"error":{"message":"forbidden"}}`},
		{429, `{"error":{"message":"Too many requests","type":"rate_limit_error"}}`},
		{429, `{"error":{"message":"quota exhausted","type":"insufficient_quota"}}`},
		{402, `{"error":{"message":"Insufficient balance"}}`},
		{503, `{"error":{"message":"upstream connect error"}}`},
	} {
		r := s.restAfter(&c, tc.status, http.Header{"Retry-After": {"3600"}}, []byte(tc.body))
		if r.By != "off" || r.Until.After(time.Now()) || resting(c) {
			t.Fatalf("status %d: by=%s, resting=%v", tc.status, r.By, resting(c))
		}
	}
	for i := 0; i <= slowRests; i++ {
		if _, ok := restSlow(&c, time.Now()); ok {
			t.Fatal("slow starts rested")
		}
	}
	routed.Lock()
	failures, slow := routed.failures[c.restKey()]+routed.failures[c.restID()], routed.slow[c.restID()].n
	routed.Unlock()
	if failures != 0 || slow != 0 {
		t.Fatalf("failure counts: %d, slow starts: %d", failures, slow)
	}
	sunk.Lock()
	_, keySank := sunk.m[c.restKey()]
	_, modelSank := sunk.m[c.restID()]
	sunk.Unlock()
	if keySank || modelSank {
		t.Fatal("rate limit changed the next request's order")
	}
}

// Changing the setting takes effect for existing whole-key, account and
// model rests, without a restart or a separate Try now action.
func TestRestAllOffExisting(t *testing.T) {
	fresh(t)
	p := provider.Provider{ID: "relay", Name: "Relay", Chat: "https://example.invalid/v1", Key: "k"}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	keys := []string{"relay", "relay/m", "relay#second", "relay#second/m", "relay@user@example.com", "relay@user@example.com/m"}
	until := time.Now().Add(time.Hour)
	for _, key := range append(keys, "neighbor/m") {
		t.Cleanup(func() { unsink(key) })
		restingUntil.Lock()
		restingUntil.m[key] = until
		restingUntil.note[key] = Rest{Why: failOther, By: "backoff", Until: until}
		restingUntil.Unlock()
		sink(key, time.Now())
	}
	p.RestCap = provider.RestCapAllOff
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	if rs := RestsUnder("relay@"); len(rs) != 0 {
		t.Fatalf("account page still shows %d rests", len(rs))
	}
	for _, key := range keys {
		if _, ok := RestOf(key); ok {
			t.Fatalf("saved all-off still rests %s", key)
		}
	}
	if restingAt("relay", until) {
		t.Fatal("an old rest still qualifies for background probing")
	}
	c := candidate{p: p, rest: "relay", model: "m"}
	if _, ok := sunkAt(&c); ok {
		t.Fatal("old rate limit still changes order")
	}
	if _, ok := RestOf("neighbor/m"); !ok {
		t.Fatal("another provider's rest was cleared")
	}
	// Returning to default doesn't resurrect the discarded rests.
	p.RestCap = 0
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if _, ok := RestOf(key); ok {
			t.Fatalf("old rest returned for %s", key)
		}
	}
}

func TestRestAllOffStillFailsOver(t *testing.T) {
	fresh(t)
	a := &scripted{replies: []reply{{400, "", modelscopeNoProvider400}}}
	b := &scripted{replies: []reply{{200, "", chatOK}}}
	scriptedOn(t, "a", provider.Chat, a)
	scriptedOn(t, "b", provider.Chat, b)
	if err := provider.SetRestCap("a", provider.RestCapAllOff); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"a/m", "b/m"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	s := New()
	for i := 1; i <= 2; i++ {
		code, body := postAs(t, s, "", `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`)
		if code != 200 || !strings.Contains(body, "hello") || a.n != i || b.n != i {
			t.Fatalf("request %d: status=%d, a=%d, b=%d", i, code, a.n, b.n)
		}
	}
}

func TestRestAllOffDiscardsMissingModel(t *testing.T) {
	fresh(t)
	scriptedOn(t, "a", provider.Chat, &scripted{replies: []reply{{200, "", chatOK}}})
	c := candidate{p: provider.Provider{ID: "a"}, rest: "a", model: "m"}
	now := time.Now()
	noteLacks(&c, now)
	if !lacksModel(&c, now) {
		t.Fatal("missing model was not remembered with default rests")
	}
	if err := provider.SetRestCap("a", provider.RestCapAllOff); err != nil {
		t.Fatal(err)
	}
	if lacksModel(&c, now) {
		t.Fatal("old missing-model refusal still changes routing with all rests off")
	}
	// A request started before the setting changed may still report a refusal.
	noteLacks(&c, now)
	if err := provider.SetRestCap("a", 0); err != nil {
		t.Fatal(err)
	}
	if lacksModel(&c, now) {
		t.Fatal("returning to default brought back a missing-model refusal")
	}
}

func TestRestAllOffSavedDuringCooldown(t *testing.T) {
	fresh(t)
	forgetSinks(t)
	a := &scripted{replies: []reply{{400, "", modelscopeNoProvider400}}}
	b := &scripted{replies: []reply{{200, "", chatOK}}}
	scriptedOn(t, "a", provider.Chat, a)
	scriptedOn(t, "b", provider.Chat, b)
	if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"a/m", "b/m"}, Routing: provider.Ordered, Sink: true}); err != nil {
		t.Fatal(err)
	}
	s := New()
	request := `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`
	if code, _ := postAs(t, s, "", request); code != 200 || a.n != 1 || b.n != 1 {
		t.Fatal("initial request did not fail over")
	}
	if _, ok := RestOf("a/m"); !ok {
		t.Fatal("fixture did not rest the model")
	}
	sink("a", time.Now())
	if err := provider.SetRestCap("a", provider.RestCapAllOff); err != nil {
		t.Fatal(err)
	}
	// No separate read of the rest: the next real request must discover
	// the new setting and try a first despite its old rest and sink.
	if code, _ := postAs(t, s, "", request); code != 200 || a.n != 2 || b.n != 2 {
		t.Fatalf("after save: a=%d b=%d", a.n, b.n)
	}
}

func TestRestAllOffStopsQueuedProbe(t *testing.T) {
	fresh(t)
	s := New()
	key, until := "relay", time.Now().Add(time.Hour)
	p := provider.Provider{ID: key, Chat: "https://example.invalid/v1", Key: "k", RestCap: provider.RestCapAllOff}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	restingUntil.Lock()
	restingUntil.m[key] = until
	restingUntil.note[key] = Rest{Why: failOther, By: "backoff", Until: until}
	restingUntil.Unlock()
	restProbes.Lock()
	restProbes.m[key] = restProbe{by: s, p: p, until: until, next: time.Now().Add(time.Minute)}
	restProbes.Unlock()
	t.Cleanup(func() {
		restProbes.Lock()
		delete(restProbes.m, key)
		restProbes.Unlock()
	})
	var asks sync.WaitGroup
	s.probeDue(context.Background(), &asks, time.Now())
	asks.Wait()
	if probeQueued(key) {
		t.Fatal("all-off left the background probe queued")
	}
}

func TestRestAllOffStillRetries(t *testing.T) {
	for _, status := range []int{502, 429} {
		fresh(t)
		a := &scripted{replies: []reply{
			{status, "", `{"error":{"message":"temporarily overloaded"}}`},
			{200, "", chatOK},
		}}
		scriptedOn(t, "a", provider.Chat, a)
		if err := provider.SetRestCap("a", provider.RestCapAllOff); err != nil {
			t.Fatal(err)
		}
		code, body := postAs(t, New(), "", `{"model":"a/m","messages":[{"role":"user","content":"hi"}]}`)
		if code != 200 || !strings.Contains(body, "hello") || a.n != 2 {
			t.Fatalf("status %d: reply=%d, tries=%d", status, code, a.n)
		}
	}
}

func TestRestAllOffKeepsRetryBounds(t *testing.T) {
	for _, timed := range []bool{false, true} {
		fresh(t)
		a := &scripted{replies: []reply{{429, "", `{"error":{"message":"Rate limit exceeded, please try again later"}}`}}}
		want := 1 + rateRetries + replanRounds
		if timed {
			a.limited = http.Header{"Retry-After": {"3600"}}
			want = 1
		}
		scriptedOn(t, "a", provider.Chat, a)
		if err := provider.SetRestCap("a", provider.RestCapAllOff); err != nil {
			t.Fatal(err)
		}
		code, _ := postAs(t, New(), "", `{"model":"a/m","messages":[{"role":"user","content":"hi"}]}`)
		if code != 429 || a.n != want {
			t.Fatalf("timed=%v: reply=%d, tries=%d, want=%d", timed, code, a.n, want)
		}
	}
}

func TestRestAllOffAccountPaths(t *testing.T) {
	codexSignedIn(t)
	p, err := provider.Find("codex")
	if err != nil {
		t.Fatal(err)
	}
	c := candidate{p: *p, model: codexDrawerFamily, rest: "codex"}
	restDrawer(&c, 429, "You have exhausted your capacity. Your quota will reset after 3h.")
	if _, ok := imageRestOf("codex", p.Account.User, time.Now()); !ok {
		t.Fatal("fixture did not rest the image model")
	}
	if err := provider.SetRestCap("codex", provider.RestCapAllOff); err != nil {
		t.Fatal(err)
	}
	if _, ok := imageRestOf("codex", p.Account.User, time.Now()); ok {
		t.Fatal("old image rest still holds")
	}
	// Use the pre-save provider: in-flight failures must read the new setting.
	restDrawer(&c, 429, "You have exhausted your capacity. Your quota will reset after 3h.")
	if _, ok := restOf(c.restID()); ok {
		t.Fatal("image refusal rested after all-off was saved")
	}
	for _, on := range []*provider.Provider{p, nil} {
		if key := codexHoldKey(provider.CodexBase, on); key != "" {
			t.Fatal("a relayed Codex turn still uses a refusal hold")
		}
	}
	r := New().restAfter(&c, 401, http.Header{}, []byte(`{"error":{"message":"invalid api key"}}`))
	if r.By != "off" {
		t.Fatal("in-flight account failure did not read all-off")
	}
}
