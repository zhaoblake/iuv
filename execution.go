package iuv

import (
	"context"
	"strings"
)

func (c *Client) runCheck(ctx context.Context, p check, emit func(Event), run *runState) (result Result) {
	result = Result{ID: p.ID, Protocol: p.Protocol, Parameter: p.Parameter}
	defer func() { result.Reason = c.redact(result.Reason) }()
	if ctx.Err() != nil {
		result.Status = Skipped
		result.Reason = "The run was canceled; no request was sent"
		return
	}
	s := &checkSession{ctx: ctx, client: c, check: p, emit: emit, run: run, result: &result}
	if run.options.depth == Deep && p.deep != nil {
		v := p.deep(s)
		result.Status, result.Reason = v.Status, v.Reason
		if result.Verification != nil && result.Verification.Cleanup != nil && result.Verification.Cleanup.Status == "incomplete" {
			result.Reason += "; cleanup was incomplete or a create outcome could not be tracked"
		}
		return
	}
	v := s.runProbe(p.control)
	result.Status, result.Reason = v.Status, v.Reason
	return
}

// runProbe evaluates the same target with or without a preceding control.
func (s *checkSession) runProbe(buildControl func(string) request) verdict {
	model := s.client.cfg.Model
	var control *observation
	if buildControl != nil {
		o := s.request(ControlPhase, buildControl(model)).observation
		if !o.Valid {
			return conclude(Inconclusive, "The control request failed; the parameter effect cannot be attributed: "+o.Error)
		}
		control = &o
	}
	target := s.request(TargetPhase, s.check.build(model))
	if !target.Valid {
		return classifyFailure(s.check, target)
	}
	return s.check.evaluate(target.observation, control)
}

func classifyFailure(p check, response requestResult) verdict {
	o := response.observation
	v := conclude(Inconclusive, "Cannot determine compatibility: "+o.Error)
	if response.httpError && !unrelatedFailure(o) && p.baseline && (o.HTTPStatus == 404 || o.HTTPStatus == 405 || o.HTTPStatus == 501) {
		return conclude(Unsupported, "The protocol endpoint is unavailable: "+o.Error)
	}
	if response.httpError && !unrelatedFailure(o) && !p.baseline && (o.HTTPStatus == 400 || o.HTTPStatus == 422) {
		// Attribution is to this precise check combination, not every possible value.
		v = conclude(Unsupported, "The baseline passed, but this parameter and value combination was rejected: "+o.Error)
		if o.ErrorParam != "" {
			v.Reason += " (param=" + o.ErrorParam + ")"
		}
	}
	return v
}

// A valid baseline does not make quota, permission or model errors attributable
// to the parameter. Providers sometimes report these with HTTP 400 or 404.
func unrelatedFailure(o observation) bool {
	code := strings.ToLower(o.ErrorCode)
	for _, marker := range []string{"model", "auth", "permission", "access", "api_key", "quota", "rate_limit", "billing", "credit", "balance", "context_length", "content_filter", "safety", "overload", "account"} {
		if strings.Contains(code, marker) {
			return true
		}
	}
	return false
}
