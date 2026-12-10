package gateway

import "encoding/json"

// optionalItemPrefixWrong finds complete messages and function calls whose
// optional IDs OpenAI refuses by kind. Their contents and call_id suffice
// for replay; a stored reference does not, so it is never a candidate here.
func optionalItemPrefixWrong(it []byte) bool {
	rawType := memberOrNil(it, "type")
	typ, ok := stringBytes(rawType)
	if rawType != nil && !ok {
		return false
	}
	id, _ := stringBytes(memberOrNil(it, "id"))
	if len(id) == 0 {
		return false
	}
	switch string(typ) {
	case "", "message":
		if hasPrefix(id, "msg_") {
			return false
		}
		content := trimJSON(memberOrNil(it, "content"))
		return len(content) > 0 && (content[0] == '[' || content[0] == '"')
	case "function_call":
		if hasPrefix(id, "fc_") {
			return false
		}
		call, _ := stringBytes(memberOrNil(it, "call_id"))
		name, _ := stringBytes(memberOrNil(it, "name"))
		args := memberOrNil(it, "arguments")
		return len(call) > 0 && len(name) > 0 && len(args) > 0 && args[0] == '"'
	}
	return false
}

// referencedItemIDs keeps local reference targets addressable when an
// optional ID would otherwise be omitted. Type is optional on a reference.
func referencedItemIDs(items []json.RawMessage) map[string]bool {
	var refs map[string]bool
	for _, it := range items {
		typ, _ := stringBytes(memberOrNil(it, "type"))
		if string(typ) != "item_reference" &&
			(memberOrNil(it, "type") != nil || memberOrNil(it, "role") != nil || memberOrNil(it, "content") != nil) {
			continue
		}
		if id, ok := stringBytes(memberOrNil(it, "id")); ok && len(id) > 0 {
			if refs == nil {
				refs = make(map[string]bool)
			}
			refs[string(id)] = true
		}
	}
	return refs
}
