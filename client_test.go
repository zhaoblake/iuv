package iuv

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestNewNormalizesServiceRootsAndEndpoints(t *testing.T) {
	for input, want := range map[string]string{
		"https://example.test/":                  "https://example.test/v1",
		"http://example.test:8080/prefix/v2/":    "http://example.test:8080/prefix/v2",
		"https://example.test/chat/completions":  "https://example.test",
		"https://example.test/api/v1/responses/": "https://example.test/api/v1",
		"https://example.test/v1/messages":       "https://example.test/v1",
	} {
		c, err := New(Config{BaseURL: input, Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		if c.cfg.BaseURL != want {
			t.Errorf("New(%q): base URL = %q, want %q", input, c.cfg.BaseURL, want)
		}
	}
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	for _, url := range []string{"", "relative/path", "ftp://example.test", "https://u:p@example.test", "https://example.test?", "https://example.test?q=1", "https://example.test/#fragment"} {
		if _, err := New(Config{BaseURL: url, Model: "m"}); err == nil {
			t.Errorf("accepted URL %q", url)
		}
	}
	for name, modify := range map[string]func(*Config){
		"blank model":          func(c *Config) { c.Model = " \t" },
		"negative timeout":     func(c *Config) { c.Timeout = -1 },
		"negative interval":    func(c *Config) { c.MinInterval = -1 },
		"negative retry delay": func(c *Config) { c.RetryDelay = -1 },
		"negative retries":     func(c *Config) { c.MaxRetries = -1 },
		"excess retries":       func(c *Config) { c.MaxRetries = 11 },
		"negative size":        func(c *Config) { c.MaxResponseBytes = -1 },
		"excess size":          func(c *Config) { c.MaxResponseBytes = 1<<30 + 1 },
		"reserved header":      func(c *Config) { c.Headers = http.Header{"ANTHROPIC-VERSION": {"test"}} },
		"bad header name":      func(c *Config) { c.Headers = http.Header{"bad name": {"test"}} },
		"bad header value":     func(c *Config) { c.Headers = http.Header{"X-Test": {"hi\n"}} },
		"bad key":              func(c *Config) { c.APIKey = "a\x00b" },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := Config{BaseURL: "https://example.test", Model: "m"}
			modify(&cfg)
			if _, err := New(cfg); err == nil {
				t.Fatal("configuration accepted")
			}
		})
	}
}

func TestBaselineRequestDefaults(t *testing.T) {
	const prompt = "Reply with the single word hello."
	messages := []any{map[string]any{"role": "user", "content": prompt}}
	for _, tc := range []struct {
		id       CheckID
		protocol Protocol
		path     string
		payload  map[string]any
	}{
		{CheckChatCompletionsBaseline, ChatCompletions, "/v1/chat/completions", map[string]any{"model": "fixture-model", "messages": messages}},
		{CheckResponsesBaseline, Responses, "/v1/responses", map[string]any{"model": "fixture-model", "input": prompt}},
		{CheckMessagesBaseline, Messages, "/v1/messages", map[string]any{"model": "fixture-model", "messages": messages, "max_tokens": float64(128)}},
	} {
		t.Run(string(tc.protocol), func(t *testing.T) {
			headers := http.Header{"X-Route": {"original"}}
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				p := readPayload(t, r)
				if r.Method != http.MethodPost || r.URL.Path != tc.path || !reflect.DeepEqual(p, tc.payload) {
					t.Errorf("unexpected %s %s: %v", r.Method, r.URL.Path, p)
				}
				if r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Route") != "original" {
					t.Errorf("unexpected headers %v", r.Header)
				}
				if tc.protocol == Messages {
					if r.Header.Get("x-api-key") != "dummy" || r.Header.Get("anthropic-version") != "2023-06-01" || r.Header.Get("Authorization") != "" {
						t.Error("incorrect Messages authentication")
					}
				} else if r.Header.Get("Authorization") != "Bearer dummy" || r.Header.Get("x-api-key") != "" {
					t.Error("incorrect OpenAI authentication")
				}
				serveHello(w, r)
			}, func(c *Config) { c.Headers = headers; c.APIKey = "dummy" })
			headers["X-Route"][0] = "mutated"
			r, err := c.ValidateChecks(t.Context(), []CheckID{tc.id})
			if err != nil || !r.Supports(tc.id) {
				t.Fatalf("report %+v, err %v", r, err)
			}
		})
	}
}

func TestStreamDoesNotRequireReasoningOff(t *testing.T) {
	var streams []bool
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		p := readPayload(t, r)
		if _, ok := p["reasoning_effort"]; ok {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"code":"unsupported_parameter","param":"reasoning_effort"}}`)
			return
		}
		stream, _ := p["stream"].(bool)
		streams = append(streams, stream)
		if !stream {
			serveHello(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, dataFrame(`{"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"hello"},"finish_reason":"stop"}]}`)+dataFrame("[DONE]"))
	})
	r, err := c.ValidateChecks(t.Context(), []CheckID{CheckChatCompletionsStream})
	if err != nil {
		t.Fatal(err)
	}
	stream, ok := r.Find(CheckChatCompletionsStream)
	if !ok || stream.Status != Supported || r.RequestCount != 2 || !reflect.DeepEqual(streams, []bool{false, true}) {
		t.Fatalf("stream requests %v, report %+v", streams, r)
	}
}

func TestTargetFailureAttributionAndRedaction(t *testing.T) {
	for _, tc := range []struct {
		name      string
		code      int
		errorCode string
		status    Status
	}{
		{"invalid value", 422, "invalid_parameter", Unsupported}, {"model missing", 400, "model_not_found", Inconclusive},
		{"quota", 400, "insufficient_quota", Inconclusive}, {"authentication", 401, "unauthorized", Inconclusive},
		{"rate limited", 429, "rate_limit", Inconclusive}, {"server error", 503, "unavailable", Inconclusive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path != "/private-route/chat/completions" || readPayload(t, r)["model"] != "model-private-key" {
					t.Error("redaction must not change the wire request")
				}
				if calls == 1 {
					w.Header().Set("Content-Type", "application/json")
					io.WriteString(w, strings.Replace(chatHello, "hello", "private-generated-text", 1))
					return
				}
				w.WriteHeader(tc.code)
				json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": tc.errorCode, "param": "private-key.private-route.private-bearer", "message": "private-message"}})
			}, func(c *Config) {
				c.BaseURL = "https://fixture.invalid/private-route"
				c.Model = "model-private-key"
				c.APIKey = "private-key"
				c.Headers = http.Header{"X-Route": {"private-route"}, "Authorization": {"Bearer private-bearer"}}
			})
			var events []Event
			r, err := c.ValidateChecks(t.Context(), []CheckID{CheckChatCompletionsSeed}, WithObserver(func(e Event) { events = append(events, e) }))
			if err != nil {
				t.Fatal(err)
			}
			if r.Model != "model-[REDACTED]" || r.BaseURL != "https://fixture.invalid/[REDACTED]" || events[0].Model != r.Model || events[0].BaseURL != r.BaseURL {
				t.Fatal("report and start event must share the redacted probe context")
			}
			result, ok := r.Find(CheckChatCompletionsSeed)
			if !ok || calls != 2 || result.Status != tc.status || len(result.Evidence) != 1 || result.Evidence[0].ErrorCode != tc.errorCode {
				t.Fatalf("calls=%d result=%+v", calls, result)
			}
			data, err := json.Marshal([]any{r, events})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "private-") {
				t.Errorf("private content in report or events: %s", data)
			}
		})
	}
}

func TestResponseBodyLimit(t *testing.T) {
	for _, tc := range []struct {
		size int
		want Status
	}{{len(chatHello), Supported}, {len(chatHello) - 1, Inconclusive}} {
		c := fixtureClient(t, serveHello, func(c *Config) { c.MaxResponseBytes = int64(tc.size) })
		r, err := c.ChatCompletions().ValidateBaseline(t.Context())
		if err != nil || r.Status != tc.want {
			t.Errorf("limit %d: %+v, %v", tc.size, r, err)
		}
	}
}

func TestRetryAfterTooLongDoesNotRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "31")
			w.WriteHeader(429)
		}, func(c *Config) { c.MaxRetries = 2 })
		r, err := c.ValidateChecks(t.Context(), []CheckID{CheckResponsesBaseline})
		if err != nil || r.RequestCount != 1 || r.Results[0].Status != Inconclusive {
			t.Fatalf("report %+v, err %v", r, err)
		}
	})
}

func TestRedirectDoesNotForwardProbe(t *testing.T) {
	calls := 0
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Host != "fixture.invalid" {
			t.Errorf("probe followed redirect to %s", r.URL)
			return
		}
		http.Redirect(w, r, "https://other.invalid/elsewhere", http.StatusTemporaryRedirect)
	}, func(c *Config) { c.APIKey = "fixture-key" })
	result, err := c.ChatCompletions().ValidateBaseline(t.Context())
	if err != nil || calls != 1 || result.Status != Inconclusive || len(result.Evidence) != 1 || result.Evidence[0].HTTPStatus != 307 {
		t.Fatalf("requests %d, result %+v, err %v", calls, result, err)
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRequestTimeoutDoesNotCancelWholeRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, err := New(Config{
			BaseURL: "https://fixture.invalid", Model: "m", MaxRetries: 1, Timeout: time.Second,
			HTTPClient: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				defer r.Body.Close()
				<-r.Context().Done()
				return nil, r.Context().Err()
			})},
		})
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.ValidateChecks(t.Context(), []CheckID{CheckMessagesTopK})
		if err != nil {
			t.Fatal(err)
		}
		baseline := r.Results[0]
		if r.RequestCount != 1 || baseline.Status != Inconclusive || len(baseline.Evidence) != 1 || !strings.Contains(baseline.Evidence[0].Error, "timed out") || r.Results[1].Status != Skipped {
			t.Fatalf("unexpected timeout report: %+v", r)
		}
	})
}
