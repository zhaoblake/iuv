package iuv

import "testing"

func TestConstraintEvidence(t *testing.T) {
	text := func(s string) observation { return observation{Valid: true, Text: s, FinishReason: "stop"} }
	usage := func(n int) observation {
		return observation{Valid: true, HasUsage: true, OutputTokens: n, FinishReason: "length"}
	}
	calls := func(names ...string) observation {
		o := observation{Valid: true, FinishReason: "tool_calls"}
		for _, n := range names {
			o.ToolCalls = append(o.ToolCalls, toolCall{Name: n})
		}
		return o
	}
	stream := func(usage bool) observation {
		return observation{Valid: true, Stream: true, StreamComplete: true, HasUsage: usage, EventCount: 2}
	}
	for _, tc := range []struct {
		name            string
		evaluate        func(observation, *observation) verdict
		target, control observation
		want            Status
	}{
		{"limit binding", evaluateTokenLimit, usage(16), usage(17), Supported},
		{"limit exceeded", evaluateTokenLimit, usage(17), usage(25), Ineffective},
		{"control hits same limit", evaluateTokenLimit, usage(16), usage(16), Inconclusive},
		{"missing target usage", evaluateTokenLimit, text("short"), usage(20), Accepted},
		{"stop before marker", evaluateStop, text("IUV_START "), text("IUV_START IUV_STOP IUV_END"), Supported},
		{"stop marker emitted", evaluateStop, text("IUV_STOP"), text("IUV_STOP"), Ineffective},
		{"instruction wins", evaluateInstruction, text("IUV_SYSTEM"), text("IUV_USER"), Supported},
		{"instruction ignored", evaluateInstruction, text("IUV_USER"), text("IUV_USER"), Ineffective},
		{"json object rejects null", evaluateJSONObject, text("null"), text("IUV_PLAIN_TEXT"), Ineffective},
		{"strict schema", evaluateJSONSchema, text(`{"value":"iuv-ok"}`), text("IUV_PLAIN_TEXT"), Supported},
		{"unexpected property", evaluateJSONSchema, text(`{"value":"iuv-ok","x":1}`), text("IUV_PLAIN_TEXT"), Ineffective},
		{"truncated JSON", evaluateJSONSchema, observation{Valid: true, Text: `{"value":`, FinishReason: "length"}, text("IUV_PLAIN_TEXT"), Inconclusive},
		{"stream usage added", evaluateStreamUsage, stream(true), stream(false), Supported},
		{"stream usage absent", evaluateStreamUsage, stream(false), stream(false), Ineffective},
		{"stream usage by default", evaluateStreamUsage, stream(true), stream(true), Accepted},
		{"matching tool", evaluateTools, observation{ToolCalls: []toolCall{{Name: "iuv_echo", Arguments: []byte(`{"value":"iuv-ok"}`)}}}, observation{}, Supported},
		{"wrong tool arguments", evaluateTools, observation{ToolCalls: []toolCall{{Name: "iuv_echo", Arguments: []byte(`{"value":42}`)}}}, observation{}, Accepted},
		{"forced tool", evaluateToolChoice, calls("iuv_echo_b"), calls("iuv_echo_a"), Supported},
		{"mixed forced calls", evaluateToolChoice, calls("iuv_echo_b", "iuv_echo_a"), calls("iuv_echo_a"), Ineffective},
		{"unhelpful control", evaluateToolChoice, calls("iuv_echo_b"), calls("iuv_echo_b"), Inconclusive},
		{"two lookups to one", evaluateParallelToolCalls, calls("get_weather"), calls("get_weather", "get_exchange_rate"), Supported},
		{"single lookup control", evaluateParallelToolCalls, calls("get_weather"), calls("get_weather"), Accepted},
		{"repeated same lookup", evaluateParallelToolCalls, calls("get_weather", "get_weather"), calls("get_weather", "get_exchange_rate"), Ineffective},
		{"refused target", evaluateParallelToolCalls, observation{Valid: true, Refused: true, FinishReason: "completed"}, calls("get_weather", "get_exchange_rate"), Inconclusive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if v := tc.evaluate(tc.target, &tc.control); v.Status != tc.want {
				t.Errorf("verdict %+v, want %s", v, tc.want)
			}
		})
	}
}
