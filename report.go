package iuv

// Find locates a check result by ID, for example CheckChatCompletionsStream.
func (r *Report) Find(id CheckID) (Result, bool) {
	for _, result := range r.Results {
		if result.ID == id {
			return result, true
		}
	}
	return Result{}, false
}

// Supports returns true only for behavior that was observed, never mere acceptance.
func (r *Report) Supports(id CheckID) bool {
	result, ok := r.Find(id)
	return ok && result.Status == Supported
}
