package iuv

import (
	"encoding/json"
	"mime"
	"strings"
)

func endpointPath(p Protocol) string {
	switch p {
	case ChatCompletions:
		return "/chat/completions"
	case Responses:
		return "/responses"
	case Messages:
		return "/messages"
	default:
		return ""
	}
}

func baselineRequest(p Protocol, model string) request {
	payload := map[string]any{"model": model}
	const prompt = "Reply with the single word hello."
	if p == Responses {
		payload["input"] = prompt
	} else {
		payload["messages"] = []any{map[string]any{"role": "user", "content": prompt}}
	}
	// Every generation starts with thinking explicitly disabled. Dedicated
	// thinking checks override their protocol's field in their own builder.
	switch p {
	case ChatCompletions:
		payload["reasoning_effort"] = "none"
	case Responses:
		payload["reasoning"] = map[string]any{"effort": "none"}
	case Messages:
		payload["max_tokens"] = 128
		payload["thinking"] = map[string]any{"type": "disabled"}
	}
	return request{Payload: payload}
}

// parseResponse intentionally preserves no raw provider error messages: they may
// echo credentials or request contents. Data remains available only in memory.
func parseResponse(p Protocol, contentType string, body []byte, streaming bool) observation {
	media, _, _ := mime.ParseMediaType(contentType)
	if streaming {
		if media == "text/event-stream" {
			return parseSSE(p, body)
		}
		// A well-formed same-protocol JSON response is concrete evidence that
		// the server silently ignored stream=true, rather than a transport error.
		// Keep Stream false so the evaluator can report ineffective.
		if media != "application/json" && !strings.HasSuffix(media, "+json") {
			return observation{Error: "expected text/event-stream response"}
		}
	}
	if media != "" && media != "application/json" && !strings.HasSuffix(media, "+json") {
		return observation{Error: "expected JSON response"}
	}
	var data map[string]any
	if json.Unmarshal(body, &data) != nil || data == nil {
		return observation{Error: "malformed JSON response"}
	}
	return parseJSONResponse(p, data)
}

func parseJSONResponse(p Protocol, data map[string]any) observation {
	o := observation{Data: data}
	if errorData, exists := data["error"]; exists && errorData != nil {
		o.Error = "provider returned an API error"
		if e, ok := errorData.(map[string]any); ok {
			o.ErrorCode = safeToken(e["code"])
			o.ErrorParam = safeToken(e["param"])
			if o.ErrorCode == "" {
				o.ErrorCode = safeToken(e["type"])
			}
		}
		return o
	}
	switch p {
	case ChatCompletions:
		return parseChatJSON(data)
	case Responses:
		return parseResponsesJSON(data)
	case Messages:
		return parseMessagesJSON(data)
	default:
		o.Error = "unknown protocol"
		return o
	}
}

func readUsage(o *observation, value any, key string) {
	if usage, ok := value.(map[string]any); ok {
		if n, ok := usage[key].(float64); ok && n >= 0 && n == float64(int(n)) {
			o.OutputTokens = int(n)
			o.HasUsage = true
		}
	}
}
func str(v any) string { s, _ := v.(string); return s }
func safeToken(v any) string {
	s := str(v)
	if len(s) > 128 {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_.-[]", r)) {
			return ""
		}
	}
	return s
}

func integer(v any) (int, bool) {
	n, ok := v.(float64)
	return int(n), ok && n >= 0 && n <= 1<<30 && n == float64(int(n))
}
