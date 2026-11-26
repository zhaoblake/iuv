package main

import (
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func openInputFile() (*os.File, error) {
	return os.OpenFile("CONIN$", os.O_RDWR, 0)
}

func readInput(f *os.File, buf []byte, _ <-chan struct{}) (int, error) {
	return f.Read(buf)
}

func closeInputFile(f *os.File, done <-chan struct{}) {
	// File.Close does not interrupt synchronous Windows console reads. Cancel
	// until the reader exits, including a read racing with the stop signal.
	conn, _ := f.SyscallConn()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		_ = conn.Control(func(fd uintptr) { _ = windows.CancelIoEx(windows.Handle(fd), nil) })
		select {
		case <-done:
			_ = f.Close()
			return
		case <-tick.C:
		}
	}
}

func enableANSI(f *os.File) (func(), error) {
	handle := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return nil, err
	}
	if err := windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return nil, err
	}
	return func() { _ = windows.SetConsoleMode(handle, mode) }, nil
}
