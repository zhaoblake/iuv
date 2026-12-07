package iuv

var chatCompletionsChecks = []check{
	streamCheck(ChatCompletions),
	samplingCheck(Temperature, ChatCompletions, 0.3), samplingCheck(TopP, ChatCompletions, 0.8),
	tokenCheck(MaxTokens, ChatCompletions), tokenCheck(MaxCompletionTokens, ChatCompletions),
	stopCheck(Stop, ChatCompletions), instructionCheck(System, ChatCompletions),
	choiceCountCheck(), seedCheck(),
	acceptanceCheck(PresencePenalty, ChatCompletions, "Check presence_penalty acceptance; statistical effects are not verified", map[string]any{"presence_penalty": 0.5}),
	acceptanceCheck(FrequencyPenalty, ChatCompletions, "Check frequency_penalty acceptance; statistical effects are not verified", map[string]any{"frequency_penalty": 0.5}),
	logprobsCheck(), topLogprobsCheck(), jsonObjectCheck(), jsonSchemaCheck(ResponseFormatJSONSchema, ChatCompletions),
	streamUsageCheck(), toolsCheck(ChatCompletions), toolChoiceCheck(ChatCompletions), parallelToolCallsCheck(ChatCompletions),
}

func choiceCountCheck() check {
	return check{
		name:        N,
		description: "Request two response choices",
		build: func(model string) request {
			r := baselineRequest(ChatCompletions, model)
			r.Payload["n"] = 2
			return r
		},
		evaluate: evaluateChoiceCount,
	}
}

func evaluateChoiceCount(o observation, _ *observation) verdict {
	if o.Choices == 2 {
		return conclude(Supported, "The response returned the two requested choices")
	}
	return conclude(Ineffective, "The number of response choices does not match the requested n=2")
}

func logprobsCheck() check {
	return check{
		name:        Logprobs,
		description: "Check token log probabilities in the response",
		build: func(model string) request {
			r := baselineRequest(ChatCompletions, model)
			r.Payload["logprobs"] = true
			return r
		},
		evaluate: evaluateLogprobs,
	}
}

func evaluateLogprobs(o observation, _ *observation) verdict {
	if o.HasLogprobs {
		return conclude(Supported, "The response includes valid token log probabilities")
	}
	if uninformativeGeneration(o) {
		return conclude(Inconclusive, "Cannot verify logprobs because the output is empty, truncated, or refused")
	}
	return conclude(Ineffective, "Requested logprobs, but the response contains no valid token log probabilities")
}

func topLogprobsCheck() check {
	return check{
		name:        TopLogprobs,
		description: "Check alternative token log probabilities; requires logprobs=true",
		build: func(model string) request {
			r := baselineRequest(ChatCompletions, model)
			r.Payload["logprobs"] = true
			r.Payload["top_logprobs"] = 2
			return r
		},
		evaluate: evaluateTopLogprobs,
	}
}

func evaluateTopLogprobs(o observation, _ *observation) verdict {
	if o.HasTopLogprobs {
		return conclude(Supported, "The response includes valid alternative token log probabilities (requires logprobs=true)")
	}
	if uninformativeGeneration(o) {
		return conclude(Inconclusive, "Cannot verify top_logprobs because the output is empty, truncated, or refused")
	}
	return conclude(Ineffective, "The response does not include valid alternative token log probabilities (requires logprobs=true)")
}
