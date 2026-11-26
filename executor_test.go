package iuv

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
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
		r, err := c.ValidateChecks(t.Context(), []CheckID{CheckMessagesBaseline}, WithObserver(func(e Event) { events = append(events, e) }))
		if err != nil || !r.Supports(CheckMessagesBaseline) || r.RequestCount != 2 || len(starts) != 2 || starts[1].Sub(starts[0]) < 2*time.Second || r.Results[0].Evidence[0].Attempts != 2 {
			t.Fatalf("starts %v, report %+v, error %v", starts, r, err)
		}
		var kinds []EventKind
		for _, e := range events {
			kinds = append(kinds, e.Kind)
		}
		if !slices.Equal(kinds, []EventKind{RunStarted, CheckStarted, RequestStarted, RetryScheduled, RequestStarted, CheckFinished, RunFinished}) {
			t.Fatalf("events: %v", kinds)
		}
		retry := events[3]
		if retry.HTTPStatus != 429 || retry.Attempt != 1 || retry.CheckID != CheckMessagesBaseline || retry.Phase != TargetPhase || retry.RetryAt.Sub(retry.Time) != 2*time.Second || events[4].Attempt != 2 || events[6].RequestCount != 2 {
			t.Errorf("invalid retry metadata: %+v", events)
		}
	})
}

func TestFailedBaselineOnlySkipsItsDependents(t *testing.T) {
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/messages" {
			w.WriteHeader(405)
			return
		}
		serveHello(w, r)
	})
	ids := []CheckID{CheckMessagesTopK, CheckResponsesMetadata, CheckMessagesTopK, CheckResponsesBaseline}
	r, err := c.ValidateChecks(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	var got []CheckID
	for _, v := range r.Results {
		got = append(got, v.ID)
	}
	want := []CheckID{CheckResponsesBaseline, CheckResponsesMetadata, CheckMessagesBaseline, CheckMessagesTopK}
	if !slices.Equal(got, want) || r.RequestCount != 3 || !reflect.DeepEqual(r.Summary, map[Status]int{Supported: 1, Accepted: 1, Unsupported: 1, Skipped: 1}) {
		t.Fatalf("report %+v", r)
	}
	blocked := r.Results[3]
	if blocked.Status != Skipped || len(blocked.Evidence) != 1 || blocked.Evidence[0].Role != "baseline" || blocked.Evidence[0].HTTPStatus != 405 || r.Results[2].Evidence[0].Role != "target" {
		t.Errorf("baseline evidence: %+v, dependent %+v", r.Results[2], blocked)
	}
	if r.Supports(CheckResponsesMetadata) || r.Supports("missing") {
		t.Error("mere acceptance or a missing result was reported as support")
	}
}

func TestCancellationDuringRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		c := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }, func(c *Config) { c.MaxRetries = 2; c.RetryDelay = 20 * time.Second })
		r, err := c.ValidateChecks(ctx, []CheckID{CheckMessagesTopK}, WithObserver(func(e Event) {
			if e.Kind == RetryScheduled {
				cancel()
			}
		}))
		if !errors.Is(err, context.Canceled) || r == nil || r.RequestCount != 1 || r.Results[0].Status != Inconclusive || r.Results[1].Status != Skipped || len(r.Results[1].Evidence) != 0 {
			t.Fatalf("report %+v, err %v", r, err)
		}
	})
}

func TestSlowBaselineDoesNotBlockReadyChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow, target := make(chan struct{}), make(chan struct{})
		// Each send represents a request that has started but not yet returned.
		started := make(chan string, 8)
		c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			p := readPayload(t, r)
			switch {
			case r.URL.Path == "/v1/messages":
				started <- "messages"
				<-slow
			case p["temperature"] != nil || p["seed"] != nil:
				started <- "parameter"
				<-target
			}
			serveHello(w, r)
		})
		var report *Report
		var err error
		go func() {
			report, err = c.ValidateChecks(t.Context(), []CheckID{CheckMessagesBaseline, CheckChatCompletionsSeed, CheckChatCompletionsTemperature}, WithConcurrency(2))
		}()
		synctest.Wait()
		var before []string
		for len(started) > 0 {
			before = append(before, <-started)
		}
		slices.Sort(before)
		close(slow)
		synctest.Wait()
		after := len(started)
		close(target)
		synctest.Wait()
		if !slices.Equal(before, []string{"messages", "parameter"}) || after != 1 || err != nil || report.RequestCount != 4 {
			t.Fatalf("started before release %v, after %d; report %+v, err %v", before, after, report, err)
		}
	})
}

func TestConcurrentCallsHaveIndependentBaselines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := make(chan struct{})
		started := make(chan struct{}, 4)
		c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { started <- struct{}{}; <-gate; serveHello(w, r) })
		var reports [2]*Report
		var errs [2]error
		for i := range reports {
			go func() {
				reports[i], errs[i] = c.ValidateChecks(t.Context(), []CheckID{CheckResponsesStore}, WithConcurrency(1))
			}()
		}
		synctest.Wait()
		concurrent := len(started)
		close(gate)
		synctest.Wait()
		if concurrent != 2 || len(started) != 4 {
			t.Fatalf("%d concurrent starts; %d requests overall", concurrent, len(started))
		}
		for i, r := range reports {
			if errs[i] != nil || r.RequestCount != 2 || !r.Supports(CheckResponsesBaseline) {
				t.Errorf("call %d: %+v, %v", i, r, errs[i])
			}
		}
	})
}
