package iuv

// Find returns a check's result, including an implicit baseline if present.
func (r *Report) Find(check Check) (Result, bool) {
	for _, result := range r.Results {
		if result.Check == check {
			return result, true
		}
	}
	return Result{}, false
}

// AllSupported is true only for a complete report in which every requested
// check demonstrated support. Mere acceptance is not evidence of support.
func (r *Report) AllSupported() bool {
	if !r.Complete {
		return false
	}
	requested := false
	for _, result := range r.Results {
		if result.Requested {
			requested = true
			if result.Status != Supported {
				return false
			}
		}
	}
	return requested
}

// Unverified returns requested results without observed support in catalog order.
// An empty slice does not imply a canceled run completed; use AllSupported for gating.
func (r *Report) Unverified() []Result {
	var out []Result
	for _, result := range r.Results {
		if result.Requested && result.Status != Supported {
			out = append(out, result)
		}
	}
	return out
}
