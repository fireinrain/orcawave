package dto

import (
	"encoding/json"
	"testing"

	"orcawave/internal/api"
)

func TestProgressOptionsCoverAllValues(t *testing.T) {
	opts := ProgressOptions()
	if len(opts) != 5 {
		t.Fatalf("expected 5 options, got %d", len(opts))
	}
	for _, o := range opts {
		if o.Value == "" || o.Label == "" {
			t.Fatalf("option must have value and label: %+v", o)
		}
	}
}

func TestReviewInputToUpdateTriState(t *testing.T) {
	rating := 4.0
	text := ""
	progress := ""

	u := ReviewInput{Rating: &rating, ReviewText: &text, Progress: &progress}.ToUpdate()
	if !u.Rating.Present || u.Rating.Value == nil || *u.Rating.Value != 4 {
		t.Fatalf("rating should be Set(4), got %+v", u.Rating)
	}
	if !u.ReviewText.Present || u.ReviewText.Value != nil {
		t.Fatalf("empty text should become Clear, got %+v", u.ReviewText)
	}
	if !u.Progress.Present || u.Progress.Value != nil {
		t.Fatalf("empty progress should become Clear, got %+v", u.Progress)
	}
}

func TestReviewInputOmitsNilFields(t *testing.T) {
	u := ReviewInput{WorkID: 1}.ToUpdate()
	if u.Empty() != true {
		t.Fatal("nil fields must produce an empty update")
	}
}

func TestReviewInputClearSerializesAsNull(t *testing.T) {
	progress := ""
	u := ReviewInput{Progress: &progress}.ToUpdate()
	b, err := json.Marshal(struct {
		Progress api.Optional[string] `json:"progress,omitzero"`
	}{Progress: u.Progress})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(b) != `{"progress":null}` {
		t.Fatalf("got %s, want {\"progress\":null}", b)
	}
}

// TestReviewInputZeroRatingClears 锁定实测语义：上游 rating=null 才能清空评分，
// 而 Go 侧 *float64 收到 JSON null 会解码为 nil（= 不修改），因此前端必须传 0，
// 由 ToUpdate 转成 Clear 并序列化为 null。
func TestReviewInputZeroRatingClears(t *testing.T) {
	zero := 0.0
	u := ReviewInput{Rating: &zero}.ToUpdate()
	if !u.Rating.Present || u.Rating.Value != nil {
		t.Fatalf("rating 0 should become Clear, got %+v", u.Rating)
	}
	b, err := json.Marshal(struct {
		Rating api.Optional[float64] `json:"rating,omitzero"`
	}{Rating: u.Rating})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(b) != `{"rating":null}` {
		t.Fatalf("got %s, want {\"rating\":null}", b)
	}
}

// TestReviewInputNullDecodesAsUnchanged 说明前端传 JSON null 的后果：
// 指针为 nil，语义是「不修改」，不会清空上游字段。
func TestReviewInputNullDecodesAsUnchanged(t *testing.T) {
	var in ReviewInput
	if err := json.Unmarshal([]byte(`{"workId":1,"rating":null,"reviewText":null,"progress":null}`), &in); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !in.ToUpdate().Empty() {
		t.Fatal("null fields must decode to nil and produce an empty update")
	}
}
