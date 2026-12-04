package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/zhaoblake/iuv"
)

func probe(args []string, stdout, stderr io.Writer) int {
	f := flags("iuv probe")
	baseURL := f.String("base-url", "", "`URL` is a service root, API prefix, or full endpoint URL.")
	model := f.String("model", "", "Provider `MODEL` ID.")
	apiKey := f.String("api-key", "", "Provider API `KEY`.")
	var protocol iuv.Protocol
	var protocolErr error
	f.Func("protocol", "Exactly one `PROTOCOL`: chat-completions, responses, or messages.", func(value string) error {
		switch {
		case protocol != "", strings.Contains(value, ","):
			protocolErr = errors.New("--protocol accepts exactly one protocol")
		case strings.TrimSpace(value) == "":
			protocolErr = errors.New("--protocol is required")
		default:
			protocol, protocolErr = parseProtocol(value)
		}
		return protocolErr
	})
	include := f.String("include", "", "Comma-separated check `IDS`; required baselines are added.")
	deep := f.Bool("deep", false, "Enable sampling, parallel tool controls, and persistence checks.")
	format := f.String("format", "text", "Report `FORMAT`: text, json, or markdown.")
	output := f.String("output", "", "Write a private `FILE` (0600). Default: stdout.")
	timeout := f.Duration("timeout", 60*time.Second, "Timeout `DURATION` per request.")
	concurrency := f.Int("concurrency", 2, "Up to `N` concurrent checks, including baselines (1–128).")
	retries := f.Int("retries", 1, "Up to `N` retries for HTTP 429 or 5xx (0–10).")
	interval := f.Duration("interval", 0, "Minimum `DURATION` between request starts, e.g. 500ms.")
	redact := func(value string) string {
		if *apiKey != "" {
			return strings.ReplaceAll(value, *apiKey, "[REDACTED]")
		}
		return value
	}
	badConfig := func(message string) int { return configError(stderr, "probe", redact(message)) }
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			probeUsage(stderr, f)
			return 0
		}
		if protocolErr != nil {
			return configError(stderr, "probe", protocolErr.Error())
		}
		return configError(stderr, "probe", flagErrorMessage(f, err))
	}
	if f.NArg() != 0 {
		return badConfig("probe does not accept positional arguments")
	}
	switch {
	case strings.TrimSpace(*baseURL) == "":
		return badConfig("--base-url is required.")
	case strings.TrimSpace(*model) == "":
		return badConfig("--model is required.")
	case strings.TrimSpace(*apiKey) == "":
		return badConfig("--api-key is required.")
	case protocol == "":
		return badConfig("--protocol is required.")
	}
	if !validFormat(*format) {
		return badConfig("unsupported output format: " + *format)
	}
	if *timeout <= 0 || *concurrency <= 0 || *concurrency > 128 || *retries < 0 || *interval < 0 {
		return badConfig("timeout must be positive, concurrency must be 1..128, and retries and interval must not be negative")
	}
	ids, err := selectCheckIDs(protocol, *include)
	if err != nil {
		return badConfig(err.Error())
	}
	client, err := iuv.New(iuv.Config{
		BaseURL: *baseURL, APIKey: *apiKey, Model: *model,
		Timeout: *timeout, MaxRetries: *retries, MinInterval: *interval,
	})
	if err != nil {
		return badConfig(err.Error())
	}
	depth := iuv.Basic
	if *deep {
		depth = iuv.Deep
	}
	validate := func(ctx context.Context, observe func(iuv.Event)) (*iuv.Report, error) {
		return client.ValidateChecks(ctx, ids, iuv.WithConcurrency(*concurrency), iuv.WithObserver(observe), iuv.WithDepth(depth))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var display *terminal
	if *format == "text" && *output == "" && isTerminal(stdout) {
		display = openTerminal(stderr)
	}
	var report *iuv.Report
	var runErr error
	if display == nil {
		report, runErr = validate(ctx, nil)
	} else {
		report, runErr = runWithProgress(ctx, validate, display, protocol)
	}
	if report != nil {
		if *format == "text" {
			view := *report
			view.Model, view.BaseURL = redact(report.Model), redact(report.BaseURL)
			report = &view
		}
		write := func(w io.Writer) error { return renderReport(w, *format, report, protocol, runErr) }
		if *output == "" {
			err = write(stdout)
		} else {
			err = writeFile(*output, write)
		}
		if err != nil {
			return fail(stderr, "Output", "failed to write report: "+redact(err.Error()), "")
		}
	}
	if runErr != nil {
		return fail(stderr, "Execution", "probe run did not complete: "+redact(runErr.Error()), "")
	}
	if report == nil {
		return fail(stderr, "Execution", "probe run returned no report", "")
	}
	return 0
}
