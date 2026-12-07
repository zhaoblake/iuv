package main

import "time"

func (v textView) dashboard(p *progress, now time.Time, height int) []string {
	p.page, p.limit = 0, 0
	if height < 1 {
		return nil
	}
	const action = "Ctrl+C cancel"
	duration := time.Duration(0)
	if !p.started.IsZero() {
		duration = now.Sub(p.started)
	}
	status := v.runLines("Running", len(p.results), p.total, p.httpAttempts, duration)
	footer := v.parts(action)
	if v.width < 20 || height <= len(status)+len(footer) {
		compact := append(status, footer...)
		return compact[:min(len(compact), height)]
	}

	var lines []string
	if height-len(status)-len(footer) >= 5 {
		context := v.probeContext(p.baseURL, p.model, p.protocol)
		lines = append(lines, context[:min(2, len(context))]...)
	}
	lines = append(lines, status...)

	body := v.reportResults(p.protocol, p.results, true)
	if len(body) == 0 {
		body = v.prose("Waiting for the first result.", colorText)
	}
	available := height - len(lines) - len(footer)
	if len(body) > max(1, available-1) {
		controls := v.parts(action, "↑↓ scroll", "PgUp/PgDn page", "f top")
		if height-len(lines)-len(controls) >= 2 {
			footer = controls
			available = height - len(lines) - len(footer)
		}
	}
	if available > 1 {
		lines = append(lines, "")
		available--
	}

	// Keep the connection and progress visible while the results scroll.
	p.page = available
	p.limit = max(0, len(body)-p.page)
	p.offset = min(p.offset, p.limit)
	lines = append(lines, body[p.offset:min(len(body), p.offset+p.page)]...)
	if len(lines)+len(footer) < height {
		lines = append(lines, "")
	}
	return append(lines, footer...)
}
