package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestManualDistributionChecksItsStableRelease(t *testing.T) {
	old := ManualOnly
	ManualOnly = true
	t.Cleanup(func() { ManualOnly = old })
	oldURL := manualLatestURL
	t.Cleanup(func() { manualLatestURL = oldURL })
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/latest" {
			t.Errorf("path = %q, want /latest", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","body":"release notes","html_url":"https://github.com/mxyhi/token_proxy/releases/tag/v0.2.0","draft":false,"prerelease":false}`))
	}))
	defer srv.Close()
	manualLatestURL = srv.URL + "/latest"
	t.Setenv("MAGPIE_UPDATE_FEED", srv.URL)
	for _, latest := range []func(context.Context) (*Release, error){
		Latest, LatestStable,
		func(ctx context.Context) (*Release, error) { return LatestEvery(ctx, "zh") },
	} {
		if rel, err := latest(context.Background()); err != nil || rel == nil || rel.Version != "0.2.0" || rel.URL != ManualReleases+"/tag/v0.2.0" || len(rel.Assets) != 0 {
			t.Fatalf("manual distribution should check its own stable release: %v, %v", rel, err)
		}
	}
	if Released("0.2.0-prelease.1") || requests.Load() != 3 {
		t.Fatalf("manual distribution should query its own release: released=%v requests=%d", Released("0.2.0-prelease.1"), requests.Load())
	}
}
