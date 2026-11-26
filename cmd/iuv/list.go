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
	format := f.String("format", "table", "output format: table, json, or markdown")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	if f.NArg() != 0 {
		return fail(stderr, "list does not accept positional arguments")
	}
	protocols, err := parseProtocols(*protocolFlag)
	if err != nil {
		return fail(stderr, err.Error())
	}
	if !validFormat(*format) {
		return fail(stderr, "unsupported output format: "+*format)
	}
	selected := make(map[iuv.Protocol]bool, len(protocols))
	for _, protocol := range protocols {
		selected[protocol] = true
	}
	checks := []iuv.CheckInfo{}
	for _, check := range iuv.Checks() {
		if selected[check.Protocol] {
			checks = append(checks, check)
		}
	}
	if *format == "json" {
		err = encodeJSON(stdout, checks)
	} else {
		rows := make([][]string, 0, len(checks))
		for _, check := range checks {
			rows = append(rows, []string{string(check.ID), protocolName(check.Protocol), check.Parameter, check.Description})
		}
		err = renderRows(stdout, *format, []string{"Check ID", "Protocol", "Parameter", "Description"}, rows)
	}
	if err != nil {
		return fail(stderr, "failed to write results: "+err.Error())
	}
	return 0
}
