package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/zhaoblake/iuv"
)

// CLI IDs are qualified so names printed by list can be copied unambiguously.
func qualified(protocol iuv.Protocol, check iuv.Check) string {
	return string(protocol) + "." + string(check)
}

func selectChecks(protocol iuv.Protocol, include *string) ([]iuv.Check, error) {
	available := iuv.AllChecks(protocol)
	if include == nil {
		return available, nil
	}
	var checks []iuv.Check
	for value := range strings.SplitSeq(*include, ",") {
		id := strings.TrimSpace(value)
		if id == "" {
			return nil, errors.New("include must not contain empty check IDs")
		}
		prefix, name, ok := strings.Cut(id, ".")
		if !ok || prefix == "" || name == "" {
			return nil, fmt.Errorf("unknown check %q", id)
		}
		if prefix != string(protocol) {
			return nil, fmt.Errorf("check %q belongs to an unselected protocol", id)
		}
		check := iuv.Check(name)
		if !slices.Contains(available, check) {
			return nil, fmt.Errorf("unknown check %q", id)
		}
		checks = append(checks, check)
	}
	return checks, nil
}
