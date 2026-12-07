package main

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zhaoblake/iuv"
)

func TestSplitKeyboardInput(t *testing.T) {
	var decoder keyDecoder
	var got []progressKey
	for _, chunk := range []string{"\x1b", "[", "B\x1b[5", "~", "gGkf", "\x1b[", "\x03", "jq"} {
		got = append(got, decoder.decode([]byte(chunk))...)
	}
	if !slices.Equal(got, []progressKey{keyDown, keyPageUp, keyHome, keyEnd, keyUp, keyHome, keyCancel, keyDown}) {
		t.Errorf("decoded %v", got)
	}
}

func TestDashboardUpdatesAndRedrawsOnResize(t *testing.T) {
	p := &progress{}
	now := time.Unix(100, 0)
	p.update(iuv.Event{Kind: iuv.ProbeStarted, Protocol: iuv.Messages, Time: now, Total: 2, Model: "fixture", BaseURL: "http://fixture.test"})
	var output bytes.Buffer
	width := 140
	term := terminal{writer: &output, size: func() (int, int) { return width, 24 }}
	if err := term.draw(p, now); err != nil {
		t.Fatal(err)
	}
	assertOutput(t, strings.Join(term.frame, "\n"), "http://fixture.test · fixture · messages\nRunning · 0/2 resolved",
		"Waiting for the first result.", "Ctrl+C cancel")

	p.update(iuv.Event{Kind: iuv.AttemptStarted, Check: iuv.Temperature})
	p.update(iuv.Event{Kind: iuv.AttemptStarted, Check: iuv.Temperature, Attempt: 2})
	p.update(iuv.Event{Kind: iuv.CheckFinished, Check: iuv.Temperature, Status: iuv.Inconclusive,
		Reason: "Insufficient evidence", VerificationMethod: "statistical", ValidSamples: 3, PlannedSamples: 180, CleanupStatus: "incomplete"})
	if err := term.draw(p, now); err != nil {
		t.Fatal(err)
	}
	assertOutput(t, strings.Join(term.frame, "\n"), "http://fixture.test · fixture · messages\nRunning · 1/2 resolved",
		"2 HTTP attempts", "ATTENTION", "messages.temperature", "Insufficient evidence", "3/180 valid", "Cleanup: incomplete")

	p.update(iuv.Event{Kind: iuv.CheckFinished, Check: iuv.Baseline, Status: iuv.Supported, Reason: "Valid baseline."})
	width = 75
	output.Reset()
	if err := term.draw(p, now); err != nil {
		t.Fatal(err)
	}
	assertOutput(t, strings.Join(term.frame, "\n"), "http://fixture.test · fixture · messages\nRunning · 2/2 resolved",
		"ATTENTION", "messages.temperature", "Insufficient evidence", "OTHER RESULTS", "messages.baseline", "Ctrl+C cancel")
	if !strings.Contains(output.String(), "\x1b[2J") {
		t.Fatal("resizing did not redraw the frame")
	}
	output.Reset()
	if err := term.draw(p, now); err != nil {
		t.Fatal(err)
	}
	if output.Len() != 0 {
		t.Error("unchanged frame was redrawn")
	}
}

func TestLiveReportFitsNarrowTerminal(t *testing.T) {
	p := &progress{}
	now := time.Unix(100, 0)
	p.update(iuv.Event{Kind: iuv.ProbeStarted, Protocol: iuv.ChatCompletions, Time: now, Total: 3, Model: "fixture", BaseURL: "https://fixture.test/v1"})
	p.update(iuv.Event{Kind: iuv.CheckFinished, Check: iuv.Temperature,
		Status: iuv.Unsupported, Reason: "The provider rejected the target request."})
	p.update(iuv.Event{Kind: iuv.CheckFinished, Check: iuv.Baseline, Status: iuv.Supported})
	for _, width := range []int{8, 19, 20, 32, 79} {
		for _, height := range []int{1, 4, 7, 24} {
			v := textView{width: width, color: true, unicode: true}
			frame := v.dashboard(p, now, height)
			if len(frame) > height || !strings.Contains(strings.Join(frame, "\n"), "Running") {
				t.Fatalf("progress does not fit %dx%d: %v", width, height, frame)
			}
			p.navigate(keyEnd)
			for _, line := range append(frame, v.dashboard(p, now, height)...) {
				if displayWidth(line) > width {
					t.Fatalf("line does not fit %d columns: %q", width, line)
				}
			}
			p.navigate(keyHome)
		}
	}
}

func TestDashboardWrapsWideModelAndReason(t *testing.T) {
	now := time.Unix(100, 0)
	p := &progress{}
	p.update(iuv.Event{Kind: iuv.ProbeStarted, Protocol: iuv.Messages, Time: now, Total: 1, Model: strings.Repeat("模型", 10)})
	p.update(iuv.Event{Kind: iuv.CheckFinished, Check: iuv.Baseline, Status: iuv.Skipped, Reason: strings.Repeat("汉字", 8)})
	v := textView{width: 26, color: true, unicode: true}
	frame := sgrPattern.ReplaceAllString(strings.Join(v.dashboard(p, now, 16), "\n"), "")
	assertOutput(t, frame, strings.Repeat("模型", 6)+"模\n型"+strings.Repeat("模型", 3)+" · messages\nRunning · 1/1 resolved",
		"skipped", "  "+strings.Repeat("汉字", 6)+"\n  "+strings.Repeat("汉字", 2))
	for line := range strings.SplitSeq(frame, "\n") {
		if displayWidth(line) > v.width {
			t.Fatalf("line exceeds %d terminal columns: %q", v.width, line)
		}
	}
}

func TestProgressReturnsReportWithoutWaitingForInput(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var output bytes.Buffer
	closed, restored := false, false
	display := &terminal{
		writer: &output, input: make(chan []byte), size: func() (int, int) { return 80, 24 },
		closeInput: func() { closed = true }, restore: func() { restored = true },
	}
	report := &iuv.Report{}
	got, err := runWithProgress(ctx, func(_ context.Context, observe func(iuv.Event)) (*iuv.Report, error) {
		observe(iuv.Event{Kind: iuv.ProbeStarted, Time: time.Now(), Total: 1})
		observe(iuv.Event{Kind: iuv.CheckFinished, Check: iuv.Baseline, Status: iuv.Supported})
		observe(iuv.Event{Kind: iuv.ProbeFinished})
		return report, nil
	}, display)
	if got != report || err != nil || ctx.Err() != nil {
		t.Fatalf("expected the report before needing keyboard input, got %p, %v (context: %v)", got, err, ctx.Err())
	}
	if !closed || !restored || !strings.HasSuffix(output.String(), "\x1b[?1049l") {
		t.Fatalf("the terminal was not restored before returning: %q", output.String())
	}
}

func TestProgressCtrlCCancelsActiveRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	input := make(chan []byte, 1)
	input <- []byte{3}
	display := &terminal{writer: &bytes.Buffer{}, input: input, size: func() (int, int) { return 80, 24 }}
	_, err := runWithProgress(ctx, func(ctx context.Context, observe func(iuv.Event)) (*iuv.Report, error) {
		observe(iuv.Event{Kind: iuv.ProbeStarted, Time: time.Now(), Total: 1})
		<-ctx.Done()
		return nil, ctx.Err()
	}, display)
	if !errors.Is(err, context.Canceled) || ctx.Err() != nil {
		t.Fatalf("expected Ctrl+C to cancel before the deadline, got %v", err)
	}
}

type failedDisplay struct{ err error }

func (w failedDisplay) Write([]byte) (int, error) { return 0, w.err }

func TestProgressWriteFailureCancelsRunAndRestoresTerminal(t *testing.T) {
	failure := errors.New("output closed")
	closed, restored := false, false
	display := &terminal{writer: failedDisplay{failure}, size: func() (int, int) { return 80, 24 }, closeInput: func() { closed = true }, restore: func() { restored = true }}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := runWithProgress(ctx, func(ctx context.Context, observe func(iuv.Event)) (*iuv.Report, error) {
		observe(iuv.Event{Kind: iuv.ProbeStarted, Time: time.Now(), Total: 1})
		<-ctx.Done()
		return nil, ctx.Err()
	}, display)
	if !errors.Is(err, failure) || !errors.Is(err, context.Canceled) || !closed || !restored {
		t.Errorf("err %v, input closed %t, restored %t", err, closed, restored)
	}
}
