package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"orcawave/internal/netproxy"
)

type Mode string

const (
	ModeProxy  Mode = "proxy"
	ModeDirect Mode = "direct"
)

const DefaultMaxBytes int64 = 512 << 20

var forwardedHeaders = []string{
	"Content-Type",
	"Content-Length",
	"Content-Range",
	"Accept-Ranges",
	"ETag",
	"Last-Modified",
	"Cache-Control",
}

type Proxy struct {
	mode     Mode
	upstream *url.URL
	client   *http.Client
	referer  string
	auth     func(context.Context) (string, error)
	maxBytes int64
	proxyRaw string
}

type Option func(*Proxy)

func WithReferer(r string) Option { return func(p *Proxy) { p.referer = r } }

func WithTokenSource(fn func(context.Context) (string, error)) Option {
	return func(p *Proxy) { p.auth = fn }
}

// WithProxy sets the proxy address used for upstream media requests.
// An empty raw value means direct connection; http/https/socks5/socks5h are supported.
// When the proxy is unreachable the request falls back to a direct connection.
func WithProxy(raw string) Option {
	return func(p *Proxy) { p.proxyRaw = raw }
}

func NewProxy(upstream string, opts ...Option) (*Proxy, error) {
	u, err := url.Parse(upstream)
	if err != nil {
		return nil, fmt.Errorf("parse upstream url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported upstream scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("upstream url missing host")
	}
	p := &Proxy{
		mode:     ModeProxy,
		upstream: u,
		maxBytes: DefaultMaxBytes,
	}
	for _, opt := range opts {
		opt(p)
	}
	rt, err := netproxy.RoundTripper(func() *http.Transport {
		return &http.Transport{
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     90 * time.Second,
		}
	}, p.proxyRaw)
	if err != nil {
		return nil, fmt.Errorf("configure proxy: %w", err)
	}
	p.client = &http.Client{Transport: rt}
	return p, nil
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if p.mode == ModeDirect {
		w.Header().Set("Location", p.upstream.String())
		w.WriteHeader(http.StatusFound)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, p.upstream.String(), nil)
	if err != nil {
		http.Error(w, "bad upstream request", http.StatusBadGateway)
		return
	}
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	if ir := r.Header.Get("If-Range"); ir != "" {
		req.Header.Set("If-Range", ir)
	}
	if p.referer != "" {
		req.Header.Set("Referer", p.referer)
	}
	if p.auth != nil {
		if tok, terr := p.auth(r.Context()); terr == nil && tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}

	resp, err := p.client.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		http.Error(w, "upstream unreachable", http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		http.Error(w, upstreamMessage(resp.StatusCode), resp.StatusCode)
		return
	}

	for _, h := range forwardedHeaders {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")

	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, io.LimitReader(resp.Body, p.maxBytes)); err != nil {
		return
	}
}

func upstreamMessage(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "upstream unauthorized"
	case http.StatusForbidden:
		return "upstream forbidden"
	case http.StatusNotFound:
		return "upstream not found"
	case http.StatusTooManyRequests:
		return "upstream rate limited"
	default:
		return "upstream status " + strconv.Itoa(status)
	}
}

func IsAudioContentType(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if ct == "" {
		return false
	}
	if strings.HasPrefix(ct, "audio/") {
		return true
	}
	return ct == "application/octet-stream" || ct == "binary/octet-stream"
}
