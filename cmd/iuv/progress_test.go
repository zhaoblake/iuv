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
	if !slices.Equal(got, []progressKey{keyDown, keyPageUp, keyHome, keyEnd, keyUp, keyFollow, keyCancel, keyDown, keyQuit}) {
		t.Errorf("decoded %v", got)
	}
}

func TestDashboardFocusAndCompactDiagnostics(t *testing.T) {
	p := newProgress(iuv.Messages)
	id := iuv.CheckMessagesTemperature
	p.configure([]iuv.CheckID{id}, time.Minute)
	now := time.Unix(100, 0)
	p.update(iuv.Event{Kind: iuv.RunStarted, Time: now, Total: 2, Model: "fixture", BaseURL: "http://fixture.test"})
	p.update(iuv.Event{Kind: iuv.CheckStarted, CheckID: iuv.CheckMessagesBaseline, Time: now})
	p.navigate(keyDown)
	if p.focus != id || p.follow {
		t.Fatal("navigation did not pin the queued parameter")
	}
	p.navigate(keyFollow)
	if p.focus != iuv.CheckMessagesBaseline || !p.follow {
		t.Fatal("follow did not select the active baseline")
	}
	p.update(iuv.Event{Kind: iuv.CheckFinished, CheckID: iuv.CheckMessagesBaseline, Status: iuv.Supported})
	p.update(iuv.Event{Kind: iuv.CheckStarted, CheckID: id, Time: now})
	p.update(iuv.Event{Kind: iuv.RequestStarted, CheckID: id, Time: now, Phase: iuv.TargetPhase, Attempt: 1})
	p.update(iuv.Event{Kind: iuv.RetryScheduled, CheckID: id, Time: now, Phase: iuv.TargetPhase, Attempt: 1, HTTPStatus: 429, RetryAt: now.Add(5 * time.Second)})
	var output bytes.Buffer
	width := 140
	term := terminal{writer: &output, size: func() (int, int) { return width, 45 }}
	if err := term.draw(p, now); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Protocol:", "Base URL:", "Model:", "Checks", "Duration", "Details", "Following", "About this check", "Retry scheduled", "429", "1 HTTP requests"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
	if n := strings.Count(output.String(), "Anthropic Messages"); n != 2 {
		t.Errorf("expected the same protocol name in the header and details, got %d occurrences", n)
	}
	p.update(iuv.Event{Kind: iuv.CheckFinished, CheckID: id, Status: iuv.Inconclusive, Reason: "Insufficient evidence", VerificationMethod: "statistical", SamplesCompleted: 3, SamplesTotal: 180})
	p.update(iuv.Event{Kind: iuv.RunFinished, RequestCount: 1})
	width = 75
	output.Reset()
	if err := term.draw(p, now); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Check 2/2", "Last result", "Verdict", "Insufficient evidence", "3/180 valid", "2/2 completed", "q quit"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("compact output missing %q: %s", want, output.String())
		}
	}
	output.Reset()
	if err := term.draw(p, now); err != nil {
		t.Fatal(err)
	}
	if output.Len() != 0 {
		t.Error("unchanged frame was redrawn")
	}
}

type frameWrites chan string

func (w frameWrites) Write(b []byte) (int, error) {
	w <- string(b)
	return len(b), nil
}

func TestBrowseCompletedRun(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
	}{{"quit", 140}, {"ctrl-c", 80}, {"eof", 80}, {"signal", 140}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			input := make(chan []byte, 1)
			writes := make(frameWrites, 16)
			display := &terminal{writer: writes, input: input, size: func() (int, int) { return tc.width, 24 }}
			report := &iuv.Report{}
			returned := make(chan error, 1)
			go func() {
				got, err := runWithProgress(ctx, func(_ context.Context, observe func(iuv.Event)) (*iuv.Report, error) {
					observe(iuv.Event{Kind: iuv.RunStarted, Time: time.Now(), Total: 2})
					observe(iuv.Event{Kind: iuv.CheckFinished, CheckID: iuv.CheckMessagesBaseline, Status: iuv.Unsupported, Reason: "FIRST VERDICT " + strings.Repeat("more details ", 200)})
					observe(iuv.Event{Kind: iuv.CheckFinished, CheckID: iuv.CheckMessagesTemperature, Status: iuv.Accepted, Reason: "SECOND VERDICT"})
					observe(iuv.Event{Kind: iuv.RunFinished})
					return report, nil
				}, display)
				if got != report {
					err = errors.New("lost completed report")
				}
				returned <- err
			}()
			await := func(text string) string {
				t.Helper()
				for {
					select {
					case frame := <-writes:
						if strings.Contains(frame, text) {
							return frame
						}
					case err := <-returned:
						t.Fatalf("exited before %q: %v", text, err)
					case <-ctx.Done():
						t.Fatalf("timed out waiting for %q", text)
					}
				}
			}
			if frame := await("q quit"); strings.Contains(frame, "FIRST VERDICT") {
				t.Fatal("completion also printed the unselected check's diagnostic")
			}
			input <- []byte("k")
			await("FIRST VERDICT")
			input <- []byte("\x1b[6~")
			await("PgUp/PgDn scroll")
			input <- []byte("j")
			await("SECOND VERDICT")
			switch tc.name {
			case "quit":
				input <- []byte("q")
			case "ctrl-c":
				input <- []byte{3}
			case "eof":
				close(input)
			case "signal":
				cancel()
			}
			select {
			case err := <-returned:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("review did not exit")
			}
			select {
			case frame := <-writes:
				if !strings.Contains(frame, "\x1b[?1049l") {
					t.Fatalf("unexpected closing frame: %q", frame)
				}
			default:
				t.Fatal("did not restore the shell screen")
			}
		})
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
		observe(iuv.Event{Kind: iuv.RunStarted, Time: time.Now(), Total: 1})
		<-ctx.Done()
		return nil, ctx.Err()
	}, display)
	if !errors.Is(err, failure) || !errors.Is(err, context.Canceled) || !closed || !restored {
		t.Errorf("err %v, input closed %t, restored %t", err, closed, restored)
	}
}
