package iuv

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

const samplesPerArm = 30 // Per prompt in temperature and top_p checks.

// Versioned prompts deliberately admit multiple reasonable answers. Keeping the
// response alphabet small makes repeated outcomes informative at modest budgets.
var samplingPrompts = [...]string{
	"Choose a name for a seaside cafe. Reply with exactly one option letter, A through H, without explanation. A: Tide B: Blue Bay C: Sea Breeze D: White Sail E: Sandbank F: Lighthouse G: Whale Song H: Sunny Harbor",
	"Choose a name for a playful kitten. Reply with exactly one option letter, A through H, without explanation. A: Bean B: Mochi C: Pepper D: Pudding E: Chestnut F: Snowball G: Coco H: Biscuit",
	"Choose a title for a short story. Reply with exactly one option letter, A through H, without explanation. A: The Last Train B: A Letter After Rain C: Midnight Garden D: A Stranger's Map E: The Missing Bell F: Summer Echoes G: The Nameless Street H: A Light in the Window",
}

func samplingCheck(id CheckID, p Protocol, parameter string, basicValue float64) check {
	return parameterCheck(id, p, parameter,
		"Check acceptance; deep mode compares repeated samples with other sampling parameters omitted",
		map[string]any{parameter: basicValue}, runSampling, true)
}

func samplingRequest(p Protocol, model, prompt string) request {
	r := baselineRequest(p, model)
	setCheckPrompt(&r, p, prompt)
	// Request reasoning off for both preflight and every sample. If this
	// template is rejected, only the sampling experiment is inconclusive.
	switch p {
	case ChatCompletions:
		r.Payload["max_completion_tokens"] = 256
		r.Payload["reasoning_effort"] = "none"
	case Responses:
		r.Payload["max_output_tokens"] = 256
		r.Payload["reasoning"] = map[string]any{"effort": "none"}
	case Messages:
		r.Payload["max_tokens"] = 256
		r.Payload["thinking"] = map[string]any{"type": "disabled"}
	}
	return r
}

type backendIdentity struct {
	initialized        bool
	model, fingerprint string
}

func (b *backendIdentity) consistent(o observation) bool {
	model, fingerprint := str(o.Data["model"]), str(o.Data["system_fingerprint"])
	if !b.initialized {
		b.initialized, b.model, b.fingerprint = true, model, fingerprint
	}
	return b.model == model && b.fingerprint == fingerprint
}

func sampleLetter(o observation) (byte, bool) {
	value := strings.TrimSpace(o.Text)
	if !o.Valid || uninformativeGeneration(o) || o.FinishReason == "incomplete" || len(o.ToolCalls) != 0 || len(value) != 1 || value[0] < 'A' || value[0] > 'H' {
		return 0, false
	}
	return value[0] - 'A', true
}

// Preflight checks the exact common template without the parameter under test.
// A token-budget/format failure here cannot be attributed to that parameter.
func (s *checkSession) samplingPreflight(base func(int) request, backend *backendIdentity) *verdict {
	for i := range samplingPrompts {
		r := s.request(PreflightPhase, base(i))
		if _, ok := sampleLetter(r.observation); !ok {
			v := conclude(Inconclusive, "Sampling preflight (with reasoning requested off) failed or did not return one complete A-H answer; parameter effects cannot be attributed")
			if r.Error != "" {
				v.Reason += ": " + r.Error
			}
			return &v
		}
		if !backend.consistent(r.observation) {
			v := conclude(Inconclusive, "The returned model or system fingerprint changed during preflight")
			return &v
		}
	}
	return nil
}

type sampleTask struct{ prompt, slot int }

func samplingSchedule(promptCount, slots int) []sampleTask {
	tasks := make([]sampleTask, 0, promptCount*slots)
	for p := range promptCount {
		for slot := range slots {
			tasks = append(tasks, sampleTask{p, slot})
		}
	}
	rand.Shuffle(len(tasks), func(i, j int) { tasks[i], tasks[j] = tasks[j], tasks[i] })
	return tasks
}

func runSampling(s *checkSession) verdict {
	v := s.verification("statistical")
	v.PromptSetVersion = "sampling-v1"
	v.TestedValues = []float64{1, 0.1}
	v.OmittedParameters = []string{"seed", "top_p"}
	if s.check.Parameter == "top_p" {
		v.OmittedParameters = []string{"seed", "temperature"}
	}
	const slots = 2 * samplesPerArm
	v.PlannedSamples = len(samplingPrompts) * slots
	base := func(i int) request { return samplingRequest(s.check.Protocol, s.client.cfg.Model, samplingPrompts[i]) }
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
		phase, value := ControlPhase, 1.0
		if task.slot >= samplesPerArm {
			phase, value = TargetPhase, 0.1
		}
		r.Payload[s.check.Parameter] = value
		response := s.request(phase, r)
		if !response.Valid {
			return classifyFailure(s.check, response)
		}
		letter, ok := sampleLetter(response.observation)
		if !ok {
			return conclude(Inconclusive, "A sampling request was refused, truncated, or did not return one A-H answer; no replacement samples were collected")
		}
		if !backend.consistent(response.observation) {
			return conclude(Inconclusive, "The returned model or system fingerprint changed during sampling")
		}
		rows[task.prompt][task.slot] = letter
		s.sampleFinished()
	}
	return s.evaluateStatistics(rows, samplingRates, "pairwise_agreement", 0.10, 0)
}

func (s *checkSession) evaluateStatistics(rows [][]byte, rates rateFunction, metric string, minEffect, minTarget float64) verdict {
	c, t, effects := rates(rows)
	p, err := permutationP(s.ctx, rows, t-c, rates)
	if err != nil {
		return conclude(Inconclusive, "Statistical evaluation was canceled")
	}
	s.result.Verification.Statistics = &StatisticalEvidence{
		ControlRate: c, TargetRate: t, EffectSize: t - c, PromptEffects: effects,
		PValue: p, SignificanceThreshold: s.run.alpha, Permutations: permutationCount, Metric: metric,
	}
	positive := 0
	for _, effect := range effects {
		if effect > 0 {
			positive++
		}
	}
	var unmet []string
	if t-c < minEffect {
		unmet = append(unmet, fmt.Sprintf("effect >= %.3f", minEffect))
	}
	if positive < 2 {
		unmet = append(unmet, "positive prompts >= 2")
	}
	if t < minTarget {
		unmet = append(unmet, fmt.Sprintf("within-seed agreement >= %.3f", minTarget))
	}
	if p > s.run.alpha {
		unmet = append(unmet, "p <= alpha")
	}
	status, explanation := Supported, "The fixed-sample experiment observed the expected statistical effect"
	if len(unmet) > 0 {
		status, explanation = Inconclusive, "The fixed-sample experiment did not establish a behavioral effect"
		if c == 1 && t == 1 {
			explanation = "No within-group variation was observed; this agreement test cannot establish a parameter effect"
		}
	}
	controlLabel, targetLabel := "control_agreement", "target_agreement"
	if metric == "within_seed_minus_cross_seed_agreement" {
		controlLabel, targetLabel = "cross_seed_agreement", "within_seed_agreement"
	}
	reason := fmt.Sprintf("%s (%s=%.3f, %s=%.3f, effect=%.3f, positive_prompts=%d/%d, p=%.4f, alpha=%.4f)", explanation, controlLabel, c, targetLabel, t, t-c, positive, len(effects), p, s.run.alpha)
	if len(unmet) > 0 {
		reason += "; unmet criteria: " + strings.Join(unmet, ", ")
	}
	return conclude(status, reason+"; reasoning was requested off; omitted sampling parameters use server defaults")
}
