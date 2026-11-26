package iuv

// CheckID identifies a built-in validation check in selections, events, and reports.
// Use the exported constants; ValidateChecks rejects unknown IDs before execution.
type CheckID string

// Chat Completions check IDs.
const (
	CheckChatCompletionsBaseline                  CheckID = "chat-completions.baseline"
	CheckChatCompletionsStream                    CheckID = "chat-completions.stream"
	CheckChatCompletionsTemperature               CheckID = "chat-completions.temperature"
	CheckChatCompletionsTopP                      CheckID = "chat-completions.top_p"
	CheckChatCompletionsMaxTokens                 CheckID = "chat-completions.max_tokens"
	CheckChatCompletionsMaxCompletionTokens       CheckID = "chat-completions.max_completion_tokens"
	CheckChatCompletionsStop                      CheckID = "chat-completions.stop"
	CheckChatCompletionsSystem                    CheckID = "chat-completions.system"
	CheckChatCompletionsN                         CheckID = "chat-completions.n"
	CheckChatCompletionsSeed                      CheckID = "chat-completions.seed"
	CheckChatCompletionsPresencePenalty           CheckID = "chat-completions.presence_penalty"
	CheckChatCompletionsFrequencyPenalty          CheckID = "chat-completions.frequency_penalty"
	CheckChatCompletionsLogprobs                  CheckID = "chat-completions.logprobs"
	CheckChatCompletionsTopLogprobs               CheckID = "chat-completions.top_logprobs"
	CheckChatCompletionsResponseFormatJSONObject  CheckID = "chat-completions.response_format.json_object"
	CheckChatCompletionsResponseFormatJSONSchema  CheckID = "chat-completions.response_format.json_schema"
	CheckChatCompletionsStreamOptionsIncludeUsage CheckID = "chat-completions.stream_options.include_usage"
	CheckChatCompletionsTools                     CheckID = "chat-completions.tools"
	CheckChatCompletionsToolChoice                CheckID = "chat-completions.tool_choice"
	CheckChatCompletionsParallelToolCalls         CheckID = "chat-completions.parallel_tool_calls"
)

// Responses check IDs.
const (
	CheckResponsesBaseline             CheckID = "responses.baseline"
	CheckResponsesStream               CheckID = "responses.stream"
	CheckResponsesTemperature          CheckID = "responses.temperature"
	CheckResponsesTopP                 CheckID = "responses.top_p"
	CheckResponsesMaxOutputTokens      CheckID = "responses.max_output_tokens"
	CheckResponsesInstructions         CheckID = "responses.instructions"
	CheckResponsesTextFormatJSONSchema CheckID = "responses.text.format.json_schema"
	CheckResponsesReasoningEffort      CheckID = "responses.reasoning.effort"
	CheckResponsesStore                CheckID = "responses.store"
	CheckResponsesMetadata             CheckID = "responses.metadata"
	CheckResponsesTools                CheckID = "responses.tools"
	CheckResponsesToolChoice           CheckID = "responses.tool_choice"
	CheckResponsesParallelToolCalls    CheckID = "responses.parallel_tool_calls"
)

// Messages check IDs.
const (
	CheckMessagesBaseline      CheckID = "messages.baseline"
	CheckMessagesStream        CheckID = "messages.stream"
	CheckMessagesTemperature   CheckID = "messages.temperature"
	CheckMessagesTopP          CheckID = "messages.top_p"
	CheckMessagesMaxTokens     CheckID = "messages.max_tokens"
	CheckMessagesStopSequences CheckID = "messages.stop_sequences"
	CheckMessagesSystem        CheckID = "messages.system"
	CheckMessagesTopK          CheckID = "messages.top_k"
	CheckMessagesThinking      CheckID = "messages.thinking"
	CheckMessagesTools         CheckID = "messages.tools"
	CheckMessagesToolChoice    CheckID = "messages.tool_choice"
)
