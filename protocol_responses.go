package iuv

import (
	"encoding/json"
	"strings"
)

func parseResponsesJSON(data map[string]any) observation {
	o := observation{Data: data}
	if str(data["object"]) != "response" {
		o.Error = "invalid response object"
		return o
	}
	status := str(data["status"])
	if status != "completed" && status != "incomplete" {
		o.Error = "response did not reach a successful terminal state"
		return o
	}
	output, ok := data["output"].([]any)
	if !ok {
		o.Error = "missing response output"
		return o
	}
	for _, v := range output {
		item, ok := v.(map[string]any)
		if !ok {
			o.Error = "invalid response output item"
			return o
		}
		switch str(item["type"]) {
		case "message":
			if str(item["role"]) != "assistant" {
				o.Error = "invalid response message role"
				return o
			}
			blocks, ok := item["content"].([]any)
			if !ok {
				o.Error = "invalid response message content"
				return o
			}
			for _, v := range blocks {
				block, ok := v.(map[string]any)
				if !ok {
					o.Error = "invalid response content block"
					return o
				}
				switch str(block["type"]) {
				case "output_text":
					text, ok := block["text"].(string)
					if !ok {
						o.Error = "invalid response text"
						return o
					}
					o.Text += text
				case "refusal":
					if _, ok := block["refusal"].(string); !ok {
						o.Error = "invalid response refusal"
						return o
					}
					o.Refused = true
				default:
					o.Error = "unsupported response content block"
					return o
				}
			}
		case "function_call":
			name, args := str(item["name"]), str(item["arguments"])
			if name == "" || !json.Valid([]byte(args)) {
				o.Error = "invalid response function call"
				return o
			}
			o.ToolCalls = append(o.ToolCalls, toolCall{Name: name, Arguments: json.RawMessage(args)})
		case "reasoning", "web_search_call", "file_search_call", "computer_call", "image_generation_call", "code_interpreter_call", "mcp_call", "mcp_list_tools", "mcp_approval_request", "custom_tool_call":
			// These are valid output items but not interpreted by text probes.
		default:
			o.Error = "unsupported response output item"
			return o
		}
	}
	o.FinishReason = status
	if details, ok := data["incomplete_details"].(map[string]any); ok && str(details["reason"]) != "" {
		o.FinishReason = str(details["reason"])
	}
	readUsage(&o, data["usage"], "output_tokens")
	o.Valid = true
	return o
}

func parseResponsesSSE(events []sseEvent) observation {
	o := observation{Stream: true}
	started, terminal := false, false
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
			o.Error = "invalid responses stream event"
			return o
		}
		typ := str(m["type"])
		if e.name != "" && e.name != typ {
			o.Error = "SSE event type mismatch"
			return o
		}
		switch typ {
		case "response.created":
			if started {
				o.Error = "duplicate response.created"
				return o
			}
			started = true
			response, ok := m["response"].(map[string]any)
			if !ok || str(response["object"]) != "response" {
				o.Error = "invalid response.created"
				return o
			}
		case "response.completed", "response.incomplete":
			if !started {
				o.Error = "missing response.created"
				return o
			}
			response, ok := m["response"].(map[string]any)
			if !ok {
				o.Error = "missing final response"
				return o
			}
			final := parseJSONResponse(Responses, response)
			final.Stream = true
			final.EventCount = o.EventCount
			if !final.Valid {
				return final
			}
			if (typ == "response.completed" && str(response["status"]) != "completed") || (typ == "response.incomplete" && str(response["status"]) != "incomplete") {
				o.Error = "response terminal status mismatch"
				return o
			}
			final.StreamComplete = true
			o = final
			terminal = true
		case "response.failed", "error":
			o.Error = "responses stream returned an error"
			return o
		case "response.output_text.delta":
			if !started {
				o.Error = "missing response.created"
				return o
			}
			if _, ok := m["delta"].(string); !ok {
				o.Error = "invalid response text delta"
				return o
			}
		default:
			if !started || !strings.HasPrefix(typ, "response.") {
				o.Error = "unexpected responses stream event"
				return o
			}
		}
	}
	if !terminal {
		o.Valid = false
		o.Error = "responses stream missing terminal event"
	}
	return o
}
