package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/zhaoblake/iuv"
	"golang.org/x/term"
)

type terminal struct {
	writer     io.Writer
	size       func() (int, int)
	restore    func()
	color      bool
	frame      []string
	columns    int
	height     int
	started    bool
	checks     []iuv.CheckID
	timeout    time.Duration
	input      <-chan []byte
	closeInput func()
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func openTerminal(w io.Writer) *terminal {
	if !isTerminal(w) || os.Getenv("TERM") == "dumb" {
		return nil
	}
	f := w.(*os.File)
	restore, err := enableANSI(f)
	if err != nil {
		return nil
	}
	t := &terminal{
		writer: w, restore: restore, color: true,
		size: func() (int, int) {
			width, height, err := term.GetSize(int(f.Fd()))
			if err != nil || width < 1 || height < 1 {
				return 80, 24
			}
			return width, height
		},
	}
	t.openInput()
	if t.input == nil {
		t.close()
		return nil // No keyboard: emit the regular report rather than trapping the user.
	}
	return t
}

func (t *terminal) close() {
	if t.closeInput != nil {
		t.closeInput()
		t.closeInput = nil
	}
	if t.started {
		_, _ = io.WriteString(t.writer, "\x1b[0m\x1b[?25h\x1b[?1049l")
	}
	if t.restore != nil {
		t.restore()
	}
}

func (t *terminal) resized() bool {
	columns, height := t.size()
	return columns != t.columns || height != t.height
}

func (t *terminal) draw(p *progress, now time.Time) error {
	columns, height := t.size()
	view := progressView{width: max(1, columns-1), color: t.color}
	frame := view.dashboard(p, now, height)
	var out strings.Builder
	if !t.started {
		t.started = true
		out.WriteString("\x1b[?1049h\x1b[?25l") // Keep the dashboard out of shell scrollback.
	}
	if columns != t.columns || height != t.height {
		out.WriteString("\x1b[2J")
		t.frame = nil
	}
	for i := range max(len(t.frame), len(frame)) {
		line := ""
		if i < len(frame) {
			line = frame[i]
		}
		if i < len(t.frame) && line == t.frame[i] {
			continue
		}
		fmt.Fprintf(&out, "\x1b[%d;1H%s\x1b[K", i+1, line)
	}
	if out.Len() > 0 {
		n, err := io.WriteString(t.writer, out.String())
		if err != nil {
			return err
		}
		if n != out.Len() {
			return io.ErrShortWrite
		}
	}
	t.frame, t.columns, t.height = frame, columns, height
	return nil
}
