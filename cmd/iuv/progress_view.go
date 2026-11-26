package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zhaoblake/iuv"
)

const (
	colorText      = "38;5;255"
	colorMuted     = "38;5;146"
	colorRule      = "38;5;240"
	colorAccent    = "38;5;183"
	colorGreen     = "38;5;150"
	colorBlue      = "38;5;153"
	colorRed       = "38;5;210"
	colorYellow    = "38;5;221"
	colorActiveRow = "48;2;53;56;75"
)

type progressView struct {
	width int
	color bool
}

func (v progressView) paint(value, style string) string {
	if !v.color || value == "" {
		return value
	}
	return "\x1b[" + style + "m" + value + "\x1b[0m"
}

func (v progressView) header(p *progress) []string {
	protocols := make([]string, 0, len(p.protocols))
	for _, protocol := range p.protocols {
		protocols = append(protocols, protocolName(protocol))
	}
	protocol := strings.Join(protocols, ", ")
	if protocol == "" {
		protocol = "custom"
	}
	return []string{
		v.metadata("Protocol", protocol, colorText),
		v.metadata("Base URL", p.baseURL, colorMuted),
		v.metadata("Model", p.model, "1;"+colorText),
		v.paint(strings.Repeat("-", v.width), colorText),
	}
}

func (v progressView) metadata(label, value, style string) string {
	label += ":"
	prefix := fmt.Sprintf("%-11s ", label)
	if v.width <= len(prefix) {
		return v.paint(clip(label+" "+value, v.width), colorMuted)
	}
	return v.paint(prefix, colorMuted) + v.paint(clip(value, v.width-len(prefix)), style)
}

func wrapText(value string, width int) []string {
	remaining := []rune(strings.Join(strings.Fields(cleanCell(value)), " "))
	var lines []string
	for len(remaining) > 0 {
		n := min(width, len(remaining))
		if n < len(remaining) && remaining[n] != ' ' {
			for i := n - 1; i > 0; i-- {
				if remaining[i] == ' ' {
					n = i
					break
				}
			}
		}
		lines = append(lines, string(remaining[:n]))
		remaining = remaining[n:]
		for len(remaining) > 0 && remaining[0] == ' ' {
			remaining = remaining[1:]
		}
	}
	return lines
}

func (v progressView) statusLines(p *progress) []string {
	var counts []progressPart
	for _, status := range statusOrder {
		if n := p.counts[status]; n > 0 {
			counts = append(counts, progressPart{fmt.Sprint(n), string(status), "1;" + statusColor(status)})
		}
	}
	return v.wrapParts(counts)
}

func (v progressView) progressLines(p *progress, now time.Time) []string {
	count, duration := p.settled, now.Sub(p.started)
	state := ""
	if p.finished {
		duration = p.duration
		if p.err != nil {
			state = "canceled "
			count -= p.counts[iuv.Skipped]
		}
	}
	parts := []progressPart{{fmt.Sprintf("%s%d/%d", state, count, p.total), "completed", colorText}}
	if !p.finished {
		parts = append(parts, progressPart{fmt.Sprint(max(0, p.total-p.settled-len(p.active))), "pending", colorText})
	}
	parts = append(parts, progressPart{elapsed(duration), "elapsed", colorText})
	parts = append(parts, progressPart{fmt.Sprint(p.requests), "HTTP requests", colorText})
	lines := v.wrapParts(parts)
	if !p.finished {
		const hint = "Ctrl+C cancel"
		last := len(lines) - 1
		if gap := v.width - displayWidth(lines[last]) - len(hint); gap >= 3 {
			lines[last] += strings.Repeat(" ", gap) + v.paint(hint, colorMuted)
		} else {
			lines = append(lines, v.paint(clip(hint, v.width), colorMuted))
		}
	}
	return lines
}

type progressPart struct {
	value, label, style string
}

func (v progressView) wrapParts(parts []progressPart) []string {
	var lines []string
	line := ""
	for _, part := range parts {
		plain := part.value + " " + part.label
		text := v.paint(part.value, part.style) + v.paint(" "+part.label, colorMuted)
		if utf8.RuneCountInString(plain) > v.width {
			text = v.paint(clip(plain, v.width), part.style)
		}
		if line != "" {
			if displayWidth(line)+3+displayWidth(text) > v.width {
				lines = append(lines, line)
				line = ""
			} else {
				line += "   "
			}
		}
		line += text
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

var statusOrder = []iuv.Status{iuv.Supported, iuv.Accepted, iuv.Unsupported, iuv.Ineffective, iuv.Inconclusive, iuv.Skipped}

func statusMark(s iuv.Status) string {
	switch s {
	case iuv.Supported:
		return "+"
	case iuv.Accepted:
		return "~"
	case iuv.Unsupported:
		return "x"
	case iuv.Ineffective:
		return "!"
	case iuv.Inconclusive:
		return "?"
	default:
		return "-"
	}
}

func statusColor(s iuv.Status) string {
	switch s {
	case iuv.Supported:
		return colorGreen
	case iuv.Accepted:
		return colorBlue
	case iuv.Unsupported:
		return colorRed
	case iuv.Ineffective, iuv.Inconclusive:
		return colorYellow
	default:
		return colorMuted
	}
}

func padRight(value string, width int) string {
	return fmt.Sprintf("%-*s", width, clip(value, width))
}

func padLeft(value string, width int) string {
	return fmt.Sprintf("%*s", width, clip(value, width))
}

// Only the renderer emits SGR sequences; untrusted content is sanitized before
// styling. Their bytes must not count as columns when laying out the dashboard.
var sgrPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func displayWidth(value string) int {
	return utf8.RuneCountInString(sgrPattern.ReplaceAllString(value, ""))
}

func clip(value string, width int) string {
	runes := []rune(cleanCell(value))
	if len(runes) <= width {
		return string(runes)
	}
	if width < 4 {
		return string(runes[:max(0, width)])
	}
	return string(runes[:width-3]) + "..."
}
