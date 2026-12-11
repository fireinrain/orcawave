package api

import (
	"encoding/json"
	"testing"
)

func TestWorkNo(t *testing.T) {
	cases := []struct {
		name string
		w    Work
		want string
	}{
		{"source id uppercase", Work{SourceID: "rj01707990"}, "RJ01707990"},
		{"derived from numeric id", Work{ID: 1707990}, "RJ01707990"},
		{"small id padding", Work{ID: 123}, "RJ00000123"},
		{"prefers source id", Work{ID: 1, SourceID: "BJ123456"}, "BJ123456"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.w.WorkNo(); got != c.want {
				t.Fatalf("WorkNo() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestCircleNameFallsBack(t *testing.T) {
	if got := (Work{Name: "社团"}).CircleName(); got != "社团" {
		t.Fatalf("expected name, got %q", got)
	}
	if got := (Work{Circle: Circle{Name: "circle-name"}}).CircleName(); got != "circle-name" {
		t.Fatalf("expected circle fallback, got %q", got)
	}
}

func TestPaginationHasMore(t *testing.T) {
	cases := []struct {
		p    Pagination
		want bool
	}{
		{Pagination{CurrentPage: 1, PageSize: 20, TotalCount: 100}, true},
		{Pagination{CurrentPage: 5, PageSize: 20, TotalCount: 100}, false},
		{Pagination{CurrentPage: 4, PageSize: 20, TotalCount: 100}, true},
		{Pagination{CurrentPage: 1, PageSize: 0, TotalCount: 100}, false},
	}
	for _, c := range cases {
		if got := c.p.HasMore(); got != c.want {
			t.Fatalf("HasMore(%+v) = %v, want %v", c.p, got, c.want)
		}
	}
}

func TestNaturalSort(t *testing.T) {
	names := []string{"10 雨.wav", "2 风.wav", "01 开场.mp3"}
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			if !naturalLess(names[i], names[j]) && !naturalLess(names[j], names[i]) {
				t.Fatalf("inconsistent ordering between %q and %q", names[i], names[j])
			}
		}
	}
	if !naturalLess("2 风.wav", "10 雨.wav") {
		t.Fatal("2 should sort before 10")
	}
	if !naturalLess("01 开场.mp3", "2 风.wav") {
		t.Fatal("01 should sort before 2")
	}
}

func TestDedupeVersionsPrefersLossy(t *testing.T) {
	audio := []TrackNode{
		{Type: "audio", Title: "01 开场.flac"},
		{Type: "audio", Title: "01 开场.wav"},
		{Type: "audio", Title: "01 开场.mp3"},
		{Type: "audio", Title: "02 正篇.mp3"},
	}
	got := dedupeVersions(audio, PrefLossy)
	if len(got) != 2 {
		t.Fatalf("expected 2 tracks after dedupe, got %d", len(got))
	}
	if got[0].Title != "01 开场.mp3" {
		t.Fatalf("expected mp3 preferred, got %q", got[0].Title)
	}
}

func TestDedupeVersionsPrefersLossless(t *testing.T) {
	audio := []TrackNode{
		{Type: "audio", Title: "01 开场.mp3"},
		{Type: "audio", Title: "01 开场.flac"},
		{Type: "audio", Title: "01 开场.wav"},
	}
	got := dedupeVersions(audio, PrefLossless)
	if len(got) != 1 {
		t.Fatalf("expected 1 track, got %d", len(got))
	}
	if got[0].Title != "01 开场.flac" {
		t.Fatalf("expected flac preferred, got %q", got[0].Title)
	}
}

func TestSubtitlePairingExactName(t *testing.T) {
	audio := []TrackNode{{Type: "audio", Title: "01 开场.mp3", Duration: 120}}
	texts := []TrackNode{{Type: "text", Title: "01 开场.lrc", Duration: 120}}
	pairs := pairSubtitles(audio, texts)
	if len(pairs[0]) != 1 {
		t.Fatalf("expected exact-name pairing, got %d", len(pairs[0]))
	}
}

func TestSubtitlePairingScoring(t *testing.T) {
	audio := []TrackNode{{Type: "audio", Title: "01 开场.mp3", Duration: 100}}
	texts := []TrackNode{
		{Type: "text", Title: "无关字幕.srt", Duration: 400},
		{Type: "text", Title: "01 开场 中文.ass", Duration: 101},
	}
	pairs := pairSubtitles(audio, texts)
	if len(pairs[0]) != 1 {
		t.Fatalf("expected scored pairing, got %d", len(pairs[0]))
	}
	if pairs[0][0].Title != "01 开场 中文.ass" {
		t.Fatalf("paired wrong subtitle: %q", pairs[0][0].Title)
	}
}

func TestSubtitleBelowThresholdNotPaired(t *testing.T) {
	audio := []TrackNode{{Type: "audio", Title: "完全无关.mp3", Duration: 60}}
	texts := []TrackNode{{Type: "text", Title: "zzzzzzzz.srt", Duration: 600}}
	pairs := pairSubtitles(audio, texts)
	if len(pairs[0]) != 0 {
		t.Fatalf("expected no pairing below threshold, got %d", len(pairs[0]))
	}
}

func TestBuildTracksFiltersAndSorts(t *testing.T) {
	nodes := []TrackNode{
		{Type: "folder", Title: "本篇", Children: []TrackNode{
			{Type: "audio", Title: "10 终章.mp3", Duration: 90},
			{Type: "audio", Title: "2 第二段.mp3", Duration: 90},
		}},
		{Type: "text", Title: "台本.txt"},
		{Type: "image", Title: "封面.jpg"},
	}
	got := BuildTracks(nodes, PrefLossy, "zh-cn")
	if len(got) != 2 {
		t.Fatalf("expected 2 audio tracks, got %d", len(got))
	}
	if got[0].DisplayTitle != "2 第二段" {
		t.Fatalf("unexpected first track %q", got[0].DisplayTitle)
	}
}

func TestIsAudioAndSubtitle(t *testing.T) {
	if !IsAudio("a.MP3") {
		t.Fatal("MP3 should be audio")
	}
	if IsAudio("a.txt") {
		t.Fatal("txt should not be audio")
	}
	if !IsSubtitle("a.vtt") {
		t.Fatal("vtt should be subtitle")
	}
	if IsSubtitle("a.txt") {
		t.Fatal("txt is script, not subtitle")
	}
}

func TestTagDisplayFallback(t *testing.T) {
	tag := Tag{Name: "fallback", I18n: map[string]TagLabel{"zh-cn": "耳语"}}
	if got := tag.Display("zh-CN"); got != "耳语" {
		t.Fatalf("expected zh-cn i18n, got %q", got)
	}
	if got := (Tag{Name: "fallback"}).Display("zh-cn"); got != "fallback" {
		t.Fatalf("expected name fallback, got %q", got)
	}
}

func TestTagLabelAcceptsStringAndObject(t *testing.T) {
	var labels struct {
		Legacy map[string]TagLabel `json:"legacy"`
		Nested map[string]TagLabel `json:"nested"`
	}
	payload := `{"legacy":{"zh-cn":"耳语"},"nested":{"zh-cn":{"name":"耳语","history":[{"name":"耳语"}]},"ja-jp":{"name":"囁き"}}}`
	if err := json.Unmarshal([]byte(payload), &labels); err != nil {
		t.Fatalf("decode labels: %v", err)
	}
	if got := string(labels.Legacy["zh-cn"]); got != "耳语" {
		t.Fatalf("legacy string label = %q", got)
	}
	if got := string(labels.Nested["zh-cn"]); got != "耳语" {
		t.Fatalf("nested object label = %q", got)
	}
	if got := string(labels.Nested["ja-jp"]); got != "囁き" {
		t.Fatalf("nested ja label = %q", got)
	}
}

func TestVADecodesUUIDString(t *testing.T) {
	payload := `{"id":"71b7f585-7117-55a8-b9c2-736852a83a73","name":"陽向葵ゅか"}`
	var va VA
	if err := json.Unmarshal([]byte(payload), &va); err != nil {
		t.Fatalf("decode va: %v", err)
	}
	if va.ID != "71b7f585-7117-55a8-b9c2-736852a83a73" {
		t.Fatalf("unexpected va id %q", va.ID)
	}
	if va.Name != "陽向葵ゅか" {
		t.Fatalf("unexpected va name %q", va.Name)
	}
}

func TestDecodeWorksToleratesRankShapes(t *testing.T) {
	payload := `{"works":[
		{"id":1,"title":"array rank","rank":[{"term":"day","category":"voice","rank":3,"rank_date":"2026-10-02"}]},
		{"id":2,"title":"numeric rank","rank":12},
		{"id":3,"title":"null rank","rank":null},
		{"id":4,"title":"missing rank"}
	],"pagination":{"currentPage":1,"pageSize":20,"totalCount":4}}`

	page, err := decodeWorks(json.RawMessage(payload), ListQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("decode works: %v", err)
	}
	if len(page.Works) != 4 {
		t.Fatalf("expected 4 works, got %d", len(page.Works))
	}
	if page.Pagination.TotalCount != 4 {
		t.Fatalf("expected total 4, got %d", page.Pagination.TotalCount)
	}

	entries := page.Works[0].Rank
	if len(entries) != 1 {
		t.Fatalf("expected 1 rank entry, got %d", len(entries))
	}
	if entries[0].Term != "day" || entries[0].Category != "voice" || entries[0].Rank != 3 {
		t.Fatalf("unexpected rank entry: %+v", entries[0])
	}
	for _, w := range page.Works[1:] {
		if len(w.Rank) != 0 {
			t.Fatalf("work %d should have no rank entries, got %+v", w.ID, w.Rank)
		}
	}
}

func TestRankEntriesUnmarshalInvalid(t *testing.T) {
	var r RankEntries
	if err := r.UnmarshalJSON([]byte(`[{"term":"day"}]`)); err != nil {
		t.Fatalf("valid array rejected: %v", err)
	}
	if len(r) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(r))
	}
	if err := r.UnmarshalJSON([]byte(`"unexpected"`)); err != nil {
		t.Fatalf("scalar should be tolerated: %v", err)
	}
	if r != nil {
		t.Fatalf("scalar should reset rank to nil, got %+v", r)
	}
}
