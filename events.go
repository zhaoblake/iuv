package iuv

import "time"

type EventKind string

const (
	ProbeStarted   EventKind = "probe_started"
	CheckStarted   EventKind = "check_started"
	AttemptStarted EventKind = "attempt_started"
	SampleFinished EventKind = "sample_finished"
	RetryScheduled EventKind = "retry_scheduled"
	CheckFinished  EventKind = "check_finished"
	ProbeFinished  EventKind = "probe_finished"
)

type RequestPhase string

const (
	ControlPhase   RequestPhase = "control"
	TargetPhase    RequestPhase = "target"
	PreflightPhase RequestPhase = "preflight"
	ReadbackPhase  RequestPhase = "readback"
	CleanupPhase   RequestPhase = "cleanup"
)

// Event describes one execution transition. It contains metadata only, never
// credentials, request/response bodies, or tool arguments.
//
// ProbeStarted supplies redacted BaseURL and Model, plus the total number of checks.
// Every event identifies the probe's Protocol; check events also identify its protocol-local Check.
// AttemptStarted supplies Phase and the one-based HTTP Attempt. RetryScheduled adds
// HTTPStatus and RetryAt; Attempt identifies the request that will be retried.
// SampleFinished supplies ValidSamples and PlannedSamples for a deep experiment.
// CheckFinished supplies Status, redacted Reason, and Duration, including skipped checks, and
// optional verification method, sample counts, and cleanup status.
// ProbeFinished supplies Duration, HTTPAttempts, and Err (nil for a
// completed probe). HTTPAttempts includes retries and cleanup attempts.
type Event struct {
	Kind               EventKind
	Protocol           Protocol
	Time               time.Time
	BaseURL            string
	Model              string
	Total              int
	Check              Check
	Phase              RequestPhase
	Attempt            int
	HTTPStatus         int
	RetryAt            time.Time
	Status             Status
	Reason             string
	Duration           time.Duration
	Err                error
	HTTPAttempts       int
	ValidSamples       int
	PlannedSamples     int
	VerificationMethod string
	CleanupStatus      string
}
