package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testToken(exp time.Time) string {
	payload, _ := json.Marshal(map[string]any{"exp": exp.Unix()})
	enc := base64.RawURLEncoding.EncodeToString(payload)
	return "eyJhbGciOiJIUzI1NiJ9." + enc + ".sig"
}

func newAuthClient(t *testing.T, h http.Handler) *Client {
	t.Helper()
	exp := time.Now().Add(2 * time.Hour)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(AuthResponse{Token: testToken(exp)})
	})
	mux.Handle("/", h)
	return newTestClient(t, mux, WithCredentials("guest", "guest"))
}

func newTestClient(t *testing.T, h http.Handler, opts ...Option) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL, opts...)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return c
}

func TestNormalizeBaseURL(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"https://api.asmr.one", "https://api.asmr.one", false},
		{"https://api.asmr.one/", "https://api.asmr.one", false},
		{"https://api.asmr.one/api", "https://api.asmr.one", false},
		{"https://api.asmr.one/api/", "https://api.asmr.one", false},
		{"api.asmr.one", "https://api.asmr.one", false},
		{"http://127.0.0.1:8080/sub/", "http://127.0.0.1:8080/sub", false},
		{"", "", true},
		{"ftp://x/y", "", true},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got, err := NormalizeBaseURL(c.in)
			if c.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", c.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.String() != c.want {
				t.Fatalf("NormalizeBaseURL(%q) = %q, want %q", c.in, got.String(), c.want)
			}
		})
	}
}

func TestDetectForm(t *testing.T) {
	if got := detectForm("api.asmr.one"); got != FormASMROne {
		t.Fatalf("expected asmr.one form, got %v", got)
	}
	if got := detectForm("kikoeru.example.com"); got != FormKikoeru {
		t.Fatalf("expected kikoeru form, got %v", got)
	}
}

func TestSameOrigin(t *testing.T) {
	c, err := NewClient("https://api.asmr.one")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if !c.SameOrigin("https://api.asmr.one/api/cover/1.jpg") {
		t.Fatal("expected same origin")
	}
	if c.SameOrigin("https://cdn.example.com/a.mp3") {
		t.Fatal("expected different origin")
	}
	if c.SameOrigin("/api/relative") {
		t.Fatal("relative url should not count as same origin")
	}
}

func TestLoginStoresToken(t *testing.T) {
	exp := time.Now().Add(2 * time.Hour)
	var seenAuth string
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/me" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		var creds Credentials
		if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
			t.Errorf("decode creds: %v", err)
		}
		seenAuth = creds.Name
		_ = json.NewEncoder(w).Encode(AuthResponse{
			Token: testToken(exp),
			User:  User{Name: creds.Name, LoggedIn: true},
		})
	}), WithCredentials("alice", "secret"))

	out, err := c.Login(context.Background())
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if seenAuth != "alice" {
		t.Fatalf("expected alice to be sent, got %q", seenAuth)
	}
	if out.User.Name != "alice" || !out.User.LoggedIn {
		t.Fatalf("unexpected user: %+v", out.User)
	}
	tok, err := c.Token()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	if tok == "" {
		t.Fatal("expected cached token")
	}
}

func TestListWorksParsesPagination(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/works" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("pageSize"); got != "10" {
			t.Errorf("pageSize = %q", got)
		}
		_ = json.NewEncoder(w).Encode(Page{
			Works:      []Work{{ID: 1, Title: "a", SourceID: "RJ01"}},
			Pagination: Pagination{CurrentPage: 1, PageSize: 10, TotalCount: 42},
		})
	}))

	page, err := c.ListWorks(context.Background(), ListQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("list works: %v", err)
	}
	if len(page.Works) != 1 || page.Pagination.TotalCount != 42 {
		t.Fatalf("unexpected page: %+v", page)
	}
}

func TestListWorksEnvelopeShape(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"works":[{"id":7,"title":"wrapped"}],"pagination":{"currentPage":1,"pageSize":20,"totalCount":1}}}`))
	}))

	page, err := c.ListWorks(context.Background(), ListQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("list works: %v", err)
	}
	if len(page.Works) != 1 || page.Works[0].ID != 7 {
		t.Fatalf("envelope not unwrapped: %+v", page.Works)
	}
}

func TestUnauthorizedRefreshesOnceAndRetries(t *testing.T) {
	exp := time.Now().Add(2 * time.Hour)
	var logins, works int32
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/me":
			atomic.AddInt32(&logins, 1)
			_ = json.NewEncoder(w).Encode(AuthResponse{Token: testToken(exp)})
		case "/api/works":
			n := atomic.AddInt32(&works, 1)
			if n == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(Page{Works: []Work{{ID: 1}}})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}), WithCredentials("guest", "guest"))

	if _, err := c.ListWorks(context.Background(), ListQuery{}); err != nil {
		t.Fatalf("expected retry success, got %v", err)
	}
	if atomic.LoadInt32(&logins) != 1 {
		t.Fatalf("expected exactly 1 login, got %d", logins)
	}
	if atomic.LoadInt32(&works) != 2 {
		t.Fatalf("expected 2 work calls, got %d", works)
	}
}

func TestServerErrorRetriesThenFails(t *testing.T) {
	var hits int32
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusBadGateway)
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := c.ListWorks(ctx, ListQuery{})
	if err == nil {
		t.Fatal("expected failure")
	}
	if !IsKind(err, KindServer) {
		t.Fatalf("expected KindServer, got %v", err)
	}
	if atomic.LoadInt32(&hits) < 2 {
		t.Fatalf("expected retries, got %d hits", hits)
	}
}

func TestNotFoundIsPermanent(t *testing.T) {
	var hits int32
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusNotFound)
	}), WithCredentials("guest", "guest"))

	_, err := c.GetWork(context.Background(), 1)
	if !IsKind(err, KindNotFound) {
		t.Fatalf("expected KindNotFound, got %v", err)
	}
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("404 must not be retried, got %d hits", hits)
	}
}

func TestSearchFallsBackToWorks(t *testing.T) {
	var paths []string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/search"):
			w.WriteHeader(http.StatusNotFound)
		default:
			_ = json.NewEncoder(w).Encode(Page{Works: []Work{{ID: 5}}})
		}
	}))

	page, err := c.Search(context.Background(), "耳语", SearchOptions{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(page.Works) != 1 || page.Works[0].ID != 5 {
		t.Fatalf("unexpected search result: %+v", page)
	}
	if len(paths) < 2 {
		t.Fatalf("expected fallback chain, got %v", paths)
	}
}

func TestSearchDoesNotFallbackOnNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("hijack unsupported")
		}
		conn, _, _ := hj.Hijack()
		_ = conn.Close()
	}))
	defer srv.Close()

	c, err := NewClient(srv.URL, WithCredentials("guest", "guest"))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = c.Search(ctx, "x", SearchOptions{})
	if err == nil {
		t.Fatal("expected network error to propagate")
	}
}

func TestCoverURLPrefersReturnedURL(t *testing.T) {
	c, err := NewClient("https://api.asmr.one")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	w := Work{ID: 1707990, MainCoverURL: "https://cdn.example.com/main.jpg"}
	if got := c.CoverURL(w, "main"); got != "https://cdn.example.com/main.jpg" {
		t.Fatalf("expected returned url, got %q", got)
	}
	w = Work{ID: 1707990}
	if got := c.CoverURL(w, "240x240"); got != "https://api.asmr.one/api/cover/1707990.jpg?type=240x240" {
		t.Fatalf("unexpected fallback url %q", got)
	}
}

func TestCoverURLKikoeruShape(t *testing.T) {
	c, err := NewClient("https://kiko.example.com")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	c.form = FormKikoeru
	if got := c.CoverURL(Work{ID: 9}, "main"); got != "https://kiko.example.com/api/works/9/cover" {
		t.Fatalf("unexpected kikoeru cover url %q", got)
	}
}

func TestJWTExpiryParsing(t *testing.T) {
	want := time.Unix(1800000000, 0)
	tok := testToken(want)
	got, err := jwtExpiry(tok)
	if err != nil {
		t.Fatalf("jwtExpiry: %v", err)
	}
	if !got.Equal(want) {
		t.Fatalf("exp = %v, want %v", got, want)
	}
	if _, err := jwtExpiry("not-a-token"); err == nil {
		t.Fatal("expected error for malformed token")
	}
}

func TestGetTracksDecodesNested(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tracks/1" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"type":"folder","title":"a","children":[{"type":"audio","title":"b.mp3","duration":12.5}]}]`))
	}))

	nodes, err := c.GetTracks(context.Background(), 1)
	if err != nil {
		t.Fatalf("get tracks: %v", err)
	}
	if len(nodes) != 1 || len(nodes[0].Children) != 1 {
		t.Fatalf("unexpected nodes: %+v", nodes)
	}
	if nodes[0].Children[0].Duration != 12.5 {
		t.Fatalf("duration mismatch: %v", nodes[0].Children[0].Duration)
	}
}

func TestListQueryOmitsSeedUnlessRandom(t *testing.T) {
	q := ListQuery{Page: 2, PageSize: 5, Order: "release", Seed: "42"}
	v := q.values()
	if v.Get("seed") != "" {
		t.Fatal("seed must be dropped for non-random order")
	}
	q.Order = "random"
	if v2 := q.values(); v2.Get("seed") != "42" {
		t.Fatal("seed must be kept for random order")
	}
	if v.Get("page") != "2" || v.Get("pageSize") != "5" {
		t.Fatalf("unexpected paging values: %v", v)
	}
}

func TestListQueryDropsNonNumericSeed(t *testing.T) {
	q := ListQuery{Page: 1, PageSize: 1, Order: "random", Seed: "abc123"}
	if got := q.values().Get("seed"); got != "" {
		t.Fatalf("non-numeric seed must be dropped, got %q", got)
	}
}

func TestSanitizeSeed(t *testing.T) {
	cases := map[string]string{
		"":           "",
		" 123456 ":   "123456",
		"1234567890": "1234567890",
		"12a45":      "",
		"-5":         "",
	}
	for in, want := range cases {
		if got := SanitizeSeed(in); got != want {
			t.Fatalf("SanitizeSeed(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestListQueryClampsPageSize(t *testing.T) {
	if got := (ListQuery{PageSize: 999}).values().Get("pageSize"); got != strconv.Itoa(DefaultPageSize) {
		t.Fatalf("expected clamp to default, got %q", got)
	}
}

func TestSanitizeOrderWhitelist(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"create_date", "create_date"},
		{"release", "release"},
		{"rate_average_2dp", "rate_average_2dp"},
		{"dl_count", "dl_count"},
		{"review_count", "review_count"},
		{"price", "price"},
		{"nsfw", "nsfw"},
		{"random", "random"},
		{"betterRandom", "betterRandom"},
		{"created_at", "release"},
		{"updated_at", "release"},
		{"rank", "release"},
	}
	for _, tc := range cases {
		if got := SanitizeOrder(tc.in); got != tc.want {
			t.Fatalf("SanitizeOrder(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestListQuerySanitizesOrder(t *testing.T) {
	v := ListQuery{Page: 1, PageSize: 10, Order: "created_at"}.values()
	if got := v.Get("order"); got != "release" {
		t.Fatalf("unsupported order must fall back to release, got %q", got)
	}
	v = ListQuery{Page: 1, PageSize: 10, Order: "dl_count"}.values()
	if got := v.Get("order"); got != "dl_count" {
		t.Fatalf("supported order must be kept, got %q", got)
	}
	v = ListQuery{Page: 1, PageSize: 10, Order: "create_date"}.values()
	if got := v.Get("order"); got != "create_date" {
		t.Fatalf("create_date must be kept, got %q", got)
	}
}
