package media

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newUpstream(t *testing.T, body string, contentType string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"v1"`)
		http.ServeContent(w, r, "track.mp3", time.Time{}, strings.NewReader(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestProxyForwardsRangeAndReturns206(t *testing.T) {
	const body = "0123456789abcdef"
	up := newUpstream(t, body, "audio/mpeg")
	p, err := NewProxy(up.URL)
	if err != nil {
		t.Fatalf("new proxy: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/audio", nil)
	req.Header.Set("Range", "bytes=4-7")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("expected 206, got %d", rec.Code)
	}
	if got := rec.Body.String(); got != "4567" {
		t.Fatalf("expected partial body 4567, got %q", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "audio/mpeg" {
		t.Fatalf("content-type not forwarded: %q", ct)
	}
	if cr := rec.Header().Get("Content-Range"); cr == "" {
		t.Fatal("content-range must be forwarded for 206")
	}
	if rec.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatal("accept-ranges must be forwarded")
	}
}

func TestProxyFullRequestReturns200(t *testing.T) {
	const body = "hello-audio"
	up := newUpstream(t, body, "audio/mpeg")
	p, err := NewProxy(up.URL)
	if err != nil {
		t.Fatalf("new proxy: %v", err)
	}

	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/audio", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != body {
		t.Fatalf("body mismatch: %q", rec.Body.String())
	}
}

func TestProxyPropagatesUpstreamError(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(up.Close)

	p, err := NewProxy(up.URL)
	if err != nil {
		t.Fatalf("new proxy: %v", err)
	}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/audio", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 passthrough, got %d", rec.Code)
	}
}

func TestProxyRespectsMaxBytes(t *testing.T) {
	up := newUpstream(t, strings.Repeat("x", 100), "audio/mpeg")
	p, err := NewProxy(up.URL)
	if err != nil {
		t.Fatalf("new proxy: %v", err)
	}
	p.maxBytes = 10
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/audio", nil))
	if len(rec.Body.String()) > 10 {
		t.Fatalf("body exceeded cap: %d", len(rec.Body.String()))
	}
}

func TestProxyDirectModeRedirects(t *testing.T) {
	p, err := NewProxy("https://cdn.example.com/a.mp3")
	if err != nil {
		t.Fatalf("new proxy: %v", err)
	}
	p.mode = ModeDirect
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/audio", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "https://cdn.example.com/a.mp3" {
		t.Fatalf("unexpected location %q", loc)
	}
}

func TestProxySendsRefererAndToken(t *testing.T) {
	var seenReferer, seenAuth string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenReferer = r.Header.Get("Referer")
		seenAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(up.Close)

	p, err := NewProxy(up.URL,
		WithReferer("https://asmr.one/"),
		WithTokenSource(func(context.Context) (string, error) { return "tok", nil }),
	)
	if err != nil {
		t.Fatalf("new proxy: %v", err)
	}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/audio", nil))
	if seenReferer != "https://asmr.one/" {
		t.Fatalf("referer not forwarded: %q", seenReferer)
	}
	if seenAuth != "Bearer tok" {
		t.Fatalf("token not forwarded: %q", seenAuth)
	}
}

func TestNewProxyRejectsBadScheme(t *testing.T) {
	if _, err := NewProxy("ftp://x/y"); err == nil {
		t.Fatal("expected scheme error")
	}
	if _, err := NewProxy("https://"); err == nil {
		t.Fatal("expected host error")
	}
}

func TestIsAudioContentType(t *testing.T) {
	cases := map[string]bool{
		"audio/mpeg":               true,
		"audio/ogg":                true,
		"application/octet-stream": true,
		"image/jpeg":               false,
		"":                         false,
	}
	for ct, want := range cases {
		if got := IsAudioContentType(ct); got != want {
			t.Fatalf("IsAudioContentType(%q) = %v, want %v", ct, got, want)
		}
	}
}
