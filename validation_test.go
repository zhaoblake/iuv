package iuv

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
)

// HTTP 200 alone must not turn a parameter into a supported capability.
func TestAllChecksAgainstHello(t *testing.T) {
	c := fixtureClient(t, serveHello)
	for protocol, want := range map[Protocol]map[Check]Status{
		ChatCompletions: {Baseline: Supported, Stream: Ineffective, Temperature: Accepted, TopP: Accepted, MaxTokens: Inconclusive, MaxCompletionTokens: Inconclusive, Stop: Inconclusive, System: Inconclusive, N: Ineffective, Seed: Accepted, PresencePenalty: Accepted, FrequencyPenalty: Accepted, Logprobs: Ineffective, TopLogprobs: Ineffective, ResponseFormatJSONObject: Inconclusive, ResponseFormatJSONSchema: Inconclusive, StreamOptionsIncludeUsage: Inconclusive, Tools: Accepted, ToolChoice: Inconclusive, ParallelToolCalls: Accepted},
		Responses:       {Baseline: Supported, Stream: Ineffective, Temperature: Accepted, TopP: Accepted, MaxOutputTokens: Inconclusive, Instructions: Inconclusive, TextFormatJSONSchema: Inconclusive, ReasoningEffort: Accepted, Store: Accepted, Metadata: Accepted, Tools: Accepted, ToolChoice: Inconclusive, ParallelToolCalls: Accepted},
		Messages:        {Baseline: Supported, Stream: Ineffective, Temperature: Accepted, TopP: Accepted, MaxTokens: Inconclusive, StopSequences: Inconclusive, System: Inconclusive, TopK: Accepted, Thinking: Accepted, Tools: Accepted, ToolChoice: Inconclusive},
	} {
		t.Run(string(protocol), func(t *testing.T) {
			checks := AllChecks(protocol)
			r, err := c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: protocol, Checks: checks})
			if err != nil {
				t.Fatal(err)
			}
			if r.Protocol != protocol || !r.Complete || r.AllSupported() || len(r.Results) != len(want) || len(checks) != len(want) {
				t.Fatalf("unexpected report: %+v", r)
			}
			for i, result := range r.Results {
				if !result.Requested || result.Check != checks[i] || result.Status != want[result.Check] || len(result.Evidence) == 0 {
					t.Errorf("unexpected result: %+v", result)
				}
				delete(want, result.Check) // also detect duplicate catalog entries
			}
		})
	}
}

func TestProbeSelectionAndReport(t *testing.T) {
	c := fixtureClient(t, serveHello)
	for _, tc := range []struct {
		checks, results, unverified []Check
		baselineRequested           bool
	}{
		{nil, []Check{Baseline}, nil, true},
		{[]Check{Baseline}, []Check{Baseline}, nil, true},
		{[]Check{Tools, Stream, Tools}, []Check{Baseline, Stream, Tools}, []Check{Stream, Tools}, false},
		{[]Check{Tools, Baseline}, []Check{Baseline, Tools}, []Check{Tools}, true},
	} {
		r, err := c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: Responses, Checks: tc.checks})
		if err != nil {
			t.Fatal(err)
		}
		var results, unverified []Check
		for _, v := range r.Results {
			results = append(results, v.Check)
		}
		for _, v := range r.Unverified() {
			unverified = append(unverified, v.Check)
		}
		base, ok := r.Find(Baseline)
		if !ok || base.Requested != tc.baselineRequested || r.AllSupported() != (len(tc.unverified) == 0) || !slices.Equal(results, tc.results) || !slices.Equal(unverified, tc.unverified) || r.HTTPAttempts != len(results) {
			t.Fatalf("unexpected report: %+v", r)
		}
		if _, ok := r.Find(TopK); ok {
			t.Fatal("found an unselected check")
		}
	}
}

func TestInvalidProbeDoesNotStartRun(t *testing.T) {
	c := fixtureClient(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected request") })
	for _, req := range []ProbeRequest{
		{Model: "m"}, {Model: "m", Protocol: "other"}, {Model: " \t", Protocol: Messages},
		{Model: "m", Protocol: Responses, Checks: []Check{}},
		{Model: "m", Protocol: Responses, Checks: []Check{Stream, TopK}}, {Model: "m", Protocol: Messages, Checks: []Check{"missing"}},
		{Model: "m", Protocol: Messages, Concurrency: -1}, {Model: "m", Protocol: Messages, Concurrency: 129},
	} {
		req.Observer = func(Event) { t.Error("unexpected event") }
		if r, err := c.Probe(t.Context(), req); err == nil || r != nil {
			t.Fatalf("invalid request returned %+v, %v", r, err)
		}
	}
}

func TestCancellationPreventsRoutingEvenWithSupportedResults(t *testing.T) {
	c := fixtureClient(t, serveHello)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r, err := c.Probe(ctx, ProbeRequest{Model: "m", Protocol: Responses, Observer: func(e Event) {
		if e.Kind == CheckFinished {
			cancel()
		}
	}})
	if !errors.Is(err, context.Canceled) || r.Complete || r.AllSupported() || r.Results[0].Status != Supported {
		t.Fatalf("report %+v, err %v", r, err)
	}
}
