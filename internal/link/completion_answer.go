package link

import "encoding/json"

// CapAnswer fails an answered attempt whose report is larger than limit, the
// coordinator's bound on a request body.
func (r *Completion) CapAnswer(limit int) {
	if r.Output == nil {
		return
	}

	if data, err := json.Marshal(r); err == nil && len(data) > limit {
		r.dropAnswer()
	}
}

// dropAnswer turns the report into a failure that says the answer was too
// large; what the attempt spent stays in it.
func (r *Completion) dropAnswer() {
	r.Outcome, r.Output, r.ErrorCode = "failed", nil, new("output_too_large")
}
