package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

const (
	CategoryTag    = "tag"
	CategoryCircle = "circle"
	CategoryVA     = "va"
)

// Tags returns the full tag list, ordered by work count on the upstream side.
func (c *Client) Tags(ctx context.Context) ([]Tag, error) {
	var out []Tag
	if err := c.do(ctx, http.MethodGet, "/tags", nil, &out, true); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Tag{}
	}
	return out, nil
}

// Circles returns the full circle list.
func (c *Client) Circles(ctx context.Context) ([]Circle, error) {
	var out []Circle
	if err := c.do(ctx, http.MethodGet, "/circles", nil, &out, true); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Circle{}
	}
	return out, nil
}

// VAs returns the full voice actor list.
func (c *Client) VAs(ctx context.Context) ([]VA, error) {
	var out []VA
	if err := c.do(ctx, http.MethodGet, "/vas", nil, &out, true); err != nil {
		return nil, err
	}
	if out == nil {
		out = []VA{}
	}
	return out, nil
}

// CategoryWorks lists the works belonging to a tag, circle or voice actor.
func (c *Client) CategoryWorks(ctx context.Context, kind, id string, q ListQuery) (Page, error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return Page{}, &Error{Kind: KindNotFound, Endpoint: "/" + kind, Message: "empty category id"}
	}
	var path string
	switch kind {
	case CategoryTag:
		path = "/tags/" + url.PathEscape(trimmed) + "/works"
	case CategoryCircle:
		path = "/circles/" + url.PathEscape(trimmed) + "/works"
	case CategoryVA:
		path = "/vas/" + url.PathEscape(trimmed) + "/works"
	default:
		return Page{}, &Error{Kind: KindNotFound, Endpoint: "/" + kind, Message: "unknown category kind"}
	}

	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, path+"?"+q.values().Encode(), nil, &raw, true); err != nil {
		return Page{}, err
	}
	return decodeWorks(raw, q)
}
