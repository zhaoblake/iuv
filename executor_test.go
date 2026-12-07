package iuv

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestRetryEventsAndAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var starts []time.Time
		c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			starts = append(starts, time.Now())
			if len(starts) == 1 {
				w.Header().Set("Retry-After", "2")
				w.WriteHeader(429)
				return
			}
			serveHello(w, r)
		}, func(c *Config) { c.MaxRetries = 1; c.RetryDelay = time.Second })
		var events []Event
		r, err := c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: Messages, Observer: func(e Event) { events = append(events, e) }})
		if err != nil || !r.AllSupported() || r.HTTPAttempts != 2 || len(starts) != 2 || starts[1].Sub(starts[0]) < 2*time.Second || r.Results[0].Evidence[0].Attempts != 2 {
			t.Fatalf("starts %v, report %+v, error %v", starts, r, err)
		}
		var kinds []EventKind
		for _, e := range events {
			if e.Protocol != Messages {
				t.Errorf("%s event protocol = %q, want %q", e.Kind, e.Protocol, Messages)
			}
			kinds = append(kinds, e.Kind)
		}
		if !slices.Equal(kinds, []EventKind{ProbeStarted, CheckStarted, AttemptStarted, RetryScheduled, AttemptStarted, CheckFinished, ProbeFinished}) {
			t.Fatalf("events: %v", kinds)
		}
		retry := events[3]
		if retry.HTTPStatus != 429 || retry.Attempt != 1 || retry.Check != Baseline || retry.Phase != TargetPhase || retry.RetryAt.Sub(retry.Time) != 2*time.Second || events[4].Attempt != 2 || events[6].HTTPAttempts != 2 {
			t.Errorf("invalid retry metadata: %+v", events)
		}
	})
}

func TestFailedBaselineSkipsRequestedChecks(t *testing.T) {
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(405) })
	r, err := c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: Messages, Checks: []Check{Tools, TopK}})
	if err != nil || !r.Complete || r.AllSupported() || len(r.Unverified()) != 2 || r.HTTPAttempts != 1 || r.Summary[Unsupported] != 1 || r.Summary[Skipped] != 2 {
		t.Fatalf("report %+v, err %v", r, err)
	}
	for _, result := range r.Unverified() {
		if result.Status != Skipped || len(result.Evidence) != 0 || !strings.Contains(result.Reason, "see the baseline result") {
			t.Fatalf("expected the skip to refer to the baseline without copying evidence: %+v", result)
		}
	}
	base, ok := r.Find(Baseline)
	if !ok || len(base.Evidence) != 1 || base.Evidence[0].Role != "target" || base.Evidence[0].HTTPStatus != 405 {
		t.Fatalf("missing baseline evidence: %+v", base)
	}
}

func TestCancellationDuringRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		c := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }, func(c *Config) { c.MaxRetries = 2; c.RetryDelay = 20 * time.Second })
		r, err := c.Probe(ctx, ProbeRequest{Model: "m", Protocol: Messages, Checks: []Check{TopK}, Observer: func(e Event) {
			if e.Kind == RetryScheduled {
				cancel()
			}
		}})
		if !errors.Is(err, context.Canceled) || r == nil || r.Complete || r.HTTPAttempts != 1 || r.Results[0].Status != Inconclusive || r.Results[1].Status != Skipped || len(r.Results[1].Evidence) != 0 {
			t.Fatalf("report %+v, err %v", r, err)
		}
	})
}

func TestProbeConcurrency(t *testing.T) {
	for _, limit := range []int{0, 1, 2} {
		synctest.Test(t, func(t *testing.T) {
			baseline, targets := make(chan struct{}), make(chan struct{})
			var started atomic.Int32
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				if started.Add(1) == 1 {
					<-baseline
				} else {
					<-targets
				}
				serveHello(w, r)
			})
			var report *Report
			var err error
			go func() {
				report, err = c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: ChatCompletions, Checks: []Check{Temperature, TopP, Seed}, Concurrency: limit})
			}()
			synctest.Wait()
			whileBaselinePending := started.Load()
			close(baseline)
			synctest.Wait()
			concurrent := int(started.Load()) - 1
			close(targets)
			synctest.Wait()
			if whileBaselinePending != 1 {
				t.Errorf("limit %d: %d requests started before the baseline completed", limit, whileBaselinePending)
			}
			if concurrent != max(1, limit) || err != nil || report.HTTPAttempts != 4 {
				t.Fatalf("limit %d: %d concurrent, report %+v, err %v", limit, concurrent, report, err)
			}
		})
	}
}

func TestCancellationWhileRunningTargets(t *testing.T) {
	c := fixtureClient(t, serveHello)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var started []Check
	r, err := c.Probe(ctx, ProbeRequest{
		Model: "m", Protocol: ChatCompletions, Checks: []Check{Temperature, TopP, Seed}, Observer: func(e Event) {
			if e.Kind == CheckStarted {
				started = append(started, e.Check)
			}
			if e.Kind == CheckFinished && e.Check == Temperature {
				cancel()
			}
		},
	})
	if !errors.Is(err, context.Canceled) || r.Complete || r.HTTPAttempts != 2 || !slices.Equal(started, []Check{Baseline, Temperature}) {
		t.Fatalf("started %v, report %+v, err %v", started, r, err)
	}
	for _, check := range []Check{TopP, Seed} {
		result, ok := r.Find(check)
		if !ok || result.Status != Skipped || result.Reason != canceledCheckReason || len(result.Evidence) != 0 {
			t.Errorf("unexpected result for unstarted check %s: %+v", check, result)
		}
	}
}

func TestObserverPanicCancelsAndJoinsWorkers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := make(chan struct{})
		stopped := make(chan struct{})
		c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			if readPayload(t, r)["temperature"] != nil {
				close(started)
				<-r.Context().Done()
				close(stopped)
			}
			serveHello(w, r)
		})
		sentinel := errors.New("observer panic")
		defer func() {
			if recovered := recover(); recovered != sentinel {
				t.Errorf("recovered %v, want %v", recovered, sentinel)
			}
			select {
			case <-stopped:
			default:
				t.Error("panic propagated before worker stopped")
			}
		}()
		c.Probe(t.Context(), ProbeRequest{
			Model: "m", Protocol: ChatCompletions, Checks: []Check{Temperature, TopP}, Concurrency: 2, Observer: func(e Event) {
				if e.Kind == AttemptStarted && e.Check == Temperature {
					<-started
					panic(sentinel)
				}
			},
		})
	})
}

func TestConcurrentModelsAndProtocolsShareOneClient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := make(chan struct{})
		var started atomic.Int32
		c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			model := readPayload(t, r)["model"]
			if (r.URL.Path == "/v1/messages" && model != "a") || (r.URL.Path == "/v1/responses" && model != "b") {
				t.Errorf("unexpected model %v on %s", model, r.URL.Path)
			}
			started.Add(1)
			<-gate
			serveHello(w, r)
		})
		for _, req := range []ProbeRequest{{Model: "a", Protocol: Messages, Checks: []Check{Temperature}}, {Model: "b", Protocol: Responses, Checks: []Check{Temperature}}} {
			go func() {
				r, err := c.Probe(t.Context(), req)
				if err != nil || r.Model != req.Model || r.Protocol != req.Protocol || r.HTTPAttempts != 2 {
					t.Errorf("report %+v, err %v", r, err)
				}
			}()
		}
		synctest.Wait()
		concurrent := started.Load()
		close(gate)
		synctest.Wait()
		if concurrent != 2 || started.Load() != 4 {
			t.Fatalf("%d concurrent starts; %d requests overall", concurrent, started.Load())
		}
	})
}
