package iuv

import (
	"encoding/json"
	"strings"
)

const (
	toolPrompt       = "Call the iuv_echo tool with value iuv-ok. Do not provide a text answer."
	toolChoiceA      = "iuv_echo_a"
	toolChoiceB      = "iuv_echo_b"
	toolChoicePrompt = "Call the " + toolChoiceA + " tool with value iuv-ok. Do not provide a text answer."
)

func toolsCheck(id CheckID, p Protocol) check {
	return check{
		CheckInfo: CheckInfo{
			ID:          id,
			Protocol:    p,
			Parameter:   "tools",
			Description: "Verify a structured iuv_echo call with arguments matching the declared schema",
		},
		build:    func(model string) request { return toolRequest(p, model, toolPrompt, "iuv_echo") },
		evaluate: evaluateTools,
	}
}

func toolChoiceCheck(id CheckID, p Protocol) check {
	control := func(model string) request { return toolRequest(p, model, toolChoicePrompt, toolChoiceA, toolChoiceB) }
	return check{
		CheckInfo: CheckInfo{
			ID:          id,
			Protocol:    p,
			Parameter:   "tool_choice",
			Description: "Verify that forcing iuv_echo_b overrides a prompt to call iuv_echo_a with both tools declared",
		},
		control: control,
		build: func(model string) request {
			r := control(model)
			setForcedToolChoice(&r, p, toolChoiceB)
			return r
		},
		evaluate: evaluateToolChoice,
	}
}

func toolRequest(p Protocol, model, prompt string, names ...string) request {
	r := baselineRequest(p, model)
	setCheckPrompt(&r, p, prompt)
	tools := make([]any, 0, len(names))
	for _, name := range names {
		tools = append(tools, functionTool(p, name, "Echo a test value.", checkSchema()))
	}
	r.Payload["tools"] = tools
	return r
}

func functionTool(p Protocol, name, description string, schema map[string]any) map[string]any {
	tool := map[string]any{"name": name, "description": description}
	if p == Messages {
		tool["input_schema"] = schema
		return tool
	}
	tool["parameters"] = schema
	if p == ChatCompletions {
		return map[string]any{"type": "function", "function": tool}
	}
	tool["type"] = "function"
	return tool
}

func setForcedToolChoice(r *request, p Protocol, name string) {
	switch p {
	case ChatCompletions:
		r.Payload["tool_choice"] = map[string]any{"type": "function", "function": map[string]any{"name": name}}
	case Responses:
		r.Payload["tool_choice"] = map[string]any{"type": "function", "name": name}
	case Messages:
		r.Payload["tool_choice"] = map[string]any{"type": "tool", "name": name}
	}
}

func hasExpectedToolCall(o observation) bool {
	for _, call := range o.ToolCalls {
		if call.Name != "iuv_echo" {
			continue
		}
		var args map[string]any
		if json.Unmarshal(call.Arguments, &args) == nil && len(args) == 1 && args["value"] == checkValue {
			return true
		}
	}
	return false
}

func evaluateTools(o observation, _ *observation) verdict {
	if hasExpectedToolCall(o) {
		return conclude(Supported, "The response includes the expected tool with arguments matching the schema")
	}
	if uninformativeGeneration(o) {
		return conclude(Inconclusive, "Cannot determine the tool parameter effect because the output is empty, truncated, or refused")
	}
	return conclude(Accepted, "The tools request was accepted, but no valid call to the expected tool was observed")
}

func onlyCalls(calls []toolCall, name string) bool {
	for _, call := range calls {
		if call.Name != name {
			return false
		}
	}
	return len(calls) > 0
}

func completeToolGeneration(o observation) bool {
	if !o.Valid || o.Refused {
		return false
	}
	switch o.FinishReason {
	case "stop", "tool_calls", "completed", "end_turn", "tool_use", "stop_sequence":
		return true
	}
	return false
}

func evaluateToolChoice(o observation, control *observation) verdict {
	if control == nil || !completeToolGeneration(*control) || !onlyCalls(control.ToolCalls, toolChoiceA) {
		return conclude(Inconclusive, "The unforced control did not establish an exclusive selection of iuv_echo_a")
	}
	if !completeToolGeneration(o) || len(o.ToolCalls) == 0 && strings.TrimSpace(o.Text) == "" {
		return conclude(Inconclusive, "No complete, non-refused target generation was available to verify tool_choice")
	}
	if onlyCalls(o.ToolCalls, toolChoiceB) {
		return conclude(Supported, "The unforced control selected only iuv_echo_a; forcing iuv_echo_b switched the selection to that tool")
	}
	return conclude(Ineffective, "Forced iuv_echo_b, but the target made no structured tool call or selected a different tool")
}
