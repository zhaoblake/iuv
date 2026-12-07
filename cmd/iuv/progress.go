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

type probeFunc func(context.Context, func(iuv.Event)) (*iuv.Report, error)

// One loop owns the display. The SDK observer only transfers events; it never
// writes to the terminal or shares mutable state with the renderer.
func runWithProgress(ctx context.Context, run probeFunc, display *terminal) (*iuv.Report, error) {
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
			case iuv.ProbeStarted, iuv.AttemptStarted, iuv.CheckFinished:
				events <- e
			}
		})
		done <- outcome{report, err}
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	p := &progress{}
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
			if e.Kind == iuv.ProbeStarted {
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
	total, httpAttempts int
	results             []resultRow
	catalogOrder        map[iuv.Check]int
	offset, page, limit int
}

func (p *progress) update(e iuv.Event) {
	switch e.Kind {
	case iuv.ProbeStarted:
		p.protocol = e.Protocol
		p.catalogOrder = make(map[iuv.Check]int)
		for i, check := range iuv.AllChecks(e.Protocol) {
			p.catalogOrder[check] = i + 1
		}
		p.baseURL, p.model, p.total, p.started = e.BaseURL, e.Model, e.Total, e.Time
	case iuv.AttemptStarted:
		p.httpAttempts++
	case iuv.CheckFinished:
		p.results = append(p.results, resultRow{
			Check: e.Check, Status: e.Status, Reason: e.Reason,
			VerificationMethod: e.VerificationMethod, ValidSamples: e.ValidSamples, PlannedSamples: e.PlannedSamples, CleanupStatus: e.CleanupStatus,
		})
		// Concurrent checks can finish in any order. Match the final report's
		// catalog order within each result group as the live report fills in.
		rank := func(id iuv.Check) int {
			if n := p.catalogOrder[id]; n > 0 {
				return n
			}
			return len(p.catalogOrder) + 1
		}
		slices.SortStableFunc(p.results, func(a, b resultRow) int { return cmp.Compare(rank(a.Check), rank(b.Check)) })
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
