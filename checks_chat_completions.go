package iuv

var (
	chatCompletionsBaseline            = baselineCheck(CheckChatCompletionsBaseline, ChatCompletions)
	chatCompletionsStream              = streamCheck(CheckChatCompletionsStream, ChatCompletions)
	chatCompletionsTemperature         = samplingCheck(CheckChatCompletionsTemperature, ChatCompletions, "temperature", 0.3)
	chatCompletionsTopP                = samplingCheck(CheckChatCompletionsTopP, ChatCompletions, "top_p", 0.8)
	chatCompletionsMaxTokens           = tokenCheck(CheckChatCompletionsMaxTokens, ChatCompletions, "max_tokens")
	chatCompletionsMaxCompletionTokens = tokenCheck(CheckChatCompletionsMaxCompletionTokens, ChatCompletions, "max_completion_tokens")
	chatCompletionsStop                = stopCheck(CheckChatCompletionsStop, ChatCompletions, "stop")
	chatCompletionsSystem              = instructionCheck(CheckChatCompletionsSystem, ChatCompletions, "system")
	chatCompletionsN                   = choiceCountCheck()
	chatCompletionsSeed                = seedCheck()
	chatCompletionsPresencePenalty     = acceptanceCheck(CheckChatCompletionsPresencePenalty, ChatCompletions, "presence_penalty",
		"Check presence_penalty acceptance; statistical effects are not verified",
		map[string]any{"presence_penalty": 0.5})
	chatCompletionsFrequencyPenalty = acceptanceCheck(CheckChatCompletionsFrequencyPenalty, ChatCompletions, "frequency_penalty",
		"Check frequency_penalty acceptance; statistical effects are not verified",
		map[string]any{"frequency_penalty": 0.5})
	chatCompletionsLogprobs                  = logprobsCheck()
	chatCompletionsTopLogprobs               = topLogprobsCheck()
	chatCompletionsResponseFormatJSONObject  = jsonObjectCheck()
	chatCompletionsResponseFormatJSONSchema  = jsonSchemaCheck(CheckChatCompletionsResponseFormatJSONSchema, ChatCompletions)
	chatCompletionsStreamOptionsIncludeUsage = streamUsageCheck()
	chatCompletionsTools                     = toolsCheck(CheckChatCompletionsTools, ChatCompletions)
	chatCompletionsToolChoice                = toolChoiceCheck(CheckChatCompletionsToolChoice, ChatCompletions)
	chatCompletionsParallelToolCalls         = parallelToolCallsCheck(CheckChatCompletionsParallelToolCalls, ChatCompletions)
)

var chatCompletionsChecks = []check{
	chatCompletionsBaseline,
	chatCompletionsStream,
	chatCompletionsTemperature,
	chatCompletionsTopP,
	chatCompletionsMaxTokens,
	chatCompletionsMaxCompletionTokens,
	chatCompletionsStop,
	chatCompletionsSystem,
	chatCompletionsN,
	chatCompletionsSeed,
	chatCompletionsPresencePenalty,
	chatCompletionsFrequencyPenalty,
	chatCompletionsLogprobs,
	chatCompletionsTopLogprobs,
	chatCompletionsResponseFormatJSONObject,
	chatCompletionsResponseFormatJSONSchema,
	chatCompletionsStreamOptionsIncludeUsage,
	chatCompletionsTools,
	chatCompletionsToolChoice,
	chatCompletionsParallelToolCalls,
}

func choiceCountCheck() check {
	return check{
		CheckInfo: CheckInfo{
			ID:          CheckChatCompletionsN,
			Protocol:    ChatCompletions,
			Parameter:   "n",
			Description: "Request two response choices",
		},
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
		CheckInfo: CheckInfo{
			ID:          CheckChatCompletionsLogprobs,
			Protocol:    ChatCompletions,
			Parameter:   "logprobs",
			Description: "Check token log probabilities in the response",
		},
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
		CheckInfo: CheckInfo{
			ID:          CheckChatCompletionsTopLogprobs,
			Protocol:    ChatCompletions,
			Parameter:   "top_logprobs",
			Description: "Check alternative token log probabilities; requires logprobs=true",
		},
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
