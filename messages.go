package iuv

import "context"

// MessagesValidator validates the Messages protocol for one client.
// Single checks include a fresh baseline and any necessary control requests.
// Provider failures are results; cancellation returns a result and context error.
// It holds no execution state and is safe for concurrent use.
type MessagesValidator struct{ client *Client }

// Messages returns the client's Messages validator.
func (c *Client) Messages() *MessagesValidator {
	return &MessagesValidator{client: c}
}

// Validate runs every covered Messages check, sharing one baseline.
// Provider failures appear in the report; cancellation returns a partial report.
func (v *MessagesValidator) Validate(ctx context.Context, opts ...RunOption) (*Report, error) {
	return v.client.validate(ctx, messagesChecks, opts...)
}

// ValidateBaseline sends one minimal request and validates the response structure.
func (v *MessagesValidator) ValidateBaseline(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesBaseline, opts...)
}

// ValidateStream checks stream=true and complete SSE termination.
func (v *MessagesValidator) ValidateStream(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesStream, opts...)
}

// ValidateTemperature checks acceptance, or repeated-sample effects with WithDepth(Deep).
// Deep requests omit top_p and seed and use the server defaults for those fields.
func (v *MessagesValidator) ValidateTemperature(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesTemperature, opts...)
}

// ValidateTopP checks acceptance, or repeated-sample effects with WithDepth(Deep).
// Deep requests omit temperature and seed and use the server defaults for those fields.
func (v *MessagesValidator) ValidateTopP(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesTopP, opts...)
}

// ValidateMaxTokens checks max_tokens=16 against a control using reported token usage.
func (v *MessagesValidator) ValidateMaxTokens(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesMaxTokens, opts...)
}

// ValidateStopSequences compares stop_sequences behavior with a control.
func (v *MessagesValidator) ValidateStopSequences(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesStopSequences, opts...)
}

// ValidateSystem checks higher-priority system instructions against a conflicting user instruction.
func (v *MessagesValidator) ValidateSystem(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesSystem, opts...)
}

// ValidateTopK checks top_k=20 acceptance; statistical effects are not verified.
func (v *MessagesValidator) ValidateTopK(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesTopK, opts...)
}

// ValidateThinking checks for thinking blocks with max_tokens=2048 and budget_tokens=1024.
func (v *MessagesValidator) ValidateThinking(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesThinking, opts...)
}

// ValidateTools checks for a structured call to the declared tool without executing it.
func (v *MessagesValidator) ValidateTools(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesTools, opts...)
}

// ValidateToolChoice checks forced tool selection against an unforced control.
func (v *MessagesValidator) ValidateToolChoice(ctx context.Context, opts ...RunOption) (Result, error) {
	return v.client.validateOne(ctx, messagesToolChoice, opts...)
}
