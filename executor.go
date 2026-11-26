package iuv

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// validate owns all scheduling state for one invocation. Callers provide a
// complete selection, including the baseline for each selected protocol.
func (c *Client) validate(ctx context.Context, checks []check, opts ...RunOption) (*Report, error) {
	options, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	statisticalChecks := 0
	for _, p := range checks {
		if p.statistical {
			statisticalChecks++
		}
	}
	run := &runState{options: options, alpha: 0.05 / float64(max(1, statisticalChecks))}
	observe := options.observe
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
	}()
	start := time.Now()
	r := &Report{SchemaVersion: "1", BaseURL: c.cfg.BaseURL, Model: c.cfg.Model, StartedAt: start.UTC(), Summary: map[Status]int{}}
	r.Results = make([]Result, len(checks))
	notify := func(e Event) {
		if observe != nil {
			observe(e)
		}
	}
	notify(Event{Kind: RunStarted, Time: start, BaseURL: c.redact(c.cfg.BaseURL), Model: c.redact(c.cfg.Model), Total: len(checks)})

	// The coordinator owns scheduling, results, and observer delivery. Request
	// events rendezvous here before their worker can finish, preserving order.
	requests := make(chan Event)
	finished := make(chan checkCompletion, options.concurrency)
	var attempts atomic.Int64
	emit := func(e Event) {
		// Count cleanup and retries even if cancellation suppresses observer delivery.
		if e.Kind == RequestStarted {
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
	resolved := 0
	record := func(i int, result Result) {
		resolved++
		r.Results[i] = result
		r.Summary[result.Status]++
		e := Event{Kind: CheckFinished, Time: time.Now(), CheckID: result.ID, Status: result.Status, Reason: result.Reason, Duration: time.Duration(result.DurationMS) * time.Millisecond}
		if v := result.Verification; v != nil {
			e.VerificationMethod, e.SamplesCompleted, e.SamplesTotal = v.Method, v.ValidSamples, v.PlannedSamples
			if v.Cleanup != nil {
				e.CleanupStatus = v.Cleanup.Status
			}
		}
		notify(e)
	}
	skip := func(i int, reason string, evidence []Evidence) {
		p := checks[i]
		record(i, Result{ID: p.ID, Protocol: p.Protocol, Parameter: p.Parameter, Status: Skipped, Reason: reason, Evidence: evidence})
	}
	ready := make([]int, 0, len(checks))
	dependents := map[Protocol][]int{}
	for i, p := range checks {
		if p.baseline {
			ready = append(ready, i)
		} else {
			dependents[p.Protocol] = append(dependents[p.Protocol], i)
		}
	}
	started := make([]bool, len(checks))
	running := 0
	canceled := false
	cancelSignal := ctx.Done()
	for resolved < len(checks) {
		if ctx.Err() != nil && !canceled {
			canceled = true
			cancelSignal = nil
			ready = nil
			clear(dependents)
			for i := range checks {
				if !started[i] && r.Results[i].Status == "" {
					skip(i, "The run was canceled; no request was sent", nil)
				}
			}
		}
		for len(ready) > 0 && running < options.concurrency && ctx.Err() == nil {
			i := ready[0]
			ready = ready[1:]
			started[i] = true
			running++
			at := time.Now()
			notify(Event{Kind: CheckStarted, Time: at, CheckID: checks[i].ID})
			wg.Add(1)
			go func(i int, at time.Time) {
				defer wg.Done()
				result := c.runCheck(ctx, checks[i], emit, run)
				result.DurationMS = time.Since(at).Milliseconds()
				// Every active worker can finish even during observer panic.
				finished <- checkCompletion{i, result}
			}(i, at)
		}
		if running == 0 {
			continue
		}
		select {
		case e := <-requests:
			notify(e)
		case done := <-finished:
			running--
			record(done.index, done.result)
			p := checks[done.index]
			if !p.baseline {
				continue
			}
			pending := dependents[p.Protocol]
			delete(dependents, p.Protocol)
			if ctx.Err() != nil {
				continue
			}
			if done.result.Status == Supported {
				// Run ready parameters before starting more potentially slow baselines.
				ready = append(pending, ready...)
			} else {
				for _, j := range pending {
					evidence := append([]Evidence(nil), done.result.Evidence...)
					for k := range evidence {
						evidence[k].Role = "baseline"
					}
					skip(j, "The protocol baseline did not pass ("+string(done.result.Status)+"): "+done.result.Reason, evidence)
				}
			}
		case <-cancelSignal:
			// Resolve checks that never started on the next iteration.
		}
	}
	duration := time.Since(start)
	r.DurationMS = duration.Milliseconds()
	r.RequestCount = int(attempts.Load())
	err = ctx.Err()
	notify(Event{Kind: RunFinished, Time: time.Now(), Duration: duration, RequestCount: r.RequestCount, Err: err})
	return r, err
}

type checkCompletion struct {
	index  int
	result Result
}
