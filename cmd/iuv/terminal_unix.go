//go:build !windows

package main

import (
	"os"
	"syscall"
	"time"
)

func openInputFile() (*os.File, error) {
	// Some terminals (including /dev/tty on macOS) cannot use Go's file poller.
	// Read them explicitly in nonblocking mode so both input and shutdown work.
	return os.OpenFile("/dev/tty", os.O_RDWR|syscall.O_NONBLOCK, 0)
}

func readInput(f *os.File, buf []byte, stop <-chan struct{}) (int, error) {
	conn, err := f.SyscallConn()
	if err != nil {
		return 0, err
	}
	for {
		var n int
		var readErr error
		if err := conn.Control(func(fd uintptr) { n, readErr = syscall.Read(int(fd), buf) }); err != nil {
			return 0, err
		}
		if readErr == syscall.EINTR {
			continue
		}
		if readErr != syscall.EAGAIN && readErr != syscall.EWOULDBLOCK {
			return n, readErr
		}
		select {
		case <-stop:
			return 0, os.ErrClosed
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func closeInputFile(f *os.File, done <-chan struct{}) {
	_ = f.Close()
	<-done
}

func enableANSI(_ *os.File) (func(), error) {
	return func() {}, nil
}
