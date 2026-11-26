package main

import (
	"os"
	"slices"

	"golang.org/x/term"
)

type progressKey int

const (
	keyUp progressKey = iota + 1
	keyDown
	keyHome
	keyEnd
	keyPageUp
	keyPageDown
	keyFollow
	keyQuit
	keyCancel
)

// Keep incomplete escape sequences across reads: terminals may deliver the
// bytes of an arrow key separately. No input bytes are echoed by the renderer.
type keyDecoder struct{ escape []byte }

func (d *keyDecoder) decode(data []byte) []progressKey {
	var keys []progressKey
	for _, b := range data {
		if b == 3 {
			d.escape = nil
			keys = append(keys, keyCancel)
			continue
		}
		if len(d.escape) > 0 {
			if len(d.escape) == 1 && b != '[' && b != 'O' {
				d.escape = nil
			} else {
				d.escape = append(d.escape, b)
				if len(d.escape) > 2 && b >= 0x40 && b <= 0x7e {
					switch string(d.escape[1:]) {
					case "[A", "OA":
						keys = append(keys, keyUp)
					case "[B", "OB":
						keys = append(keys, keyDown)
					case "[H", "OH", "[1~", "[7~":
						keys = append(keys, keyHome)
					case "[F", "OF", "[4~", "[8~":
						keys = append(keys, keyEnd)
					case "[5~":
						keys = append(keys, keyPageUp)
					case "[6~":
						keys = append(keys, keyPageDown)
					}
					d.escape = nil
				} else if len(d.escape) > 32 {
					d.escape = nil
				}
				continue
			}
		}
		switch b {
		case 27:
			d.escape = []byte{b}
		case 'k':
			keys = append(keys, keyUp)
		case 'j':
			keys = append(keys, keyDown)
		case 'g':
			keys = append(keys, keyHome)
		case 'G':
			keys = append(keys, keyEnd)
		case 'f':
			keys = append(keys, keyFollow)
		case 'q':
			keys = append(keys, keyQuit)
		}
	}
	return keys
}

func (t *terminal) openInput() {
	// Never consume redirected stdin. A separate console descriptor lets close
	// interrupt the read without closing the process's standard input.
	if !isTerminal(os.Stdin) {
		return
	}
	f, err := openInputFile()
	if err != nil {
		return
	}
	conn, err := f.SyscallConn()
	if err != nil {
		_ = f.Close()
		return
	}
	var state *term.State
	var rawErr error
	err = conn.Control(func(fd uintptr) { state, rawErr = term.MakeRaw(int(fd)) })
	if err != nil || rawErr != nil {
		_ = f.Close()
		return
	}
	input := make(chan []byte)
	stop := make(chan struct{})
	done := make(chan struct{})
	t.input = input
	t.closeInput = func() {
		close(stop)
		_ = conn.Control(func(fd uintptr) { _ = term.Restore(int(fd), state) })
		closeInputFile(f, done)
	}
	go func() {
		defer close(done)
		defer close(input)
		buf := make([]byte, 64)
		for {
			select {
			case <-stop:
				return
			default:
			}
			n, err := readInput(f, buf, stop)
			if n > 0 {
				data := slices.Clone(buf[:n])
				select {
				case input <- data:
				case <-stop:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
}
