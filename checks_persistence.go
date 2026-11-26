package iuv

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"reflect"
	"strings"
	"time"
)

func storeCheck() check {
	return parameterCheck(CheckResponsesStore, Responses, "store",
		"Check store=false acceptance; deep mode compares stored and unstored responses through retrieval, then cleans up",
		map[string]any{"store": false}, runStore, false)
}

func metadataCheck() check {
	return parameterCheck(CheckResponsesMetadata, Responses, "metadata",
		"Check metadata acceptance; deep mode verifies distinct metadata values through creation and retrieval, then cleans up",
		map[string]any{"metadata": map[string]any{"iuv_probe": "compatibility"}}, runMetadata, false)
}

type responseResource struct {
	id     string
	absent bool
}

type persistenceSession struct {
	*checkSession
	resources []responseResource
	cleanup   *CleanupEvidence
}

func (s *checkSession) persistence() *persistenceSession {
	v := s.verification("roundtrip")
	v.Cleanup = &CleanupEvidence{Status: "pending"}
	return &persistenceSession{checkSession: s, cleanup: v.Cleanup}
}

func (s *persistenceSession) create(phase RequestPhase, store bool, metadata map[string]any) (requestResult, string) {
	req := baselineRequest(Responses, s.client.cfg.Model)
	req.Payload["store"] = store
	if metadata != nil {
		req.Payload["metadata"] = metadata
	}
	r := s.request(phase, req)
	if r.Attempts > 1 || !r.Valid && r.Attempts > 0 && (!r.httpError || r.HTTPStatus >= 500) {
		s.cleanup.UntrackedCreates = true
	}
	id := str(r.Data["id"])
	if str(r.Data["object"]) == "response" && validResponseID(id) {
		for _, resource := range s.resources {
			if resource.id == id {
				r.Valid, r.Error = false, "the server reused a response ID across create requests"
				return r, ""
			}
		}
		s.resources = append(s.resources, responseResource{id: id})
		s.cleanup.Tracked++
	} else if r.Valid {
		s.cleanup.UntrackedCreates = true
		r.Valid, r.Error = false, "the create response has no safe, usable response ID"
	}
	return r, id
}

func responseNotFound(r requestResult) bool {
	if r.HTTPStatus != http.StatusNotFound || !r.httpError || !r.errorJSON || unrelatedFailure(r.observation) {
		return false
	}
	switch strings.ToLower(r.ErrorCode) {
	case "not_found", "resource_not_found", "response_not_found":
		return true
	case "", "invalid_request_error":
		return r.resourceMissing
	default:
		return false
	}
}

func (s *persistenceSession) retrieve(id string) requestResult {
	start := time.Now()
	var r requestResult
	for _, offset := range s.run.options.readbackDelays {
		if err := waitContext(s.ctx, time.Until(start.Add(offset))); err != nil {
			return requestResult{observation: observation{Error: "readback canceled"}}
		}
		r = s.request(ReadbackPhase, request{Method: http.MethodGet, ResponseID: id})
		if !responseNotFound(r) {
			return r
		}
	}
	return r
}

func (s *persistenceSession) finish() {
	// Cancellation stops experiments immediately but leaves a bounded window to
	// delete only IDs observed in this check's own creation responses.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), 10*time.Second)
	defer cancel()
	for _, resource := range s.resources {
		if resource.absent {
			s.cleanup.Absent++
			continue
		}
		r := s.do(ctx, CleanupPhase, request{Method: http.MethodDelete, ResponseID: resource.id})
		if r.Valid {
			s.cleanup.Deleted++
		} else if responseNotFound(r) {
			s.cleanup.Absent++
		}
	}
	s.cleanup.Status = "complete"
	if s.cleanup.Deleted+s.cleanup.Absent != s.cleanup.Tracked || s.cleanup.UntrackedCreates {
		s.cleanup.Status = "incomplete"
	}
}

func storedResponseMatches(created, read requestResult, id string) bool {
	return read.Valid && str(read.Data["id"]) == id && reflect.DeepEqual(created.Data["output"], read.Data["output"])
}

func runStore(s *checkSession) verdict {
	p := s.persistence()
	defer p.finish()
	control, id := p.create(ControlPhase, true, nil)
	if !control.Valid {
		return conclude(Inconclusive, "The store=true control could not be created: "+control.Error)
	}
	if read := p.retrieve(id); !storedResponseMatches(control, read, id) {
		return conclude(Inconclusive, "The store=true control could not be retrieved with matching ID and output; storage behavior cannot be attributed")
	}
	target, id := p.create(TargetPhase, false, nil)
	if !target.Valid {
		return classifyFailure(s.check, target)
	}
	read := p.retrieve(id)
	if responseNotFound(read) {
		for i := range p.resources {
			if p.resources[i].id == id {
				p.resources[i].absent = true
			}
		}
		verified := true
		s.result.Verification.PersistenceVerified = &verified
		return conclude(Supported, "The stored control was retrievable and store=false remained unavailable throughout the readback window; internal retention is not verified")
	}
	if read.Valid && str(read.Data["id"]) == id {
		verified := false
		s.result.Verification.PersistenceVerified = &verified
		return conclude(Ineffective, "A response created with store=false was retrievable by its ID")
	}
	return conclude(Inconclusive, "The store=false readback did not establish a valid matching response or a resource-not-found result")
}

func metadataMatches(o observation, expected map[string]any) bool {
	actual, ok := o.Data["metadata"].(map[string]any)
	if !ok {
		return false
	}
	for key, value := range expected {
		if actual[key] != value {
			return false
		}
	}
	return true
}

func runMetadata(s *checkSession) verdict {
	p := s.persistence()
	defer p.finish()
	control, id := p.create(ControlPhase, true, nil)
	if !control.Valid {
		return conclude(Inconclusive, "The metadata experiment's store=true control could not be created: "+control.Error)
	}
	if read := p.retrieve(id); !storedResponseMatches(control, read, id) {
		return conclude(Inconclusive, "The metadata experiment requires a working storage and retrieval control")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return conclude(Inconclusive, "A unique metadata marker could not be generated")
	}
	marker := hex.EncodeToString(nonce[:])
	echoOK, persistenceOK := true, true
	for i, label := range []string{"\u4e2d\u6587\u6d4b\u8bd5", "second-case"} {
		metadata := map[string]any{"iuv_probe": marker + string(rune('a'+i)), "label": label}
		created, id := p.create(TargetPhase, true, metadata)
		if !created.Valid {
			return classifyFailure(s.check, created)
		}
		if !metadataMatches(created.observation, metadata) {
			echoOK = false
			s.result.Verification.EchoVerified = &echoOK
			return conclude(Ineffective, "The creation response omitted or changed a supplied metadata value")
		}
		s.result.Verification.EchoVerified = &echoOK
		read := p.retrieve(id)
		if !storedResponseMatches(created, read, id) {
			return conclude(Inconclusive, "Metadata was echoed at creation but a matching stored response could not be retrieved")
		}
		if !metadataMatches(read.observation, metadata) {
			persistenceOK = false
			s.result.Verification.PersistenceVerified = &persistenceOK
			return conclude(Ineffective, "The retrieved response omitted or changed a supplied metadata value")
		}
	}
	s.result.Verification.EchoVerified = &echoOK
	s.result.Verification.PersistenceVerified = &persistenceOK
	return conclude(Supported, "Two distinct metadata objects were echoed and retrieved with matching string values and response IDs")
}
