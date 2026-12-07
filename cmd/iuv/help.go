package main

import (
	"flag"
	"io"
	"strings"
)

const requestWarning = "Probes send real API requests and may incur charges."

var probeExample = []string{
	`  iuv probe --base-url "$BASE_URL" --model "$MODEL" \`,
	`    --api-key "$API_KEY" --protocol chat-completions`,
}

func usage(w io.Writer) {
	_ = writeText(w, func(v textView) []string {
		lines := []string{"Check LLM API compatibility.", "", v.section("QUICK START"),
			"  iuv list --protocol chat-completions"}
		lines = append(lines, probeExample...)
		lines = append(lines, "")
		lines = append(lines, v.prose(requestWarning, colorText)...)
		lines = append(lines, "", v.section("COMMANDS"))
		lines = append(lines, v.helpEntries([]helpEntry{
			{"iuv list", "Browse the check catalog without sending requests."},
			{"iuv probe", "Check one protocol against a model and endpoint."},
			{"iuv version", "Print the version. Also: --version."},
			{"iuv help", "Show this help. Also: -h, --help."},
		})...)
		lines = append(lines, "")
		return append(lines, v.prose("Run iuv list --help or iuv probe --help for options.", colorText)...)
	})
}

func listUsage(w io.Writer, f *flag.FlagSet) {
	_ = writeText(w, func(v textView) []string {
		lines := []string{"Inspect available checks without sending requests.", "", v.section("QUICK START"),
			"  iuv list", "  iuv list --protocol chat-completions,responses", "", v.section("OPTIONS")}
		return append(lines, v.helpEntries(flagEntries(f, "protocol"))...)
	})
}

func probeUsage(w io.Writer, f *flag.FlagSet) {
	_ = writeText(w, func(v textView) []string {
		lines := []string{"Check one protocol against a model and API endpoint.", "", v.section("QUICK START")}
		lines = append(lines, probeExample...)
		lines = append(lines, v.indent("Without --include, the CLI runs all checks for the protocol (SDK: iuv.AllChecks(protocol)). Use --include IDS to narrow the selection; an empty value is invalid.", "  ", colorText)...)
		lines = append(lines, v.indent(requestWarning, "  ", colorText)...)
		for _, group := range []struct {
			title string
			flags []string
		}{
			{"REQUIRED", []string{"base-url", "model", "api-key", "protocol"}},
			{"CHECKS", []string{"include", "deep"}},
			{"REPORT", []string{"format", "output"}},
			{"REQUESTS", []string{"timeout", "concurrency", "retries", "interval"}},
		} {
			lines = append(lines, "", v.section(group.title))
			lines = append(lines, v.helpEntries(flagEntries(f, group.flags...))...)
		}
		return lines
	})
}

type helpEntry struct{ label, description string }

func flagEntries(f *flag.FlagSet, keys ...string) []helpEntry {
	entries := make([]helpEntry, 0, len(keys))
	for _, key := range keys {
		option := f.Lookup(key)
		metavar, description := flag.UnquoteUsage(option)
		label := "--" + key
		if metavar != "" {
			label += " " + metavar
		}
		if option.DefValue != "" && option.DefValue != "false" {
			description += " Default: " + option.DefValue + "."
		}
		entries = append(entries, helpEntry{label, description})
	}
	return entries
}

func (v textView) helpEntries(entries []helpEntry) []string {
	width := 0
	for _, entry := range entries {
		width = max(width, len(entry.label))
	}
	var lines []string
	for _, entry := range entries {
		label := "  " + v.paint(entry.label, colorText)
		if v.width-width-5 < 32 {
			lines = append(lines, label)
			lines = append(lines, v.indent(entry.description, "    ", colorText)...)
			continue
		}
		indent := width + 5
		desc := v.indent(entry.description, strings.Repeat(" ", indent), colorText)
		lines = append(lines, label+strings.Repeat(" ", indent-2-len(entry.label))+desc[0][indent:])
		lines = append(lines, desc[1:]...)
	}
	return lines
}
