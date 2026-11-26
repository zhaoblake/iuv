package iuv

import (
	"slices"
	"strings"
	"testing"
)

func TestSplitSSE(t *testing.T) {
	for _, newline := range []string{"\n", "\r\n", "\r"} {
		wire := strings.Join([]string{": heartbeat", "id: ignored", "event: first", "data: one", "data: two", "", "data: three", "", ""}, newline)
		events, err := splitSSE([]byte(wire))
		if err != nil || !slices.Equal(events, []sseEvent{{"first", "one\ntwo"}, {"", "three"}}) {
			t.Errorf("newline %q: events %v, error %v", newline, events, err)
		}
	}
	for _, wire := range []string{"", ": heartbeat\n\n", "data: incomplete\n", "data: complete\n\nevent: unfinished\n"} {
		if _, err := splitSSE([]byte(wire)); err == nil {
			t.Errorf("accepted empty or incomplete frame %q", wire)
		}
	}
}

func dataFrame(data string) string { return "data: " + data + "\n\n" }

func TestProtocolEventStreams(t *testing.T) {
	chat := dataFrame(`{"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"he"}}]}`) +
		dataFrame(`{"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"llo"},"finish_reason":"stop"}]}`) +
		dataFrame(`{"object":"chat.completion.chunk","choices":[],"usage":{"completion_tokens":2}}`)
	response := "event: response.created\n" + dataFrame(`{"type":"response.created","response":{"object":"response"}}`) +
		dataFrame(`{"type":"response.output_text.delta","delta":"hello"}`)
	message := dataFrame(`{"type":"message_start","message":{"type":"message","role":"assistant"}}`) +
		dataFrame(`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"he"}}`) +
		dataFrame(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"llo"}}`) +
		dataFrame(`{"type":"content_block_stop","index":0}`) +
		dataFrame(`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`) +
		dataFrame(`{"type":"message_delta","delta":{"stop_reason":null},"usage":{"output_tokens":2}}`)
	for _, tc := range []struct {
		p                        Protocol
		prefix, terminal, finish string
		events                   int
		usage                    bool
	}{
		{ChatCompletions, chat, dataFrame("[DONE]"), "stop", 4, true},
		{Responses, response, dataFrame(`{"type":"response.completed","response":` + responsesHello + `}`), "completed", 3, false},
		{Messages, message, dataFrame(`{"type":"message_stop"}`), "end_turn", 7, true},
	} {
		t.Run(string(tc.p), func(t *testing.T) {
			wire := tc.prefix + tc.terminal
			parse := func(body string) observation {
				return parseResponse(tc.p, "text/event-stream; charset=utf-8", []byte(body), true)
			}
			o := parse(wire)
			if !o.Valid || !o.Stream || !o.StreamComplete || o.EventCount != tc.events || o.Text != "hello" || o.FinishReason != tc.finish || o.HasUsage != tc.usage || tc.usage && o.OutputTokens != 2 {
				t.Fatalf("complete stream: %+v", o)
			}
			for name, body := range map[string]string{"truncated": tc.prefix, "no start": tc.terminal, "trailing data": wire + tc.terminal, "provider error": tc.prefix + dataFrame(`{"type":"error","error":{}}`) + tc.terminal} {
				o := parse(body)
				if o.Valid || o.StreamComplete || o.Error == "" {
					t.Errorf("%s: %+v", name, o)
				}
			}
		})
	}
}

func TestParseProtocolToolCalls(t *testing.T) {
	for _, tc := range []struct {
		protocol Protocol
		body     string
	}{
		{ChatCompletions, `{"object":"chat.completion","choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"type":"function","function":{"name":"lookup","arguments":"{\"x\":1}"}}]}}]}`},
		{Responses, `{"object":"response","status":"completed","output":[{"type":"function_call","name":"lookup","arguments":"{\"x\":1}"}]}`},
		{Messages, `{"type":"message","role":"assistant","stop_reason":"tool_use","content":[{"type":"tool_use","name":"lookup","input":{"x":1}}]}`},
	} {
		t.Run(string(tc.protocol), func(t *testing.T) {
			o := parseResponse(tc.protocol, "application/vnd.fixture+json", []byte(tc.body), false)
			if !o.Valid || len(o.ToolCalls) != 1 || o.ToolCalls[0].Name != "lookup" || string(o.ToolCalls[0].Arguments) != `{"x":1}` {
				t.Fatalf("tool call: %+v", o)
			}
		})
	}
}

func TestInvalidProtocolResponse(t *testing.T) {
	for _, tc := range []struct {
		name        string
		p           Protocol
		media, body string
	}{
		{"wrong media", ChatCompletions, "text/html", chatHello},
		{"truncated JSON", Responses, "application/json", `{"object":`},
		{"error envelope", Responses, "application/json", `{"error":{"code":"model_not_found"}}`},
		{"wrong protocol", Messages, "application/json", chatHello},
		{"missing choices", ChatCompletions, "application/json", `{"object":"chat.completion","choices":[]}`},
		{"wrong role", ChatCompletions, "application/json", strings.Replace(chatHello, "assistant", "user", 1)},
		{"nonterminal", Responses, "application/json", strings.Replace(responsesHello, "completed", "in_progress", 1)},
		{"bad tool arguments", Responses, "application/json", `{"object":"response","status":"completed","output":[{"type":"function_call","name":"lookup","arguments":"not json"}]}`},
		{"invalid block", Messages, "application/json", strings.Replace(messagesHello, `"text":"hello"`, `"text":true`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := parseResponse(tc.p, tc.media, []byte(tc.body), false)
			if o.Valid || o.Error == "" {
				t.Fatalf("observation %+v", o)
			}
		})
	}
}
