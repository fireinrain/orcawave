package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cenkalti/backoff/v4"

	"orcawave/internal/netproxy"
)

const (
	DefaultBaseURL  = "https://api.asmr.one"
	DefaultPageSize = 20
	MaxBodyBytes    = 16 << 20
	refreshLeadTime = 5 * time.Minute
)

type Form int

const (
	FormASMROne Form = iota
	FormKikoeru
)

type Kind int

const (
	KindNetwork Kind = iota
	KindTimeout
	KindUnauthorized
	KindForbidden
	KindNotFound
	KindRateLimited
	KindServer
	KindParse
)

type Error struct {
	Kind       Kind
	StatusCode int
	Endpoint   string
	Message    string
	Cause      error
}

func (e *Error) Error() string {
	switch {
	case e.Message != "":
		return fmt.Sprintf("%s: %s", e.Endpoint, e.Message)
	case e.Cause != nil:
		return fmt.Sprintf("%s: %v", e.Endpoint, e.Cause)
	default:
		return fmt.Sprintf("%s: status %d", e.Endpoint, e.StatusCode)
	}
}

func (e *Error) Unwrap() error { return e.Cause }

func IsKind(err error, kind Kind) bool {
	var target *Error
	return errors.As(err, &target) && target.Kind == kind
}

type Credentials struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

type User struct {
	Name            string `json:"name"`
	Group           string `json:"group"`
	Email           string `json:"email"`
	RecommenderUUID string `json:"recommenderUuid"`
	LoggedIn        bool   `json:"loggedIn"`
}

type AuthResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

type Client struct {
	origin   *url.URL
	form     Form
	http     *http.Client
	creds    Credentials
	proxyRaw string

	timeout time.Duration

	mu       sync.Mutex
	token    string
	tokenExp time.Time
	refresh  sync.Mutex
}

type Option func(*Client)

// WithProxy sets the proxy address used for API requests.
// An empty raw value means direct connection; http/https/socks5/socks5h are supported.
// When the proxy is unreachable the request falls back to a direct connection.
func WithProxy(raw string) Option {
	return func(c *Client) { c.proxyRaw = raw }
}

func WithCredentials(name, password string) Option {
	return func(c *Client) { c.creds = Credentials{Name: name, Password: password} }
}

// WithTimeout 设置整体请求超时与响应头超时（规格书 §16「请求超时」默认 15s）。
// 非正值表示沿用默认的 30s。
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.timeout = d }
}

func NewClient(baseURL string, opts ...Option) (*Client, error) {
	origin, err := NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	newTransport := func() *http.Transport {
		return &http.Transport{
			DialContext:           dialer.DialContext,
			ResponseHeaderTimeout: 30 * time.Second,
			MaxIdleConnsPerHost:   8,
			ForceAttemptHTTP2:     true,
		}
	}
	c := &Client{
		origin: origin,
		form:   detectForm(origin.Host),
		creds:  Credentials{Name: "guest", Password: "guest"},
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.http == nil {
		timeout := c.timeout
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		rt, err := netproxy.RoundTripper(newTransport, c.proxyRaw)
		if err != nil {
			return nil, fmt.Errorf("configure proxy: %w", err)
		}
		c.http = &http.Client{Timeout: timeout, Transport: rt}
	}
	return c, nil
}

func NormalizeBaseURL(raw string) (*url.URL, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("api: empty base url")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("parse base url: %w", err)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("parse base url: missing host in %q", raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("parse base url: unsupported scheme %q", u.Scheme)
	}
	path := strings.TrimRight(u.Path, "/")
	path = strings.TrimSuffix(path, "/api")
	return &url.URL{Scheme: u.Scheme, Host: u.Host, Path: path}, nil
}

func detectForm(host string) Form {
	h := strings.ToLower(host)
	if strings.Contains(h, "asmr.one") || strings.Contains(h, "asmr-200") {
		return FormASMROne
	}
	return FormKikoeru
}

func (c *Client) Origin() string         { return c.origin.String() }
func (c *Client) apiURL(p string) string { return c.origin.String() + "/api" + p }

func (c *Client) SameOrigin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return false
	}
	return u.Scheme == c.origin.Scheme && u.Host == c.origin.Host
}

func (c *Client) Login(ctx context.Context) (AuthResponse, error) {
	body, err := json.Marshal(c.creds)
	if err != nil {
		return AuthResponse{}, fmt.Errorf("encode credentials: %w", err)
	}
	var out AuthResponse
	if err := c.do(ctx, http.MethodPost, "/auth/me", body, &out, false); err != nil {
		return AuthResponse{}, err
	}
	exp, err := jwtExpiry(out.Token)
	if err != nil {
		return AuthResponse{}, err
	}
	c.mu.Lock()
	c.token, c.tokenExp = out.Token, exp
	c.mu.Unlock()
	return out, nil
}

func (c *Client) Token() (string, error) {
	return c.currentToken(context.Background())
}

func (c *Client) currentToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	tok, exp := c.token, c.tokenExp
	c.mu.Unlock()
	if tok != "" && time.Until(exp) > refreshLeadTime {
		return tok, nil
	}
	return c.refreshToken(ctx)
}

func (c *Client) refreshToken(ctx context.Context) (string, error) {
	c.refresh.Lock()
	defer c.refresh.Unlock()

	c.mu.Lock()
	tok, exp := c.token, c.tokenExp
	c.mu.Unlock()
	if tok != "" && time.Until(exp) > refreshLeadTime {
		return tok, nil
	}

	body, err := json.Marshal(c.creds)
	if err != nil {
		return "", fmt.Errorf("encode credentials: %w", err)
	}
	var out AuthResponse
	if err := c.do(ctx, http.MethodPost, "/auth/me", body, &out, false); err != nil {
		return "", fmt.Errorf("refresh token: %w", err)
	}
	newExp, err := jwtExpiry(out.Token)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.token, c.tokenExp = out.Token, newExp
	c.mu.Unlock()
	return out.Token, nil
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, out any, withAuth bool) error {
	endpoint := c.apiURL(path)

	var payload []byte
	var lastErr error
	op := func() error {
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
		if err != nil {
			return backoff.Permanent(&Error{Kind: KindNetwork, Endpoint: path, Cause: err})
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if withAuth {
			tok, err := c.currentToken(ctx)
			if err != nil {
				return backoff.Permanent(err)
			}
			req.Header.Set("Authorization", "Bearer "+tok)
		}

		resp, err := c.http.Do(req)
		if err != nil {
			err = classifyTransport(path, err)
			lastErr = err
			return err
		}
		defer func() { _ = resp.Body.Close() }()

		data, readErr := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes))
		if readErr != nil {
			return &Error{Kind: KindNetwork, Endpoint: path, Cause: readErr}
		}

		if resp.StatusCode == http.StatusUnauthorized && withAuth {
			if _, rerr := c.refreshToken(ctx); rerr != nil {
				return backoff.Permanent(rerr)
			}
			return errors.New("retry after token refresh")
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			payload = data
			return nil
		}

		apiErr := classifyStatus(path, resp.StatusCode, data)
		lastErr = apiErr
		if apiErr.Kind == KindRateLimited || apiErr.Kind == KindServer {
			return apiErr
		}
		return backoff.Permanent(apiErr)
	}

	exp := backoff.NewExponentialBackOff()
	exp.InitialInterval = 1 * time.Second
	exp.MaxInterval = 30 * time.Second
	exp.MaxElapsedTime = 45 * time.Second
	if err := backoff.Retry(op, backoff.WithContext(exp, ctx)); err != nil {
		if lastErr != nil && (errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)) {
			return fmt.Errorf("%s %s: %w", method, path, lastErr)
		}
		return fmt.Errorf("%s %s: %w", method, path, err)
	}

	if out == nil {
		return nil
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return &Error{Kind: KindParse, Endpoint: path, Cause: err}
	}
	return nil
}

func classifyTransport(endpoint string, err error) error {
	var nerr interface{ Timeout() bool }
	if errors.As(err, &nerr) && nerr.Timeout() {
		return &Error{Kind: KindTimeout, Endpoint: endpoint, Cause: err}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return backoff.Permanent(&Error{Kind: KindTimeout, Endpoint: endpoint, Cause: err})
	}
	return &Error{Kind: KindNetwork, Endpoint: endpoint, Cause: err}
}

func classifyStatus(endpoint string, status int, body []byte) *Error {
	e := &Error{Endpoint: endpoint, StatusCode: status, Message: serverMessage(body)}
	switch status {
	case http.StatusUnauthorized:
		e.Kind = KindUnauthorized
	case http.StatusForbidden:
		e.Kind = KindForbidden
	case http.StatusNotFound:
		e.Kind = KindNotFound
	case http.StatusTooManyRequests:
		e.Kind = KindRateLimited
	default:
		e.Kind = KindServer
	}
	return e
}

func serverMessage(body []byte) string {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return ""
	}
	for _, k := range []string{"message", "error", "msg", "detail"} {
		if v, ok := m[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func jwtExpiry(token string) (time.Time, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}, &Error{Kind: KindUnauthorized, Endpoint: "/auth/me", Message: "malformed token"}
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, fmt.Errorf("decode token payload: %w", err)
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return time.Time{}, fmt.Errorf("decode token claims: %w", err)
	}
	if claims.Exp == 0 {
		return time.Now().Add(24 * time.Hour), nil
	}
	return time.Unix(claims.Exp, 0), nil
}

type ListQuery struct {
	Page     int
	PageSize int
	Order    string
	Sort     string
	Keyword  string
	Subtitle bool
	Seed     string
}

// 上游只接受这些 order 维度，其余（如 created_at/updated_at/rank）会直接 400。
//
// create_date 是站点默认的「最近收录」排序，与 release（原作发售日）不同：
// 实测同一天数据下 create_date 首条 create_date=2026-11-01，
// release 首条 release=2026-10-02，两者排序结果确有差异。
var allowedOrders = map[string]bool{
	"create_date":      true,
	"release":          true,
	"rate_average_2dp": true,
	"dl_count":         true,
	"review_count":     true,
	"price":            true,
	"nsfw":             true,
	"random":           true,
	"betterRandom":     true,
}

// SanitizeOrder 把未知维度收敛为 release，避免整页请求因 400 直接失败。
func SanitizeOrder(order string) string {
	if order == "" {
		return ""
	}
	if allowedOrders[order] {
		return order
	}
	return "release"
}

// SanitizeSeed 保证 seed 只含数字：上游对非数字 seed 直接返回 400。
func SanitizeSeed(seed string) string {
	seed = strings.TrimSpace(seed)
	if seed == "" {
		return ""
	}
	for _, r := range seed {
		if r < '0' || r > '9' {
			return ""
		}
	}
	if len(seed) > 18 {
		return seed[:18]
	}
	return seed
}

func (q ListQuery) values() url.Values {
	v := url.Values{}
	page := q.Page
	if page < 1 {
		page = 1
	}
	size := q.PageSize
	if size < 1 || size > 100 {
		size = DefaultPageSize
	}
	v.Set("page", strconv.Itoa(page))
	v.Set("pageSize", strconv.Itoa(size))
	if order := SanitizeOrder(q.Order); order != "" {
		v.Set("order", order)
	}
	if q.Sort != "" {
		v.Set("sort", q.Sort)
	}
	if q.Subtitle {
		v.Set("subtitle", "1")
	}
	if seed := SanitizeSeed(q.Seed); seed != "" && q.Order == "random" {
		v.Set("seed", seed)
	}
	if q.Keyword != "" {
		v.Set("keyword", q.Keyword)
	}
	return v
}

func (c *Client) Health(ctx context.Context) error {
	return c.do(ctx, http.MethodGet, "/health?cache=false", nil, nil, false)
}

func (c *Client) ListWorks(ctx context.Context, q ListQuery) (Page, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, "/works?"+q.values().Encode(), nil, &raw, true); err != nil {
		return Page{}, err
	}
	return decodeWorks(raw, q)
}

func (c *Client) GetWork(ctx context.Context, id int) (Work, error) {
	var w Work
	if err := c.do(ctx, http.MethodGet, "/work/"+strconv.Itoa(id), nil, &w, true); err != nil {
		return Work{}, err
	}
	return w, nil
}

func (c *Client) GetTracks(ctx context.Context, id int) ([]TrackNode, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, "/tracks/"+strconv.Itoa(id), nil, &raw, true); err != nil {
		return nil, err
	}
	return decodeTracks(raw)
}
