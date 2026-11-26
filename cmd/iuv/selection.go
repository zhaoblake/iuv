package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/zhaoblake/iuv"
)

// The CLI resolves names from SDK metadata before opening a terminal display.
// The SDK adds baselines only for protocols that actually have selected checks.
func selectCheckIDs(protocols []iuv.Protocol, include string) ([]iuv.CheckID, error) {
	selected := make(map[iuv.Protocol]bool, len(protocols))
	for _, protocol := range protocols {
		selected[protocol] = true
	}
	catalog := iuv.Checks()
	var ids []iuv.CheckID
	if include == "" {
		for _, item := range catalog {
			if selected[item.Protocol] {
				ids = append(ids, item.ID)
			}
		}
		return ids, nil
	}
	byID := make(map[iuv.CheckID]iuv.CheckInfo, len(catalog))
	for _, item := range catalog {
		byID[item.ID] = item
	}
	for value := range strings.SplitSeq(include, ",") {
		id := iuv.CheckID(strings.TrimSpace(value))
		if id == "" {
			return nil, errors.New("include must not contain empty check IDs")
		}
		item, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("unknown check %q", id)
		}
		if !selected[item.Protocol] {
			return nil, fmt.Errorf("check %q belongs to an unselected protocol", id)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func selectedProtocols(ids []iuv.CheckID) []iuv.Protocol {
	wanted := make(map[iuv.CheckID]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	seen := make(map[iuv.Protocol]bool)
	var protocols []iuv.Protocol
	for _, item := range iuv.Checks() {
		if wanted[item.ID] && !seen[item.Protocol] {
			seen[item.Protocol] = true
			protocols = append(protocols, item.Protocol)
		}
	}
	return protocols
}
