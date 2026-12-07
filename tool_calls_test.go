package iuv

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestStreamedToolCallAssembly(t *testing.T) {
	// A tool's arguments need only be valid JSON after all deltas arrive.
	chatTool := dataFrame(`{"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"function":{"name":"look","arguments":"{\"x\":"}}]}}]}`) +
		dataFrame(`{"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"name":"up","arguments":"1}"}}]},"finish_reason":"tool_calls"}]}`) + dataFrame("[DONE]")
	messageTool := dataFrame(`{"type":"message_start","message":{"type":"message","role":"assistant"}}`) +
		dataFrame(`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","name":"lookup","input":{}}}`) +
		dataFrame(`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"x\":"}}`) +
		dataFrame(`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"1}"}}`) +
		dataFrame(`{"type":"content_block_stop","index":0}`) +
		dataFrame(`{"type":"message_delta","delta":{"stop_reason":"tool_use"}}`) + dataFrame(`{"type":"message_stop"}`)

	for _, tc := range []struct {
		protocol Protocol
		wire     string
	}{{ChatCompletions, chatTool}, {Messages, messageTool}} {
		t.Run(string(tc.protocol), func(t *testing.T) {
			o := parseResponse(tc.protocol, "text/event-stream", []byte(tc.wire), true)
			if !o.Valid || !o.StreamComplete || len(o.ToolCalls) != 1 || o.ToolCalls[0].Name != "lookup" || string(o.ToolCalls[0].Arguments) != `{"x":1}` {
				t.Fatalf("assembled stream: %+v", o)
			}
			invalid := strings.Replace(tc.wire, `"1}"`, `"1"`, 1)
			o = parseResponse(tc.protocol, "text/event-stream", []byte(invalid), true)
			if o.Valid || o.StreamComplete || o.Error == "" {
				t.Errorf("accepted malformed assembled arguments: %+v", o)
			}
		})
	}
}

func TestParallelToolsUsesMatchedControlOnlyInDeepMode(t *testing.T) {
	for _, protocol := range []Protocol{Responses, ChatCompletions} {
		for _, deep := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/deep=%t", protocol, deep), func(t *testing.T) {
				var control, target map[string]any
				c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
					p := readPayload(t, r)
					if _, ok := p["tools"]; !ok {
						serveHello(w, r)
						return
					}
					wantCalls := []string{"get_weather", "get_exchange_rate"}
					names := make([]string, 0, 2)
					tools, _ := p["tools"].([]any)
					for _, raw := range tools {
						tool, _ := raw.(map[string]any)
						if protocol == ChatCompletions {
							tool, _ = tool["function"].(map[string]any)
						}
						name, _ := tool["name"].(string)
						names = append(names, name)
					}
					slices.Sort(names)
					if !slices.Equal(names, []string{"get_exchange_rate", "get_weather"}) {
						t.Errorf("declared tools: %v", names)
					}
					if _, ok := p["tool_choice"]; ok {
						t.Error("parallel experiment forced a tool")
					}
					if flag, ok := p["parallel_tool_calls"]; ok {
						if flag != false {
							t.Errorf("parallel_tool_calls = %v", flag)
						}
						target = p
						wantCalls = wantCalls[:1]
					} else {
						control = p
					}
					writeToolReply(w, protocol, wantCalls)
				})
				r, err := c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: protocol, Checks: []Check{ParallelToolCalls}, Deep: deep})
				if err != nil {
					t.Fatal(err)
				}
				result, _ := r.Find(ParallelToolCalls)
				if target == nil {
					t.Fatal("no flagged request sent")
				}
				if !deep {
					if control != nil || r.HTTPAttempts != 2 || result.Status != Accepted {
						t.Errorf("basic: requests %d, result %+v", r.HTTPAttempts, result)
					}
					return
				}
				delete(target, "parallel_tool_calls")
				if !reflect.DeepEqual(control, target) {
					t.Errorf("requests differ beyond flag: control %v, target %v", control, target)
				}
				if r.HTTPAttempts != 3 || result.Status != Supported || result.Verification == nil || result.Verification.Method != "controlled_comparison" {
					t.Errorf("deep: requests %d, result %+v", r.HTTPAttempts, result)
				}
			})
		}
	}
}

func writeToolReply(w http.ResponseWriter, protocol Protocol, names []string) {
	w.Header().Set("Content-Type", "application/json")
	var calls []map[string]any
	if protocol == Responses {
		for _, name := range names {
			calls = append(calls, map[string]any{"type": "function_call", "name": name, "arguments": "{}"})
		}
		json.NewEncoder(w).Encode(map[string]any{"object": "response", "status": "completed", "output": calls})
		return
	}
	for _, name := range names {
		calls = append(calls, map[string]any{"type": "function", "function": map[string]string{"name": name, "arguments": "{}"}})
	}
	choice := map[string]any{"finish_reason": "tool_calls", "message": map[string]any{"role": "assistant", "tool_calls": calls}}
	json.NewEncoder(w).Encode(map[string]any{"object": "chat.completion", "choices": []any{choice}})
}
