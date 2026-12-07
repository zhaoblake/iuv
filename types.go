// Package iuv probes observable compatibility of LLM API endpoints.
// Results describe one endpoint/model at one point in time, not a provider guarantee.
package iuv

import (
	"net/http"
	"time"
)

type Protocol string

const (
	ChatCompletions Protocol = "chat-completions"
	Responses       Protocol = "responses"
	Messages        Protocol = "messages"
)

// Status separates acceptance from observable behavior.
type Status string

const (
	Supported    Status = "supported"
	Unsupported  Status = "unsupported"
	Ineffective  Status = "ineffective"
	Accepted     Status = "accepted"
	Inconclusive Status = "inconclusive"
	Skipped      Status = "skipped"
)

// Config describes the endpoint and transport shared by a client's probes.
type Config struct {
	BaseURL string
	APIKey  string
	// Headers supports gateway routing and alternative authentication.
	// The protocol-managed anthropic-version header cannot be set here.
	Headers    http.Header
	HTTPClient *http.Client
	// AttemptTimeout limits one HTTP attempt. Zero uses 30 seconds.
	AttemptTimeout time.Duration
	// MaxRetries applies only to 429 and 5xx, never to parameter rejection.
	MaxRetries int
	RetryDelay time.Duration
	// MaxResponseBytes bounds both JSON and SSE bodies.
	MaxResponseBytes int64
	// MinInterval limits HTTP attempt starts across all probes on this client, including retries.
	MinInterval time.Duration
}

// Result describes a check within its report's protocol.
type Result struct {
	Check Check `json:"check"`
	// Requested is false only for an automatically added baseline.
	Requested    bool          `json:"requested"`
	Status       Status        `json:"status"`
	Reason       string        `json:"reason"`
	DurationMS   int64         `json:"duration_ms"`
	Evidence     []Evidence    `json:"evidence,omitempty"`
	Verification *Verification `json:"verification,omitempty"`
}

type Report struct {
	Protocol Protocol `json:"protocol"`
	// Complete is false when a probe was canceled, even if it returned results.
	Complete      bool      `json:"complete"`
	SchemaVersion string    `json:"schema_version"`
	BaseURL       string    `json:"base_url"`
	Model         string    `json:"model"`
	StartedAt     time.Time `json:"started_at"`
	DurationMS    int64     `json:"duration_ms"`
	Results       []Result  `json:"results"`
	// Summary counts all results, including the baseline and skipped checks.
	Summary map[Status]int `json:"summary"`
	// HTTPAttempts counts HTTP attempts started, including retries and cleanup.
	HTTPAttempts int `json:"http_attempts"`
}
