package iuv

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// CheckInfo describes one catalog entry without exposing its implementation.
type CheckInfo struct {
	Check       Check    `json:"check"`
	Protocol    Protocol `json:"protocol"`
	Description string   `json:"description"`
}

type check struct {
	name        Check
	description string
	build       func(model string) request
	control     func(model string) request
	evaluate    func(target observation, control *observation) verdict
	deep        func(*checkSession) verdict
	statistical bool
}

type checkGroup struct {
	protocol Protocol
	baseline check
	checks   []check
}

var catalog = []checkGroup{
	{ChatCompletions, baselineCheck(ChatCompletions), chatCompletionsChecks},
	{Responses, baselineCheck(Responses), responsesChecks},
	{Messages, baselineCheck(Messages), messagesChecks},
}

func (c check) info(protocol Protocol) CheckInfo {
	return CheckInfo{Check: c.name, Protocol: protocol, Description: c.description}
}

// Catalog returns metadata for all protocols and checks in report order.
func Catalog() []CheckInfo {
	var items []CheckInfo
	for _, group := range catalog {
		items = append(items, group.baseline.info(group.protocol))
		for _, c := range group.checks {
			items = append(items, c.info(group.protocol))
		}
	}
	return items
}

// AllChecks returns every check for protocol in report order, or nil for an unknown protocol.
func AllChecks(protocol Protocol) []Check {
	group := protocolGroup(protocol)
	if group == nil {
		return nil
	}
	names := make([]Check, 1, 1+len(group.checks))
	names[0] = group.baseline.name
	for _, c := range group.checks {
		names = append(names, c.name)
	}
	return names
}

func protocolGroup(protocol Protocol) *checkGroup {
	for i := range catalog {
		if catalog[i].protocol == protocol {
			return &catalog[i]
		}
	}
	return nil
}

type probePlan struct {
	baseline          check
	baselineRequested bool
	checks            []check
}

func (g *checkGroup) plan(names []Check) (probePlan, error) {
	wanted := make(map[Check]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	plan := probePlan{baseline: g.baseline, baselineRequested: names == nil || wanted[Baseline]}
	delete(wanted, Baseline)
	for _, c := range g.checks {
		if wanted[c.name] {
			plan.checks = append(plan.checks, c)
			delete(wanted, c.name)
		}
	}
	for _, name := range names {
		if wanted[name] {
			return probePlan{}, fmt.Errorf("unknown check %q for protocol %q", name, g.protocol)
		}
	}
	return plan, nil
}

// ProbeRequest describes one probe of one model and protocol.
type ProbeRequest struct {
	Model    string
	Protocol Protocol
	// Nil Checks selects Baseline only. A non-nil empty slice is invalid.
	// Duplicates are ignored. Each run shares one baseline.
	Checks []Check
	// Deep enables additional experiments for selected checks that implement them.
	// It can send additional requests and create temporary Responses resources.
	Deep bool
	// Concurrency limits active checks in this call. Zero means one; maximum 128.
	Concurrency int
	// Observer receives events serially within this call and must return promptly.
	// A panic propagates after workers have been canceled and joined.
	Observer func(Event)
}

// Probe checks the selected behaviors. Invalid requests fail before any HTTP request
// or event. Provider verdicts are results, not errors. Cancellation returns a
// partial report and the context error; never use a partial report to enable routes.
func (c *Client) Probe(ctx context.Context, req ProbeRequest) (*Report, error) {
	if strings.TrimSpace(req.Model) == "" {
		return nil, errors.New("model is required")
	}
	group := protocolGroup(req.Protocol)
	if group == nil {
		return nil, fmt.Errorf("unknown protocol %q", req.Protocol)
	}
	if req.Checks != nil && len(req.Checks) == 0 {
		return nil, errors.New("checks must not be empty")
	}
	if req.Concurrency < 0 || req.Concurrency > 128 {
		return nil, errors.New("concurrency must be between 0 and 128")
	}
	if req.Concurrency == 0 {
		req.Concurrency = 1
	}
	plan, err := group.plan(req.Checks)
	if err != nil {
		return nil, err
	}
	return c.execute(ctx, req, plan)
}
