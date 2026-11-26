package iuv

const (
	weatherTool        = "get_weather"
	exchangeTool       = "get_exchange_rate"
	parallelToolPrompt = "Call the " + weatherTool + " tool for today's weather in Shanghai. Call the " + exchangeTool + " tool for the USD to CNY rate. These lookups are independent: request both in this turn, without a text answer."
)

func parallelToolCallsCheck(id CheckID, p Protocol) check {
	control := func(model string) request {
		r := baselineRequest(p, model)
		setCheckPrompt(&r, p, parallelToolPrompt)
		lookup := func(name, description string) map[string]any {
			return functionTool(p, name, description, map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false})
		}
		r.Payload["tools"] = []any{
			lookup(weatherTool, "Get today's weather in Shanghai."),
			lookup(exchangeTool, "Get the current USD to CNY exchange rate."),
		}
		return r
	}
	return check{
		CheckInfo: CheckInfo{
			ID:          id,
			Protocol:    p,
			Parameter:   "parallel_tool_calls",
			Description: "Request two independent lookups with parallel_tool_calls=false; deep mode compares against a control omitting the flag",
		},
		build: func(model string) request {
			r := control(model)
			r.Payload["parallel_tool_calls"] = false
			return r
		},
		evaluate: evaluateParallelToolCalls,
		deep: func(s *checkSession) verdict {
			s.verification("controlled_comparison").PromptSetVersion = "parallel-tools-v1"
			return s.runProbe(control)
		},
	}
}

func calledBothLookups(calls []toolCall) bool {
	var weather, exchange bool
	for _, c := range calls {
		switch c.Name {
		case weatherTool:
			weather = true
		case exchangeTool:
			exchange = true
		default:
			return false
		}
	}
	return weather && exchange
}

func evaluateParallelToolCalls(o observation, control *observation) verdict {
	if !completeToolGeneration(o) {
		return conclude(Inconclusive, "No complete, non-refused target generation was available to count tool calls")
	}
	if len(o.ToolCalls) > 1 {
		return conclude(Ineffective, "The target returned multiple structured calls in one turn despite parallel_tool_calls=false")
	}
	if control == nil {
		return conclude(Accepted, "The target returned at most one call; without a multi-call control the effect of parallel_tool_calls=false is unverified")
	}
	if !completeToolGeneration(*control) {
		return conclude(Inconclusive, "No complete, non-refused control generation was available to count tool calls")
	}
	if !calledBothLookups(control.ToolCalls) {
		return conclude(Accepted, "The unflagged control did not demonstrate both requested lookups in one turn")
	}
	if len(o.ToolCalls) == 1 && (o.ToolCalls[0].Name == weatherTool || o.ToolCalls[0].Name == exchangeTool) {
		return conclude(Supported, "The control called both lookups in one turn; with parallel_tool_calls=false the target called only one of them")
	}
	return conclude(Accepted, "The control called both lookups, but the target did not call either requested tool")
}
