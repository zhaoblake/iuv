package iuv

func streamCheck(id CheckID, p Protocol) check {
	return check{
		CheckInfo: CheckInfo{
			ID:          id,
			Protocol:    p,
			Parameter:   "stream",
			Description: "Validate SSE streaming and complete termination events",
		},
		build:    func(model string) request { return streamRequest(p, model) },
		evaluate: evaluateStream,
	}
}

func streamRequest(p Protocol, model string) request {
	r := baselineRequest(p, model)
	r.Payload["stream"] = true
	return r
}

func evaluateStream(o observation, _ *observation) verdict {
	if o.Valid && !o.Stream {
		return conclude(Ineffective, "Requested stream=true, but received a valid non-streaming JSON response")
	}
	if o.Stream && o.StreamComplete && o.EventCount > 0 {
		return conclude(Supported, "Observed valid SSE events and complete termination markers")
	}
	return conclude(Inconclusive, "No complete protocol event stream was observed")
}

func streamUsageCheck() check {
	return check{
		CheckInfo: CheckInfo{
			ID:          CheckChatCompletionsStreamOptionsIncludeUsage,
			Protocol:    ChatCompletions,
			Parameter:   "stream_options.include_usage",
			Description: "Verify streaming token usage against a control; requires stream=true",
		},
		control: func(model string) request { return streamRequest(ChatCompletions, model) },
		build: func(model string) request {
			r := streamRequest(ChatCompletions, model)
			r.Payload["stream_options"] = map[string]any{"include_usage": true}
			return r
		},
		evaluate: evaluateStreamUsage,
	}
}

func evaluateStreamUsage(o observation, control *observation) verdict {
	if !o.Stream || !o.StreamComplete {
		return conclude(Inconclusive, "Cannot verify streaming usage without a complete SSE stream")
	}
	if !o.HasUsage {
		return conclude(Ineffective, "Requested include_usage=true, but the complete event stream contains no usage fields")
	}
	if control == nil || !control.Valid || !control.StreamComplete {
		return conclude(Inconclusive, "No valid, complete streaming control is available")
	}
	if control.HasUsage {
		return conclude(Accepted, "Both target and control include usage, so the independent effect of include_usage cannot be verified")
	}
	return conclude(Supported, "The control has no usage; the event stream includes usage when include_usage is set")
}
