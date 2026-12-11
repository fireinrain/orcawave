package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type SearchOptions struct {
	Page                    int
	PageSize                int
	Order                   string
	Sort                    string
	Subtitle                bool
	IncludeTranslationWorks bool
}

func (o SearchOptions) values() url.Values {
	v := url.Values{}
	page := o.Page
	if page < 1 {
		page = 1
	}
	size := o.PageSize
	if size < 1 || size > 100 {
		size = DefaultPageSize
	}
	v.Set("page", strconv.Itoa(page))
	v.Set("pageSize", strconv.Itoa(size))
	if o.Order != "" {
		v.Set("order", SanitizeOrder(o.Order))
	}
	if o.Sort != "" {
		v.Set("sort", o.Sort)
	}
	if o.Subtitle {
		v.Set("subtitle", "1")
	}
	v.Set("includeTranslationWorks", strconv.FormatBool(o.IncludeTranslationWorks))
	return v
}

const maxSearchPathKeyword = 500

func (c *Client) Search(ctx context.Context, keyword string, opts SearchOptions) (Page, error) {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return c.ListWorks(ctx, ListQuery{
			Page: opts.Page, PageSize: opts.PageSize,
			Order: opts.Order, Sort: opts.Sort, Subtitle: opts.Subtitle,
		})
	}

	if len([]rune(kw)) <= maxSearchPathKeyword {
		raw, err := c.getPage(ctx, "/search/"+url.PathEscape(kw)+"?"+opts.values().Encode())
		if err == nil {
			return raw, nil
		}
		if !isEndpointMissing(err) {
			return Page{}, err
		}
	}

	if len([]rune(kw)) > maxSearchPathKeyword {
		body := map[string]any{
			"keyword":                 kw,
			"page":                    opts.values().Get("page"),
			"pageSize":                opts.values().Get("pageSize"),
			"subtitle":                0,
			"localSubtitledWorks":     []int{},
			"withPlaylistStatus":      []int{},
			"includeTranslationWorks": opts.IncludeTranslationWorks,
		}
		if opts.Subtitle {
			body["subtitle"] = 1
		}
		payload, err := json.Marshal(body)
		if err != nil {
			return Page{}, fmt.Errorf("encode search body: %w", err)
		}
		raw, err := c.postPage(ctx, "/search/", payload)
		if err == nil {
			return raw, nil
		}
		if !isEndpointMissing(err) {
			return Page{}, err
		}
	}

	q := url.Values{}
	for k, vs := range opts.values() {
		q[k] = vs
	}
	q.Set("keyword", kw)
	raw, err := c.getPage(ctx, "/search?"+q.Encode())
	if err == nil {
		return raw, nil
	}
	if !isEndpointMissing(err) {
		return Page{}, err
	}

	return c.ListWorks(ctx, ListQuery{
		Page: opts.Page, PageSize: opts.PageSize,
		Order: opts.Order, Sort: opts.Sort, Subtitle: opts.Subtitle, Keyword: kw,
	})
}

// SearchSubtitles 走 GET /api/search/subtitles 做字幕内容搜索。
//
// 实测（guest 只读）：该端点存在且返回 works 结构（pagination 字段名是
// totalCount/currentPage，与 /api/works 的 total_count/current_page 不同），
// 但关键词对结果没有任何影响——无论传 "です"、"中文"、RJ 号还是 "zzzzzzzz"，
// 都恒定返回同一条作品（id 344137）。因此它当前是**上游未实现的桩**。
func (c *Client) SearchSubtitles(ctx context.Context, keyword string, page, pageSize int) (Page, error) {
	kw := strings.TrimSpace(keyword)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = DefaultPageSize
	}
	q := url.Values{}
	q.Set("keyword", kw)
	q.Set("page", strconv.Itoa(page))
	q.Set("pageSize", strconv.Itoa(pageSize))
	raw, err := c.getPage(ctx, "/search/subtitles?"+q.Encode())
	if err != nil {
		return Page{}, err
	}
	return raw, nil
}

func isEndpointMissing(err error) bool {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.StatusCode == http.StatusNotFound || apiErr.StatusCode == http.StatusMethodNotAllowed
}

func (c *Client) getPage(ctx context.Context, path string) (Page, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, path, nil, &raw, true); err != nil {
		return Page{}, err
	}
	return decodeWorks(raw, ListQuery{Page: 1, PageSize: DefaultPageSize})
}

func (c *Client) postPage(ctx context.Context, path string, body []byte) (Page, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodPost, path, body, &raw, true); err != nil {
		return Page{}, err
	}
	return decodeWorks(raw, ListQuery{Page: 1, PageSize: DefaultPageSize})
}

type RecommenderRequest struct {
	Keyword         string
	Page            int
	PageSize        int
	Subtitle        bool
	RecommenderUUID string
}

func (c *Client) Popular(ctx context.Context, req RecommenderRequest) (Page, error) {
	body, err := c.recommenderBody(req, false)
	if err != nil {
		return Page{}, err
	}
	return c.postPage(ctx, "/recommender/popular", body)
}

func (c *Client) RecommendForUser(ctx context.Context, req RecommenderRequest) (Page, error) {
	body, err := c.recommenderBody(req, true)
	if err != nil {
		return Page{}, err
	}
	return c.postPage(ctx, "/recommender/recommend-for-user", body)
}

func (c *Client) recommenderBody(req RecommenderRequest, withUUID bool) ([]byte, error) {
	page := req.Page
	if page < 1 {
		page = 1
	}
	size := req.PageSize
	if size < 1 || size > 100 {
		size = DefaultPageSize
	}
	body := map[string]any{
		"keyword":             strings.TrimSpace(req.Keyword),
		"page":                page,
		"pageSize":            size,
		"subtitle":            0,
		"localSubtitledWorks": []int{},
		"withPlaylistStatus":  []int{},
	}
	if req.Subtitle {
		body["subtitle"] = 1
	}
	if withUUID {
		body["recommenderUuid"] = req.RecommenderUUID
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode recommender body: %w", err)
	}
	return payload, nil
}

func (c *Client) CoverURL(w Work, tier string) string {
	switch tier {
	case "main":
		if w.MainCoverURL != "" {
			return c.resolve(w.MainCoverURL)
		}
	case "sam":
		if w.SamCoverURL != "" {
			return c.resolve(w.SamCoverURL)
		}
	}
	if w.ThumbnailCoverURL != "" {
		return c.resolve(w.ThumbnailCoverURL)
	}
	switch c.form {
	case FormASMROne:
		return c.apiURL("/cover/" + strconv.Itoa(w.ID) + ".jpg?type=" + url.QueryEscape(tier))
	default:
		return c.apiURL("/works/" + strconv.Itoa(w.ID) + "/cover")
	}
}

func (c *Client) resolve(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "//") {
		return c.origin.Scheme + ":" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	if u.IsAbs() {
		return u.String()
	}
	return c.origin.String() + "/" + strings.TrimLeft(s, "/")
}
