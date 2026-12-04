package main

import (
	"slices"
	"testing"
)

func TestTextLayoutUsesTerminalCells(t *testing.T) {
	const accented = "e\u0301"
	if got := displayWidth("\x1b[1m模型" + accented + "\x1b[0m"); got != 5 {
		t.Errorf("styled text occupies %d cells, want 5", got)
	}
	if got, want := wrapText(accented+"中文 ok", 3), []string{accented + "中", "文", "ok"}; !slices.Equal(got, want) {
		t.Errorf("wrapped %q, want %q", got, want)
	}
	if got, want := wrapText("界 "+accented, 1), []string{"?", accented}; !slices.Equal(got, want) {
		t.Errorf("wrapped %q, want %q", got, want)
	}
	if got, want := clip("中word", 5), "中..."; got != want {
		t.Errorf("clipped %q, want %q", got, want)
	}
	if got, want := clip(accented+"中文", 4), accented+"..."; got != want {
		t.Errorf("clipped %q, want %q", got, want)
	}
}
