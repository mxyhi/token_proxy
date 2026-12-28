package redact

import (
	"slices"
	"strings"
	"sync"
)

// A document's or a collaboration page's link is an address the agent and
// the user open and hand on, not a key: the id in its path is the page's,
// the one in its query says which view or which message is shared. Masked,
// the link opens nothing. The local model takes the id in one for a secret
// — a Feishu docx id is 27 letters and digits, the shape a key has — and
// once masked the value is known and goes as a placeholder everywhere it
// comes again (knownSpans), the link included: the agent wrote the
// placeholder where the link belonged, and the comment it delivered had a
// link that opened nothing (AIDEV-163, 2026-11-16). The page's id is in
// every place the link is, and the model then wrote one of it wrong, which
// Restore could not put back. A message's share link went the same way:
// applink.feishu.cn/client/message/link/open?token=… is a link to open,
// and its token a share id, no credential.
//
// What a link holds in a place a credential goes is masked as before: a
// user:password@ of it, a query's value whose name says it is one
// (access_token=, tenant_access_token=, app_secret=), and the path of a
// host's API or webhook (open.feishu.cn/open-apis/bot/v2/hook/…, whose
// path is the bot's key). Only a value found as a secret by no format of
// its own (the model's, a ?token= rule's, a value known from one) goes as
// written there: a key in a vendor's format (sk-…, ghp_…, a JWT) in such
// a link is a key, and personal data in one (?email=…) is personal data.
// (blindcat-10835, #6872; eiyuuzaki2333 on X.)

// docHosts are the hosts whose links are documents and collaboration
// pages: a link to one is opened, not presented as a credential. A host
// matches itself or a subdomain of it, so pcnfy7i3x66l.feishu.cn is a
// Feishu host.
var docHosts = []string{
	// Feishu and Lark: docx, wiki, sheets, base, drive, minutes
	"feishu.cn", "larksuite.com", "larkoffice.com",
	// Google Docs, Sheets, Slides and Drive
	"docs.google.com", "drive.google.com", "sheets.google.com", "slides.google.com", "docs.googleusercontent.com",
	// Notion, Yuque, Shimo, Tencent Docs, WPS
	"notion.so", "notion.site", "yuque.com", "shimo.im", "docs.qq.com", "kdocs.cn", "wps.cn",
}

// docURLExempt says s[a:b], which a finder took for a secret, is a part of
// a document's or a collaboration page's link that goes as written: the
// page's path, its fragment, or a query's value whose name is no
// credential's. It is asked of every finder's span but the user's own
// (noDocLinks), so a value known from elsewhere in a request is no
// placeholder in a link of it either.
func docURLExempt(s string, a, b int) bool {
	start, end, ok := urlAround(s, a, b)
	if !ok {
		return false
	}
	u := s[start:end]
	scheme := strings.Index(u, "://")
	if scheme < 0 {
		return false
	}
	hostAt := scheme + 3
	tail := strings.IndexAny(u[hostAt:], "/?#")
	if tail < 0 {
		return false // the host alone
	}
	host := u[hostAt : hostAt+tail]
	if at := strings.LastIndexByte(host, '@'); at >= 0 {
		host = host[at+1:]
	}
	if h, _, port := strings.Cut(host, ":"); port {
		host = h
	}
	if !docHost(host) {
		return false
	}
	api := apiHost(host)
	// where the path starts: at the first / after the host, or at the ? or #
	// of a link with no path
	path := start + hostAt + tail
	if s[path] != '/' {
		path++
	}
	if a < path {
		return false // the host's or the userinfo's: a credential may be there
	}
	if api && !larkDocAPI(host, u[path-start:]) {
		return false
	}
	q, f := strings.IndexByte(u, '?'), strings.IndexByte(u, '#')
	query, frag, regionEnd := -1, -1, end
	if q >= 0 {
		query = start + q
	}
	if f >= 0 {
		frag = start + f
	}
	if query >= 0 {
		regionEnd = min(regionEnd, query)
	}
	if frag >= 0 {
		regionEnd = min(regionEnd, frag)
	}
	if a < regionEnd {
		// the path, but an API's or a webhook's
		return b <= regionEnd && (api || !apiPath(s[path:regionEnd]))
	}
	if frag >= 0 && a >= frag {
		// the page's view, not a value: a heading's id, a block's; but a
		// key=value in it is judged as a query's (#access_token=…)
		if eq := strings.LastIndexByte(s[frag:a], '='); eq >= 0 {
			k := frag + 1
			if amp := strings.LastIndexByte(s[k:a], '&'); amp >= 0 {
				k += amp + 1
			}
			return k < frag+eq && !credentialQuery(s[k:frag+eq]) && b <= end
		}
		return b <= end
	}
	if query < 0 {
		return false
	}
	// a query's parameter: the value after its =, whose name is no
	// credential's, and which the span stays inside. A collaboration
	// host's ?token= is no credential: it is the share id the link opens
	// by (applink.feishu.cn/client/message/link/open?token=…), as a Feishu
	// message's share link is; masked, the link opens nothing.
	k := a
	for k > query+1 && s[k-1] != '&' {
		k--
	}
	for first := true; ; first = false {
		paramEnd := end
		if amp := strings.IndexByte(s[k:end], '&'); amp >= 0 {
			paramEnd = k + amp
		}
		eq := strings.IndexByte(s[k:paramEnd], '=')
		if eq < 0 {
			return false
		}
		value := k + eq + 1
		if first && a < value {
			return false
		}
		if name := s[k : value-1]; credentialQuery(name) && !(api && larkDocName(name) && larkDocID(s[value:paramEnd])) {
			return false
		}
		if api && strings.EqualFold(s[k:value-1], "token") && !larkDocID(s[value:paramEnd]) {
			return false
		}
		if b <= paramEnd {
			return true
		}
		if paramEnd == end {
			return false // past the link's end
		}
		// the span goes on over the next parameter, as the rule for a
		// ?token= takes &obj_type=wiki with it: each is asked
		k = paramEnd + 1
		if b <= k {
			return true
		}
	}
}

// credentialQuery says a link's query name holds a credential even on a
// document's or a collaboration page's host: whatever SecretName says is
// a secret's name (access_token, tenant_access_token, app_secret, api_key,
// password), but a bare token. On such a host a bare token is the link's:
// a message's share id (applink.feishu.cn/client/message/link/open?token=…),
// a view's.
func credentialQuery(name string) bool {
	return !strings.EqualFold(name, "token") && SecretName(name)
}

// apiHost says h, a document host's name, serves its API or its webhooks,
// not its pages: open.feishu.cn, open.larksuite.com, api.….
func apiHost(h string) bool {
	h = strings.ToLower(h)
	return strings.HasPrefix(h, "open.") || strings.HasPrefix(h, "api.") || strings.Contains(h, ".api.")
}

// apiPath says a document host's path is its API's or a webhook's, which
// may hold a key: /open-apis/bot/v2/hook/…, /api/v2/….
func apiPath(p string) bool {
	for _, seg := range strings.Split(strings.ToLower(p), "/") {
		switch seg {
		case "open-apis", "api", "apis", "hook", "hooks", "webhook", "webhooks", "callback", "oauth", "oauth2", "token", "auth":
			return true
		}
	}
	return false
}

// docHost says h, a link's host, is one of docHosts' or a subdomain of one.
func docHost(h string) bool {
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	return slices.ContainsFunc(docHosts, func(d string) bool {
		return h == d || strings.HasSuffix(h, "."+d)
	})
}

// urlAround is the link s[a:b] is in: where it starts and ends, trimmed of
// what a sentence or Markdown puts around it. ok is false where s[a:b] is
// no part of a link's, and start is -1 with it where what s[a:b] is in goes
// on for longer than a document's link does (urlReach): that is none of one,
// and a page with thousands of finds in one such run would be walked from
// end to end for each.
func urlAround(s string, a, b int) (start, end int, ok bool) {
	start, end = a, b
	for start > 0 && !urlStop(s[start-1]) {
		if start--; a-start > urlReach {
			return -1, 0, false
		}
	}
	for end < len(s) && !urlStop(s[end]) {
		if end++; end-b > urlReach {
			return -1, 0, false
		}
	}
	for end > b && urlTrail(s[end-1]) {
		end--
	}
	if start >= end || !strings.Contains(s[start:end], "://") {
		return 0, 0, false
	}
	return start, end, true
}

// urlReach is how far a link goes on either side of a find in it: the
// longest of the docHosts' own, a signed one of a file, has some 3 KB.
const urlReach = 4 << 10

// urlStop says c ends a link: a space, a quote, a bracket, or a character
// of a script that is no part of a link's (a Chinese full stop after one).
func urlStop(c byte) bool {
	return c >= 0x80 || strings.IndexByte(" \t\r\n\"'`<>()[]{}|\\^", c) >= 0
}

// urlTrail says c ends a link's text where no part of a link does: a
// sentence's stop or a comma, a colon, a question's mark.
func urlTrail(c byte) bool {
	return c < 0x80 && strings.IndexByte(".,;:!?", c) >= 0
}

// noDocLinks is found without the secrets of no format of their own that
// sit in a document's or a collaboration page's link, or that are a Feishu
// document's id: in a field named for one (larkDocField), or anywhere in a
// text that has the document's own link too. What the user's own
// rules and words, a plugin's and a vendor format's find stays. It is
// asked after every other finder, so a value known from elsewhere in a
// request is no placeholder in a link of it either.
func noDocLinks(s string, found []span) []span {
	linked := sync.OnceValue(func() map[string]bool { return larkLinkedDocs(s) })
	return slices.DeleteFunc(found, func(f span) bool {
		if f.by == ByWord || f.yours() || f.plugin() || f.kind != "SECRET" {
			return false
		}
		if docURLExempt(s, f.start, f.end) || larkDocField(s, f.start, f.end) {
			return true
		}
		id := s[f.start:f.end]
		return larkDocID(id) && linked()[id]
	})
}
