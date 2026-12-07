package main

import (
	"fmt"
	"strings"

	"github.com/zhaoblake/iuv"
)

func (v textView) catalog(checks []iuv.CheckInfo) []string {
	const idIndent = "  "
	var protocols []iuv.Protocol
	groups := make(map[iuv.Protocol][]iuv.CheckInfo)
	var longestID int
	for _, check := range checks {
		if _, seen := groups[check.Protocol]; !seen {
			protocols = append(protocols, check.Protocol)
		}
		groups[check.Protocol] = append(groups[check.Protocol], check)
		longestID = max(longestID, len(qualified(check.Protocol, check.Check)))
	}

	detailColumn := len(idIndent) + longestID + 3
	inline := v.width >= 90 && v.width-detailColumn >= 24
	detailIndent := "    "
	if inline {
		detailIndent = strings.Repeat(" ", detailColumn)
	}
	var lines []string
	for i, protocol := range protocols {
		if i > 0 {
			lines = append(lines, "")
		}
		group := groups[protocol]
		heading := fmt.Sprintf("%s%s%d checks", protocolName(protocol), v.separator(), len(group))
		lines = append(lines, v.prose(heading, styleHeading)...)
		for _, check := range group {
			id := idIndent + cleanCell(qualified(check.Protocol, check.Check)) // Never split or truncate a copyable ID.
			details := v.indent(check.Description, detailIndent, colorText)
			if inline && len(details) > 0 {
				lines = append(lines, id+detailIndent[len(id):]+details[0][detailColumn:])
				details = details[1:]
			} else {
				lines = append(lines, id)
			}
			lines = append(lines, details...)
		}
	}
	return lines
}
