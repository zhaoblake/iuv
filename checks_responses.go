package iuv

var responsesChecks = []check{
	streamCheck(Responses),
	samplingCheck(Temperature, Responses, 0.3),
	samplingCheck(TopP, Responses, 0.8),
	tokenCheck(MaxOutputTokens, Responses),
	instructionCheck(Instructions, Responses),
	jsonSchemaCheck(TextFormatJSONSchema, Responses),
	acceptanceCheck(ReasoningEffort, Responses,
		"Check reasoning.effort=low acceptance; no inference about internal reasoning",
		map[string]any{"reasoning": map[string]any{"effort": "low"}}),
	storeCheck(), metadataCheck(), toolsCheck(Responses), toolChoiceCheck(Responses), parallelToolCallsCheck(Responses),
}
