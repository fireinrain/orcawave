package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestNormalizeProgress(t *testing.T) {
	cases := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"marked", "marked", true},
		{"listening", "listening", true},
		{"listened", "listened", true},
		{"replay", "replay", true},
		{"postponed", "postponed", true},
		{"  LISTENING  ", "listening", true},
		{"", "", false},
		{"unknown", "", false},
		{"marked extra", "", false},
	}
	for _, tc := range cases {
		got, ok := NormalizeProgress(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Fatalf("NormalizeProgress(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestProgressValuesAndLabels(t *testing.T) {
	values := ProgressValues()
	if len(values) != 5 {
		t.Fatalf("expected 5 progress values, got %d", len(values))
	}
	for _, v := range values {
		if ProgressLabel(v) == "" {
			t.Fatalf("missing label for %q", v)
		}
	}
	if ProgressLabel("nope") != "" {
		t.Fatal("unknown progress should have empty label")
	}
}

func TestReviewBodyTriState(t *testing.T) {
	cases := []struct {
		name string
		body reviewBody
		want string
	}{
		{"unchanged fields omitted", reviewBody{WorkID: 1}, `{"work_id":1}`},
		{"set field serialized", reviewBody{WorkID: 1, Progress: Set("listening")}, `{"work_id":1,"progress":"listening"}`},
		{"clear field becomes null", reviewBody{WorkID: 1, Rating: Clear[float64]()}, `{"work_id":1,"rating":null}`},
		{"mixed set and clear", reviewBody{WorkID: 1, Rating: Set(4.0), ReviewText: Clear[string]()}, `{"work_id":1,"rating":4,"review_text":null}`},
	}
	for _, tc := range cases {
		got, err := json.Marshal(tc.body)
		if err != nil {
			t.Fatalf("%s: marshal: %v", tc.name, err)
		}
		if string(got) != tc.want {
			t.Fatalf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestUpdateReviewSendsExpectedBody(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		buf, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(buf, &gotBody)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "更新成功"})
	}))

	if err := c.UpdateReview(context.Background(), 1709667, ReviewUpdate{Progress: Set(ProgressListening)}); err != nil {
		t.Fatalf("update review: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Fatalf("expected PUT, got %s", gotMethod)
	}
	if gotPath != "/api/review" {
		t.Fatalf("unexpected path %s", gotPath)
	}
	if gotBody["work_id"].(float64) != 1709667 {
		t.Fatalf("work_id = %v, want 1709667", gotBody["work_id"])
	}
	if gotBody["progress"] != "listening" {
		t.Fatalf("progress = %v, want listening", gotBody["progress"])
	}
	if _, ok := gotBody["rating"]; ok {
		t.Fatal("untouched rating must be omitted")
	}
}

func TestUpdateReviewSendsExplicitNullForClear(t *testing.T) {
	var rawBody string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf, _ := io.ReadAll(r.Body)
		rawBody = string(buf)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "ok"})
	}))

	if err := c.UpdateReview(context.Background(), 42, ReviewUpdate{
		Rating:   Set(4.0),
		Progress: Clear[string](),
	}); err != nil {
		t.Fatalf("update review: %v", err)
	}
	if !strings.Contains(rawBody, `"progress":null`) {
		t.Fatalf("cleared progress must be explicit null, body=%s", rawBody)
	}
}

func TestUpdateReviewRejectsInvalidInput(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("invalid input must not reach the network")
	}))

	if err := c.UpdateReview(context.Background(), 0, ReviewUpdate{Progress: Set(ProgressMarked)}); err == nil {
		t.Fatal("expected error for zero work id")
	}
	if err := c.UpdateReview(context.Background(), 1, ReviewUpdate{}); err == nil {
		t.Fatal("expected error for empty update")
	}
	if err := c.UpdateReview(context.Background(), 1, ReviewUpdate{Progress: Set("nope")}); err == nil {
		t.Fatal("expected error for invalid progress")
	}
	if err := c.UpdateReview(context.Background(), 1, ReviewUpdate{Progress: Set("")}); err == nil {
		t.Fatal("expected error for empty progress string")
	}
	if err := c.UpdateReview(context.Background(), 1, ReviewUpdate{Rating: Set(6.0)}); err == nil {
		t.Fatal("expected error for rating out of range")
	}
}

func TestClearReviewUsesQueryParam(t *testing.T) {
	var gotMethod, gotQuery string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotQuery = r.Method, r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "删除标记成功"})
	}))

	if err := c.ClearReview(context.Background(), 1709667); err != nil {
		t.Fatalf("clear review: %v", err)
	}
	if gotMethod != http.MethodDelete {
		t.Fatalf("expected DELETE, got %s", gotMethod)
	}
	if gotQuery != "work_id=1709667" {
		t.Fatalf("query = %q, want work_id=1709667", gotQuery)
	}
}

func TestListReviewsUsesUpdatedAtOrder(t *testing.T) {
	var gotQuery string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(Page{
			Works:      []Work{{ID: 1, Title: "x"}},
			Pagination: Pagination{CurrentPage: 1, PageSize: 20, TotalCount: 1},
		})
	}))

	if _, err := c.ListReviews(context.Background(), 1, 20, false); err != nil {
		t.Fatalf("list reviews: %v", err)
	}
	for _, want := range []string{"order=updated_at", "sort=desc", "page=1", "pageSize=20"} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("query %q missing %q", gotQuery, want)
		}
	}
	if strings.Contains(gotQuery, "progress") {
		t.Fatalf("progress filter is not supported upstream, must not be sent: %q", gotQuery)
	}
	if strings.Contains(gotQuery, "filter") {
		t.Fatalf("plain review list must not send filter: %q", gotQuery)
	}
}

func TestListReviewsMarkedOnlySendsFilter(t *testing.T) {
	var gotQuery string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(Page{
			Works:      []Work{{ID: 1, Title: "x", Progress: ProgressMarked}},
			Pagination: Pagination{CurrentPage: 1, PageSize: 20, TotalCount: 1},
		})
	}))

	if _, err := c.ListReviews(context.Background(), 1, 20, true); err != nil {
		t.Fatalf("list marked reviews: %v", err)
	}
	if !strings.Contains(gotQuery, "filter=marked") {
		t.Fatalf("query %q missing filter=marked", gotQuery)
	}
	for _, want := range []string{"order=updated_at", "sort=desc", "page=1"} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("query %q missing %q", gotQuery, want)
		}
	}
}

func TestItemNeighborsStripsRJPrefix(t *testing.T) {
	var gotBody map[string]any
	var gotRaw string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/recommender/item-neighbors" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		buf, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(buf, &gotBody)
		gotRaw = string(buf)
		_ = json.NewEncoder(w).Encode(Page{
			Works:      []Work{{ID: 2, Title: "similar"}},
			Pagination: Pagination{CurrentPage: 1, PageSize: 20, TotalCount: 1},
		})
	}))

	for _, in := range []string{"RJ01709667", "rj01709667", "01709667"} {
		gotBody, gotRaw = nil, ""
		if _, err := c.ItemNeighbors(context.Background(), NeighborRequest{ItemID: in, PageSize: 20}); err != nil {
			t.Fatalf("item neighbors(%q): %v", in, err)
		}
		if gotBody["itemId"] != "01709667" {
			t.Fatalf("ItemNeighbors(%q) sent itemId=%v, want 01709667", in, gotBody["itemId"])
		}
		// 上游不接受 page/pageSize，带上会返回空列表。
		if strings.Contains(gotRaw, `"page"`) || strings.Contains(gotRaw, `"pageSize"`) {
			t.Fatalf("neighbors body must not include pagination: %s", gotRaw)
		}
	}
}

func TestItemNeighborsRejectsEmptyID(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("empty id must not reach the network")
	}))
	if _, err := c.ItemNeighbors(context.Background(), NeighborRequest{ItemID: "RJ"}); err == nil {
		t.Fatal("expected error for empty item id")
	}
}

func TestFeedbackSendsMilestoneBody(t *testing.T) {
	var gotBody map[string]any
	var gotRaw string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/recommender/feedback" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		buf, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(buf, &gotBody)
		gotRaw = string(buf)
		_, _ = w.Write([]byte("1"))
	}))

	// 实测 body 只有三个字段：type / recommenderUuid / itemId。
	err := c.Feedback(context.Background(), FeedbackStartListen, "39a0e99f-e693-4c96-82b3-9208e706afce", "RJ01709667")
	if err != nil {
		t.Fatalf("feedback: %v", err)
	}
	if gotBody["type"] != "start-listen" {
		t.Fatalf("feedback type = %v, want start-listen", gotBody["type"])
	}
	if gotBody["itemId"] != "01709667" {
		t.Fatalf("feedback itemId = %v, want 01709667 (RJ 前缀需剥离)", gotBody["itemId"])
	}
	if gotBody["recommenderUuid"] != "39a0e99f-e693-4c96-82b3-9208e706afce" {
		t.Fatalf("feedback recommenderUuid = %v", gotBody["recommenderUuid"])
	}
	for _, extra := range []string{`"page"`, `"pageSize"`, `"keyword"`} {
		if strings.Contains(gotRaw, extra) {
			t.Fatalf("feedback body must not include %s: %s", extra, gotRaw)
		}
	}
}

func TestFeedbackRejectsEmptyID(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("empty id must not reach the network")
	}))
	if err := c.Feedback(context.Background(), FeedbackStartListen, "uuid", "RJ"); err == nil {
		t.Fatal("expected error for empty item id")
	}
}
