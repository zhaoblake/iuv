package iuv

import (
	"context"
	"errors"
	"fmt"
)

// CheckInfo describes a covered validation item. It contains no executable callbacks.
type CheckInfo struct {
	ID          CheckID  `json:"id"`
	Protocol    Protocol `json:"protocol"`
	Parameter   string   `json:"parameter"`
	Description string   `json:"description"`
}

// Definitions are immutable. Builders return fresh payloads for every request.
type check struct {
	CheckInfo
	baseline    bool
	build       func(model string) request
	control     func(model string) request
	evaluate    func(target observation, control *observation) verdict
	deep        func(*checkSession) verdict
	statistical bool
}

var catalog = func() []check {
	var all []check
	all = append(all, chatCompletionsChecks...)
	all = append(all, responsesChecks...)
	return append(all, messagesChecks...)
}()

// Checks returns an independent metadata catalog in report order.
func Checks() []CheckInfo {
	items := make([]CheckInfo, len(catalog))
	for i, c := range catalog {
		items[i] = c.CheckInfo
	}
	return items
}

// ValidateChecks validates an explicit selection, adding each required protocol
// baseline once. IDs are deduplicated; results follow catalog order. Empty or
// unknown selections fail before events or requests are emitted.
// Provider failures appear in the report; cancellation returns a partial report.
func (c *Client) ValidateChecks(ctx context.Context, ids []CheckID, opts ...RunOption) (*Report, error) {
	checks, err := selectChecks(ids)
	if err != nil {
		return nil, err
	}
	return c.validate(ctx, checks, opts...)
}

func selectChecks(ids []CheckID) ([]check, error) {
	if len(ids) == 0 {
		return nil, errors.New("at least one check is required")
	}
	wanted := make(map[CheckID]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	found := make(map[CheckID]bool, len(wanted))
	protocols := make(map[Protocol]bool)
	for _, c := range catalog {
		if wanted[c.ID] {
			found[c.ID] = true
			protocols[c.Protocol] = true
		}
	}
	for _, id := range ids {
		if !found[id] {
			return nil, fmt.Errorf("unknown check %q", id)
		}
	}
	var selected []check
	for _, c := range catalog {
		if wanted[c.ID] || c.baseline && protocols[c.Protocol] {
			selected = append(selected, c)
		}
	}
	return selected, nil
}

func (c *Client) validateOne(ctx context.Context, item check, opts ...RunOption) (Result, error) {
	checks := []check{item}
	if !item.baseline {
		for _, candidate := range catalog {
			if candidate.Protocol == item.Protocol && candidate.baseline {
				checks = []check{candidate, item}
				break
			}
		}
	}
	report, err := c.validate(ctx, checks, opts...)
	if report == nil {
		return Result{}, err
	}
	result, _ := report.Find(item.ID)
	return result, err
}
