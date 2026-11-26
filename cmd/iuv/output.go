package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/zhaoblake/iuv"
)

func fail(stderr io.Writer, message string) int { fmt.Fprintln(stderr, message); return 1 }
func validFormat(format string) bool {
	return format == "json" || format == "table" || format == "markdown"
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

func renderReport(w io.Writer, format string, report *iuv.Report) error {
	if format == "json" {
		return encodeJSON(w, report)
	}
	rows := make([][]string, 0, len(report.Results))
	deep := false
	for _, result := range report.Results {
		deep = deep || result.Verification != nil
	}
	for _, result := range report.Results {
		row := []string{string(result.ID), protocolName(result.Protocol), string(result.Status), result.Reason}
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
	return renderRows(w, format, columns, rows)
}

func cleanCell(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, value)
}

func renderRows(w io.Writer, format string, columns []string, rows [][]string) error {
	if format == "markdown" {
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
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, strings.Join(columns, "\t")); err != nil {
		return err
	}
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = cleanCell(cell)
		}
		if _, err := fmt.Fprintln(tw, strings.Join(cells, "\t")); err != nil {
			return err
		}
	}
	return tw.Flush()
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
