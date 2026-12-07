package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/zhaoblake/iuv"
)

func fail(stderr io.Writer, category, message, hint string) int {
	_ = writeText(stderr, func(v textView) []string {
		lines := v.parts(v.paint("Error", "1;"+colorRed), category)
		lines = append(lines, "")
		lines = append(lines, v.prose(message, colorText)...)
		if hint != "" {
			lines = append(lines, v.prose("See: "+hint, colorText)...)
		}
		return lines
	})
	return 1
}

func configError(stderr io.Writer, command, message string) int {
	return fail(stderr, "Configuration", message, "iuv "+command+" --help")
}

func validFormat(format string) bool {
	return format == "json" || format == "text" || format == "markdown"
}
func encodeJSON(w io.Writer, value any) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(value)
}

// protocolName is for human-readable output; flags, check IDs and JSON use the protocol ID.
func protocolName(protocol iuv.Protocol) string {
	switch protocol {
	case iuv.ChatCompletions:
		return "OpenAI Chat Completions"
	case iuv.Responses:
		return "OpenAI Responses"
	case iuv.Messages:
		return "Anthropic Messages"
	default:
		return string(protocol)
	}
}

func renderReport(w io.Writer, format string, report *iuv.Report, runErr error) error {
	switch format {
	case "json":
		return encodeJSON(w, report)
	case "markdown":
		return renderMarkdownReport(w, report)
	case "text":
		return writeText(w, func(v textView) []string { return v.report(report, runErr) })
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}

// resultRow is the display projection shared by progress events and final results.
type resultRow struct {
	Check              iuv.Check
	Status             iuv.Status
	Reason             string
	VerificationMethod string
	ValidSamples       int
	PlannedSamples     int
	CleanupStatus      string
}

func reportRow(result iuv.Result) resultRow {
	row := resultRow{Check: result.Check, Status: result.Status, Reason: result.Reason}
	if v := result.Verification; v != nil {
		row.VerificationMethod, row.ValidSamples, row.PlannedSamples = v.Method, v.ValidSamples, v.PlannedSamples
		if v.Cleanup != nil {
			row.CleanupStatus = v.Cleanup.Status
		}
	}
	return row
}

func (v textView) report(report *iuv.Report, err error) []string {
	total := len(report.Results)
	lines := v.probeContext(report.BaseURL, report.Model, report.Protocol)
	lines = append(lines, v.runLines(runState(err), total, total, report.HTTPAttempts, time.Duration(report.DurationMS)*time.Millisecond)...)
	if summary := v.statusLines(report.Summary); len(summary) != 0 {
		lines = append(lines, "")
		lines = append(lines, summary...)
	}
	rows := make([]resultRow, len(report.Results))
	for i, result := range report.Results {
		rows[i] = reportRow(result)
	}
	if results := v.reportResults(report.Protocol, rows, false); len(results) != 0 {
		lines = append(lines, "")
		lines = append(lines, results...)
	}
	return lines
}

// reportResults is shared by the live viewport and the final text report.
// The viewport wraps wide IDs rather than letting them push terminal rows down.
func (v textView) reportResults(protocol iuv.Protocol, results []resultRow, wrapIDs bool) []string {
	var groups [otherPriority + 1][]resultRow
	for _, result := range results {
		priority := attentionPriority(result.Status)
		groups[priority] = append(groups[priority], result)
	}
	var lines []string
	addResult := func(result resultRow) {
		id := cleanCell(qualified(protocol, result.Check))
		if v.width < displayWidth(v.status(result.Status))+2+displayWidth(id) {
			lines = append(lines, v.status(result.Status))
			lines = append(lines, v.resultID(id, wrapIDs)...)
		} else {
			lines = append(lines, v.resultLabel(result.Status, v.resultID(id, false)[0]))
		}
		lines = append(lines, v.indent(result.Reason, "  ", colorText)...)
		lines = append(lines, v.verification(result.VerificationMethod, result.ValidSamples, result.PlannedSamples, result.CleanupStatus)...)
	}
	addSection := func(title string, groups ...[]resultRow) {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, v.section(title))
		start := len(lines)
		for _, group := range groups {
			for _, result := range group {
				if len(lines) > start {
					lines = append(lines, "")
				}
				addResult(result)
			}
		}
	}
	attention := len(groups[0])+len(groups[1])+len(groups[2]) != 0
	if attention {
		addSection("ATTENTION", groups[:otherPriority]...)
	}
	if others := groups[otherPriority]; len(others) > 0 {
		title := "RESULTS"
		if attention {
			title = "OTHER RESULTS"
		}
		addSection(title, others)
	}
	return lines
}

func renderMarkdownReport(w io.Writer, report *iuv.Report) error {
	rows := make([][]string, 0, len(report.Results))
	deep := false
	for _, result := range report.Results {
		deep = deep || result.Verification != nil
	}
	for _, result := range report.Results {
		row := []string{qualified(report.Protocol, result.Check), protocolName(report.Protocol), string(result.Status), result.Reason}
		if deep {
			method, samples := "", ""
			if v := result.Verification; v != nil {
				method = v.Method
				if v.PlannedSamples > 0 {
					samples = fmt.Sprintf("%d/%d", v.ValidSamples, v.PlannedSamples)
				}
			}
			row = append(row, method, samples)
		}
		rows = append(rows, row)
	}
	columns := []string{"Check ID", "Protocol", "Status", "Reason"}
	if deep {
		columns = append(columns, "Verification", "Samples")
	}
	write := func(cells []string) error {
		escaped := make([]string, len(cells))
		for i, cell := range cells {
			escaped[i] = strings.NewReplacer("\\", "\\\\", "|", "\\|", "<", "&lt;", ">", "&gt;").Replace(cleanCell(cell))
		}
		_, err := fmt.Fprintln(w, "| "+strings.Join(escaped, " | ")+" |")
		return err
	}
	if err := write(columns); err != nil {
		return err
	}
	separator := make([]string, len(columns))
	for i := range separator {
		separator[i] = "---"
	}
	if err := write(separator); err != nil {
		return err
	}
	for _, row := range rows {
		if err := write(row); err != nil {
			return err
		}
	}
	return nil
}

func cleanCell(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, value)
}

// writeFile atomically replaces the destination and keeps reports private,
// including when replacing an existing file with broader permissions.
func writeFile(path string, write func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".iuv-report-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = write(f); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
