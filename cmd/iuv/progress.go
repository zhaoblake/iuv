package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/zhaoblake/iuv"
)

type validationFunc func(context.Context, func(iuv.Event)) (*iuv.Report, error)

// One loop owns the display. The SDK observer only transfers events; it never
// writes to the terminal or shares mutable state with the renderer.
func runWithProgress(ctx context.Context, run validationFunc, display *terminal, protocols ...iuv.Protocol) (*iuv.Report, error) {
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
		report, err := run(ctx, func(e iuv.Event) { events <- e })
		done <- outcome{report, err}
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	p := newProgress(protocols...)
	p.configure(display.checks, display.timeout)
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
	var result outcome
	var reviewDone <-chan struct{}
	for {
		select {
		case e := <-events:
			p.update(e)
			if e.Kind == iuv.RunStarted {
				draw()
			}
		case <-tick.C:
			if !p.started.IsZero() && (!p.finished || display.resized()) {
				draw()
			}
		case data, ok := <-input:
			if !ok {
				input = nil
				break
			}
			for _, key := range keys.decode(data) {
				if key == keyCancel || (key == keyQuit && p.finished) {
					cancel()
				} else {
					p.navigate(key)
				}
			}
			if !p.started.IsZero() {
				draw()
			}
		case result = <-done:
			done = nil // The worker is finished; only navigation and resize can redraw now.
			reviewDone = ctx.Done()
			draw()
		case <-reviewDone:
		}
		if done == nil && (input == nil || ctx.Err() != nil || result.err != nil || !p.finished) {
			return result.report, errors.Join(result.err, displayErr)
		}
	}
}

type activeCheck struct {
	started                        time.Time
	phase                          iuv.RequestPhase
	requestStarted                 time.Time
	requests, attempt, httpStatus  int
	retryAt                        time.Time
	samplesCompleted, samplesTotal int
}

type progressCheck struct {
	iuv.CheckInfo
	activeCheck
	result *iuv.Event
}

type progress struct {
	baseURL, model           string
	protocols                []iuv.Protocol
	started                  time.Time
	duration                 time.Duration
	total, settled           int
	requests                 int
	active                   map[iuv.CheckID]*progressCheck
	checks                   map[iuv.CheckID]*progressCheck
	order                    []iuv.CheckID
	focus, lastFinished      iuv.CheckID
	follow                   bool
	detailOffset, detailPage int
	timeout                  time.Duration
	counts                   map[iuv.Status]int
	finished                 bool
	err                      error
}

func newProgress(protocols ...iuv.Protocol) *progress {
	return &progress{
		protocols: protocols, active: map[iuv.CheckID]*progressCheck{},
		checks: map[iuv.CheckID]*progressCheck{}, counts: map[iuv.Status]int{}, follow: true,
	}
}

// The CLI already knows the selection before execution. Include the same
// protocol baselines as the SDK so queued rows are visible from the first frame.
func (p *progress) configure(ids []iuv.CheckID, timeout time.Duration) {
	p.timeout = timeout
	wanted := make(map[iuv.CheckID]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	protocols := selectedProtocols(ids)
	for _, item := range iuv.Checks() {
		selected := wanted[item.ID]
		for _, protocol := range protocols {
			selected = selected || item.Protocol == protocol && item.Parameter == "baseline"
		}
		if selected {
			p.check(item.ID).CheckInfo = item
		}
	}
	p.followFocus()
}

func (p *progress) check(id iuv.CheckID) *progressCheck {
	if item := p.checks[id]; item != nil {
		return item
	}
	item := &progressCheck{CheckInfo: iuv.CheckInfo{ID: id}}
	p.checks[id] = item
	p.order = append(p.order, id)
	return item
}

func (p *progress) update(e iuv.Event) {
	switch e.Kind {
	case iuv.RunStarted:
		p.baseURL, p.model, p.total, p.started = e.BaseURL, e.Model, e.Total, e.Time
	case iuv.CheckStarted:
		item := p.check(e.CheckID)
		item.activeCheck = activeCheck{started: e.Time}
		p.active[e.CheckID] = item
	case iuv.RequestStarted, iuv.RetryScheduled:
		if e.Kind == iuv.RequestStarted {
			p.requests++
		}
		if task, ok := p.active[e.CheckID]; ok {
			task.phase, task.retryAt = e.Phase, e.RetryAt
			task.attempt = e.Attempt
			if e.Kind == iuv.RequestStarted {
				task.requests++
				task.requestStarted = e.Time
				task.httpStatus = 0
			} else {
				task.httpStatus = e.HTTPStatus
			}
		}
	case iuv.CheckFinished:
		p.check(e.CheckID).result = &e
		if e.Status != iuv.Skipped || p.lastFinished == "" {
			p.lastFinished = e.CheckID
		}
		delete(p.active, e.CheckID)
		p.settled++
		p.counts[e.Status]++
	case iuv.SampleFinished:
		if task, ok := p.active[e.CheckID]; ok {
			task.samplesCompleted, task.samplesTotal = e.SamplesCompleted, e.SamplesTotal
		}
	case iuv.RunFinished:
		p.finished, p.err, p.duration = true, e.Err, e.Duration
		p.requests = e.RequestCount
	}
	p.followFocus()
}

func (p *progress) followFocus() {
	if !p.follow || p.active[p.focus] != nil {
		return
	}
	id := p.lastFinished
	if ids := p.activeIDs(); len(ids) > 0 {
		id = ids[0]
	} else if id == "" && len(p.order) > 0 {
		id = p.order[0]
	}
	if id != p.focus {
		p.focus, p.detailOffset = id, 0
	}
}

func (p *progress) navigate(key progressKey) {
	switch key {
	case keyFollow:
		p.follow, p.detailOffset = true, 0
		p.followFocus()
	case keyUp, keyDown, keyHome, keyEnd:
		if len(p.order) == 0 {
			return
		}
		index := 0
		for i, id := range p.order {
			if id == p.focus {
				index = i
				break
			}
		}
		switch key {
		case keyUp:
			index--
		case keyDown:
			index++
		case keyHome:
			index = 0
		case keyEnd:
			index = len(p.order) - 1
		}
		p.focus = p.order[max(0, min(index, len(p.order)-1))]
		p.follow, p.detailOffset = false, 0
	case keyPageUp:
		p.follow = false
		p.detailOffset = max(0, p.detailOffset-max(1, p.detailPage))
	case keyPageDown:
		p.follow = false
		p.detailOffset += max(1, p.detailPage)
	}
}

func (p *progress) activeIDs() []iuv.CheckID {
	ids := make([]iuv.CheckID, 0, len(p.active))
	for id := range p.active {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b iuv.CheckID) int {
		if order := p.active[a].started.Compare(p.active[b].started); order != 0 {
			return order
		}
		return cmp.Compare(a, b)
	})
	return ids
}

func (p *progress) checkName(id iuv.CheckID) string {
	if len(p.protocols) == 1 {
		return strings.TrimPrefix(string(id), string(p.protocols[0])+".")
	}
	return string(id)
}

func elapsed(d time.Duration) string {
	d = max(0, d)
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}
