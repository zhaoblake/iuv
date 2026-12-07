package iuv

// Check names a behavior or parameter within the protocol of a ProbeRequest.
// AllChecks lists the checks available for a particular protocol.
type Check string

const (
	Baseline                  Check = "baseline"
	Stream                    Check = "stream"
	Temperature               Check = "temperature"
	TopP                      Check = "top_p"
	MaxTokens                 Check = "max_tokens"
	MaxCompletionTokens       Check = "max_completion_tokens"
	MaxOutputTokens           Check = "max_output_tokens"
	Stop                      Check = "stop"
	StopSequences             Check = "stop_sequences"
	System                    Check = "system"
	Instructions              Check = "instructions"
	N                         Check = "n"
	Seed                      Check = "seed"
	PresencePenalty           Check = "presence_penalty"
	FrequencyPenalty          Check = "frequency_penalty"
	Logprobs                  Check = "logprobs"
	TopLogprobs               Check = "top_logprobs"
	ResponseFormatJSONObject  Check = "response_format.json_object"
	ResponseFormatJSONSchema  Check = "response_format.json_schema"
	TextFormatJSONSchema      Check = "text.format.json_schema"
	StreamOptionsIncludeUsage Check = "stream_options.include_usage"
	Tools                     Check = "tools"
	ToolChoice                Check = "tool_choice"
	ParallelToolCalls         Check = "parallel_tool_calls"
	ReasoningEffort           Check = "reasoning.effort"
	Store                     Check = "store"
	Metadata                  Check = "metadata"
	TopK                      Check = "top_k"
	Thinking                  Check = "thinking"
)
