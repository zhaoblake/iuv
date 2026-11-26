package iuv

var (
	responsesBaseline             = baselineCheck(CheckResponsesBaseline, Responses)
	responsesStream               = streamCheck(CheckResponsesStream, Responses)
	responsesTemperature          = samplingCheck(CheckResponsesTemperature, Responses, "temperature", 0.3)
	responsesTopP                 = samplingCheck(CheckResponsesTopP, Responses, "top_p", 0.8)
	responsesMaxOutputTokens      = tokenCheck(CheckResponsesMaxOutputTokens, Responses, "max_output_tokens")
	responsesInstructions         = instructionCheck(CheckResponsesInstructions, Responses, "instructions")
	responsesTextFormatJSONSchema = jsonSchemaCheck(CheckResponsesTextFormatJSONSchema, Responses)
	responsesReasoningEffort      = acceptanceCheck(CheckResponsesReasoningEffort, Responses, "reasoning.effort",
		"Check reasoning.effort=low acceptance; no inference about internal reasoning",
		map[string]any{"reasoning": map[string]any{"effort": "low"}})
	responsesStore             = storeCheck()
	responsesMetadata          = metadataCheck()
	responsesTools             = toolsCheck(CheckResponsesTools, Responses)
	responsesToolChoice        = toolChoiceCheck(CheckResponsesToolChoice, Responses)
	responsesParallelToolCalls = parallelToolCallsCheck(CheckResponsesParallelToolCalls, Responses)
)

var responsesChecks = []check{
	responsesBaseline,
	responsesStream,
	responsesTemperature,
	responsesTopP,
	responsesMaxOutputTokens,
	responsesInstructions,
	responsesTextFormatJSONSchema,
	responsesReasoningEffort,
	responsesStore,
	responsesMetadata,
	responsesTools,
	responsesToolChoice,
	responsesParallelToolCalls,
}
