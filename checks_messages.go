package iuv

var (
	messagesBaseline      = baselineCheck(CheckMessagesBaseline, Messages)
	messagesStream        = streamCheck(CheckMessagesStream, Messages)
	messagesTemperature   = samplingCheck(CheckMessagesTemperature, Messages, "temperature", 0.3)
	messagesTopP          = samplingCheck(CheckMessagesTopP, Messages, "top_p", 0.8)
	messagesMaxTokens     = tokenCheck(CheckMessagesMaxTokens, Messages, "max_tokens")
	messagesStopSequences = stopCheck(CheckMessagesStopSequences, Messages, "stop_sequences")
	messagesSystem        = instructionCheck(CheckMessagesSystem, Messages, "system")
	messagesTopK          = acceptanceCheck(CheckMessagesTopK, Messages, "top_k",
		"Check top_k acceptance; statistical effects are not verified",
		map[string]any{"top_k": 20})
	messagesThinking   = thinkingCheck()
	messagesTools      = toolsCheck(CheckMessagesTools, Messages)
	messagesToolChoice = toolChoiceCheck(CheckMessagesToolChoice, Messages)
)

var messagesChecks = []check{
	messagesBaseline,
	messagesStream,
	messagesTemperature,
	messagesTopP,
	messagesMaxTokens,
	messagesStopSequences,
	messagesSystem,
	messagesTopK,
	messagesThinking,
	messagesTools,
	messagesToolChoice,
}

func thinkingCheck() check {
	return check{
		CheckInfo: CheckInfo{
			ID:          CheckMessagesThinking,
			Protocol:    Messages,
			Parameter:   "thinking",
			Description: "Enable thinking with max_tokens=2048; may generate many tokens",
		},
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
