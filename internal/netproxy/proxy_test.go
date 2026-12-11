package netproxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "empty means direct", in: "", want: ""},
		{name: "blank means direct", in: "   ", want: ""},
		{name: "http", in: "http://127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{name: "https", in: "https://proxy.example:8443", want: "https://proxy.example:8443"},
		{name: "socks5", in: "socks5://127.0.0.1:7890", want: "socks5://127.0.0.1:7890"},
		{name: "socks5h", in: "socks5h://127.0.0.1:7890", want: "socks5h://127.0.0.1:7890"},
		{name: "with credentials", in: "socks5://user:pass@127.0.0.1:7890", want: "socks5://user:pass@127.0.0.1:7890"},
		{name: "missing scheme defaults to http", in: "127.0.0.1:7890", want: "http://127.0.0.1:7890"},
		{name: "trims spaces", in: "  socks5://127.0.0.1:7890  ", want: "socks5://127.0.0.1:7890"},
		{name: "unsupported scheme", in: "ftp://127.0.0.1:21", wantErr: true},
		{name: "missing host", in: "http://", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Normalize(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("Normalize(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestFuncDirectWhenEmpty(t *testing.T) {
	fn, err := Func("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fn != nil {
		t.Fatal("empty proxy must yield a nil selector")
	}
}

func TestFuncReturnsProxyForRequest(t *testing.T) {
	fn, err := Func("socks5://127.0.0.1:7890")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "https://api.asmr.one/api/works", nil)
	u, err := fn(req)
	if err != nil {
		t.Fatalf("selector error: %v", err)
	}
	if u == nil || u.Host != "127.0.0.1:7890" || u.Scheme != "socks5" {
		t.Fatalf("unexpected proxy url: %v", u)
	}
}

func newTransport() *http.Transport { return &http.Transport{} }

func TestRoundTripperDirectWhenEmpty(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "direct")
	}))
	t.Cleanup(upstream.Close)

	rt, err := RoundTripper(newTransport, "")
	if err != nil {
		t.Fatalf("build round tripper: %v", err)
	}
	client := &http.Client{Transport: rt}
	resp, err := client.Get(upstream.URL)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "direct" {
		t.Fatalf("unexpected body %q", body)
	}
}

func TestRoundTripperUsesProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "upstream")
	}))
	t.Cleanup(upstream.Close)

	var proxied atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		outReq, err := http.NewRequestWithContext(r.Context(), r.Method, r.URL.String(), nil)
		if err != nil {
			http.Error(w, "bad proxy request", http.StatusBadGateway)
			return
		}
		resp, err := http.DefaultTransport.RoundTrip(outReq)
		if err != nil {
			http.Error(w, "proxy upstream failed", http.StatusBadGateway)
			return
		}
		defer func() { _ = resp.Body.Close() }()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	t.Cleanup(proxySrv.Close)

	rt, err := RoundTripper(newTransport, proxySrv.URL)
	if err != nil {
		t.Fatalf("build round tripper: %v", err)
	}
	client := &http.Client{Transport: rt}
	resp, err := client.Get(upstream.URL + "/audio")
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "upstream" {
		t.Fatalf("unexpected body %q", body)
	}
	if proxied.Load() == 0 {
		t.Fatal("request did not go through the proxy")
	}
}

func TestRoundTripperFallsBackToDirect(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = io.WriteString(w, "echo:"+string(body))
	}))
	t.Cleanup(upstream.Close)

	rt, err := RoundTripper(newTransport, "socks5://127.0.0.1:1")
	if err != nil {
		t.Fatalf("build round tripper: %v", err)
	}
	client := &http.Client{Transport: rt}
	resp, err := client.Post(upstream.URL, "text/plain", strings.NewReader("payload"))
	if err != nil {
		t.Fatalf("request should fall back to direct: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "echo:payload" {
		t.Fatalf("unexpected body %q", body)
	}
}
