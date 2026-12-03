package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/zhaoblake/iuv"
	"golang.org/x/term"
)

func writeListTable(w io.Writer, checks []iuv.CheckInfo) error {
	width := 100 // Stable layout when stdout is redirected.
	if f, ok := w.(*os.File); ok {
		if columns, _, err := term.GetSize(int(f.Fd())); err == nil && columns > 0 {
			width = columns
		}
	}
	return renderListTable(w, checks, width)
}

func renderListTable(w io.Writer, checks []iuv.CheckInfo, width int) error {
	const idIndent = "  "
	var protocols []iuv.Protocol
	groups := make(map[iuv.Protocol][]iuv.CheckInfo)
	var longestID int
	for _, check := range checks {
		if _, seen := groups[check.Protocol]; !seen {
			protocols = append(protocols, check.Protocol)
		}
		groups[check.Protocol] = append(groups[check.Protocol], check)
		longestID = max(longestID, len(check.ID))
	}

	detailColumn := len(idIndent) + longestID + 3
	inline := width >= 90 && width-detailColumn >= 24
	detailIndent := "    "
	if inline {
		detailIndent = strings.Repeat(" ", detailColumn)
	}
	detailWidth := max(1, width-len(detailIndent))
	var out strings.Builder
	for i, protocol := range protocols {
		if i > 0 {
			out.WriteByte('\n')
		}
		group := groups[protocol]
		fmt.Fprintf(&out, "%s (%d)\n", protocolName(protocol), len(group))

		for _, check := range group {
			id := idIndent + cleanCell(string(check.ID))
			lines := wrapText(check.Description, detailWidth)
			out.WriteString(id) // Keep the full ID intact, even in a very narrow terminal.
			if inline && len(lines) > 0 {
				out.WriteString(detailIndent[len(id):])
				out.WriteString(lines[0])
				lines = lines[1:]
			}
			out.WriteByte('\n')
			for _, line := range lines {
				out.WriteString(detailIndent)
				out.WriteString(line)
				out.WriteByte('\n')
			}
		}
	}
	_, err := io.WriteString(w, out.String())
	return err
}
