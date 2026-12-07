package iuv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func storedReply(id string) string { return `{"id":"` + id + `",` + responsesHello[1:] }
func deletionReply(id string) string {
	return `{"object":"response.deleted","id":"` + id + `","deleted":true}`
}

func TestDeepStoreReadback(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   Status
		absent bool
	}{
		{"resource absent", 404, `{"error":{"type":"invalid_request_error","message":"Response resp_target not found"}}`, Supported, true},
		{"another resource", 404, `{"error":{"type":"invalid_request_error","message":"Response resp_target2 not found"}}`, Inconclusive, false},
		{"missing model", 404, `{"error":{"code":"model_not_found","message":"Response resp_target not found"}}`, Inconclusive, false},
		{"missing route", 404, "route not found", Inconclusive, false},
		{"still retrievable", 200, storedReply("resp_target"), Ineffective, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var trace []string
				c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					id := strings.TrimPrefix(r.URL.Path, "/v1/responses/")
					switch r.Method {
					case "POST":
						p := readPayload(t, r)
						if r.URL.Path != "/v1/responses" {
							t.Errorf("unexpected POST %s", r.URL.Path)
						}
						switch p["store"] {
						case nil:
							id = "baseline"
						case true:
							id = "resp_control"
						case false:
							id = "resp_target"
						default:
							t.Errorf("store = %v", p["store"])
						}
						io.WriteString(w, storedReply(id))
					case "GET":
						if id == "resp_target" {
							w.WriteHeader(tc.status)
							io.WriteString(w, tc.body)
						} else {
							io.WriteString(w, storedReply(id))
						}
					case "DELETE":
						io.WriteString(w, deletionReply(id))
					default:
						t.Errorf("unexpected method %s", r.Method)
					}
					trace = append(trace, r.Method+" "+id)
				})
				r, err := c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: Responses, Checks: []Check{Store}, Deep: true})
				if err != nil {
					t.Fatal(err)
				}
				want := []string{"POST baseline", "POST resp_control", "GET resp_control", "POST resp_target", "GET resp_target"}
				if tc.absent {
					want = append(want, "GET resp_target", "GET resp_target")
				}
				want = append(want, "DELETE resp_control")
				if !tc.absent {
					want = append(want, "DELETE resp_target")
				}
				res, _ := r.Find(Store)
				v := res.Verification
				if !slices.Equal(trace, want) || res.Status != tc.want || r.HTTPAttempts != len(want) || v == nil || v.Cleanup == nil || v.Cleanup.Status != "complete" || v.Cleanup.Tracked != 2 {
					t.Fatalf("trace %v; verdict %s, verification %+v", trace, res.Status, v)
				}
				if tc.want == Inconclusive && v.PersistenceVerified != nil || tc.want != Inconclusive && (v.PersistenceVerified == nil || *v.PersistenceVerified != tc.absent) {
					t.Errorf("incorrect persistence evidence: %+v", v)
				}
			})
		})
	}
}

func TestPersistenceCleansUpAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var deletes []string
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case "POST":
			p := readPayload(t, r)
			if p["store"] == nil {
				serveHello(w, r)
				return
			}
			if p["store"] != true {
				t.Error("target ran without passing control")
			}
			io.WriteString(w, storedReply("owned"))
		case "GET":
			cancel()
			w.WriteHeader(503)
		case "DELETE":
			deletes = append(deletes, r.URL.Path)
			end, ok := r.Context().Deadline()
			if !ok || r.Context().Err() != nil || time.Until(end) > 10*time.Second {
				t.Error("cleanup requires a live, bounded context")
			}
			io.WriteString(w, deletionReply("wrong-id"))
		}
	})
	r, err := c.Probe(ctx, ProbeRequest{Model: "m", Protocol: Responses, Checks: []Check{Store}, Deep: true})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	result, _ := r.Find(Store)
	v := result.Verification
	if result.Status != Inconclusive || !slices.Equal(deletes, []string{"/v1/responses/owned"}) || r.HTTPAttempts != 4 || v == nil || v.Cleanup == nil || v.Cleanup.Status != "incomplete" || v.Cleanup.Deleted != 0 {
		t.Fatalf("deletes %v, verdict %+v", deletes, result)
	}
}

func TestMetadataEchoAndPersistence(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		alterRead, failDelete bool
		want                  Status
		fixtures              int
		cleanup               string
	}{
		{"round trip", false, false, Supported, 3, "complete"},
		{"metadata changed on read", true, false, Ineffective, 2, "complete"},
		{"cleanup failure preserves verdict", false, true, Supported, 3, "incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resources := map[string]map[string]any{}
			markers := map[string]bool{}
			var deleted []string
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				id := strings.TrimPrefix(r.URL.Path, "/v1/responses/")
				var metadata map[string]any
				switch r.Method {
				case "POST":
					p := readPayload(t, r)
					if p["store"] == nil {
						serveHello(w, r)
						return
					}
					if p["store"] != true {
						t.Error("metadata requires storage")
					}
					id = fmt.Sprintf("resp_%d", len(resources))
					metadata, _ = p["metadata"].(map[string]any)
					resources[id] = metadata
					if metadata != nil {
						marker, _ := metadata["iuv_probe"].(string)
						if marker == "" || markers[marker] {
							t.Errorf("missing or reused marker %q", marker)
						}
						markers[marker] = true
					}
				case "GET":
					var ok bool
					metadata, ok = resources[id]
					if !ok {
						t.Errorf("read unknown id %s", id)
					}
					if metadata != nil && tc.alterRead {
						metadata = map[string]any{"iuv_probe": metadata["iuv_probe"], "label": "changed"}
					}
				case "DELETE":
					if _, ok := resources[id]; !ok || slices.Contains(deleted, id) {
						t.Errorf("unexpected cleanup %s", id)
					}
					deleted = append(deleted, id)
					if tc.failDelete {
						w.WriteHeader(503)
					} else {
						io.WriteString(w, deletionReply(id))
					}
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"object": "response", "id": id, "status": "completed", "output": []any{}, "metadata": metadata})
			})
			r, err := c.Probe(t.Context(), ProbeRequest{Model: "m", Protocol: Responses, Checks: []Check{Metadata}, Deep: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(markers) != tc.fixtures-1 {
				t.Errorf("distinct metadata markers = %d, want %d", len(markers), tc.fixtures-1)
			}
			if len(deleted) != tc.fixtures {
				t.Errorf("attempted deletions = %v, want %d", deleted, tc.fixtures)
			}
			// One baseline, then a create, readback, and cleanup per fixture.
			if want := 1 + 3*tc.fixtures; r.HTTPAttempts != want {
				t.Errorf("requests = %d, want %d", r.HTTPAttempts, want)
			}
			res, ok := r.Find(Metadata)
			if !ok {
				t.Fatal("missing metadata result")
			}
			if res.Status != tc.want {
				t.Errorf("status = %s, want %s: %s", res.Status, tc.want, res.Reason)
			}
			v := res.Verification
			if v == nil || v.Cleanup == nil {
				t.Fatal("missing round-trip or cleanup evidence")
			}
			if v.EchoVerified == nil || !*v.EchoVerified {
				t.Error("creation did not verify the metadata echo")
			}
			if want := !tc.alterRead; v.PersistenceVerified == nil || *v.PersistenceVerified != want {
				t.Errorf("readback did not report persistence_verified=%t", want)
			}
			if v.Cleanup.Status != tc.cleanup {
				t.Errorf("cleanup = %q, want %q", v.Cleanup.Status, tc.cleanup)
			}
		})
	}
}
