package iuv

import (
	"encoding/json"
	"strings"
)

func parseChatJSON(data map[string]any) observation {
	o := observation{Data: data}
	if str(data["object"]) != "chat.completion" {
		o.Error = "invalid chat completion object"
		return o
	}
	choices, ok := data["choices"].([]any)
	if !ok || len(choices) == 0 {
		o.Error = "missing completion choices"
		return o
	}
	o.Choices = len(choices)
	for i, c := range choices {
		choice, ok := c.(map[string]any)
		if !ok {
			o.Error = "invalid completion choice"
			return o
		}
		message, ok := choice["message"].(map[string]any)
		if !ok || str(message["role"]) != "assistant" || str(choice["finish_reason"]) == "" {
			o.Error = "incomplete completion choice"
			return o
		}
		text, calls, ok := parseChatMessage(message)
		if !ok {
			o.Error = "invalid completion message"
			return o
		}
		if i == 0 {
			o.Text = text
			o.Refused = str(message["refusal"]) != ""
			o.ToolCalls = calls
			o.FinishReason = str(choice["finish_reason"])
		}
		readChatLogprobs(&o, choice["logprobs"])
	}
	readUsage(&o, data["usage"], "completion_tokens")
	o.Valid = true
	return o
}

// readChatLogprobs records evidence from valid entries only. A provider can
// legitimately return fewer top candidates than requested.
func readChatLogprobs(o *observation, value any) {
	if o.HasTopLogprobs {
		return
	}
	logprobs, _ := value.(map[string]any)
	for _, item := range array(logprobs["content"]) {
		entry, _ := item.(map[string]any)
		if !validTokenLogprob(entry) {
			continue
		}
		o.HasLogprobs = true
		for _, item := range array(entry["top_logprobs"]) {
			candidate, _ := item.(map[string]any)
			if validTokenLogprob(candidate) {
				o.HasTopLogprobs = true
				return
			}
		}
	}
}

func validTokenLogprob(entry map[string]any) bool {
	// JSON decoding rejects non-finite numbers. Zero is a valid log probability.
	logprob, ok := entry["logprob"].(float64)
	return ok && logprob <= 0 && str(entry["token"]) != ""
}

func parseChatMessage(m map[string]any) (string, []toolCall, bool) {
	text, textOK := m["content"].(string)
	var calls []toolCall
	if value, exists := m["tool_calls"]; exists && value != nil {
		entries, ok := value.([]any)
		if !ok {
			return "", nil, false
		}
		for _, v := range entries {
			call, ok := v.(map[string]any)
			if !ok || str(call["type"]) != "function" {
				return "", nil, false
			}
			f, ok := call["function"].(map[string]any)
			if !ok {
				return "", nil, false
			}
			name, args := str(f["name"]), str(f["arguments"])
			if name == "" || !json.Valid([]byte(args)) {
				return "", nil, false
			}
			calls = append(calls, toolCall{Name: name, Arguments: json.RawMessage(args)})
		}
	}
	// Refusal-only and reasoning-only completions are legal, but give no text evidence.
	refusal, _ := m["refusal"].(string)
	reasoning, _ := m["reasoning_content"].(string)
	return text, calls, textOK || len(calls) > 0 || refusal != "" || reasoning != ""
}

func parseChatSSE(events []sseEvent) (o observation) {
	o.Stream = true
	var text strings.Builder
	// Preserve partial text on invalid or truncated streams as well as successful ones.
	defer func() { o.Text = text.String() }()
	finished := map[int]bool{}
	seen := map[int]bool{}
	roles := map[int]bool{}
	tools := map[int]*toolCall{}
	terminal := false
	for _, e := range events {
		o.EventCount++
		if terminal {
			o.Valid = false
			o.StreamComplete = false
			o.Error = "data after stream termination"
			return o
		}
		if e.data == "[DONE]" {
			terminal = true
			continue
		}
		m, ok := eventJSON(e)
		if !ok || str(m["object"]) != "chat.completion.chunk" {
			o.Error = "invalid chat stream event"
			return o
		}
		choices, ok := m["choices"].([]any)
		if !ok {
			o.Error = "missing stream choices"
			return o
		}
		readUsage(&o, m["usage"], "completion_tokens")
		for _, v := range choices {
			c, ok := v.(map[string]any)
			if !ok {
				o.Error = "invalid stream choice"
				return o
			}
			idx, ok := integer(c["index"])
			if !ok || idx < 0 {
				o.Error = "invalid stream choice index"
				return o
			}
			if finished[idx] {
				o.Error = "choice data after finish reason"
				return o
			}
			seen[idx] = true
			d, ok := c["delta"].(map[string]any)
			if !ok {
				o.Error = "missing stream delta"
				return o
			}
			if role, exists := d["role"]; exists {
				if str(role) != "assistant" {
					o.Error = "invalid stream role"
					return o
				}
				roles[idx] = true
			}
			if content, exists := d["content"]; exists && content != nil {
				s, ok := content.(string)
				if !ok {
					o.Error = "invalid stream content"
					return o
				}
				if idx == 0 {
					text.WriteString(s)
				}
			}
			if idx == 0 {
				if raw, exists := d["tool_calls"]; exists {
					calls, ok := raw.([]any)
					if !ok {
						o.Error = "invalid stream tool calls"
						return o
					}
					for _, v := range calls {
						call, ok := v.(map[string]any)
						if !ok {
							o.Error = "invalid stream tool call"
							return o
						}
						ti, ok := integer(call["index"])
						if !ok || ti < 0 {
							o.Error = "invalid stream tool index"
							return o
						}
						if tools[ti] == nil {
							tools[ti] = &toolCall{}
						}
						f, ok := call["function"].(map[string]any)
						if !ok {
							o.Error = "invalid stream function"
							return o
						}
						tools[ti].Name += str(f["name"])
						tools[ti].Arguments = append(tools[ti].Arguments, []byte(str(f["arguments"]))...)
					}
				}
				readChatLogprobs(&o, c["logprobs"])
			}
			if reason := str(c["finish_reason"]); reason != "" {
				finished[idx] = true
				if idx == 0 {
					o.FinishReason = reason
				}
			}
		}
	}
	if !terminal || len(seen) == 0 {
		o.Error = "chat stream missing terminal event"
		return o
	}
	for idx := range seen {
		if !finished[idx] || !roles[idx] {
			o.Error = "incomplete chat stream choice"
			return o
		}
	}
	for i := range len(tools) {
		call := tools[i]
		if call == nil || call.Name == "" || !json.Valid(call.Arguments) {
			o.Error = "incomplete stream tool call"
			return o
		}
		o.ToolCalls = append(o.ToolCalls, *call)
	}
	o.Choices = len(seen)
	o.StreamComplete = true
	o.Valid = true
	return o
}
