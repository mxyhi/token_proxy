package update

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// TokenProxy selects the fork's release identity once, before any update starts.
// Installation still uses Magpie's download, staging and restart state machine.
var TokenProxy bool

const tokenProxyRepo = "mxyhi/token_proxy"

type tokenProxyRelease struct {
	Tag        string `json:"tag_name"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name   string `json:"name"`
		URL    string `json:"url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

func tokenProxyGet(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPI+"/repos/"+tokenProxyRepo+"/"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Token Proxy GitHub Releases: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Token Proxy GitHub Releases: %s", res.Status)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out); err != nil {
		return fmt.Errorf("Token Proxy GitHub Releases: %w", err)
	}
	return nil
}

func tokenProxyLatest(ctx context.Context, lang string) (*Release, error) {
	var gh tokenProxyRelease
	if err := tokenProxyGet(ctx, "releases/latest", &gh); err != nil {
		return nil, err
	}
	if gh.Draft || gh.Prerelease || !stableTag.MatchString(gh.Tag) {
		return nil, fmt.Errorf("Token Proxy GitHub Releases: invalid stable release %q", gh.Tag)
	}
	rel := &Release{
		Version: strings.TrimPrefix(gh.Tag, "v"), Notes: InLang(gh.Body, lang),
		URL: ManualReleases + "/tag/" + gh.Tag, Assets: map[string]Asset{},
	}
	for _, a := range gh.Assets {
		if !strings.HasPrefix(a.Name, "token-proxy-") || strings.ContainsAny(a.Name, `/\`) {
			continue
		}
		digest, ok := strings.CutPrefix(a.Digest, "sha256:")
		sum, err := hex.DecodeString(digest)
		if !ok || err != nil || len(sum) != 32 {
			return nil, fmt.Errorf("Token Proxy: %s has no valid GitHub SHA-256 digest", a.Name)
		}
		if _, exists := rel.Assets[a.Name]; exists {
			return nil, fmt.Errorf("Token Proxy: duplicate release asset %s", a.Name)
		}
		// A digest from the API is only a candidate: download requires its
		// Sigstore proof from this repository's release workflow as well.
		u := githubWeb + "/" + tokenProxyRepo + "/releases/download/" + gh.Tag + "/" + a.Name
		api := ""
		if strings.HasPrefix(a.URL, githubAPI+"/repos/"+tokenProxyRepo+"/releases/assets/") {
			api = a.URL
		}
		rel.Assets[a.Name] = Asset{URL: u, GitHub: u, API: api, Size: a.Size, SHA256: strings.ToLower(digest), tokenProxy: true}
	}
	return rel, nil
}

func tokenProxyNotes(ctx context.Context, lang string) ([]Note, error) {
	var releases []tokenProxyRelease
	// shortcut: only the latest 100 releases; paginate when older history
	// is needed by the notes UI.
	if err := tokenProxyGet(ctx, "releases?per_page=100", &releases); err != nil {
		return nil, err
	}
	var notes []Note
	for _, rel := range releases {
		if rel.Draft || rel.Prerelease || !stableTag.MatchString(rel.Tag) {
			continue
		}
		notes = append(notes, Note{Version: strings.TrimPrefix(rel.Tag, "v"), Notes: InLang(rel.Body, lang), URL: ManualReleases + "/tag/" + rel.Tag})
	}
	return notes, nil
}
