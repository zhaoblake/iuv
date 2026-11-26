package iuv

import (
	"context"
	"net/http"
	"time"
)

type runState struct {
	options runOptions
	alpha   float64
}

type checkSession struct {
	ctx    context.Context
	client *Client
	check  check
	emit   func(Event)
	run    *runState
	result *Result
}

func (s *checkSession) do(ctx context.Context, phase RequestPhase, req request) requestResult {
	r := s.client.request(ctx, s.check.Protocol, req, func(e Event) {
		e.CheckID, e.Phase = s.check.ID, phase
		s.emit(e)
	})
	e := s.client.evidence(r.observation, string(phase))
	e.Method = req.Method
	if e.Method == "" {
		e.Method = http.MethodPost
	}
	s.result.Evidence = append(s.result.Evidence, e)
	return r
}

func (s *checkSession) request(phase RequestPhase, req request) requestResult {
	return s.do(s.ctx, phase, req)
}

func (s *checkSession) verification(method string) *Verification {
	v := &Verification{Method: method, PolicyVersion: "deep-v2", Scope: "endpoint_behavior"}
	s.result.Verification = v
	return v
}

func (s *checkSession) sampleFinished() {
	v := s.result.Verification
	v.ValidSamples++
	s.emit(Event{Kind: SampleFinished, Time: time.Now(), CheckID: s.check.ID,
		SamplesCompleted: v.ValidSamples, SamplesTotal: v.PlannedSamples})
}
