package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/zhaoblake/iuv"
)

type validationFunc func(context.Context, func(iuv.Event)) (*iuv.Report, error)

// One loop owns the display. The SDK observer only transfers events; it never
// writes to the terminal or shares mutable state with the renderer.
func runWithProgress(ctx context.Context, run validationFunc, display *terminal, protocol iuv.Protocol) (*iuv.Report, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer display.close()
	events := make(chan iuv.Event)
	type outcome struct {
		report *iuv.Report
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		report, err := run(ctx, func(e iuv.Event) {
			switch e.Kind {
			case iuv.RunStarted, iuv.RequestStarted, iuv.CheckFinished:
				events <- e
			}
		})
		done <- outcome{report, err}
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	p := newProgress(protocol)
	input := display.input
	var keys keyDecoder
	var displayErr error
	draw := func() {
		if displayErr == nil {
			if err := display.draw(p, time.Now()); err != nil {
				displayErr = fmt.Errorf("write progress: %w", err)
				cancel()
			}
		}
	}
	for {
		select {
		case e := <-events:
			p.update(e)
			if e.Kind == iuv.RunStarted {
				draw()
			}
		case <-tick.C:
			if !p.started.IsZero() {
				draw()
			}
		case data, ok := <-input:
			if !ok {
				input = nil
				break
			}
			for _, key := range keys.decode(data) {
				if key == keyCancel {
					cancel()
				} else {
					p.navigate(key)
				}
			}
			if !p.started.IsZero() {
				draw()
			}
		case result := <-done:
			// Restore the terminal before probe prints the final report.
			return result.report, errors.Join(result.err, displayErr)
		}
	}
}

type progress struct {
	baseURL, model      string
	protocol            iuv.Protocol
	started             time.Time
	total, requests     int
	results             []iuv.Result
	catalogOrder        map[iuv.CheckID]int
	offset, page, limit int
}

func newProgress(protocol iuv.Protocol) *progress {
	order := map[iuv.CheckID]int{}
	for i, check := range iuv.Checks() {
		order[check.ID] = i + 1
	}
	return &progress{protocol: protocol, catalogOrder: order}
}

func (p *progress) update(e iuv.Event) {
	switch e.Kind {
	case iuv.RunStarted:
		p.baseURL, p.model, p.total, p.started = e.BaseURL, e.Model, e.Total, e.Time
	case iuv.RequestStarted:
		p.requests++
	case iuv.CheckFinished:
		result := iuv.Result{ID: e.CheckID, Status: e.Status, Reason: e.Reason}
		if e.VerificationMethod != "" || e.SamplesTotal > 0 || e.CleanupStatus != "" {
			result.Verification = &iuv.Verification{
				Method: e.VerificationMethod, ValidSamples: e.SamplesCompleted, PlannedSamples: e.SamplesTotal,
			}
			if e.CleanupStatus != "" {
				result.Verification.Cleanup = &iuv.CleanupEvidence{Status: e.CleanupStatus}
			}
		}
		p.results = append(p.results, result)
		// Concurrent checks can finish in any order. Match the final report's
		// catalog order within each result group as the live report fills in.
		rank := func(id iuv.CheckID) int {
			if n := p.catalogOrder[id]; n > 0 {
				return n
			}
			return len(p.catalogOrder) + 1
		}
		slices.SortStableFunc(p.results, func(a, b iuv.Result) int { return cmp.Compare(rank(a.ID), rank(b.ID)) })
	}
}

func (p *progress) navigate(key progressKey) {
	switch key {
	case keyUp:
		p.offset--
	case keyDown:
		p.offset++
	case keyHome:
		p.offset = 0
	case keyEnd:
		p.offset = p.limit
	case keyPageUp:
		p.offset -= p.page
	case keyPageDown:
		p.offset += p.page
	}
	p.offset = min(p.limit, max(0, p.offset))
}

func elapsed(d time.Duration) string {
	d = max(0, d)
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}
