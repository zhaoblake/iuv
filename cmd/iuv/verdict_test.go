package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zhaoblake/iuv"
)

func assertOutput(t *testing.T, text, start string, parts ...string) {
	t.Helper()
	remaining, ok := strings.CutPrefix(text, start)
	if !ok {
		t.Fatalf("expected output to start with %q, got:\n%s", start, text)
	}
	for _, part := range parts {
		_, after, ok := strings.Cut(remaining, part)
		if !ok {
			t.Fatalf("missing or out of order: %q in:\n%s", part, text)
		}
		remaining = after
	}
}

func TestReportLeadsWithAttentionAndKeepsAllResults(t *testing.T) {
	r := &iuv.Report{
		Protocol: iuv.Responses, Model: "demo-model", BaseURL: "https://provider.example/v1", DurationMS: 1400, HTTPAttempts: 8,
		Summary: map[iuv.Status]int{iuv.Supported: 1, iuv.Ineffective: 1, iuv.Accepted: 1, iuv.Inconclusive: 1, iuv.Unsupported: 1, iuv.Skipped: 1},
		Results: []iuv.Result{
			{Check: iuv.Baseline, Status: iuv.Supported, Reason: "Valid baseline."},
			{Check: iuv.Stream, Status: iuv.Ineffective, Reason: "Requested streaming; received JSON."},
			{Check: iuv.Temperature, Status: iuv.Accepted, Reason: "Effect not verified."},
			{Check: iuv.ReasoningEffort, Status: iuv.Inconclusive, Reason: "Evidence was insufficient."},
			{Check: iuv.Store, Status: iuv.Unsupported, Reason: "Provider rejected store.",
				Verification: &iuv.Verification{Method: "persistence", ValidSamples: 2, PlannedSamples: 3, Cleanup: &iuv.CleanupEvidence{Status: "incomplete"}}},
			{Check: iuv.Metadata, Status: iuv.Skipped, Reason: "Check did not run."},
		},
	}
	var out bytes.Buffer
	if err := renderReport(&out, "text", r, nil); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	assertOutput(t, text, "https://provider.example/v1 | demo-model | responses\nCompleted | 6/6 resolved | 1.4s elapsed | 8 HTTP attempts",
		"+ supported 1", "~ accepted 1", "- skipped 1", "ATTENTION",
		"responses.store", "Provider rejected store.", "Verification: persistence | Samples: 2/3 valid | Cleanup: incomplete",
		"responses.stream", "responses.reasoning.effort", "OTHER RESULTS", "responses.baseline", "responses.temperature", "responses.metadata")
	for _, gap := range []string{
		"Cleanup: incomplete\n\n! ineffective ",
		"received JSON.\n\n? inconclusive ",
		"Evidence was insufficient.\n\nOTHER RESULTS\n+ supported ",
		"Valid baseline.\n\n~ accepted ",
		"Effect not verified.\n\n- skipped ",
	} {
		if !strings.Contains(text, gap) {
			t.Errorf("missing blank line between result blocks: %q", gap)
		}
	}
	if strings.Contains(text, "\x1b") {
		t.Fatal("redirected text used color")
	}
	narrow := strings.Join((textView{width: 25}).report(r, nil), "\n")
	for _, result := range r.Results {
		for _, text := range []string{text, narrow} {
			if n := strings.Count(text, qualified(r.Protocol, result.Check)); n != 1 {
				t.Errorf("check %s shown %d times (want one intact ID)", result.Check, n)
			}
		}
	}
}

func TestReportBoldsFullCheckIDWithoutChangingLayout(t *testing.T) {
	results := []resultRow{{Check: iuv.ResponseFormatJSONSchema, Status: iuv.Ineffective, Reason: "Received JSON."}}
	bold := func(text string) string { return "\x1b[1;39m" + text + "\x1b[0m" }
	for _, tc := range []struct {
		width int
		wrap  bool
		id    string
	}{
		{80, false, bold("chat-completions.response_format.json_schema")},
		{25, false, bold("chat-completions.response_format.json_schema")},
		{25, true, bold("chat-completions.response") + "\n" + bold("_format.json_schema")},
	} {
		v := textView{width: tc.width, color: true, unicode: true}
		styled := strings.Join(v.reportResults(iuv.ChatCompletions, results, tc.wrap), "\n")
		if !strings.Contains(styled, tc.id) {
			t.Errorf("width %d, wrap %t: missing bold check ID in %q", tc.width, tc.wrap, styled)
		}
		v.color = false
		if plain := strings.Join(v.reportResults(iuv.ChatCompletions, results, tc.wrap), "\n"); sgrPattern.ReplaceAllString(styled, "") != plain {
			t.Errorf("width %d, wrap %t: styling changed layout", tc.width, tc.wrap)
		}
	}
}

func TestReportCancellationDoesNotPromoteAcceptedOrSkipped(t *testing.T) {
	r := &iuv.Report{Protocol: iuv.Messages, HTTPAttempts: 1, Results: []iuv.Result{
		{Check: iuv.Baseline, Status: iuv.Accepted},
		{Check: iuv.Stream, Status: iuv.Skipped, Reason: "No request was sent."},
	}}
	v := textView{width: 80}
	text := strings.Join(v.report(r, context.Canceled), "\n")
	assertOutput(t, text, "messages\nCanceled | 2/2 resolved", "1 HTTP attempt", "RESULTS", "messages.baseline", "messages.stream", "No request was sent.")
	if strings.Contains(text, "ATTENTION") || strings.Contains(text, "Completed") {
		t.Fatalf("unexpected section or state: %s", text)
	}
}

func TestRunningDashboardShowsOnlyFinishedResults(t *testing.T) {
	p := &progress{}
	now := time.Unix(100, 0)
	p.update(iuv.Event{Kind: iuv.ProbeStarted, Protocol: iuv.ChatCompletions, Time: now, Total: 3, Model: "deepseek-flash", BaseURL: "https://api.deepseek.com/v1"})
	p.update(iuv.Event{Kind: iuv.CheckFinished, Check: iuv.Baseline, Status: iuv.Supported, Reason: "Valid baseline."})
	p.update(iuv.Event{Kind: iuv.CheckFinished, Check: iuv.Stream, Status: iuv.Ineffective, Reason: "Received JSON instead of SSE."})
	p.update(iuv.Event{Kind: iuv.CheckStarted, Check: iuv.Temperature, Time: now})
	p.update(iuv.Event{Kind: iuv.AttemptStarted, Check: iuv.Temperature, Time: now, Phase: iuv.TargetPhase})

	v := textView{width: 80, color: true, unicode: true}
	text := sgrPattern.ReplaceAllString(strings.Join(v.dashboard(p, now, 24), "\n"), "")
	assertOutput(t, text, "https://api.deepseek.com/v1 · deepseek-flash · chat-completions\nRunning · 2/3 resolved",
		"ATTENTION", "! ineffective", "chat-completions.stream", "Received JSON instead of SSE.", "OTHER RESULTS", "chat-completions.baseline", "Valid baseline.")
	if strings.Contains(text, "chat-completions.temperature") || strings.Contains(text, "✓ supported 1") {
		t.Fatal("live output should only show completed results, without a separate status breakdown")
	}
	for _, size := range [][2]int{{8, 7}, {20, 16}, {22, 6}, {32, 12}, {75, 24}, {120, 30}} {
		v.width = size[0]
		lines := v.dashboard(p, now, size[1])
		if len(lines) > size[1] {
			t.Fatalf("dashboard has %d lines at height %d", len(lines), size[1])
		}
		for _, line := range lines {
			if displayWidth(line) > v.width {
				t.Fatalf("line exceeds %d columns: %s", v.width, line)
			}
		}
	}
}

func TestDashboardUsesFinalReportResultOrderAndScrolls(t *testing.T) {
	results := []iuv.Result{
		{Check: iuv.Baseline, Status: iuv.Supported, Reason: "Valid baseline."},
		{Check: iuv.Stream, Status: iuv.Ineffective, Reason: "Received JSON."},
		{Check: iuv.Temperature, Status: iuv.Accepted, Reason: "Effect not verified."},
		{Check: iuv.N, Status: iuv.Unsupported, Reason: "Provider rejected n.",
			Verification: &iuv.Verification{Method: "fixture", ValidSamples: 4, PlannedSamples: 6, Cleanup: &iuv.CleanupEvidence{Status: "complete"}}},
	}
	p := &progress{}
	now := time.Unix(100, 0)
	p.update(iuv.Event{Kind: iuv.ProbeStarted, Protocol: iuv.ChatCompletions, Time: now, Total: len(results), Model: "fixture"})
	for i := len(results) - 1; i >= 0; i-- {
		r := results[i]
		event := iuv.Event{Kind: iuv.CheckFinished, Check: r.Check, Status: r.Status, Reason: r.Reason}
		if r.Check == iuv.N {
			event.VerificationMethod, event.ValidSamples, event.PlannedSamples, event.CleanupStatus = "fixture", 4, 6, "complete"
		}
		p.update(event)
	}

	v := textView{width: 100, unicode: true}
	frame := strings.Join(v.dashboard(p, now, 24), "\n")
	assertOutput(t, frame, "fixture · chat-completions\nRunning · 4/4 resolved",
		"ATTENTION", "chat-completions.n", "Verification: fixture · Samples: 4/6 valid · Cleanup: complete", "chat-completions.stream", "OTHER RESULTS", "chat-completions.baseline", "chat-completions.temperature", "Ctrl+C cancel")
	final := strings.Join(v.report(&iuv.Report{Protocol: iuv.ChatCompletions, Results: results}, nil), "\n")
	_, expected, _ := strings.Cut(final, "\n\nATTENTION\n")
	_, body, _ := strings.Cut(frame, "\n\nATTENTION\n")
	if actual := strings.TrimSuffix(body, "\n\nCtrl+C cancel"); actual != expected {
		t.Fatalf("live and final report bodies differ:\n%s\n---\n%s", actual, expected)
	}

	const height = 9
	_ = v.dashboard(p, now, height)
	p.navigate(keyPageDown)
	if p.offset == 0 {
		t.Fatal("page down did not scroll")
	}
	p.navigate(keyEnd)
	frame = strings.Join(v.dashboard(p, now, height), "\n")
	assertOutput(t, frame, "fixture · chat-completions\nRunning · 4/4 resolved", "Effect not verified.", "f top")
	p.navigate(keyHome)
	frame = strings.Join(v.dashboard(p, now, height), "\n")
	assertOutput(t, frame, "fixture · chat-completions\nRunning · 4/4 resolved", "ATTENTION", "chat-completions.n", "f top")
}

func TestHelpStartsWithExamplesAndListsProbeOptions(t *testing.T) {
	var out, diag bytes.Buffer
	for _, args := range [][]string{nil, {"help"}, {"-h"}, {"--help"}} {
		out.Reset()
		if code := run(args, &out, &diag); code != 0 || diag.Len() > 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, code, diag.String())
		}
		assertOutput(t, out.String(), "Check LLM API compatibility.\n", "QUICK START", "iuv list --protocol chat-completions",
			`--api-key "$API_KEY" --protocol chat-completions`, "may incur charges", "COMMANDS", "iuv version")
	}
	out.Reset()
	if code := run([]string{"list", "--help"}, &out, &diag); code != 0 || out.Len() > 0 {
		t.Fatalf("list help: exit %d, stdout %q", code, out.String())
	}
	assertOutput(t, diag.String(), "Inspect available checks without sending requests.\n", "QUICK START", "iuv list --protocol chat-completions,responses", "OPTIONS", "Default: all.")
	diag.Reset()
	if code := run([]string{"probe", "--help"}, &out, &diag); code != 0 || out.Len() > 0 {
		t.Fatalf("probe help: exit %d, stdout %q", code, out.String())
	}
	assertOutput(t, diag.String(), "Check one protocol against a model and API endpoint.\n", "QUICK START", "Without --include", "iuv.AllChecks(protocol)", "may incur charges", "REQUIRED", "CHECKS", "REPORT", "Default: text.", "REQUESTS")
	for _, opt := range []string{"--base-url URL", "--model MODEL", "--api-key KEY", "--protocol PROTOCOL", "--include IDS", "--deep", "--format FORMAT", "--output FILE", "--timeout DURATION", "--concurrency N", "--retries N", "--interval DURATION"} {
		if !strings.Contains(diag.String(), opt) {
			t.Errorf("probe help omitted %s", opt)
		}
	}
}

func TestErrorsGiveNextStepWithoutDumpingHelp(t *testing.T) {
	var out, diag bytes.Buffer
	if code := run([]string{"stats"}, &out, &diag); code != 1 || out.Len() > 0 {
		t.Fatalf("unknown command: exit %d, stdout %q", code, out.String())
	}
	assertOutput(t, diag.String(), "Error | Unknown command\n", `"stats" is not an iuv command.`, "See: iuv --help")
	diag.Reset()
	if code := run([]string{"probe", "--invalid"}, &out, &diag); code != 1 || out.Len() > 0 {
		t.Fatalf("invalid flag: exit %d, stdout %q", code, out.String())
	}
	assertOutput(t, diag.String(), "Error | Configuration\n", "Unknown option.", "See: iuv probe --help")
	if strings.Contains(diag.String(), "QUICK START") {
		t.Fatal("flag error dumped full help")
	}
}

func TestFlagDiagnosticsNeverEchoArguments(t *testing.T) {
	const key = "fixture-private-value"
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"duration before key", []string{"--timeout", key, "--api-key", key}, "Invalid value for --timeout: expected DURATION."},
		{"duration after key", []string{"--api-key", key, "--timeout=" + key}, "Invalid value for --timeout: expected DURATION."},
		{"integer with quoted input", []string{"--retries", `" for flag -timeout: ` + key}, "Invalid value for --retries: expected N."},
		{"boolean", []string{"--deep=" + key}, "Invalid value for --deep: expected true or false."},
		{"protocol", []string{"--protocol=" + key, "--api-key", key}, "unknown protocol; expected"},
		{"unknown flag", []string{"--" + key}, "Unknown option."},
		{"invalid syntax", []string{"---" + key}, "Invalid option syntax."},
		{"missing argument", []string{"--timeout"}, "--timeout requires an argument: DURATION."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diag bytes.Buffer
			code := run(append([]string{"probe"}, tc.args...), io.Discard, &diag)
			if code != 1 || !strings.Contains(diag.String(), tc.want) || strings.Contains(diag.String(), key) {
				t.Fatalf("exit %d, stderr %q (want %q without the input value)", code, diag.String(), tc.want)
			}
		})
	}
}

func TestReportDoesNotEchoAPIKeyInProbeContext(t *testing.T) {
	const key = "fixture-secret"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) }))
	defer srv.Close()
	var out, diag bytes.Buffer
	args := []string{"probe", "--base-url", srv.URL + "/" + key, "--model", key, "--api-key", key, "--protocol", "responses", "--include", "responses.baseline"}
	for _, format := range []string{"text", "json", "markdown"} {
		out.Reset()
		if code := run(append(args, "--format", format), &out, &diag); code != 0 || diag.Len() > 0 {
			t.Fatalf("%s: exit %d, stderr %q", format, code, diag.String())
		}
		if strings.Contains(out.String(), key) || (format != "markdown" && strings.Count(out.String(), "[REDACTED]") != 2) {
			t.Fatalf("%s: probe context not redacted: %s", format, out.String())
		}
	}
	if code := run(append(args, "--format", key), io.Discard, &diag); code != 1 || strings.Contains(diag.String(), key) {
		t.Fatalf("configuration error echoed API key or returned wrong exit code: %d %q", code, diag.String())
	}
}
