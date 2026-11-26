package iuv

import "context"

// ChatCompletionsValidator validates the Chat Completions protocol for one client.
// Single checks include a fresh baseline and any necessary control requests.
// Provider failures are results; cancellation returns a result and context error.
// It holds no execution state and is safe for concurrent use.
type ChatCompletionsValidator struct{ client *Client }

// ChatCompletions returns the client's Chat Completions validator.
func (c *Client) ChatCompletions() *ChatCompletionsValidator {
	return &ChatCompletionsValidator{client: c}
}

// Validate runs every covered Chat Completions check, sharing one baseline.
// Provider failures appear in the report; cancellation returns a partial report.
func (v *ChatCompletionsValidator) Validate(ctx context.Context, opts ...RunOption) (*Report, error) {
	return v.client.validate(ctx, chatCompletionsChecks, opts...)
}

// ValidateBaseline sends one minimal request and validates the response structure.
func (v *ChatCompletionsValidator) ValidateBaseline(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsBaseline, opts...)
}

// ValidateStream checks stream=true and complete SSE termination.
func (v *ChatCompletionsValidator) ValidateStream(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsStream, opts...)
}

// ValidateTemperature checks acceptance, or repeated-sample effects with WithDepth(Deep).
// Deep requests omit top_p and seed and use the server defaults for those fields.
func (v *ChatCompletionsValidator) ValidateTemperature(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsTemperature, opts...)
}

// ValidateTopP checks acceptance, or repeated-sample effects with WithDepth(Deep).
// Deep requests omit temperature and seed and use the server defaults for those fields.
func (v *ChatCompletionsValidator) ValidateTopP(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsTopP, opts...)
}

// ValidateMaxTokens checks max_tokens=16 against a control using reported token usage.
func (v *ChatCompletionsValidator) ValidateMaxTokens(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsMaxTokens, opts...)
}

// ValidateMaxCompletionTokens checks max_completion_tokens=16 against a control using reported token usage.
func (v *ChatCompletionsValidator) ValidateMaxCompletionTokens(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsMaxCompletionTokens, opts...)
}

// ValidateStop compares stop-sequence behavior with a control.
func (v *ChatCompletionsValidator) ValidateStop(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsStop, opts...)
}

// ValidateSystem checks higher-priority system instructions against a conflicting user instruction.
func (v *ChatCompletionsValidator) ValidateSystem(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsSystem, opts...)
}

// ValidateN checks that n=2 returns two choices.
func (v *ChatCompletionsValidator) ValidateN(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsN, opts...)
}

// ValidateSeed checks acceptance, or within-seed versus cross-seed agreement with WithDepth(Deep).
func (v *ChatCompletionsValidator) ValidateSeed(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsSeed, opts...)
}

// ValidatePresencePenalty checks presence_penalty=0.5 acceptance; statistical effects are not verified.
func (v *ChatCompletionsValidator) ValidatePresencePenalty(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsPresencePenalty, opts...)
}

// ValidateFrequencyPenalty checks frequency_penalty=0.5 acceptance; statistical effects are not verified.
func (v *ChatCompletionsValidator) ValidateFrequencyPenalty(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsFrequencyPenalty, opts...)
}

// ValidateLogprobs checks for valid token log probabilities.
func (v *ChatCompletionsValidator) ValidateLogprobs(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsLogprobs, opts...)
}

// ValidateTopLogprobs checks for valid alternative token log probabilities with logprobs=true.
func (v *ChatCompletionsValidator) ValidateTopLogprobs(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsTopLogprobs, opts...)
}

// ValidateResponseFormatJSONObject checks JSON object output against a plain-text control.
func (v *ChatCompletionsValidator) ValidateResponseFormatJSONObject(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsResponseFormatJSONObject, opts...)
}

// ValidateResponseFormatJSONSchema checks strict JSON schema output against a plain-text control.
func (v *ChatCompletionsValidator) ValidateResponseFormatJSONSchema(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsResponseFormatJSONSchema, opts...)
}

// ValidateStreamOptionsIncludeUsage checks streaming usage against a control without include_usage.
func (v *ChatCompletionsValidator) ValidateStreamOptionsIncludeUsage(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsStreamOptionsIncludeUsage, opts...)
}

// ValidateTools checks for a structured call to the declared tool without executing it.
func (v *ChatCompletionsValidator) ValidateTools(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsTools, opts...)
}

// ValidateToolChoice checks forced tool selection against an unforced control.
func (v *ChatCompletionsValidator) ValidateToolChoice(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsToolChoice, opts...)
}

// ValidateParallelToolCalls requests two independent tools with parallel_tool_calls=false.
// Deep mode adds a control without the flag to verify an observed reduction to one call.
func (v *ChatCompletionsValidator) ValidateParallelToolCalls(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, chatCompletionsParallelToolCalls, opts...)
}
