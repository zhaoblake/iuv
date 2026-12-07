package main

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/zhaoblake/iuv"
)

func TestListGroupsChecks(t *testing.T) {
	for _, tc := range []struct {
		name      string
		flags     []string
		protocols []iuv.Protocol
	}{
		{"default", nil, []iuv.Protocol{iuv.ChatCompletions, iuv.Responses, iuv.Messages}},
		{"explicit all", []string{"--protocol", "all"}, []iuv.Protocol{iuv.ChatCompletions, iuv.Responses, iuv.Messages}},
		{"filtered", []string{"--protocol", "messages, responses,messages"}, []iuv.Protocol{iuv.Responses, iuv.Messages}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			if code := run(append([]string{"list"}, tc.flags...), &out, &stderr); code != 0 || stderr.Len() != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr.String())
			}
			var want, got []string
			for _, protocol := range tc.protocols {
				var ids []string
				for _, check := range iuv.Catalog() {
					if check.Protocol == protocol {
						ids = append(ids, qualified(check.Protocol, check.Check))
					}
				}
				want = append(want, fmt.Sprintf("%s | %d checks", protocolName(protocol), len(ids)))
				want = append(want, ids...)
			}
			for line := range strings.SplitSeq(out.String(), "\n") {
				switch {
				case line == "" || strings.HasPrefix(line, "    "):
				case strings.HasPrefix(line, "  "):
					got = append(got, strings.Fields(line)[0])
				default:
					got = append(got, line)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("groups and IDs = %q, want %q", got, want)
			}
		})
	}
}

func TestCatalogUsesTerminalForeground(t *testing.T) {
	v := textView{width: 100, color: true, unicode: true}
	output := strings.Join(v.catalog(iuv.Catalog()), "\n")
	if !strings.Contains(output, "\x1b[1;39mAnthropic Messages · ") || strings.Contains(output, "\x1b[38;") {
		t.Fatal("the colored catalog should use the terminal's default foreground, with bold headings")
	}
}

func TestCatalogAdaptsToWidth(t *testing.T) {
	catalog := iuv.Catalog()
	matchesDescriptionStart := func(line string) bool {
		text := strings.TrimSpace(line)
		return text != "" && strings.HasPrefix(catalog[0].Description, text)
	}
	for _, width := range []int{80, 100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			lines := (textView{width: width}).catalog(catalog)
			if len(lines) < 3 {
				t.Fatalf("expected a protocol heading and checks, got %q", lines)
			}
			id := "  chat-completions.baseline"
			if width == 80 {
				if lines[1] != id || !strings.HasPrefix(lines[2], "    ") || !matchesDescriptionStart(lines[2]) {
					t.Errorf("want stacked ID and indented description, got %q", lines[:3])
				}
			} else if remainder, ok := strings.CutPrefix(lines[1], id); !ok || !strings.HasPrefix(remainder, "   ") || !matchesDescriptionStart(remainder) {
				t.Errorf("want ID and description directly beneath the protocol, got %q", lines[:2])
			}
			for _, line := range lines {
				if len(line) > width {
					t.Errorf("line exceeds %d columns: %q", width, line)
				}
			}
		})
	}
}

func TestCatalogWrapsDescriptionWithoutLosingWords(t *testing.T) {
	var check iuv.CheckInfo
	for _, candidate := range iuv.Catalog() {
		if candidate.Protocol == iuv.Responses && candidate.Check == iuv.Store {
			check = candidate
			break
		}
	}
	if check.Check == "" {
		t.Fatal("responses.store missing from catalog")
	}
	for _, width := range []int{80, 100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			lines := (textView{width: width}).catalog([]iuv.CheckInfo{check})
			start, indent := 2, 4
			if width >= 90 {
				start, indent = 1, len("  "+qualified(check.Protocol, check.Check)+"   ")
			}
			if len(lines) < start+2 {
				t.Fatalf("expected wrapped description, got %q", lines)
			}
			parts := make([]string, 0, len(lines)-start)
			for i, line := range lines[start:] {
				if len(line) <= indent || len(line) > width || ((width < 90 || i > 0) && !strings.HasPrefix(line, strings.Repeat(" ", indent))) {
					t.Fatalf("wrong width or indentation: %q", line)
				}
				parts = append(parts, line[indent:])
			}
			if got := strings.Join(parts, " "); got != check.Description {
				t.Errorf("description = %q, want %q", got, check.Description)
			}
		})
	}
}

func TestListRejectsFormatFlag(t *testing.T) {
	for _, format := range []string{"text", "markdown", "json"} {
		t.Run(format, func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := run([]string{"list", "--format", format}, &out, &stderr)
			if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "Unknown option.") {
				t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}
