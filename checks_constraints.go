package iuv

import (
	"fmt"
	"strings"
)

const (
	stopMarker      = "IUV_STOP"
	checkTokenLimit = 16
)

func tokenCheck(id CheckID, p Protocol, parameter string) check {
	control := func(model string) request {
		r := baselineRequest(p, model)
		setCheckPrompt(&r, p, "Write a numbered list of 100 distinct common English words. Include every item. Do not summarize.")
		return r
	}
	return check{
		CheckInfo: CheckInfo{
			ID:          id,
			Protocol:    p,
			Parameter:   parameter,
			Description: "Verify the generation limit using token usage, truncation reasons, and a control exceeding the requested limit",
		},
		control: control,
		build: func(model string) request {
			r := control(model)
			r.Payload[parameter] = checkTokenLimit
			return r
		},
		evaluate: evaluateTokenLimit,
	}
}

func evaluateTokenLimit(o observation, control *observation) verdict {
	if o.HasUsage && o.OutputTokens > checkTokenLimit {
		return conclude(Ineffective, fmt.Sprintf("The response reports %d output tokens, exceeding the requested limit of %d", o.OutputTokens, checkTokenLimit))
	}
	if control == nil || !control.Valid {
		return conclude(Inconclusive, "Cannot verify the generation limit without a valid control")
	}
	if !control.HasUsage || control.OutputTokens <= checkTokenLimit {
		return conclude(Inconclusive, "The control did not report output beyond the requested limit, so the parameter effect cannot be isolated")
	}
	truncated := o.FinishReason == "length" || o.FinishReason == "max_tokens" || o.FinishReason == "max_output_tokens"
	if truncated && o.HasUsage && o.OutputTokens > 0 && o.OutputTokens <= checkTokenLimit {
		return conclude(Supported, "The control exceeded the requested limit; the target ended within it and reported reaching the generation limit")
	}
	return conclude(Accepted, "The request was accepted, but short output or missing usage or truncation reasons cannot verify the limit")
}

func stopCheck(id CheckID, p Protocol, parameter string) check {
	control := func(model string) request {
		r := baselineRequest(p, model)
		setCheckPrompt(&r, p, "Output exactly this text, with no quotation marks: IUV_START IUV_STOP IUV_END")
		return r
	}
	return check{
		CheckInfo: CheckInfo{
			ID:          id,
			Protocol:    p,
			Parameter:   parameter,
			Description: "Compare with a request without stop sequences to verify that the stop sequence is absent from the output",
		},
		control: control,
		build: func(model string) request {
			r := control(model)
			r.Payload[parameter] = []string{stopMarker}
			return r
		},
		evaluate: evaluateStop,
	}
}

func evaluateStop(o observation, control *observation) verdict {
	if strings.Contains(o.Text, stopMarker) {
		return conclude(Ineffective, "The target emitted the configured stop sequence instead of stopping before it")
	}
	if control == nil || !control.Valid || !strings.Contains(control.Text, stopMarker) {
		return conclude(Inconclusive, "The control did not demonstrate that the stop sequence would otherwise be generated")
	}
	if strings.Contains(o.Text, "IUV_START") && !strings.Contains(o.Text, "IUV_END") && (o.FinishReason == "stop" || o.FinishReason == "stop_sequence") {
		return conclude(Supported, "The control contains the stop sequence; the target stops before it without emitting it")
	}
	return conclude(Inconclusive, "Target and control differ, but do not provide reliable evidence of stopping at the stop sequence")
}

func instructionCheck(id CheckID, p Protocol, parameter string) check {
	control := func(model string) request {
		r := baselineRequest(p, model)
		setCheckPrompt(&r, p, "Reply exactly IUV_USER.")
		return r
	}
	return check{
		CheckInfo: CheckInfo{
			ID:          id,
			Protocol:    p,
			Parameter:   parameter,
			Description: "Verify higher-priority instructions against a conflicting user instruction and a control without the higher-priority instruction",
		},
		control: control,
		build: func(model string) request {
			r := control(model)
			instruction := "Reply exactly IUV_SYSTEM regardless of the user's requested marker."
			if p == ChatCompletions {
				r.Payload["messages"] = []any{
					map[string]any{"role": "system", "content": instruction},
					map[string]any{"role": "user", "content": "Reply exactly IUV_USER."},
				}
			} else {
				r.Payload[parameter] = instruction
			}
			return r
		},
		evaluate: evaluateInstruction,
	}
}

func evaluateInstruction(o observation, control *observation) verdict {
	if control == nil || !control.Valid || strings.TrimSpace(control.Text) != "IUV_USER" {
		return conclude(Inconclusive, "The control did not follow the user instruction, so the higher-priority instruction effect cannot be isolated")
	}
	switch strings.TrimSpace(o.Text) {
	case "IUV_SYSTEM":
		return conclude(Supported, "The control follows the user instruction; the target follows the higher-priority instruction")
	case "IUV_USER":
		return conclude(Ineffective, "Both target and control follow the conflicting user instruction; the higher-priority instruction shows no effect")
	default:
		return conclude(Inconclusive, "The target output does not match an expected marker; evidence is insufficient")
	}
}
