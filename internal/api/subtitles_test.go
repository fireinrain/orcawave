package api

import (
	"context"
	"net/http"
	"net/url"
	"testing"
)

func TestSearchSubtitlesSendsKeywordAndPaging(t *testing.T) {
	var gotPath string
	var gotQuery url.Values
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`{"works":[],"pagination":{"currentPage":1,"pageSize":20,"totalCount":0}}`))
	}))

	if _, err := c.SearchSubtitles(context.Background(), "です", 2, 20); err != nil {
		t.Fatalf("search subtitles: %v", err)
	}
	if gotPath != "/api/search/subtitles" {
		t.Fatalf("path = %s, want /api/search/subtitles", gotPath)
	}
	if gotQuery.Get("keyword") != "です" {
		t.Fatalf("keyword = %q, want です", gotQuery.Get("keyword"))
	}
	if gotQuery.Get("page") != "2" {
		t.Fatalf("page = %q, want 2", gotQuery.Get("page"))
	}
	if gotQuery.Get("pageSize") != "20" {
		t.Fatalf("pageSize = %q, want 20", gotQuery.Get("pageSize"))
	}
}

func TestSearchSubtitlesDecodesCamelPagination(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"works":[{"id":344137,"title":"x","has_subtitle":true}],"pagination":{"currentPage":3,"pageSize":20,"totalCount":41}}`))
	}))

	p, err := c.SearchSubtitles(context.Background(), "です", 3, 20)
	if err != nil {
		t.Fatalf("search subtitles: %v", err)
	}
	if len(p.Works) != 1 || p.Works[0].ID != 344137 {
		t.Fatalf("works = %+v", p.Works)
	}
	if p.Pagination.CurrentPage != 3 || p.Pagination.TotalCount != 41 {
		t.Fatalf("pagination = %+v, want currentPage=3 totalCount=41", p.Pagination)
	}
}
