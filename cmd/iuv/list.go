package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/zhaoblake/iuv"
)

func list(args []string, stdout, stderr io.Writer) int {
	f := flags("iuv list")
	protocolFlag := f.String("protocol", "all", "`PROTOCOLS`: chat-completions, responses, and messages, separated by commas, or all.")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			listUsage(stderr, f)
			return 0
		}
		return configError(stderr, "list", flagErrorMessage(f, err))
	}
	if f.NArg() != 0 {
		return configError(stderr, "list", "list does not accept positional arguments")
	}
	var selected map[iuv.Protocol]bool
	if *protocolFlag != "all" {
		selected = make(map[iuv.Protocol]bool)
		for part := range strings.SplitSeq(*protocolFlag, ",") {
			protocol, err := parseProtocol(part)
			if err != nil {
				return configError(stderr, "list", err.Error())
			}
			selected[protocol] = true
		}
	}
	var checks []iuv.CheckInfo
	for _, check := range iuv.Catalog() {
		if selected == nil || selected[check.Protocol] {
			checks = append(checks, check)
		}
	}
	if err := writeText(stdout, func(v textView) []string { return v.catalog(checks) }); err != nil {
		return fail(stderr, "Output", "failed to write results: "+err.Error(), "")
	}
	return 0
}
