package iuv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zhaoblake/iuv/internal/version"
)

func (c *Client) waitSlot(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.mu.Lock()
		delay := time.Until(c.nextRequest)
		if delay <= 0 {
			c.nextRequest = time.Now().Add(c.cfg.MinInterval)
			c.mu.Unlock()
			return nil
		}
		c.mu.Unlock()
		if err := waitContext(ctx, delay); err != nil {
			return err
		}
	}
}

func waitContext(ctx context.Context, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if delay <= 0 {
		return nil
	}
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// requestResult keeps failure classification independent of display text.
type requestResult struct {
	observation
	httpError       bool // A non-2xx response whose body was read completely.
	errorJSON       bool // A JSON error object, required for a resource-not-found verdict.
	resourceMissing bool // A resource-specific message, never retained verbatim.
}

func (c *Client) request(ctx context.Context, protocol Protocol, req request, notify func(Event)) requestResult {
	start := time.Now()
	obs := requestResult{}
	body, err := json.Marshal(req.Payload)
	if err != nil {
		obs.Error = "request could not be JSON encoded"
		return obs
	}
	streaming, _ := req.Payload["stream"].(bool)
	method, path := req.Method, endpointPath(protocol)
	if method == "" {
		method = http.MethodPost
	}
	if method != http.MethodPost {
		if protocol != Responses || (method != http.MethodGet && method != http.MethodDelete) || !validResponseID(req.ResponseID) {
			obs.Error = "invalid response resource request"
			return obs
		}
		path += "/" + req.ResponseID
	}
	for attempt := range c.cfg.MaxRetries + 1 {
		if err := c.waitSlot(ctx); err != nil {
			obs.Error = "request canceled"
			obs.httpError = false
			break
		}
		attemptCtx, cancel := context.WithTimeout(ctx, c.cfg.AttemptTimeout)
		var payload io.Reader
		if method == http.MethodPost {
			payload = bytes.NewReader(body)
		}
		httpReq, err := http.NewRequestWithContext(attemptCtx, method, c.cfg.BaseURL+path, payload)
		if err != nil {
			cancel()
			obs.Error = "request could not be created"
			obs.httpError = false
			break
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "application/json")
		if streaming {
			httpReq.Header.Set("Accept", "text/event-stream")
		}
		httpReq.Header.Set("User-Agent", "iuv/"+version.String())
		if protocol == Messages {
			httpReq.Header.Set("anthropic-version", "2023-06-01")
			if c.cfg.APIKey != "" {
				httpReq.Header.Set("x-api-key", c.cfg.APIKey)
			}
		} else if c.cfg.APIKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		}
		for k, v := range c.cfg.Headers {
			httpReq.Header[http.CanonicalHeaderKey(k)] = append([]string(nil), v...)
		}
		notify(Event{Kind: AttemptStarted, Time: time.Now(), Attempt: attempt + 1})
		resp, err := c.http.Do(httpReq)
		obs = requestResult{observation: observation{Attempts: attempt + 1}}
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				obs.Error = "request timed out"
			} else if ctx.Err() != nil {
				obs.Error = "request canceled"
			} else {
				obs.Error = "HTTP transport failed"
			}
			cancel()
			break
		}
		obs.HTTPStatus = resp.StatusCode
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, c.cfg.MaxResponseBytes+1))
		resp.Body.Close()
		cancel()
		if int64(len(data)) > c.cfg.MaxResponseBytes {
			obs.Error = "response exceeded size limit"
			break
		}
		if readErr != nil {
			obs.Error = "response body could not be fully read"
			break
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			parsed := parseResponse(protocol, resp.Header.Get("Content-Type"), data, streaming)
			if method == http.MethodDelete {
				parsed = parseDeletion(resp.Header.Get("Content-Type"), data, req.ResponseID)
			}
			parsed.HTTPStatus = resp.StatusCode
			parsed.Attempts = attempt + 1
			obs.observation = parsed
			break
		}
		obs.httpError = true
		obs.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		// Error messages may echo keys/prompts: only extract bounded metadata.
		var envelope struct {
			Error struct {
				Code    string `json:"code"`
				Type    string `json:"type"`
				Param   string `json:"param"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &envelope) == nil {
			var shape map[string]json.RawMessage
			if json.Unmarshal(data, &shape) == nil {
				var detail map[string]any
				obs.errorJSON = json.Unmarshal(shape["error"], &detail) == nil && len(detail) > 0
				media, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
				obs.errorJSON = obs.errorJSON && (media == "" || media == "application/json" || strings.HasSuffix(media, "+json"))
			}
			obs.ErrorCode = safeErrorToken(envelope.Error.Code)
			if obs.ErrorCode == "" {
				obs.ErrorCode = safeErrorToken(envelope.Error.Type)
			}
			obs.ErrorParam = safeErrorToken(envelope.Error.Param)
			// Generic invalid_request_error/empty codes are not evidence of absence.
			// Recognize only a bounded message naming this exact response resource;
			// discard its text rather than exposing potentially echoed credentials.
			if method != http.MethodPost && len(envelope.Error.Message) <= 1024 {
				message := strings.ToLower(envelope.Error.Message)
				obs.resourceMissing = strings.Contains(message, "response") && namesResponseID(message, req.ResponseID) &&
					(strings.Contains(message, "not found") || strings.Contains(message, "does not exist") || strings.Contains(message, "not stored"))
			}
		}
		if attempt == c.cfg.MaxRetries || (resp.StatusCode != 429 && resp.StatusCode < 500) {
			break
		}
		delay := c.cfg.RetryDelay
		for i := 0; i < attempt && delay < 30*time.Second; i++ {
			delay *= 2
		}
		if delay > 30*time.Second {
			delay = 30 * time.Second
		}
		if retry := retryAfter(resp.Header.Get("Retry-After")); retry > 30*time.Second {
			break
		} else if retry > delay {
			delay = retry
		}
		at := time.Now()
		notify(Event{Kind: RetryScheduled, Time: at, Attempt: attempt + 1, HTTPStatus: resp.StatusCode, RetryAt: at.Add(delay)})
		if err := waitContext(ctx, time.Until(at.Add(delay))); err != nil {
			obs.Error = "request canceled during retry"
			obs.httpError = false
			break
		}
	}
	obs.FinishReason = safeErrorToken(obs.FinishReason)
	obs.LatencyMS = time.Since(start).Milliseconds()
	return obs
}

func safeErrorToken(s string) string {
	if len(s) > 80 {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_.-[]", r)) {
			return ""
		}
	}
	return s
}

func retryAfter(value string) time.Duration {
	var delay time.Duration
	if n, err := strconv.Atoi(value); err == nil {
		if n > 86400 {
			n = 86400
		}
		if n > 0 {
			delay = time.Duration(n) * time.Second
		}
	} else if t, err := http.ParseTime(value); err == nil {
		delay = time.Until(t)
	}
	if delay < 0 {
		delay = 0
	}
	return delay
}
