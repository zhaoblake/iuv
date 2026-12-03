package main

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/zhaoblake/iuv"
)

func TestListTableGroupsChecks(t *testing.T) {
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
				for _, check := range iuv.Checks() {
					if check.Protocol == protocol {
						ids = append(ids, string(check.ID))
					}
				}
				want = append(want, fmt.Sprintf("%s (%d)", protocolName(protocol), len(ids)))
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

func TestRenderListTableAdaptsToWidth(t *testing.T) {
	const descriptionStart = "Validate a non-streaming request"
	for _, width := range []int{80, 100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var out bytes.Buffer
			if err := renderListTable(&out, iuv.Checks(), width); err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(out.String(), "\n")
			id := "  " + string(iuv.CheckChatCompletionsBaseline)
			if width == 80 {
				if lines[1] != id || !strings.HasPrefix(lines[2], "    "+descriptionStart) {
					t.Errorf("want stacked ID and indented description, got %q", lines[1:3])
				}
			} else if remainder, ok := strings.CutPrefix(lines[1], id); !ok || !strings.HasPrefix(remainder, "   ") || !strings.HasPrefix(strings.TrimSpace(remainder), descriptionStart) {
				t.Errorf("want ID and the start of the description on the same line, got %q", lines[1])
			}
			for _, line := range lines {
				if len(line) > width {
					t.Errorf("line exceeds %d columns: %q", width, line)
				}
			}
		})
	}
}

func TestRenderListTableWrapsDescriptionWithoutLosingWords(t *testing.T) {
	var check iuv.CheckInfo
	for _, candidate := range iuv.Checks() {
		if candidate.ID == iuv.CheckResponsesStore {
			check = candidate
			break
		}
	}
	if check.ID == "" {
		t.Fatal("responses.store missing from catalog")
	}
	for _, width := range []int{80, 100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var out bytes.Buffer
			if err := renderListTable(&out, []iuv.CheckInfo{check}, width); err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
			if len(lines) < 3 {
				t.Fatalf("expected wrapped description, got %q", lines)
			}
			start, indent := 2, 4
			if width >= 90 {
				start, indent = 1, len("  "+string(check.ID)+"   ")
			}
			parts := make([]string, 0, len(lines)-start)
			for i, line := range lines[start:] {
				if len(line) <= indent || len(line) > width || (i+start != 1 && !strings.HasPrefix(line, strings.Repeat(" ", indent))) {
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
	for _, format := range []string{"table", "markdown", "json"} {
		t.Run(format, func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := run([]string{"list", "--format", format}, &out, &stderr)
			if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "flag provided but not defined: -format") {
				t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}
