package provider

import (
	"net/http"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/catalog"
)

// A relay's one OpenAI URL (https://relay.example/v1) is where both of
// OpenAI's APIs are asked: Chat Completions, and Responses beside it. The
// user pastes it as the Chat URL, and a GPT the relay's own list names on
// Responses was asked on Chat alone, where OpenAI turns a reasoning model
// with tools away, so every turn of an agent was a 400 (JJ-Lin, #2822).

// AskResponsesAtChatBase gives p, its caller's own copy, a Responses API at
// its Chat URL to ask model on: where the user gave that URL alone, it is
// the /v1 OpenAI's APIs are asked under, and the relay's list names model
// on Responses. Else p stays as it is.
//
// Only one of OpenAI's own models, by its name. New API lists
// "openai-response" for its DeepSeek and xAI channels too, whose models
// answer on Chat with their tools, and moving those has no refusal to cure.
func (p *Provider) AskResponsesAtChatBase(model string) {
	base := p.responsesAtChat()
	if base == "" || !openAIModel(p.OwnModelID(model)) {
		return
	}
	if !slices.ContainsFunc(p.liveByID(model), func(m catalog.Model) bool {
		return slices.Contains(m.Types, string(Responses)) || slices.Contains(m.APIs, string(Responses))
	}) {
		return
	}
	p.Responses, p.declaredResponses = base, true
}

// responsesAtChat is where p's Responses API would be asked if its relay
// had one at its Chat URL; "" where the user gave p a Responses URL, or
// made the key for one API (a key's Protocol), or the Chat URL isn't a
// plain /v1. A sign-in's, a plugin's and another magpie's APIs are known.
func (p *Provider) responsesAtChat() string {
	if p.Account != nil || p.Responses != "" || p.Chat == "" || p.KeyProtocol != "" || p.IsRemoteMagpie() || p.IsPlugin() || strings.ContainsAny(p.Chat, "?#") {
		return ""
	}
	base := p.Base(Chat)
	if !strings.HasSuffix(strings.ToLower(base), "/v1") || !hasHost(trimBase(base[:len(base)-len("/v1")])) {
		return ""
	}
	return base
}

// typesUnread is whether p's list was saved before magpie kept what
// AskResponsesAtChatBase reads of it, and lists one of OpenAI's own
// models: it is fetched again once, so the model works after an update
// without the user pressing Refresh.
func (p *Provider) typesUnread() bool {
	if p.responsesAtChat() == "" || catalog.LiveTyped(p.ID) {
		return false
	}
	ms, _, ok := p.live()
	return ok && slices.ContainsFunc(ms, func(m catalog.Model) bool { return openAIModel(m.ID) })
}

// OnDeclaredResponses is whether model is asked on Responses first at p,
// from AskResponsesAtChatBase: its relay's list names it there and not on
// Chat (New API's Codex channel, which turns Chat away).
func (p *Provider) OnDeclaredResponses(model string) bool {
	return p.declaredResponses && slices.ContainsFunc(p.liveByID(model), func(m catalog.Model) bool {
		return slices.Contains(m.Types, string(Responses)) && !slices.Contains(m.Types, string(Chat))
	})
}

// NotAsDeclared is a refusal that says the relay doesn't serve on proto
// what its list says it does: its Responses API isn't there (a 404 or 405),
// or the channel this request was given to has no such route
// (catalog.NoRoute). Another of the relay's channels may, so it is no word
// on the model for good. Only at a p from AskResponsesAtChatBase: a URL
// the user gave is asked as it is.
func (p *Provider) NotAsDeclared(proto Protocol, status int, body []byte) bool {
	switch {
	case !p.declaredResponses || proto != Chat && proto != Responses:
		return false
	case proto == Responses && (status == http.StatusNotFound || status == http.StatusMethodNotAllowed):
		return true
	}
	return catalog.NoRoute(status, body)
}
