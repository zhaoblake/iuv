package iuv

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Exercise the HTTP boundary (including JSON encoding and headers) without sockets.
type fixtureHandler http.HandlerFunc

func (h fixtureHandler) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	if r.Body != nil {
		defer r.Body.Close()
	}
	h(w, r)
	return w.Result(), nil
}

func fixtureClient(t *testing.T, handler fixtureHandler, configure ...func(*Config)) *Client {
	t.Helper()
	cfg := Config{BaseURL: "https://fixture.invalid", Model: "fixture-model", HTTPClient: &http.Client{Transport: handler}}
	for _, f := range configure {
		f(&cfg)
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func readPayload(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		t.Errorf("decode request: %v", err)
	}
	return payload
}

const (
	chatHello      = `{"object":"chat.completion","choices":[{"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}]}`
	responsesHello = `{"object":"response","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hello"}]}]}`
	messagesHello  = `{"type":"message","role":"assistant","content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn"}`
)

func serveHello(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/v1/chat/completions":
		io.WriteString(w, chatHello)
	case "/v1/responses":
		io.WriteString(w, responsesHello)
	case "/v1/messages":
		io.WriteString(w, messagesHello)
	default:
		http.NotFound(w, r)
	}
}
