package iuv

import (
	"encoding/json"
	"errors"
	"strings"
)

type sseEvent struct{ name, data string }

func splitSSE(body []byte) ([]sseEvent, error) {
	text := strings.ReplaceAll(string(body), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var events []sseEvent
	var name string
	var data []string
	pending := false
	// Lines distinguishes a real blank line from the newline ending a field.
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			if len(data) > 0 {
				events = append(events, sseEvent{name: name, data: strings.Join(data, "\n")})
			}
			name = ""
			data = nil
			pending = false
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch key {
		case "event":
			name = value
			pending = true
		case "data":
			data = append(data, value)
			pending = true
		case "id", "retry":
		default:
		}
	}
	if pending {
		return nil, errors.New("unterminated SSE event")
	}
	if len(events) == 0 {
		return nil, errors.New("empty SSE stream")
	}
	return events, nil
}

func parseSSE(p Protocol, body []byte) observation {
	o := observation{Stream: true}
	events, err := splitSSE(body)
	if err != nil {
		o.Error = "malformed or truncated SSE framing"
		return o
	}
	switch p {
	case ChatCompletions:
		return parseChatSSE(events)
	case Responses:
		return parseResponsesSSE(events)
	case Messages:
		return parseMessagesSSE(events)
	default:
		o.Error = "unknown protocol"
		return o
	}
}

func eventJSON(e sseEvent) (map[string]any, bool) {
	var m map[string]any
	if json.Unmarshal([]byte(e.data), &m) != nil || m == nil {
		return nil, false
	}
	if value, ok := m["error"]; ok && value != nil {
		return nil, false
	}
	if str(m["type"]) == "error" || e.name == "error" {
		return nil, false
	}
	return m, true
}
