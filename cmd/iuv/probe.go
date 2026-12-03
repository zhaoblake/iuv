package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/zhaoblake/iuv"
)

func probe(args []string, stdout, stderr io.Writer) int {
	f := flags("iuv probe", stderr)
	baseURL := f.String("base-url", "", "service root, API prefix, or full endpoint URL (required)")
	model := f.String("model", "", "provider model ID (required)")
	apiKey := f.String("api-key", "", "provider API key (required)")
	var protocol iuv.Protocol
	f.Func("protocol", "one `protocol`: chat-completions, responses, or messages (required)", func(value string) error {
		switch {
		case protocol != "", strings.Contains(value, ","):
			return errors.New("--protocol accepts exactly one protocol")
		case strings.TrimSpace(value) == "":
			return errors.New("--protocol is required")
		}
		var err error
		protocol, err = parseProtocol(value)
		return err
	})
	include := f.String("include", "", "comma-separated check IDs to run; required baselines are added automatically")
	deep := f.Bool("deep", false, "enable deep checks (repeated sampling, parallel tool-call controls and persistence experiments)")
	format := f.String("format", "table", "output format: table, json, or markdown")
	output := f.String("output", "", "output file with permissions 0600; defaults to stdout")
	timeout := f.Duration("timeout", 60*time.Second, "timeout for each request")
	concurrency := f.Int("concurrency", 2, "maximum concurrent checks, including baselines")
	retries := f.Int("retries", 1, "maximum retries for HTTP 429 or 5xx")
	interval := f.Duration("interval", 0, "minimum interval between request starts, e.g. 500ms")
	f.Usage = func() {
		fmt.Fprintln(stderr, "Usage: "+probeUsage+"\nProbes send real API requests and may incur charges.")
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	if f.NArg() != 0 {
		return fail(stderr, "probe does not accept positional arguments")
	}
	switch {
	case strings.TrimSpace(*baseURL) == "":
		return fail(stderr, "configuration error: --base-url is required")
	case strings.TrimSpace(*model) == "":
		return fail(stderr, "configuration error: --model is required")
	case strings.TrimSpace(*apiKey) == "":
		return fail(stderr, "configuration error: --api-key is required")
	case protocol == "":
		return fail(stderr, "configuration error: --protocol is required")
	}
	if !validFormat(*format) {
		return fail(stderr, "unsupported output format: "+*format)
	}
	if *timeout <= 0 || *concurrency <= 0 || *concurrency > 128 || *retries < 0 || *interval < 0 {
		return fail(stderr, "timeout must be positive, concurrency must be 1..128, and retries and interval must not be negative")
	}
	ids, err := selectCheckIDs(protocol, *include)
	if err != nil {
		return fail(stderr, "configuration error: "+err.Error())
	}
	client, err := iuv.New(iuv.Config{
		BaseURL: *baseURL, APIKey: *apiKey, Model: *model,
		Timeout: *timeout, MaxRetries: *retries, MinInterval: *interval,
	})
	if err != nil {
		return fail(stderr, "configuration error: "+err.Error())
	}
	depth := iuv.Basic
	if *deep {
		depth = iuv.Deep
	}
	validate := validationFunc(func(ctx context.Context, observe func(iuv.Event)) (*iuv.Report, error) {
		return client.ValidateChecks(ctx, ids, iuv.WithConcurrency(*concurrency), iuv.WithObserver(observe), iuv.WithDepth(depth))
	})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var display *terminal
	if *format == "table" && *output == "" && isTerminal(stdout) {
		display = openTerminal(stderr)
	}
	var report *iuv.Report
	var runErr error
	if display == nil {
		report, runErr = validate(ctx, nil)
	} else {
		display.checks, display.timeout = ids, *timeout
		report, runErr = runWithProgress(ctx, validate, display, protocol)
	}
	if report != nil && display == nil {
		write := func(w io.Writer) error { return renderReport(w, *format, report) }
		if *output == "" {
			err = write(stdout)
		} else {
			err = writeFile(*output, write)
		}
		if err != nil {
			return fail(stderr, "failed to write report: "+err.Error())
		}
	}
	if runErr != nil {
		return fail(stderr, "probe run did not complete: "+runErr.Error())
	}
	if report == nil {
		return fail(stderr, "probe run returned no report")
	}
	return 0
}
