package iuv

import (
	"context"
	"net/http"
	"slices"
	"testing"
)

// A provider that always replies "hello" accepts valid requests, but supplies no
// evidence for most constraints. In particular, a 200 must not imply support.
func TestPublicCheckMethods(t *testing.T) {
	c := fixtureClient(t, serveHello)
	chat, resp, msg := c.ChatCompletions(), c.Responses(), c.Messages()
	tests := []struct {
		id   CheckID
		run  func(context.Context, ...RunOption) (Result, error)
		want Status
	}{
		{CheckChatCompletionsBaseline, chat.ValidateBaseline, Supported},
		{CheckChatCompletionsStream, chat.ValidateStream, Ineffective},
		{CheckChatCompletionsTemperature, chat.ValidateTemperature, Accepted},
		{CheckChatCompletionsTopP, chat.ValidateTopP, Accepted},
		{CheckChatCompletionsMaxTokens, chat.ValidateMaxTokens, Inconclusive},
		{CheckChatCompletionsMaxCompletionTokens, chat.ValidateMaxCompletionTokens, Inconclusive},
		{CheckChatCompletionsStop, chat.ValidateStop, Inconclusive},
		{CheckChatCompletionsSystem, chat.ValidateSystem, Inconclusive},
		{CheckChatCompletionsN, chat.ValidateN, Ineffective},
		{CheckChatCompletionsSeed, chat.ValidateSeed, Accepted},
		{CheckChatCompletionsPresencePenalty, chat.ValidatePresencePenalty, Accepted},
		{CheckChatCompletionsFrequencyPenalty, chat.ValidateFrequencyPenalty, Accepted},
		{CheckChatCompletionsLogprobs, chat.ValidateLogprobs, Ineffective},
		{CheckChatCompletionsTopLogprobs, chat.ValidateTopLogprobs, Ineffective},
		{CheckChatCompletionsResponseFormatJSONObject, chat.ValidateResponseFormatJSONObject, Inconclusive},
		{CheckChatCompletionsResponseFormatJSONSchema, chat.ValidateResponseFormatJSONSchema, Inconclusive},
		{CheckChatCompletionsStreamOptionsIncludeUsage, chat.ValidateStreamOptionsIncludeUsage, Inconclusive},
		{CheckChatCompletionsTools, chat.ValidateTools, Accepted},
		{CheckChatCompletionsToolChoice, chat.ValidateToolChoice, Inconclusive},
		{CheckChatCompletionsParallelToolCalls, chat.ValidateParallelToolCalls, Accepted},
		{CheckResponsesBaseline, resp.ValidateBaseline, Supported},
		{CheckResponsesStream, resp.ValidateStream, Ineffective},
		{CheckResponsesTemperature, resp.ValidateTemperature, Accepted},
		{CheckResponsesTopP, resp.ValidateTopP, Accepted},
		{CheckResponsesMaxOutputTokens, resp.ValidateMaxOutputTokens, Inconclusive},
		{CheckResponsesInstructions, resp.ValidateInstructions, Inconclusive},
		{CheckResponsesTextFormatJSONSchema, resp.ValidateTextFormatJSONSchema, Inconclusive},
		{CheckResponsesReasoningEffort, resp.ValidateReasoningEffort, Accepted},
		{CheckResponsesStore, resp.ValidateStore, Accepted},
		{CheckResponsesMetadata, resp.ValidateMetadata, Accepted},
		{CheckResponsesTools, resp.ValidateTools, Accepted},
		{CheckResponsesToolChoice, resp.ValidateToolChoice, Inconclusive},
		{CheckResponsesParallelToolCalls, resp.ValidateParallelToolCalls, Accepted},
		{CheckMessagesBaseline, msg.ValidateBaseline, Supported},
		{CheckMessagesStream, msg.ValidateStream, Ineffective},
		{CheckMessagesTemperature, msg.ValidateTemperature, Accepted},
		{CheckMessagesTopP, msg.ValidateTopP, Accepted},
		{CheckMessagesMaxTokens, msg.ValidateMaxTokens, Inconclusive},
		{CheckMessagesStopSequences, msg.ValidateStopSequences, Inconclusive},
		{CheckMessagesSystem, msg.ValidateSystem, Inconclusive},
		{CheckMessagesTopK, msg.ValidateTopK, Accepted},
		{CheckMessagesThinking, msg.ValidateThinking, Accepted},
		{CheckMessagesTools, msg.ValidateTools, Accepted},
		{CheckMessagesToolChoice, msg.ValidateToolChoice, Inconclusive},
	}
	catalog := Checks()
	if len(catalog) != len(tests) {
		t.Fatalf("catalog has %d checks; public method table has %d", len(catalog), len(tests))
	}
	for i, tc := range tests {
		t.Run(string(tc.id), func(t *testing.T) {
			info := catalog[i]
			if info.ID != tc.id || info.Description == "" || string(tc.id) != string(info.Protocol)+"."+info.Parameter {
				t.Fatalf("unexpected catalog entry at %d: %+v", i, info)
			}
			var started []CheckID
			result, err := tc.run(t.Context(), WithObserver(func(e Event) {
				if e.Kind == CheckStarted {
					started = append(started, e.CheckID)
				}
			}))
			wantStarted := []CheckID{CheckID(string(info.Protocol) + ".baseline")}
			if tc.id != wantStarted[0] {
				wantStarted = append(wantStarted, tc.id)
			}
			if err != nil || !slices.Equal(started, wantStarted) || result.ID != tc.id || result.Status != tc.want || len(result.Evidence) == 0 {
				t.Fatalf("started %v, result %+v, error %v; want %v then %s", started, result, err, wantStarted, tc.want)
			}
		})
	}
}

func TestProtocolValidation(t *testing.T) {
	c := fixtureClient(t, serveHello)
	for protocol, validate := range map[Protocol]func(context.Context, ...RunOption) (*Report, error){
		ChatCompletions: c.ChatCompletions().Validate, Responses: c.Responses().Validate, Messages: c.Messages().Validate,
	} {
		t.Run(string(protocol), func(t *testing.T) {
			report, err := validate(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var want, got []CheckID
			for _, info := range Checks() {
				if info.Protocol == protocol {
					want = append(want, info.ID)
				}
			}
			for _, result := range report.Results {
				got = append(got, result.ID)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("results = %v, want %v", got, want)
			}
		})
	}
}

func TestInvalidSelectionOrOptionDoesNotStartRun(t *testing.T) {
	c := fixtureClient(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected request") })
	for _, tc := range []struct {
		name string
		ids  []CheckID
		opt  RunOption
	}{
		{"empty", nil, WithDepth(Basic)},
		{"unknown", []CheckID{CheckMessagesBaseline, "unknown"}, WithDepth(Basic)},
		{"nil option", []CheckID{CheckMessagesBaseline}, nil},
		{"invalid depth", []CheckID{CheckMessagesBaseline}, WithDepth("invalid")},
		{"zero workers", []CheckID{CheckMessagesBaseline}, WithConcurrency(0)},
		{"too many workers", []CheckID{CheckMessagesBaseline}, WithConcurrency(129)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := c.ValidateChecks(t.Context(), tc.ids, WithObserver(func(Event) { t.Error("unexpected event") }), tc.opt)
			if err == nil || r != nil {
				t.Fatalf("report = %+v, err = %v", r, err)
			}
		})
	}
}
