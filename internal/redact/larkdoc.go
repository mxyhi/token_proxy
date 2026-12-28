package redact

import (
	"strings"
	"sync"
)

// Feishu's and Lark's API calls the id of a document, a folder or a wiki's
// node a token: GET /open-apis/wiki/v2/spaces/get_node?token=<id> answers
// {"node_token": …, "obj_token": …}. The id is the one in the page's link,
// which goes as written, and opens nothing without a sign-in. Masked where
// the API has it, it was known from then on and the page's link was asked
// for by a placeholder; with the format kept, by an id that looked right and
// was another document's (DeepStock, #11458).
//
// Only the API's document paths are meant, and only a value of an id's shape
// where a query or a field says token: a bot's webhook, an app's secret and
// every access token are masked as before.

// larkDocAPI says path, on a document host's API, is one of Feishu's or
// Lark's about documents.
func larkDocAPI(host, path string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host != "open.feishu.cn" && host != "open.larksuite.com" && host != "open.larkoffice.com" {
		return false
	}
	rest, ok := strings.CutPrefix(path, "/open-apis/")
	if !ok {
		return false
	}
	area, _, ok := strings.Cut(rest, "/")
	if !ok {
		return false
	}
	switch area {
	case "wiki", "docx", "doc", "docs", "drive", "sheets", "bitable", "board", "minutes", "slides":
		return true
	}
	return false
}

// larkDocID says v has the shape of a document's id: 27 letters and digits,
// of both cases, or one of the older ones, which begin with what they name
// and where (doccn…, wikcn…, shtus…).
func larkDocID(v string) bool {
	if len(v) < 20 || len(v) > 32 {
		return false
	}
	upper, lower := false, false
	for i := 0; i < len(v); i++ {
		switch c := v[i]; {
		case c >= 'A' && c <= 'Z':
			upper = true
		case c >= 'a' && c <= 'z':
			lower = true
		case c < '0' || c > '9':
			return false
		}
	}
	if !upper || !lower {
		return false
	}
	if len(v) == 27 {
		return true
	}
	switch v[:3] {
	case "doc", "dox", "wik", "sht", "bas", "box", "fld", "nod", "bmn", "obc":
		return v[3:5] == "cn" || v[3:5] == "us"
	}
	return false
}

// larkDocName says name, a field's or a query's, is what the API calls a
// document's id: node_token, objToken, --folder-token.
func larkDocName(name string) bool {
	_, ok := larkDocNames()[larkFold(name)]
	return ok
}

// larkDocNames are those names, with no _ or - and in lower case. One that
// is true is another service's word too (k3s's node token, a Slack app's):
// it counts only in a text that is Feishu's by something else in it.
var larkDocNames = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"objtoken": false, "docxtoken": false, "doctoken": false, "wikitoken": false, "foldertoken": false,
		"spreadsheettoken": false, "sheettoken": false, "bitabletoken": false, "minutetoken": false, "whiteboardtoken": false,
		"parentnodetoken": false, "originnodetoken": false,
		"nodetoken": true, "filetoken": true, "parenttoken": true, "apptoken": true, "token": true, "documentid": true,
	}
})

func larkFold(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(name))
}

// larkSigns are what makes a text Feishu's or Lark's: a host of theirs, or
// what stands beside a node_token or an app_token in their API's answers.
var larkSigns = []string{"feishu", "larksuite", "larkoffice", "lark-cli", "obj_token", "obj_type", "table_id"}

// larkDocField says s[a:b] is a document's id in a field the API names for
// one: {"obj_token": "<id>"}, node_token=<id>, --folder-token <id>.
func larkDocField(s string, a, b int) bool {
	if !larkDocID(s[a:b]) {
		return false
	}
	i := a
	for i > 0 && strings.IndexByte("\"'\\ \t:=", s[i-1]) >= 0 {
		i--
	}
	end := i
	for i > 0 && (strings.IndexByte(alnum, s[i-1]) >= 0 || s[i-1] == '_' || s[i-1] == '-') {
		i--
	}
	if end == a || i == end {
		return false
	}
	if start, _, in := urlAround(s, a, b); in || start < 0 {
		return false // a link's query: docURLExempt knows whose it is
	}
	asks, ok := larkDocNames()[larkFold(s[i:end])]
	if !ok || !asks {
		return ok
	}
	// near it, not anywhere in a long text: another service's token may be
	// in the same one
	near := s[max(0, i-larkNear):min(len(s), b+larkNear)]
	for _, sign := range larkSigns {
		if strings.Contains(near, sign) {
			return true
		}
	}
	return false
}

// larkNear is how far from a field larkDocField looks for Feishu's sign.
const larkNear = 400

// larkLinkedDocs are the ids of the documents whose pages' links are in s:
// what follows a / there. An id beside its own link hides nothing.
func larkLinkedDocs(s string) map[string]bool {
	ids := map[string]bool{}
	for _, d := range []string{"feishu.cn/", "larksuite.com/", "larkoffice.com/"} {
		for at := 0; ; {
			i := strings.Index(s[at:], d)
			if i < 0 {
				break
			}
			at += i + len(d)
			end := at
			for end < len(s) && !urlStop(s[end]) && s[end] != '?' && s[end] != '#' {
				end++
			}
			// docURLExempt has one answer for all of a link's path: asked of
			// each part, a long one was walked again for every id in it
			asked, exempt := false, false
			for k := at; k < end; {
				n := strings.IndexByte(s[k:end], '/')
				if n < 0 {
					n = end - k
				}
				if id := strings.TrimRight(s[k:k+n], ".,;:!"); larkDocID(id) {
					if !asked {
						asked, exempt = true, docURLExempt(s, k, k+len(id))
					}
					if !exempt {
						break
					}
					ids[id] = true
				}
				k += n + 1
			}
			at = end
		}
	}
	return ids
}
