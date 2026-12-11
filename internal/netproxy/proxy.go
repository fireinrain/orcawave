package netproxy

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

var allowedSchemes = map[string]struct{}{
	"http":    {},
	"https":   {},
	"socks5":  {},
	"socks5h": {},
}

// Parse parses a proxy address. An empty string returns nil, meaning direct connection.
// A missing scheme is treated as http.
func Parse(raw string) (*url.URL, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("parse proxy url: %w", err)
	}
	if _, ok := allowedSchemes[u.Scheme]; !ok {
		return nil, fmt.Errorf("unsupported proxy scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return nil, errors.New("proxy url missing host")
	}
	return u, nil
}

// Normalize returns the canonical proxy address. An empty string means direct connection.
func Normalize(raw string) (string, error) {
	u, err := Parse(raw)
	if err != nil {
		return "", err
	}
	if u == nil {
		return "", nil
	}
	return u.String(), nil
}

// Func returns the proxy selector for http.Transport.Proxy. A nil result means direct.
func Func(raw string) (func(*http.Request) (*url.URL, error), error) {
	u, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, nil
	}
	return http.ProxyURL(u), nil
}

// RoundTripper builds a transport that prefers the configured proxy and falls back
// to a direct connection when the proxy cannot be reached. factory must return a
// fresh transport on each call so proxied and direct paths never share state.
// An empty raw value yields a plain direct transport.
func RoundTripper(factory func() *http.Transport, raw string) (http.RoundTripper, error) {
	selector, err := Func(raw)
	if err != nil {
		return nil, err
	}
	if selector == nil {
		return factory(), nil
	}
	proxied := factory()
	proxied.Proxy = selector
	return &fallbackTransport{factory: factory, primary: proxied}, nil
}

// fallbackTransport tries the proxy first and retries once over a direct
// connection when the proxy path fails at the transport level. The direct
// transport is created lazily so the common case builds only one transport.
type fallbackTransport struct {
	factory func() *http.Transport
	primary http.RoundTripper

	once   sync.Once
	direct http.RoundTripper
}

func (t *fallbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.primary.RoundTrip(req)
	if err == nil {
		return resp, nil
	}
	if req.Context().Err() != nil {
		return nil, err
	}
	retry := req.Clone(req.Context())
	if req.Body != nil && req.Body != http.NoBody {
		if req.GetBody == nil {
			return nil, err
		}
		body, gerr := req.GetBody()
		if gerr != nil {
			return nil, err
		}
		retry.Body = body
	}
	t.once.Do(func() { t.direct = t.factory() })
	return t.direct.RoundTrip(retry)
}
