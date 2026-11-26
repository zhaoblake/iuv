package iuv

import (
	"encoding/json"
	"strings"
)

func jsonObjectCheck() check {
	return check{
		CheckInfo: CheckInfo{
			ID:          CheckChatCompletionsResponseFormatJSONObject,
			Protocol:    ChatCompletions,
			Parameter:   "response_format.json_object",
			Description: "Verify JSON format constraints against a plain-text control; schema mode also checks strict structure",
		},
		control: func(model string) request { return jsonControlRequest(ChatCompletions, model) },
		build: func(model string) request {
			r := jsonControlRequest(ChatCompletions, model)
			r.Payload["response_format"] = map[string]any{"type": "json_object"}
			return r
		},
		evaluate: evaluateJSONObject,
	}
}

func jsonSchemaCheck(id CheckID, p Protocol) check {
	parameter := "response_format.json_schema"
	if p == Responses {
		parameter = "text.format.json_schema"
	}
	return check{
		CheckInfo: CheckInfo{
			ID:          id,
			Protocol:    p,
			Parameter:   parameter,
			Description: "Verify JSON format constraints against a plain-text control; schema mode also checks strict structure",
		},
		control: func(model string) request { return jsonControlRequest(p, model) },
		build: func(model string) request {
			r := jsonControlRequest(p, model)
			if p == Responses {
				r.Payload["text"] = map[string]any{
					"format": map[string]any{"type": "json_schema", "name": "iuv_result", "strict": true, "schema": checkSchema()},
				}
			} else {
				r.Payload["response_format"] = map[string]any{
					"type":        "json_schema",
					"json_schema": map[string]any{"name": "iuv_result", "strict": true, "schema": checkSchema()},
				}
			}
			return r
		},
		evaluate: evaluateJSONSchema,
	}
}

func jsonControlRequest(p Protocol, model string) request {
	r := baselineRequest(p, model)
	// Mention JSON as required by some providers, but request plain text so
	// the control distinguishes prompt following from format enforcement.
	setCheckPrompt(&r, p, "This is a JSON formatting test. Reply exactly IUV_PLAIN_TEXT as plain text, without quotes, punctuation, or an object.")
	return r
}

func evaluateJSONObject(o observation, control *observation) verdict {
	_, v := validateJSONObject(o, control)
	return v
}

func evaluateJSONSchema(o observation, control *observation) verdict {
	value, v := validateJSONObject(o, control)
	if v.Status != Supported {
		return v
	}
	if len(value) != 1 || value["value"] != checkValue {
		return conclude(Ineffective, "The response JSON does not satisfy the requested strict schema")
	}
	return v
}

// validateJSONObject checks the shared evidence before any schema constraints.
func validateJSONObject(o observation, control *observation) (map[string]any, verdict) {
	if control == nil || !control.Valid || uninformativeGeneration(*control) || strings.TrimSpace(control.Text) != "IUV_PLAIN_TEXT" {
		return nil, conclude(Inconclusive, "The control did not return the expected plain text, so format constraints cannot be distinguished from prompt effects")
	}
	if uninformativeGeneration(o) || strings.TrimSpace(o.Text) == "" {
		return nil, conclude(Inconclusive, "Cannot verify JSON format because the output is empty, truncated, filtered, or refused")
	}
	var value map[string]any
	if err := json.Unmarshal([]byte(o.Text), &value); err != nil || value == nil {
		return nil, conclude(Ineffective, "The control is plain text, but the target still returned no valid JSON object with the JSON format configured")
	}
	return value, conclude(Supported, "The control is plain text; the target follows the configured JSON format constraints")
}
