package iuv

import (
	"bytes"
	"encoding/json"
	"maps"
	"strings"
)

func parseMessagesJSON(data map[string]any) observation {
	o := observation{Data: data}
	if str(data["type"]) != "message" || str(data["role"]) != "assistant" || str(data["stop_reason"]) == "" {
		o.Error = "invalid messages response"
		return o
	}
	blocks, ok := data["content"].([]any)
	if !ok {
		o.Error = "missing message content"
		return o
	}
	for _, v := range blocks {
		block, ok := v.(map[string]any)
		if !ok {
			o.Error = "invalid message content block"
			return o
		}
		switch str(block["type"]) {
		case "text":
			text, ok := block["text"].(string)
			if !ok {
				o.Error = "invalid message text"
				return o
			}
			o.Text += text
		case "tool_use", "server_tool_use":
			name := str(block["name"])
			args, ok := block["input"].(map[string]any)
			if name == "" || !ok {
				o.Error = "invalid message tool call"
				return o
			}
			raw, _ := json.Marshal(args)
			o.ToolCalls = append(o.ToolCalls, toolCall{Name: name, Arguments: raw})
		case "thinking", "redacted_thinking", "web_search_tool_result", "web_fetch_tool_result", "code_execution_tool_result", "bash_code_execution_tool_result", "text_editor_code_execution_tool_result", "container_upload":
		default:
			o.Error = "unsupported message content block"
			return o
		}
	}
	o.FinishReason = str(data["stop_reason"])
	readUsage(&o, data["usage"], "output_tokens")
	o.Valid = true
	return o
}

func parseMessagesSSE(events []sseEvent) observation {
	o := observation{Stream: true}
	started, terminal, deltaSeen := false, false, false
	blocks := map[int]map[string]any{}
	open := map[int]bool{}
	partial := map[int]*bytes.Buffer{}
	textBuffers := map[int]*strings.Builder{}
	var final map[string]any
	var stopReason string
	for _, e := range events {
		o.EventCount++
		if terminal {
			o.Valid = false
			o.StreamComplete = false
			o.Error = "data after stream termination"
			return o
		}
		m, ok := eventJSON(e)
		if !ok {
			o.Error = "invalid messages stream event"
			return o
		}
		typ := str(m["type"])
		if e.name != "" && e.name != typ {
			o.Error = "SSE event type mismatch"
			return o
		}
		switch typ {
		case "ping":
			continue
		case "message_start":
			if started {
				o.Error = "duplicate message_start"
				return o
			}
			message, ok := m["message"].(map[string]any)
			if !ok || str(message["type"]) != "message" || str(message["role"]) != "assistant" {
				o.Error = "invalid message_start"
				return o
			}
			started = true
			final = message
		case "content_block_start":
			if !started || deltaSeen {
				o.Error = "unexpected content block start"
				return o
			}
			idx, ok := integer(m["index"])
			if !ok || blocks[idx] != nil {
				o.Error = "invalid content block index"
				return o
			}
			block, ok := m["content_block"].(map[string]any)
			if !ok {
				o.Error = "invalid content block"
				return o
			}
			blocks[idx] = block
			open[idx] = true
			partial[idx] = &bytes.Buffer{}
		case "content_block_delta":
			idx, ok := integer(m["index"])
			if !started || !ok || !open[idx] || deltaSeen {
				o.Error = "unexpected content block delta"
				return o
			}
			d, ok := m["delta"].(map[string]any)
			if !ok {
				o.Error = "invalid content block delta"
				return o
			}
			switch str(d["type"]) {
			case "text_delta":
				text, ok := d["text"].(string)
				if !ok || str(blocks[idx]["type"]) != "text" {
					o.Error = "invalid text delta"
					return o
				}
				buffer := textBuffers[idx]
				if buffer == nil {
					buffer = &strings.Builder{}
					buffer.WriteString(str(blocks[idx]["text"]))
					textBuffers[idx] = buffer
				}
				buffer.WriteString(text)
			case "input_json_delta":
				value, ok := d["partial_json"].(string)
				if !ok || (str(blocks[idx]["type"]) != "tool_use" && str(blocks[idx]["type"]) != "server_tool_use") {
					o.Error = "invalid tool input delta"
					return o
				}
				partial[idx].WriteString(value)
			case "thinking_delta", "signature_delta", "citations_delta":
			default:
				o.Error = "unsupported content delta"
				return o
			}
		case "content_block_stop":
			idx, ok := integer(m["index"])
			if !started || !ok || !open[idx] || deltaSeen {
				o.Error = "unexpected content block stop"
				return o
			}
			open[idx] = false
			if buffer := textBuffers[idx]; buffer != nil {
				blocks[idx]["text"] = buffer.String()
				delete(textBuffers, idx)
			}
			if partial[idx].Len() > 0 {
				var input map[string]any
				if json.Unmarshal(partial[idx].Bytes(), &input) != nil || input == nil {
					o.Error = "malformed streamed tool input"
					return o
				}
				blocks[idx]["input"] = input
			}
		case "message_delta":
			if !started {
				o.Error = "unexpected message_delta"
				return o
			}
			if !deltaSeen {
				for _, v := range open {
					if v {
						o.Error = "unclosed content block"
						return o
					}
				}
			}
			d, ok := m["delta"].(map[string]any)
			if !ok {
				o.Error = "invalid message_delta"
				return o
			}
			// Multiple deltas may carry partial updates. A missing or null
			// stop reason does not clear one supplied by an earlier delta.
			if value := d["stop_reason"]; value != nil {
				reason, ok := value.(string)
				if !ok || reason == "" {
					o.Error = "invalid message_delta stop reason"
					return o
				}
				stopReason = reason
			}
			if usage, ok := m["usage"].(map[string]any); ok {
				// Usage is cumulative: replace reported counters, do not sum them.
				if previous, ok := final["usage"].(map[string]any); ok {
					maps.Copy(previous, usage)
				} else {
					final["usage"] = usage
				}
			}
			deltaSeen = true
		case "message_stop":
			if !started || !deltaSeen || stopReason == "" {
				o.Error = "incomplete message stream"
				return o
			}
			final["stop_reason"] = stopReason
			content := make([]any, 0, len(blocks))
			for i := range len(blocks) {
				block := blocks[i]
				if block == nil {
					o.Error = "noncontiguous content blocks"
					return o
				}
				content = append(content, block)
			}
			final["content"] = content
			parsed := parseJSONResponse(Messages, final)
			parsed.Stream = true
			parsed.EventCount = o.EventCount
			if !parsed.Valid {
				return parsed
			}
			parsed.StreamComplete = true
			o = parsed
			terminal = true
		default:
			o.Error = "unexpected messages stream event"
			return o
		}
	}
	if !terminal {
		o.Valid = false
		o.Error = "messages stream missing terminal event"
	}
	return o
}
