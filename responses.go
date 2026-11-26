package iuv

import "context"

// ResponsesValidator validates the Responses protocol for one client.
// Single checks include a fresh baseline and any necessary control requests.
// Provider failures are results; cancellation returns a result and context error.
// It holds no execution state and is safe for concurrent use.
type ResponsesValidator struct{ client *Client }

// Responses returns the client's Responses validator.
func (c *Client) Responses() *ResponsesValidator {
	return &ResponsesValidator{client: c}
}

// Validate runs every covered Responses check, sharing one baseline.
// Provider failures appear in the report; cancellation returns a partial report.
func (v *ResponsesValidator) Validate(ctx context.Context, opts ...RunOption) (*Report, error) {
	return v.client.validate(ctx, responsesChecks, opts...)
}

// ValidateBaseline sends one minimal request and validates the response structure.
func (v *ResponsesValidator) ValidateBaseline(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesBaseline, opts...)
}

// ValidateStream checks stream=true and complete SSE termination.
func (v *ResponsesValidator) ValidateStream(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesStream, opts...)
}

// ValidateTemperature checks acceptance, or repeated-sample effects with WithDepth(Deep).
// Deep requests omit top_p and seed and use the server defaults for those fields.
func (v *ResponsesValidator) ValidateTemperature(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesTemperature, opts...)
}

// ValidateTopP checks acceptance, or repeated-sample effects with WithDepth(Deep).
// Deep requests omit temperature and seed and use the server defaults for those fields.
func (v *ResponsesValidator) ValidateTopP(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesTopP, opts...)
}

// ValidateMaxOutputTokens checks max_output_tokens=16 against a control using reported token usage.
func (v *ResponsesValidator) ValidateMaxOutputTokens(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesMaxOutputTokens, opts...)
}

// ValidateInstructions checks instructions against a conflicting user instruction.
func (v *ResponsesValidator) ValidateInstructions(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesInstructions, opts...)
}

// ValidateTextFormatJSONSchema checks strict text.format JSON schema output against a plain-text control.
func (v *ResponsesValidator) ValidateTextFormatJSONSchema(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesTextFormatJSONSchema, opts...)
}

// ValidateReasoningEffort checks reasoning.effort=low acceptance; internal reasoning is not verified.
func (v *ResponsesValidator) ValidateReasoningEffort(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesReasoningEffort, opts...)
}

// ValidateStore checks acceptance, or storage/retrieval behavior with WithDepth(Deep).
// Deep mode creates temporary responses and attempts bounded cleanup.
func (v *ResponsesValidator) ValidateStore(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesStore, opts...)
}

// ValidateMetadata checks acceptance, or metadata echo and persistence with WithDepth(Deep).
// Deep mode creates temporary responses and attempts bounded cleanup.
func (v *ResponsesValidator) ValidateMetadata(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesMetadata, opts...)
}

// ValidateTools checks for a structured call to the declared tool without executing it.
func (v *ResponsesValidator) ValidateTools(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesTools, opts...)
}

// ValidateToolChoice checks forced tool selection against an unforced control.
func (v *ResponsesValidator) ValidateToolChoice(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesToolChoice, opts...)
}

// ValidateParallelToolCalls requests two independent tools with parallel_tool_calls=false.
// Deep mode adds a control without the flag to verify an observed reduction to one call.
func (v *ResponsesValidator) ValidateParallelToolCalls(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, responsesParallelToolCalls, opts...)
}
