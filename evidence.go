package iuv

// Evidence contains request metadata, never credentials or generated content.
// Role is target, control, preflight, readback, cleanup, or baseline
// (when a failed baseline blocks a check).
type Evidence struct {
	Role           string `json:"role"`
	Method         string `json:"method,omitempty"`
	HTTPStatus     int    `json:"http_status,omitempty"`
	Valid          bool   `json:"valid"`
	FinishReason   string `json:"finish_reason,omitempty"`
	OutputTokens   int    `json:"output_tokens,omitempty"`
	Choices        int    `json:"choices,omitempty"`
	HasLogprobs    bool   `json:"has_logprobs,omitempty"`
	HasUsage       bool   `json:"has_usage,omitempty"`
	Stream         bool   `json:"stream,omitempty"`
	StreamComplete bool   `json:"stream_complete,omitempty"`
	EventCount     int    `json:"event_count,omitempty"`
	Error          string `json:"error,omitempty"`
	ErrorCode      string `json:"error_code,omitempty"`
	ErrorParam     string `json:"error_param,omitempty"`
	LatencyMS      int64  `json:"latency_ms"`
	Attempts       int    `json:"attempts"`
}

func (c *Client) evidence(o observation, role string) Evidence {
	return Evidence{
		Role: role, HTTPStatus: o.HTTPStatus, Valid: o.Valid,
		FinishReason: c.redact(o.FinishReason), OutputTokens: o.OutputTokens,
		Choices: o.Choices, HasLogprobs: o.HasLogprobs, HasUsage: o.HasUsage,
		Stream: o.Stream, StreamComplete: o.StreamComplete, EventCount: o.EventCount,
		Error: c.redact(o.Error), ErrorCode: c.redact(o.ErrorCode), ErrorParam: c.redact(o.ErrorParam),
		LatencyMS: o.LatencyMS, Attempts: o.Attempts,
	}
}
