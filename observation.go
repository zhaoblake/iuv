package iuv

import "encoding/json"

// observation retains parsed content only while evaluating a check.
type observation struct {
	HTTPStatus     int
	Valid          bool
	Text           string
	Refused        bool
	FinishReason   string
	OutputTokens   int
	Choices        int
	ToolCalls      []toolCall
	HasLogprobs    bool
	HasTopLogprobs bool
	HasUsage       bool
	Stream         bool
	StreamComplete bool
	EventCount     int
	Data           map[string]any
	Error          string
	ErrorCode      string
	ErrorParam     string
	LatencyMS      int64
	Attempts       int
}

type toolCall struct {
	Name      string
	Arguments json.RawMessage
}

// request is built independently for each check. Payload is JSON-encoded by Client.
type request struct {
	Payload    map[string]any
	Method     string
	ResponseID string
}

type verdict struct {
	Status Status
	Reason string
}
