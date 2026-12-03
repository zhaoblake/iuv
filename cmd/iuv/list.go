package main

import (
	"errors"
	"flag"
	"io"

	"github.com/zhaoblake/iuv"
)

func list(args []string, stdout, stderr io.Writer) int {
	f := flags("iuv list", stderr)
	protocolFlag := f.String("protocol", "all", "protocols, separated by commas")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	if f.NArg() != 0 {
		return fail(stderr, "list does not accept positional arguments")
	}
	protocols := []iuv.Protocol{iuv.ChatCompletions, iuv.Responses, iuv.Messages}
	if *protocolFlag != "all" {
		var err error
		protocols, err = parseProtocols(*protocolFlag)
		if err != nil {
			return fail(stderr, err.Error())
		}
	}
	selected := make(map[iuv.Protocol]bool, len(protocols))
	for _, protocol := range protocols {
		selected[protocol] = true
	}
	var checks []iuv.CheckInfo
	for _, check := range iuv.Checks() {
		if selected[check.Protocol] {
			checks = append(checks, check)
		}
	}
	if err := writeListTable(stdout, checks); err != nil {
		return fail(stderr, "failed to write results: "+err.Error())
	}
	return 0
}
