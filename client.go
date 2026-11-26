package iuv

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Client is reusable and safe for concurrent validation calls. Config is copied by New.
type Client struct {
	cfg         Config
	http        *http.Client
	mu          sync.Mutex
	nextRequest time.Time
}

// New validates and copies endpoint configuration without making any requests.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("base URL must be an absolute http(s) URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return nil, errors.New("base URL must not contain credentials, a query, or a fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	explicitEndpoint := false
	for _, suffix := range []string{"/chat/completions", "/responses", "/messages"} {
		if basePath, ok := strings.CutSuffix(u.Path, suffix); ok {
			u.Path = basePath
			explicitEndpoint = true
			break
		}
	}
	// A supplied endpoint may deliberately use an unversioned API root.
	if u.Path == "" && !explicitEndpoint {
		u.Path = "/v1"
	}
	u.RawPath = ""
	cfg.BaseURL = u.String()
	if strings.TrimSpace(cfg.Model) == "" {
		return nil, errors.New("model is required")
	}
	if cfg.Timeout < 0 || cfg.RetryDelay < 0 || cfg.MinInterval < 0 || cfg.MaxRetries < 0 || cfg.MaxResponseBytes < 0 {
		return nil, errors.New("timeouts, limits, and retries must not be negative")
	}
	if cfg.MaxRetries > 10 {
		return nil, errors.New("retries must be <=10")
	}
	if cfg.MaxResponseBytes > 1<<30 {
		return nil, errors.New("max response size must be <=1 GiB")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.RetryDelay == 0 {
		cfg.RetryDelay = time.Second
	}
	if cfg.MaxResponseBytes == 0 {
		cfg.MaxResponseBytes = 4 << 20
	}
	cfg.Headers = cfg.Headers.Clone()
	for key, values := range cfg.Headers {
		if strings.EqualFold(key, "anthropic-version") {
			return nil, errors.New("anthropic-version is set automatically and cannot be overridden")
		}
		if !validHeaderName(key) {
			return nil, errors.New("invalid header name")
		}
		for _, value := range values {
			if strings.ContainsAny(value, "\r\n\x00") {
				return nil, errors.New("invalid header value")
			}
		}
	}
	if strings.ContainsAny(cfg.APIKey, "\r\n\x00") {
		return nil, errors.New("invalid authentication header value")
	}
	hc := http.Client{}
	if cfg.HTTPClient != nil {
		hc = *cfg.HTTPClient
	}
	// Never forward credentials to redirects or turn a POST probe into a GET.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{cfg: cfg, http: &hc}, nil
}

func validHeaderName(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", c)) {
			return false
		}
	}
	return true
}

func (c *Client) redact(s string) string {
	if c.cfg.APIKey != "" {
		s = strings.ReplaceAll(s, c.cfg.APIKey, "[REDACTED]")
	}
	for key, values := range c.cfg.Headers {
		for _, v := range values {
			if v != "" {
				s = strings.ReplaceAll(s, v, "[REDACTED]")
			}
			if strings.EqualFold(key, "Authorization") || strings.EqualFold(key, "Proxy-Authorization") {
				parts := strings.Fields(v)
				if len(parts) == 2 {
					s = strings.ReplaceAll(s, parts[1], "[REDACTED]")
				}
			}
		}
	}
	return s
}
