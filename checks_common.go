package iuv

import "strings"

const checkValue = "iuv-ok"

func baselineCheck(p Protocol) check {
	return check{
		name:        Baseline,
		description: "Validate a minimal non-streaming request and the protocol response structure",
		build:       func(model string) request { return baselineRequest(p, model) },
		evaluate: func(observation, *observation) verdict {
			return conclude(Supported, "The minimal non-streaming request returned a valid protocol response")
		},
	}
}

// acceptanceCheck checks request acceptance with explicitly named payload fields.
// Nested fields are supplied as objects rather than inferred from the probe ID.
func acceptanceCheck(name Check, p Protocol, description string, fields map[string]any) check {
	return parameterCheck(name, p, description, fields, nil, false)
}

func parameterCheck(name Check, p Protocol, description string, fields map[string]any, deep func(*checkSession) verdict, statistical bool) check {
	return check{
		name:        name,
		description: description,
		build: func(model string) request {
			r := baselineRequest(p, model)
			for key, value := range fields {
				r.Payload[key] = cloneCheckValue(value)
			}
			return r
		},
		evaluate:    evaluateAcceptance,
		deep:        deep,
		statistical: statistical,
	}
}

func evaluateAcceptance(_ observation, _ *observation) verdict {
	return conclude(Accepted, "The parameter request was accepted; its behavioral effect is not verified")
}

func cloneCheckValue(value any) any {
	// The catalog uses only JSON-compatible literals. Clone containers rather
	// than exposing the maps captured by a check closure to concurrent executions.
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = cloneCheckValue(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = cloneCheckValue(item)
		}
		return out
	case []string:
		return append([]string(nil), v...)
	default:
		return value
	}
}

func checkSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"value": map[string]any{"type": "string", "enum": []string{checkValue}}},
		"required":             []string{"value"},
		"additionalProperties": false,
	}
}

func uninformativeGeneration(o observation) bool {
	switch o.FinishReason {
	case "length", "max_tokens", "max_output_tokens", "content_filter", "refusal":
		return true
	}
	return strings.TrimSpace(o.Text) == "" && len(o.ToolCalls) == 0
}

func conclude(status Status, reason string) verdict { return verdict{Status: status, Reason: reason} }

func array(value any) []any { out, _ := value.([]any); return out }
