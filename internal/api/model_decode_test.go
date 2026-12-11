package api

import (
	"encoding/json"
	"testing"
)

func TestDecodeWorksAcceptsEmptyResult(t *testing.T) {
	raw := json.RawMessage(`{"works":[],"pagination":{"currentPage":1,"pageSize":20,"totalCount":0}}`)
	p, err := decodeWorks(raw, ListQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("empty result must decode, got error: %v", err)
	}
	if len(p.Works) != 0 {
		t.Fatalf("expected 0 works, got %d", len(p.Works))
	}
	if p.Pagination.TotalCount != 0 {
		t.Fatalf("expected totalCount 0, got %d", p.Pagination.TotalCount)
	}
}

func TestDecodeWorksAcceptsEmptyResultWithoutPagination(t *testing.T) {
	raw := json.RawMessage(`{"works":[]}`)
	p, err := decodeWorks(raw, ListQuery{Page: 2, PageSize: 10})
	if err != nil {
		t.Fatalf("empty works envelope must decode, got error: %v", err)
	}
	if len(p.Works) != 0 {
		t.Fatalf("expected 0 works, got %d", len(p.Works))
	}
	if p.Pagination.CurrentPage != 2 || p.Pagination.PageSize != 10 {
		t.Fatalf("query defaults not applied: %+v", p.Pagination)
	}
}

func TestDecodeWorksRejectsUnknownShape(t *testing.T) {
	raw := json.RawMessage(`{"unexpected":"value"}`)
	if _, err := decodeWorks(raw, ListQuery{Page: 1, PageSize: 20}); err == nil {
		t.Fatal("expected error for unknown payload shape")
	}
}

func TestDecodeWorksAcceptsPopulatedEnvelope(t *testing.T) {
	raw := json.RawMessage(`{"works":[{"id":1,"title":"a"}],"pagination":{"currentPage":1,"pageSize":20,"totalCount":42}}`)
	p, err := decodeWorks(raw, ListQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(p.Works) != 1 || p.Pagination.TotalCount != 42 {
		t.Fatalf("unexpected page: %+v", p)
	}
}
