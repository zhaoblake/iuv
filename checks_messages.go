package iuv

var messagesChecks = []check{
	streamCheck(Messages),
	samplingCheck(Temperature, Messages, 0.3), samplingCheck(TopP, Messages, 0.8),
	tokenCheck(MaxTokens, Messages), stopCheck(StopSequences, Messages), instructionCheck(System, Messages),
	acceptanceCheck(TopK, Messages, "Check top_k acceptance; statistical effects are not verified", map[string]any{"top_k": 20}),
	thinkingCheck(), toolsCheck(Messages), toolChoiceCheck(Messages),
}

func thinkingCheck() check {
	return check{
		name:        Thinking,
		description: "Enable thinking with max_tokens=2048; may generate many tokens",
		build: func(model string) request {
			r := baselineRequest(Messages, model)
			r.Payload["max_tokens"] = 2048
			r.Payload["thinking"] = map[string]any{"type": "enabled", "budget_tokens": 1024}
			return r
		},
		evaluate: evaluateThinking,
	}
}

func evaluateThinking(o observation, _ *observation) verdict {
	for _, item := range array(o.Data["content"]) {
		v, _ := item.(map[string]any)
		if v["type"] == "thinking" || v["type"] == "redacted_thinking" {
			return conclude(Supported, "The response includes thinking content blocks; the budget_tokens limit is not verified")
		}
	}
	return conclude(Accepted, "The request was accepted without observed thinking blocks; internal reasoning cannot be verified")
}
