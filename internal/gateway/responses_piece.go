package gateway

// replyPiece is one piece of a Responses reply as it streams: a delta of
// its text, its reasoning or a call's arguments, which is nearly every
// event of a reply.
type replyPiece struct {
	typ, delta, itemID string
	index              int
	placed             bool // the event says its output_index
}

// at is the event's output_index, nil for one that doesn't say it.
func (p *replyPiece) at() *int {
	if !p.placed {
		return nil
	}
	return &p.index
}

// pieceOf reads data, an event's data, as the piece it is where it lies: the
// piece's strings share data's bytes. False is every other event, and a
// piece with a member the head doesn't know or written in a way the head
// doesn't read, which decodeEvent decodes whole as it did each: a copy of
// the event and a struct with room for a whole response, for a word.
func pieceOf(data string) (p replyPiece, ok bool) {
	var h eventHead
	if !h.read(eventBytes(data)) || h.more || !h.delta.there() {
		return replyPiece{}, false
	}
	switch p.typ = h.typed(); p.typ {
	case "response.output_text.delta", "response.function_call_arguments.delta",
		"response.reasoning_summary_text.delta", "response.reasoning_text.delta",
		"response.reasoning.delta", "response.reasoning_summary.delta":
	default:
		return replyPiece{}, false
	}
	if p.delta, ok = factStringView(h.raw(h.delta)); !ok {
		return replyPiece{}, false
	}
	if h.id.there() {
		if p.itemID, ok = factStringView(h.raw(h.id)); !ok {
			return replyPiece{}, false
		}
	}
	if h.out.there() {
		if p.index, ok = h.number(h.out); !ok {
			return replyPiece{}, false
		}
		p.placed = true
	}
	return p, true
}
