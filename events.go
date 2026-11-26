package iuv

import "time"

type EventKind string

const (
	RunStarted     EventKind = "run_started"
	CheckStarted   EventKind = "check_started"
	RequestStarted EventKind = "request_started"
	SampleFinished EventKind = "sample_finished"
	RetryScheduled EventKind = "retry_scheduled"
	CheckFinished  EventKind = "check_finished"
	RunFinished    EventKind = "run_finished"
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
// RunStarted supplies BaseURL, Model, and Total.
// Check events identify CheckID.
// RequestStarted supplies Phase and the one-based Attempt. RetryScheduled adds
// HTTPStatus and RetryAt; Attempt identifies the request that will be retried.
// SampleFinished supplies completed/total valid samples for a deep experiment.
// CheckFinished supplies Status, redacted Reason, and Duration, including skipped checks, and
// optional verification method, sample counts, and cleanup status.
// RunFinished supplies Duration, RequestCount, and Err (nil for a
// completed report). RequestCount includes retries and cleanup attempts.
type Event struct {
	Kind               EventKind
	Time               time.Time
	BaseURL            string
	Model              string
	Total              int
	CheckID            CheckID
	Phase              RequestPhase
	Attempt            int
	HTTPStatus         int
	RetryAt            time.Time
	Status             Status
	Reason             string
	Duration           time.Duration
	Err                error
	RequestCount       int
	SamplesCompleted   int
	SamplesTotal       int
	VerificationMethod string
	CleanupStatus      string
}
