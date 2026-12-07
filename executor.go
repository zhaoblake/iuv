package iuv

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// execute runs the prerequisite baseline before dispatching the selected checks.
func (c *Client) execute(ctx context.Context, req ProbeRequest, plan probePlan) (*Report, error) {
	statisticalChecks := 0
	for _, p := range plan.checks {
		if p.statistical {
			statisticalChecks++
		}
	}
	run := &runState{model: req.Model, protocol: req.Protocol, deep: req.Deep, alpha: 0.05 / float64(max(1, statisticalChecks))}
	observe := req.Observer
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
	}()
	start := time.Now()
	r := &Report{SchemaVersion: "2", BaseURL: c.redact(c.cfg.BaseURL), Model: c.redact(req.Model), Protocol: req.Protocol, StartedAt: start.UTC(), Summary: map[Status]int{}}
	r.Results = make([]Result, 1+len(plan.checks))
	notify := func(e Event) {
		if observe != nil {
			e.Protocol = req.Protocol
			observe(e)
		}
	}
	notify(Event{Kind: ProbeStarted, Time: start, BaseURL: r.BaseURL, Model: r.Model, Total: len(r.Results)})

	// The coordinator owns scheduling, results, and observer delivery. Request
	// events rendezvous here before their worker can finish, preserving order.
	requests := make(chan Event)
	finished := make(chan checkCompletion, req.Concurrency)
	var attempts atomic.Int64
	emit := func(e Event) {
		// Count cleanup and retries even if cancellation suppresses observer delivery.
		if e.Kind == AttemptStarted {
			attempts.Add(1)
		}
		if observe == nil {
			return
		}
		select {
		case requests <- e:
		case <-ctx.Done():
		}
	}
	record := func(result Result, requested bool) Result {
		result.Requested = requested
		r.Summary[result.Status]++
		e := Event{Kind: CheckFinished, Time: time.Now(), Check: result.Check, Status: result.Status, Reason: result.Reason, Duration: time.Duration(result.DurationMS) * time.Millisecond}
		if v := result.Verification; v != nil {
			e.VerificationMethod, e.ValidSamples, e.PlannedSamples = v.Method, v.ValidSamples, v.PlannedSamples
			if v.Cleanup != nil {
				e.CleanupStatus = v.Cleanup.Status
			}
		}
		notify(e)
		return result
	}
	skip := func(checks []check, results []Result, requested bool, reason string) {
		for i, p := range checks {
			results[i] = record(Result{Check: p.name, Status: Skipped, Reason: reason}, requested)
		}
	}
	runBatch := func(checks []check, results []Result, requested bool) {
		next, running := 0, 0
		cancelSignal := ctx.Done()
		for next < len(checks) || running > 0 {
			for next < len(checks) && running < req.Concurrency && ctx.Err() == nil {
				i, p := next, checks[next]
				next++
				running++
				at := time.Now()
				notify(Event{Kind: CheckStarted, Time: at, Check: p.name})
				wg.Go(func() {
					result := c.runCheck(ctx, p, emit, run)
					result.DurationMS = time.Since(at).Milliseconds()
					// Every active worker can finish even during observer panic.
					finished <- checkCompletion{i, result}
				})
			}
			if cancelSignal != nil && ctx.Err() != nil {
				skip(checks[next:], results[next:], requested, canceledCheckReason)
				next = len(checks)
				cancelSignal = nil
			}
			if running == 0 {
				break
			}
			select {
			case e := <-requests:
				notify(e)
			case done := <-finished:
				running--
				results[done.index] = record(done.result, requested)
			case <-cancelSignal:
				// Resolve checks that never started on the next iteration.
			}
		}
	}

	baseline, remaining := r.Results[:1], r.Results[1:]
	runBatch([]check{plan.baseline}, baseline, plan.baselineRequested)
	switch {
	case ctx.Err() != nil:
		skip(plan.checks, remaining, true, canceledCheckReason)
	case baseline[0].Status != Supported:
		skip(plan.checks, remaining, true, "The protocol baseline did not pass ("+string(baseline[0].Status)+"); see the baseline result")
	default:
		runBatch(plan.checks, remaining, true)
	}

	duration := time.Since(start)
	r.DurationMS = duration.Milliseconds()
	r.HTTPAttempts = int(attempts.Load())
	err := ctx.Err()
	r.Complete = err == nil
	notify(Event{Kind: ProbeFinished, Time: time.Now(), Duration: duration, HTTPAttempts: r.HTTPAttempts, Err: err})
	return r, err
}

type checkCompletion struct {
	index  int
	result Result
}
