package iuv

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestDeepSamplingExperiments(t *testing.T) {
	// The null fixture always returns A. The other fixtures vary only across
	// seeds or in the high top_p arm, independent of randomized request order.
	for _, tc := range []struct {
		protocol             Protocol
		id                   Check
		param, budget, reply string
		reasoningField       string
		reasoningOff         any
		values               []float64
		repeats              int
		want                 Status
	}{
		{
			protocol: Messages, id: Temperature, param: "temperature", budget: "max_tokens", reply: messagesHello,
			reasoningField: "thinking", reasoningOff: map[string]any{"type": "disabled"},
			values: []float64{1, 0.1}, repeats: 30, want: Inconclusive,
		},
		{
			protocol: Responses, id: TopP, param: "top_p", budget: "max_output_tokens", reply: responsesHello,
			reasoningField: "reasoning", reasoningOff: map[string]any{"effort": "none"},
			values: []float64{1, 0.1}, repeats: 30, want: Supported,
		},
		{
			protocol: ChatCompletions, id: Seed, param: "seed", budget: "max_completion_tokens", reply: chatHello,
			reasoningField: "reasoning_effort", reasoningOff: "none",
			values: []float64{11, 23, 37, 41, 53, 67, 79, 97}, repeats: 5, want: Supported,
		},
	} {
		t.Run(string(tc.id), func(t *testing.T) {
			counts := map[string]map[float64]int{}
			preflight := map[string]int{}
			calls := 0
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				p := readPayload(t, r)
				if calls == 1 {
					if _, ok := p[tc.reasoningField]; ok {
						t.Errorf("baseline unexpectedly includes %s", tc.reasoningField)
					}
					serveHello(w, r)
					return
				}
				if !reflect.DeepEqual(p[tc.reasoningField], tc.reasoningOff) {
					t.Errorf("%s = %v, want %v in every experiment request", tc.reasoningField, p[tc.reasoningField], tc.reasoningOff)
				}
				if p[tc.budget] != float64(256) {
					t.Errorf("%s = %v", tc.budget, p[tc.budget])
				}
				for _, key := range []string{"seed", "temperature", "top_p"} {
					if key == tc.param {
						continue
					}
					if tc.param == "seed" && key == "temperature" {
						if p[key] != float64(1) {
							t.Errorf("seed temperature %v", p[key])
						}
						continue
					}
					if _, ok := p[key]; ok {
						t.Errorf("unrelated %s in %s request", key, tc.id)
					}
				}
				prompt, _ := p["input"].(string)
				if msgs, ok := p["messages"].([]any); ok && len(msgs) == 1 {
					m, _ := msgs[0].(map[string]any)
					prompt, _ = m["content"].(string)
				}
				if prompt == "" {
					t.Error("missing prompt")
				}
				letter := 'A'
				if calls <= 4 {
					if _, ok := p[tc.param]; ok {
						t.Errorf("preflight contains %s", tc.param)
					}
					preflight[prompt]++
				} else {
					v, ok := p[tc.param].(float64)
					if !ok {
						t.Errorf("missing %s", tc.param)
					}
					if counts[prompt] == nil {
						counts[prompt] = map[float64]int{}
					}
					if tc.param == "top_p" && v == 1 {
						letter += rune(counts[prompt][v] % 8)
					}
					if tc.param == "seed" {
						for i, seed := range tc.values {
							if v == seed {
								letter += rune(i)
							}
						}
					}
					counts[prompt][v]++
				}
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, strings.Replace(tc.reply, "hello", string(letter), 1))
			})
			samples := 0
			planned := 3 * len(tc.values) * tc.repeats
			r, err := c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: tc.protocol, Checks: []Check{tc.id}, Deep: true, Observer: func(e Event) {
				if e.Kind == SampleFinished {
					samples++
					if e.Check != tc.id || e.ValidSamples != samples || e.PlannedSamples != planned {
						t.Errorf("sample event %+v", e)
					}
				}
			}})
			if err != nil {
				t.Fatal(err)
			}
			if len(counts) != 3 || len(preflight) != 3 {
				t.Fatalf("expected three prompts, got %d preflight and %d sampled", len(preflight), len(counts))
			}
			for prompt, arms := range counts {
				if preflight[prompt] != 1 {
					t.Errorf("%q preflight count %d", prompt, preflight[prompt])
				}
				for _, value := range tc.values {
					if arms[value] != tc.repeats {
						t.Errorf("%q, %s=%v: count %d", prompt, tc.param, value, arms[value])
					}
				}
			}
			// The baseline and three preflight requests are not experiment samples.
			if want := planned + 4; r.HTTPAttempts != want || calls != want {
				t.Errorf("requests: reported %d, observed %d, want %d", r.HTTPAttempts, calls, want)
			}
			result, ok := r.Find(tc.id)
			if !ok {
				t.Fatalf("missing result for %s", tc.id)
			}
			if result.Status != tc.want {
				t.Errorf("status = %s, want %s: %s", result.Status, tc.want, result.Reason)
			}
			v := result.Verification
			if v == nil || v.Statistics == nil {
				t.Fatal("missing statistical evidence")
			}
			if samples != planned || v.ValidSamples != planned || v.PlannedSamples != planned {
				t.Errorf("samples: %d events, %d/%d reported, want %d", samples, v.ValidSamples, v.PlannedSamples, planned)
			}
			stats := v.Statistics
			switch tc.want {
			case Inconclusive:
				if stats.EffectSize != 0 || stats.PValue != 1 {
					t.Errorf("null fixture: effect = %g, p = %g; want 0, 1", stats.EffectSize, stats.PValue)
				}
			case Supported:
				if !(stats.EffectSize > 0 && stats.PValue <= 0.05) {
					t.Errorf("effect = %g, p = %g; want a positive effect with p <= 0.05", stats.EffectSize, stats.PValue)
				}
			}
		})
	}
}

func TestDeepSamplingStopsEarly(t *testing.T) {
	for _, tc := range []struct {
		name   string
		at     int
		cancel bool
	}{{"invalid preflight", 2, false}, {"changed backend", 6, false}, {"canceled sampling", 6, true}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Content-Type", "application/json")
				body := strings.Replace(chatHello, "hello", "A", 1)
				if calls == tc.at {
					switch {
					case tc.cancel:
						cancel()
					case tc.at == 2:
						body = chatHello
					default:
						body = `{"system_fingerprint":"changed",` + body[1:]
					}
				}
				io.WriteString(w, body)
			})
			r, err := c.Probe(ctx, ProbeRequest{Model: "m", Protocol: ChatCompletions, Checks: []Check{Temperature}, Deep: true})
			if tc.cancel && !errors.Is(err, context.Canceled) || !tc.cancel && err != nil {
				t.Fatalf("err %v", err)
			}
			result, _ := r.Find(Temperature)
			if calls != tc.at || r.HTTPAttempts != calls || result.Status != Inconclusive || result.Verification == nil || result.Verification.Statistics != nil {
				t.Fatalf("stopped after %d requests: %s (%s), %v", calls, result.Status, result.Reason, err)
			}
		})
	}
}

func TestSamplingPreflightRejectionDoesNotSkipOtherChecks(t *testing.T) {
	rejected := 0
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		p := readPayload(t, r)
		if p["reasoning_effort"] == "none" {
			rejected++
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"code":"unsupported_parameter","param":"reasoning_effort"}}`)
			return
		}
		serveHello(w, r)
	})
	r, err := c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: ChatCompletions, Checks: []Check{Temperature, PresencePenalty}, Deep: true})
	if err != nil {
		t.Fatal(err)
	}
	baseline, _ := r.Find(Baseline)
	statistical, _ := r.Find(Temperature)
	penalty, _ := r.Find(PresencePenalty)
	if r.HTTPAttempts != 3 || rejected != 1 || baseline.Status != Supported || statistical.Status != Inconclusive || penalty.Status != Accepted {
		t.Fatalf("expected only the sampling preflight to fail: %d rejected, report %+v", rejected, r)
	}
	v := statistical.Verification
	if v == nil || v.ValidSamples != 0 || v.Statistics != nil {
		t.Fatalf("preflight rejection must not produce samples or statistics: %+v", v)
	}
}

func TestPairwiseAgreement(t *testing.T) {
	for _, tc := range []struct {
		samples []byte
		want    float64
	}{{nil, 0}, {[]byte{0}, 0}, {[]byte{1, 1, 2, 2}, 1.0 / 3}, {[]byte{2, 2, 2}, 1}} {
		t.Run(fmt.Sprint(tc.samples), func(t *testing.T) {
			if got := agreement(tc.samples); got != tc.want {
				t.Errorf("agreement = %v, want %v", got, tc.want)
			}
		})
	}
}
