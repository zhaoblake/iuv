package iuv

var probeSeeds = [...]int{11, 23, 37, 41, 53, 67, 79, 97}

func seedCheck() check {
	return parameterCheck(CheckChatCompletionsSeed, ChatCompletions, "seed",
		"Check seed acceptance; deep mode compares within-seed and cross-seed agreement at temperature=1",
		map[string]any{"seed": 42}, runSeed, true)
}

func runSeed(s *checkSession) verdict {
	v := s.verification("statistical")
	v.PromptSetVersion = "sampling-v1"
	v.OmittedParameters = []string{"top_p"}
	for _, seed := range probeSeeds {
		v.TestedValues = append(v.TestedValues, float64(seed))
	}
	slots := len(probeSeeds) * seedRepeats
	v.PlannedSamples = len(samplingPrompts) * slots
	base := func(i int) request {
		r := samplingRequest(ChatCompletions, s.client.cfg.Model, samplingPrompts[i])
		r.Payload["temperature"] = 1.0
		return r
	}
	var backend backendIdentity
	if failure := s.samplingPreflight(base, &backend); failure != nil {
		return *failure
	}
	rows := make([][]byte, len(samplingPrompts))
	for i := range rows {
		rows[i] = make([]byte, slots)
	}
	for _, task := range samplingSchedule(len(rows), slots) {
		r := base(task.prompt)
		r.Payload["seed"] = probeSeeds[task.slot/seedRepeats]
		response := s.request(TargetPhase, r)
		if !response.Valid {
			return classifyFailure(s.check, response)
		}
		letter, ok := sampleLetter(response.observation)
		if !ok {
			return conclude(Inconclusive, "A seed request was refused, truncated, or did not return one A-H answer; no replacement samples were collected")
		}
		if !backend.consistent(response.observation) {
			return conclude(Inconclusive, "The returned model or system fingerprint changed during seed sampling")
		}
		rows[task.prompt][task.slot] = letter
		s.sampleFinished()
	}
	return s.evaluateStatistics(rows, seedRates, "within_seed_minus_cross_seed_agreement", 0.20, 0.80)
}
