package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zhaoblake/iuv"
	"github.com/zhaoblake/iuv/internal/version"
)

func TestVersionCommandsPrintOnlyTheVersionLine(t *testing.T) {
	want := "iuv " + version.String() + "\n"
	for _, command := range []string{"version", "--version"} {
		var out, stderr bytes.Buffer
		if code := run([]string{command}, &out, &stderr); code != 0 || out.String() != want || stderr.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", command, code, out.String(), stderr.String())
		}
	}
}

func TestInvalidProbeHasNoSideEffects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("invalid command sent an HTTP request") }))
	defer srv.Close()
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing base URL", []string{"--protocol=responses", "--base-url="}, "--base-url is required"},
		{"blank model", []string{"--protocol=responses", "--model", " "}, "--model is required"},
		{"missing key", []string{"--protocol=responses", "--api-key="}, "--api-key is required"},
		{"missing protocol", nil, "--protocol is required"},
		{"include without protocol", []string{"--include", "responses.store"}, "--protocol is required"},
		{"empty protocol", []string{"--protocol="}, "--protocol is required"},
		{"blank protocol", []string{"--protocol", " "}, "--protocol is required"},
		{"all protocols shorthand", []string{"--protocol=all"}, "unknown protocol"},
		{"all mixed with explicit protocol", []string{"--protocol=responses,all"}, "--protocol accepts exactly one protocol"},
		{"multiple protocols", []string{"--protocol=responses,messages"}, "--protocol accepts exactly one protocol"},
		{"duplicate protocols", []string{"--protocol=responses,responses"}, "--protocol accepts exactly one protocol"},
		{"repeated protocol flag", []string{"--protocol=responses", "--protocol=messages"}, "--protocol accepts exactly one protocol"},
		{"unknown protocol", []string{"--protocol=unknown"}, "unknown protocol"},
		{"explicit empty include", []string{"--protocol=responses", "--include="}, "include must not contain empty check IDs"},
		{"explicit blank include", []string{"--protocol=responses", "--include", " "}, "include must not contain empty check IDs"},
		{"empty include item", []string{"--protocol=responses", "--include", "responses.store,"}, "include must not contain empty check IDs"},
		{"unknown check", []string{"--protocol=responses", "--include", "responses.missing"}, `unknown check "responses.missing"`},
		{"wrong protocol", []string{"--protocol=messages", "--include", "responses.store"}, "belongs to an unselected protocol"},
		{"removed depth flag", []string{"--protocol=responses", "--depth", "deep"}, "Unknown option."},
		{"concurrency", []string{"--protocol=responses", "--concurrency", "129"}, "concurrency must be 1..128"},
		{"format", []string{"--protocol=responses", "--format", "xml"}, "unsupported output format: xml"},
		{"retired table format", []string{"--protocol=responses", "--format", "table"}, "unsupported output format: table"},
		{"unexpected argument", []string{"--protocol=responses", "extra"}, "probe does not accept positional arguments"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "report.json")
			args := []string{"probe", "--base-url", srv.URL, "--model", "m", "--api-key", "dummy", "--output", path}
			var out, diag bytes.Buffer
			if code := run(append(args, tc.args...), &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), tc.want) {
				t.Errorf("code %d, stdout %q, stderr %q (want %q)", code, out.String(), diag.String(), tc.want)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("report exists or stat failed: %v", err)
			}
		})
	}
}

func TestProbeRunsOnlyTheSelectedProtocol(t *testing.T) {
	for _, tc := range []struct {
		protocol string
		path     string
	}{
		{"chat-completions", "/v1/chat/completions"},
		{"responses", "/v1/responses"},
		{"messages", "/v1/messages"},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Path != tc.path {
					t.Errorf("unexpected request to %s; want %s", r.URL.Path, tc.path)
				}
				// A failed baseline skips the remaining checks for its protocol.
				http.NotFound(w, r)
			}))
			defer srv.Close()
			var out, diag bytes.Buffer
			args := []string{"probe", "--base-url", srv.URL, "--model", "fixture", "--api-key", "dummy", "--protocol", tc.protocol, "--format", "json"}
			if code := run(args, &out, &diag); code != 0 || diag.Len() != 0 {
				t.Fatalf("exit %d, stderr %q", code, diag.String())
			}
			var report iuv.Report
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			want := iuv.AllChecks(iuv.Protocol(tc.protocol))
			if len(report.Results) != len(want) {
				t.Fatalf("without --include: got %d checks, want %d", len(report.Results), len(want))
			}
			for i, result := range report.Results {
				if result.Check != want[i] || !result.Requested {
					t.Errorf("unexpected default selection: %+v", result)
				}
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("got %d requests, want one baseline request", got)
			}
		})
	}
}

func TestProbeAcceptsQualifiedCheckWithDots(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }))
	defer srv.Close()
	var out, diag bytes.Buffer
	args := []string{"probe", "--base-url", srv.URL, "--model=m", "--api-key=dummy", "--protocol=responses", "--include=responses.text.format.json_schema", "--format=json"}
	if code := run(args, &out, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, diag.String())
	}
	var report iuv.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Results) != 2 || report.Results[0].Check != iuv.Baseline || report.Results[1].Check != iuv.TextFormatJSONSchema {
		t.Fatalf("unexpected selected checks: %+v", report.Results)
	}
}

func TestProbeWritesMachineReadableReportOnRejection(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if got := r.UserAgent(); got != "iuv/"+version.String() {
			t.Errorf("unexpected User-Agent %q", got)
		}
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Errorf("unexpected request to %s", r.URL.Path)
		}
		var p map[string]any
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if p["store"] == false {
			w.WriteHeader(422)
			io.WriteString(w, `{"error":{"param":"store","message":"fixture-key"}}`)
			return
		}
		io.WriteString(w, `{"object":"response","status":"completed","output":[]}`)
	}))
	defer srv.Close()
	var out, diag bytes.Buffer
	args := []string{"probe", "--base-url", srv.URL, "--model", "fixture", "--api-key", "fixture-key", "--protocol", "responses", "--include", "responses.store,responses.store", "--format", "json"}
	if code := run(args, &out, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, diag.String())
	}
	var r iuv.Report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "fixture-key") {
		t.Fatal("JSON report contains the API key")
	}
	if r.Protocol != iuv.Responses || bytes.Count(out.Bytes(), []byte(`"protocol":`)) != 1 {
		t.Errorf("protocol must appear once at report level: %s", out.Bytes())
	}
	if r.SchemaVersion != "2" {
		t.Errorf("schema version = %q, want 2", r.SchemaVersion)
	}
	if observed := requests.Load(); r.HTTPAttempts != 2 || observed != 2 {
		t.Errorf("requests: reported %d, observed %d, want 2", r.HTTPAttempts, observed)
	}
	if len(r.Results) != 2 {
		t.Fatalf("got %d results, want baseline and store", len(r.Results))
	}
	if base, ok := r.Find(iuv.Baseline); !ok || base.Status != iuv.Supported || base.Requested {
		t.Error("baseline not reported as supported")
	}
	if store := r.Results[1]; store.Check != iuv.Store || store.Status != iuv.Unsupported || !store.Requested {
		t.Errorf("second result = %s (%s), want responses.store (unsupported)", store.Check, store.Status)
	}
	if got := r.Summary[iuv.Unsupported]; got != 1 {
		t.Errorf("unsupported count = %d, want 1", got)
	}
}

func TestProbeDeepFlag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// A valid baseline with no sample letter ends the deep preflight early.
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"object":"response","status":"completed","output":[]}`)
	}))
	defer srv.Close()
	for _, deep := range []bool{false, true} {
		args := []string{"probe", "--base-url", srv.URL, "--api-key", "dummy", "--model", "fixture", "--protocol", "responses", "--include", "responses.temperature", "--format", "json"}
		if deep {
			args = append(args, "--deep")
		}
		var out, diag bytes.Buffer
		if code := run(args, &out, &diag); code != 0 {
			t.Fatalf("deep=%t: exit %d: %s", deep, code, diag.String())
		}
		var report iuv.Report
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		result, ok := report.Find(iuv.Temperature)
		if !ok || (result.Verification != nil && result.Verification.Method == "statistical") != deep {
			t.Errorf("deep=%t: unexpected temperature verification: %+v", deep, result.Verification)
		}
	}
}

func TestHumanReportsShowEvidenceAndEscapeCells(t *testing.T) {
	r := &iuv.Report{Protocol: iuv.Messages, Results: []iuv.Result{{Check: iuv.Temperature, Status: iuv.Inconclusive, Reason: "a|b<note>\nnext\x1b", Verification: &iuv.Verification{Method: "statistical", ValidSamples: 4, PlannedSamples: 180}}}}
	for _, format := range []string{"markdown", "text"} {
		var out bytes.Buffer
		if err := renderReport(&out, format, r, nil); err != nil {
			t.Fatal(err)
		}
		s := out.String()
		for _, want := range []string{"Verification", "Samples", "statistical", "4/180", "messages.temperature"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: missing %q in %q", format, want, s)
			}
		}
		if strings.ContainsAny(s, "\x1b") || strings.Contains(s, "\nnext") {
			t.Errorf("raw controls: %q", s)
		}
		if format == "markdown" && !strings.Contains(s, `| Anthropic Messages | inconclusive | a\|b&lt;note&gt; next`) {
			t.Errorf("unexpected markdown: %q", s)
		}
	}
}

func TestWriteFileIsAtomicAndPrivate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report")
	if err := os.WriteFile(path, []byte("previous"), 0644); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("encode failed")
	err := writeFile(path, func(w io.Writer) error { io.WriteString(w, "partial"); return fail })
	if !errors.Is(err, fail) {
		t.Fatalf("write error %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "previous" {
		t.Fatalf("failed write replaced report: %q, %v", b, err)
	}
	if err := writeFile(path, func(w io.Writer) error { _, err := io.WriteString(w, "complete"); return err }); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "complete" {
		t.Fatalf("report: %q, %v", b, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Errorf("mode %o, want 0600", info.Mode().Perm())
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("temporary files left: %v, err %v", entries, err)
	}
}
