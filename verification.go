package iuv

// Verification describes the scope and evidence of an optional deep check.
// It never includes generated text, response IDs, or supplied metadata values.
type Verification struct {
	Method              string               `json:"method"`
	PolicyVersion       string               `json:"policy_version"`
	Scope               string               `json:"scope"`
	PromptSetVersion    string               `json:"prompt_set_version,omitempty"`
	PlannedSamples      int                  `json:"planned_samples,omitempty"`
	ValidSamples        int                  `json:"valid_samples,omitempty"`
	TestedValues        []float64            `json:"tested_values,omitempty"`
	OmittedParameters   []string             `json:"omitted_parameters,omitempty"`
	Statistics          *StatisticalEvidence `json:"statistics,omitempty"`
	EchoVerified        *bool                `json:"echo_verified,omitempty"`
	PersistenceVerified *bool                `json:"persistence_verified,omitempty"`
	Cleanup             *CleanupEvidence     `json:"cleanup,omitempty"`
}

// StatisticalEvidence reports a fixed-sample, stratified permutation experiment.
// Rates are pairwise agreement probabilities, not independent Bernoulli trials.
type StatisticalEvidence struct {
	ControlRate           float64   `json:"control_rate"`
	TargetRate            float64   `json:"target_rate"`
	EffectSize            float64   `json:"effect_size"`
	PromptEffects         []float64 `json:"prompt_effects"`
	PValue                float64   `json:"p_value"`
	SignificanceThreshold float64   `json:"significance_threshold"`
	Permutations          int       `json:"permutations"`
	Metric                string    `json:"metric"`
}

// CleanupEvidence records deletion separately from the capability verdict.
// UntrackedCreates means a failed/ambiguous POST or invalid ID prevented tracking.
type CleanupEvidence struct {
	Status           string `json:"status"`
	Tracked          int    `json:"tracked"`
	Deleted          int    `json:"deleted"`
	Absent           int    `json:"absent"`
	UntrackedCreates bool   `json:"untracked_creates,omitempty"`
}
