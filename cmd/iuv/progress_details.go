package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/zhaoblake/iuv"
)

func (v progressView) hasSidebar(height int) bool {
	return v.width >= 110 && height >= 20
}

// Narrow terminals show the selected check at full width. Both layouts use the
// same selection and detail offset, including after the probe finishes.
func (v progressView) dashboard(p *progress, now time.Time, height int) []string {
	hint := "Up/Down or j/k select   PgUp/PgDn details   f follow"
	if p.finished {
		hint = "q quit   Up/Down or j/k select   PgUp/PgDn details"
	}
	hint = v.paint(clip(hint, v.width), colorMuted)
	if height < 9 || v.width < 30 {
		if height == 1 {
			return []string{hint}
		}
		return []string{v.paint(clip("Enlarge terminal for details", v.width), colorMuted), hint}
	}
	bottom := append(v.progressLines(p, now), v.statusLines(p)...)
	bottom = append(bottom[:min(len(bottom), height-8)], hint)
	lines := v.header(p)
	if height-len(bottom)-len(lines) < 7 {
		lines = nil // Prefer the verdict and its navigation to connection metadata.
	}
	bodyHeight := height - len(lines) - len(bottom) - 1
	if v.hasSidebar(height) {
		rightWidth := min(62, v.width*2/5)
		left := progressView{width: v.width - rightWidth - 3, color: v.color}
		right := progressView{width: rightWidth, color: v.color}
		list := left.checkList(p, now, bodyHeight)
		details := right.checkDetails(p, now, bodyHeight, "Details")
		for i := range bodyHeight {
			line := list[i] + strings.Repeat(" ", left.width-displayWidth(list[i]))
			lines = append(lines, line+v.paint(" │ ", colorRule)+details[i])
		}
	} else {
		title := fmt.Sprintf("Check %d/%d", slices.Index(p.order, p.focus)+1, len(p.order))
		lines = append(lines, v.checkDetails(p, now, bodyHeight, title)...)
	}
	lines = append(lines, v.paint(strings.Repeat("-", v.width), colorRule))
	return append(lines, bottom...)
}

func (v progressView) checkList(p *progress, now time.Time, height int) []string {
	visible := max(0, height-1)
	index := 0
	for i, id := range p.order {
		if id == p.focus {
			index = i
			break
		}
	}
	start := min(max(0, index-visible/2), max(0, len(p.order)-visible))
	end := min(len(p.order), start+visible)
	title := "Checks"
	if len(p.order) > 0 {
		title += fmt.Sprintf("  %d-%d/%d", start+1, end, len(p.order))
	}
	lines := []string{v.paint(padRight(title, v.width-9)+padLeft("Duration", 9), "1;"+colorMuted)}
	for _, id := range p.order[start:end] {
		item := p.checks[id]
		mark, duration, style := " ", "--", colorMuted
		if e := item.result; e != nil {
			mark, duration, style = statusMark(e.Status), elapsed(e.Duration), statusColor(e.Status)
		} else if p.active[id] != nil {
			mark, duration, style = spinnerMark(now), elapsed(now.Sub(item.started)), colorAccent
			if !item.retryAt.IsZero() {
				mark = "!"
			}
		}
		cursor, nameStyle := " ", colorText
		if item.result == nil && p.active[id] == nil {
			nameStyle = colorMuted
		}
		if id == p.focus {
			cursor, nameStyle = ">", "1;"+colorText
		}
		line := v.paint(cursor+" ", colorAccent) + v.paint("["+mark+"] ", "1;"+style) +
			v.paint(padRight(p.checkName(id), v.width-15), nameStyle) + " " + v.paint(padLeft(duration, 8), colorMuted)
		if id == p.focus {
			line = v.highlight(line)
		}
		lines = append(lines, line)
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines
}

func (v progressView) checkDetails(p *progress, now time.Time, height int, title string) []string {
	mode := "Following"
	if p.finished {
		mode = "Last result"
	}
	if !p.follow {
		mode = "Pinned"
	}
	lines := []string{v.paint(padRight(title, v.width-len(mode))+mode, "1;"+colorMuted)}
	item := p.checks[p.focus]
	if item == nil {
		lines = append(lines, v.paint("Waiting for checks to start", colorMuted))
	} else {
		lines = append(lines, v.prose(p.checkName(item.ID), "1;"+colorText)...)
		mark, status, style := " ", "Pending", colorMuted
		if item.result != nil {
			mark, status, style = statusMark(item.result.Status), string(item.result.Status), statusColor(item.result.Status)
		} else if p.active[item.ID] != nil {
			mark, status, style = spinnerMark(now), "Running", colorAccent
			if !item.retryAt.IsZero() {
				status = "Retry scheduled"
			}
		}
		lines = append(lines, v.paint("["+mark+"] "+status, "1;"+style), v.paint(strings.Repeat("-", v.width), colorRule))
		body := v.checkDetailBody(p, item, now)
		available := max(1, height-len(lines)-1)
		p.detailPage = available
		p.detailOffset = min(p.detailOffset, max(0, len(body)-available))
		end := min(len(body), p.detailOffset+available)
		lines = append(lines, body[p.detailOffset:end]...)
		for len(lines) < height-1 {
			lines = append(lines, "")
		}
		if len(body) > available {
			position := fmt.Sprintf("%d-%d/%d", p.detailOffset+1, end, len(body))
			lines = append(lines, v.paint(padRight("PgUp/PgDn scroll", v.width-len(position))+position, colorMuted))
		}
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines[:height]
}

func (v progressView) checkDetailBody(p *progress, item *progressCheck, now time.Time) []string {
	var lines []string
	field := func(label, value string) {
		lines = append(lines, v.metadata(label, value, colorText))
	}
	if e := item.result; e != nil {
		field("Duration", elapsed(e.Duration))
		field("Requests", fmt.Sprint(item.requests))
		if e.VerificationMethod != "" {
			field("Method", e.VerificationMethod)
		}
		if e.SamplesTotal > 0 {
			field("Samples", fmt.Sprintf("%d/%d valid", e.SamplesCompleted, e.SamplesTotal))
		}
		if e.CleanupStatus != "" {
			style := colorMuted
			if e.CleanupStatus == "incomplete" {
				style = "1;" + colorYellow
			}
			lines = append(lines, v.metadata("Cleanup", e.CleanupStatus, style))
		}
		lines = append(lines, "", v.paint("Verdict", "1;"+colorMuted))
		lines = append(lines, v.prose(e.Reason, colorText)...)
	} else if p.active[item.ID] != nil {
		phase := "Waiting to send"
		switch item.phase {
		case iuv.ControlPhase:
			phase = "Control request"
		case iuv.TargetPhase:
			phase = "Target request"
		case iuv.PreflightPhase:
			phase = "Preflight"
		case iuv.ReadbackPhase:
			phase = "Storage readback"
		case iuv.CleanupPhase:
			phase = "Fixture cleanup"
		}
		field("Stage", phase)
		field("Elapsed", elapsed(now.Sub(item.started)))
		if !item.retryAt.IsZero() {
			field("Retry in", fmt.Sprintf("%ds", max(0, int(math.Ceil(item.retryAt.Sub(now).Seconds())))))
			if item.httpStatus > 0 {
				field("Last HTTP", fmt.Sprint(item.httpStatus))
			}
		} else if !item.requestStarted.IsZero() {
			field("Since send", elapsed(now.Sub(item.requestStarted)))
		}
		if p.timeout > 0 {
			field("Timeout", elapsed(p.timeout)+" / request")
		}
		if item.requests > 0 {
			field("Requests", fmt.Sprintf("%d (attempt %d)", item.requests, item.attempt))
		}
		if item.samplesTotal > 0 {
			field("Samples", fmt.Sprintf("%d/%d valid", item.samplesCompleted, item.samplesTotal))
		}
		message := "Running requests and validating results. The verdict appears when this check completes."
		if !item.retryAt.IsZero() {
			message = "The provider returned a retryable response. Waiting before the next attempt."
		} else if item.requestStarted.IsZero() {
			message = "Preparing the request or waiting for the request rate limit."
		}
		lines = append(lines, "")
		lines = append(lines, v.prose(message, colorMuted)...)
	} else {
		lines = append(lines, v.prose("Waiting for a worker and any required protocol baseline.", colorMuted)...)
	}
	if item.Description != "" {
		lines = append(lines, "", v.paint("About this check", "1;"+colorMuted))
		lines = append(lines, v.prose(item.Description, colorMuted)...)
	}
	if item.Protocol != "" {
		lines = append(lines, "")
		field("Protocol", protocolName(item.Protocol))
	}
	return lines
}

func (v progressView) prose(value, style string) []string {
	var lines []string
	for _, line := range wrapText(value, v.width) {
		lines = append(lines, v.paint(line, style))
	}
	return lines
}

func spinnerMark(now time.Time) string {
	const spinner = "|/-\\"
	return string(spinner[(now.UnixMilli()/100)%int64(len(spinner))])
}

func (v progressView) highlight(line string) string {
	if !v.color {
		return line
	}
	return "\x1b[" + colorActiveRow + "m" + strings.ReplaceAll(line, "\x1b[0m", "\x1b[0;"+colorActiveRow+"m") + "\x1b[0m"
}
