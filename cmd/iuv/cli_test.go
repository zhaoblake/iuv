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
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zhaoblake/iuv"
)

func TestCLIVersion(t *testing.T) {
	module := func(v string) *debug.BuildInfo { return &debug.BuildInfo{Main: debug.Module{Version: v}} }
	for _, tc := range []struct {
		name     string
		injected string
		info     *debug.BuildInfo
		want     string
	}{
		{"release overrides module", "v1.0.0", module("v0.9.0"), "v1.0.0"},
		{"installed module", "", module("v1.0.0-rc.1"), "v1.0.0-rc.1"},
		{"development build", "", module("(devel)"), "dev"},
		{"empty module version", "", module(""), "dev"},
		{"no build info", "", nil, "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := cliVersion(tc.injected, tc.info); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestListFilteredJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"list", "--protocol", "messages, responses,messages", "--format", "json"}, &stdout, &stderr)
	var got []iuv.CheckInfo
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil || code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d, stderr %q, decode %v", code, stderr.String(), err)
	}
	var want []iuv.CheckInfo
	for _, c := range iuv.Checks() {
		if c.Protocol != iuv.ChatCompletions {
			want = append(want, c)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("filtered catalog: %+v", got)
	}
}

func TestInvalidProbeHasNoSideEffects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("invalid command sent an HTTP request") }))
	defer srv.Close()
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing base URL", []string{"--base-url="}}, {"blank model", []string{"--model", " "}}, {"missing key", []string{"--api-key="}},
		{"protocol", []string{"--protocol", "unknown"}}, {"empty include item", []string{"--include", "responses.store,"}},
		{"unknown check", []string{"--include", "responses.missing"}}, {"wrong protocol", []string{"--protocol", "messages", "--include", "responses.store"}},
		{"removed depth flag", []string{"--depth", "deep"}}, {"concurrency", []string{"--concurrency", "129"}}, {"format", []string{"--format", "xml"}}, {"unexpected argument", []string{"extra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "report.json")
			args := []string{"probe", "--base-url", srv.URL, "--model", "m", "--api-key", "dummy", "--output", path}
			var out, diag bytes.Buffer
			if code := run(append(args, tc.args...), &out, &diag); code != 1 || out.Len() != 0 || diag.Len() == 0 {
				t.Errorf("code %d, stdout %q, stderr %q", code, out.String(), diag.String())
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("report exists or stat failed: %v", err)
			}
		})
	}
}

func TestProbeWritesMachineReadableReportOnRejection(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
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
	args := []string{"probe", "--base-url", srv.URL, "--model", "fixture", "--api-key", "fixture-key", "--include", "responses.store,responses.store", "--format", "json"}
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
	if r.SchemaVersion != "1" {
		t.Errorf("schema version = %q, want 1", r.SchemaVersion)
	}
	if observed := requests.Load(); r.RequestCount != 2 || observed != 2 {
		t.Errorf("requests: reported %d, observed %d, want 2", r.RequestCount, observed)
	}
	if len(r.Results) != 2 {
		t.Fatalf("got %d results, want baseline and store", len(r.Results))
	}
	if !r.Supports(iuv.CheckResponsesBaseline) {
		t.Error("baseline not reported as supported")
	}
	if store := r.Results[1]; store.ID != iuv.CheckResponsesStore || store.Status != iuv.Unsupported {
		t.Errorf("second result = %s (%s), want responses.store (unsupported)", store.ID, store.Status)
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
		args := []string{"probe", "--base-url", srv.URL, "--api-key", "dummy", "--model", "fixture", "--include", "responses.temperature", "--format", "json"}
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
		result, ok := report.Find(iuv.CheckResponsesTemperature)
		if !ok || (result.Verification != nil && result.Verification.Method == "statistical") != deep {
			t.Errorf("deep=%t: unexpected temperature verification: %+v", deep, result.Verification)
		}
	}
}

func TestHumanReportsShowEvidenceAndEscapeCells(t *testing.T) {
	r := &iuv.Report{Results: []iuv.Result{{ID: iuv.CheckMessagesTemperature, Protocol: iuv.Messages, Status: iuv.Inconclusive, Reason: "a|b<note>\nnext\x1b", Verification: &iuv.Verification{Method: "statistical", ValidSamples: 4, PlannedSamples: 180}}}}
	for _, format := range []string{"markdown", "table"} {
		var out bytes.Buffer
		if err := renderReport(&out, format, r); err != nil {
			t.Fatal(err)
		}
		s := out.String()
		for _, want := range []string{"Verification", "Samples", "statistical", "4/180", "messages.temperature", "Anthropic Messages"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: missing %q in %q", format, want, s)
			}
		}
		if strings.ContainsAny(s, "\x1b") || strings.Contains(s, "\nnext") {
			t.Errorf("raw controls: %q", s)
		}
		if format == "markdown" && !strings.Contains(s, `a\|b&lt;note&gt; next`) {
			t.Errorf("unescaped markdown: %q", s)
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
