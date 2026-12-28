package agent

import (
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/yetone/magpie/internal/edit"
)

// The sample config.toml magpie shows for a Codex it doesn't wire itself
// (the gateway key's web page, the reference, the site's docs) says what
// magpie's own wiring writes: the key page's lacked the header Codex offers
// its image tool for, and a Codex set up from it said built-in image
// generation is unavailable (tryanewact on X).
func TestCodexSamplesSayWhatMagpieWrites(t *testing.T) {
	root := filepath.Join("..", "..")
	want := map[string]any{} // but the address and the key, the user's own
	for _, kv := range codexProviderTable("", "", magpieID) {
		switch v := kv.Value.(type) {
		case edit.Inline:
			m := map[string]any{}
			for _, h := range v {
				m[h.Path] = h.Value
			}
			want[kv.Path] = m
		default:
			if v != "" {
				want[kv.Path] = v
			}
		}
	}
	if want["wire_api"] == nil || want["http_headers"] == nil {
		t.Fatalf("magpie's own table: %v", want)
	}
	const head = "[model_providers.magpie]"
	for file, end := range map[string]string{
		"docs/reference.md":                     "```",
		"site/public/docs/codex-models.html":    "</pre>",
		"site/public/docs/zh/codex-models.html": "</pre>",
		"site/public/docs/ja/codex-models.html": "</pre>",
		"site/public/llms-full.txt":             "```",
		"internal/gateway/keypage.html":         `].join("\n")`,
	} {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		if file == "internal/gateway/keypage.html" {
			// the page puts it together line by line: 'line', "line",
			// "name = " + q(value)
			i := strings.Index(text, `"`+head+`"`)
			if i < 0 {
				t.Fatalf("%s: no %s", file, head)
			}
			text = text[i:]
			for name, v := range want {
				if h, ok := v.(map[string]any); ok {
					for k, v := range h {
						if line := "'" + name + ` = { "` + k + `" = "` + v.(string) + `" }'`; !strings.Contains(text[:strings.Index(text, end)], line) {
							t.Errorf("%s: its sample has no %s", file, line)
						}
					}
				} else if line := "'" + name + ` = "` + v.(string) + `"'`; !strings.Contains(text[:strings.Index(text, end)], line) {
					t.Errorf("%s: its sample has no %s", file, line)
				}
			}
			continue
		}
		found := false
		for {
			i := strings.Index(text, "\n"+head+"\n")
			if i < 0 {
				break
			}
			text = text[i+1:]
			sample, rest, ok := strings.Cut(text, end)
			if !ok {
				t.Fatalf("%s: a sample that doesn't end", file)
			}
			text, found = rest, true
			var got struct {
				P map[string]map[string]any `toml:"model_providers"`
			}
			if err := toml.Unmarshal([]byte(html.UnescapeString(sample)), &got); err != nil {
				t.Fatalf("%s: %v\n%s", file, err, sample)
			}
			for name, v := range want {
				if h, ok := v.(map[string]any); ok {
					have, _ := got.P[magpieID][name].(map[string]any)
					for k, v := range h {
						if have[k] != v {
							t.Errorf("%s: its sample has %s %v, magpie writes %s = %v", file, name, have, k, v)
						}
					}
				} else if got.P[magpieID][name] != v {
					t.Errorf("%s: its sample has %s = %v, magpie writes %v", file, name, got.P[magpieID][name], v)
				}
			}
		}
		if !found {
			t.Errorf("%s: no sample with %s", file, head)
		}
	}
}
