package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/rivo/uniseg"
	"github.com/zhaoblake/iuv"
	"golang.org/x/term"
)

const (
	colorText    = "39" // Use the terminal theme's default foreground.
	styleHeading = "1;" + colorText
	colorGreen   = "38;5;150"
	colorBlue    = "38;5;153"
	colorRed     = "38;5;210"
	colorYellow  = "38;5;221"
)

type textView struct {
	width          int
	color, unicode bool
}

func writeText(w io.Writer, render func(textView) []string) error {
	v := textView{width: 100} // Stable plain text for files and redirected output.
	if f, ok := w.(*os.File); ok && isTerminal(f) {
		if columns, _, err := term.GetSize(int(f.Fd())); err == nil && columns > 1 {
			v.width = columns - 1
		}
		v.unicode = os.Getenv("TERM") != "dumb"
		if v.unicode && os.Getenv("NO_COLOR") == "" {
			if restore, err := enableANSI(f); err == nil {
				defer restore()
				v.color = true
			}
		}
	}
	_, err := io.WriteString(w, strings.Join(render(v), "\n")+"\n")
	return err
}

func (v textView) paint(value, style string) string {
	if !v.color || value == "" || style == "" {
		return value
	}
	return "\x1b[" + style + "m" + value + "\x1b[0m"
}

func (v textView) section(title string) string { return v.paint(title, styleHeading) }

func (v textView) separator() string {
	if v.unicode {
		return " · "
	}
	return " | "
}

func (v textView) parts(parts ...string) []string {
	var lines []string
	line := ""
	separator := v.separator()
	separatorWidth := displayWidth(separator)
	for _, part := range parts {
		if displayWidth(part) > v.width {
			part = clip(sgrPattern.ReplaceAllString(part, ""), v.width)
		}
		if line == "" {
			line = part
		} else if displayWidth(line)+separatorWidth+displayWidth(part) <= v.width {
			line += separator + part
		} else {
			lines = append(lines, line)
			line = part
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func (v textView) prose(value, style string) []string { return v.indent(value, "", style) }

func (v textView) indent(value, prefix, style string) []string {
	lines := wrapText(value, v.width-len(prefix))
	for i, line := range lines {
		lines[i] = prefix + v.paint(line, style)
	}
	return lines
}

func (v textView) probeContext(baseURL, model string, protocol iuv.Protocol) []string {
	var fields []string
	for _, value := range []string{baseURL, model, string(protocol)} {
		if value != "" {
			fields = append(fields, value)
		}
	}
	return v.prose(strings.Join(fields, v.separator()), colorText)
}

func runState(err error) string {
	if err == nil {
		return "Completed"
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "Canceled"
	}
	return "Failed"
}

func httpAttemptCount(n int) string {
	if n == 1 {
		return "1 HTTP attempt"
	}
	return fmt.Sprintf("%d HTTP attempts", n)
}

// Resolved checks have a verdict, including skipped checks that never ran.
func (v textView) runLines(state string, resolved, total, attempts int, duration time.Duration) []string {
	return v.parts(v.section(state), fmt.Sprintf("%d/%d resolved", resolved, total), elapsed(duration)+" elapsed", httpAttemptCount(attempts))
}

var statusOrder = []iuv.Status{iuv.Supported, iuv.Accepted, iuv.Unsupported, iuv.Ineffective, iuv.Inconclusive, iuv.Skipped}

const otherPriority = 3

func attentionPriority(s iuv.Status) int {
	switch s {
	case iuv.Unsupported:
		return 0
	case iuv.Ineffective:
		return 1
	case iuv.Inconclusive:
		return 2
	default:
		return otherPriority
	}
}

func (v textView) statusMark(s iuv.Status) string {
	switch s {
	case iuv.Supported:
		if v.unicode {
			return "✓"
		}
		return "+"
	case iuv.Accepted:
		return "~"
	case iuv.Unsupported:
		if v.unicode {
			return "×"
		}
		return "x"
	case iuv.Ineffective:
		return "!"
	case iuv.Inconclusive:
		return "?"
	default:
		if v.unicode {
			return "–"
		}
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
		return colorText
	}
}

func (v textView) status(s iuv.Status) string {
	return v.paint(v.statusMark(s)+" "+string(s), "1;"+statusColor(s))
}

func (v textView) statusLines(counts map[iuv.Status]int) []string {
	var parts []string
	for _, status := range statusOrder {
		if n := counts[status]; n > 0 {
			parts = append(parts, v.status(status)+" "+fmt.Sprint(n))
		}
	}
	return v.parts(parts...)
}

func (v textView) resultID(id string, wrap bool) []string {
	if wrap {
		return v.prose(id, styleHeading)
	}
	return []string{v.paint(id, styleHeading)}
}

func (v textView) resultLabel(s iuv.Status, id string) string {
	label := v.status(s)
	if v.width < 16+displayWidth(id) {
		return label + "  " + id
	}
	return label + strings.Repeat(" ", max(2, 16-displayWidth(label))) + id
}

func (v textView) verification(method string, valid, planned int, cleanup string) []string {
	var fields []string
	if method != "" {
		fields = append(fields, "Verification: "+method)
	}
	if planned > 0 {
		fields = append(fields, fmt.Sprintf("Samples: %d/%d valid", valid, planned))
	}
	if cleanup != "" {
		fields = append(fields, "Cleanup: "+cleanup)
	}
	return v.indent(strings.Join(fields, v.separator()), "  ", colorText)
}

func wrapText(value string, width int) []string {
	width = max(1, width)
	remaining := strings.Join(strings.Fields(cleanCell(value)), " ")
	var lines []string
	for remaining != "" {
		n := cellPrefix(remaining, width)
		if n == 0 {
			// One grapheme cannot fit. Draw a one-cell placeholder and move on.
			_, rest, _, _ := uniseg.FirstGraphemeClusterInString(remaining, -1)
			lines = append(lines, "?")
			remaining = strings.TrimLeft(rest, " ")
			continue
		}
		if n < len(remaining) && remaining[n] != ' ' {
			if gap := strings.LastIndexByte(remaining[:n], ' '); gap > 0 {
				n = gap
			}
		}
		lines = append(lines, remaining[:n])
		remaining = strings.TrimLeft(remaining[n:], " ")
	}
	return lines
}

// Only the renderer emits SGR sequences; external values are sanitized before
// styling. Their bytes must not count as columns when laying out the dashboard.
var sgrPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func displayWidth(value string) int {
	return uniseg.StringWidth(sgrPattern.ReplaceAllString(value, ""))
}

// cellPrefix returns a byte index on a grapheme boundary, not a rune count.
func cellPrefix(value string, width int) (end int) {
	g := uniseg.NewGraphemes(value)
	for g.Next() && g.Width() <= width {
		width -= g.Width()
		_, end = g.Positions()
	}
	return end
}

func clip(value string, width int) string {
	value = cleanCell(value)
	if end := cellPrefix(value, width); end == len(value) || width < 4 {
		return value[:end]
	}
	return value[:cellPrefix(value, width-3)] + "..."
}
