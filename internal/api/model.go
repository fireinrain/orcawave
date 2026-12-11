package api

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type Tag struct {
	ID    int                 `json:"id"`
	Name  string              `json:"name"`
	I18n  map[string]TagLabel `json:"i18n"`
	Count int                 `json:"count"`
}

// TagLabel 兼容上游 i18n 字段的两种形态：早期接口直接给字符串，
// 现在返回 {"name": ..., "history": [...]} 对象。
type TagLabel string

func (l *TagLabel) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*l = ""
		return nil
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*l = TagLabel(s)
		return nil
	}
	var obj struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	*l = TagLabel(obj.Name)
	return nil
}

func (t Tag) Display(lang string) string {
	for _, key := range i18nOrder(lang) {
		if v := strings.TrimSpace(string(t.I18n[key])); v != "" {
			return v
		}
	}
	return t.Name
}

func i18nOrder(lang string) []string {
	base := strings.ToLower(strings.ReplaceAll(lang, "_", "-"))
	switch {
	case strings.HasPrefix(base, "zh-tw") || strings.HasPrefix(base, "zh-hk"):
		return []string{"zh-tw", "zh-cn", "ja-jp", "en-us"}
	case strings.HasPrefix(base, "zh"):
		return []string{"zh-cn", "zh-tw", "ja-jp", "en-us"}
	case strings.HasPrefix(base, "en"):
		return []string{"en-us", "zh-cn", "zh-tw", "ja-jp"}
	default:
		return []string{"ja-jp", "zh-cn", "zh-tw", "en-us"}
	}
}

type Circle struct {
	ID       int                 `json:"id"`
	Name     string              `json:"name"`
	Count    int                 `json:"count"`
	SourceID string              `json:"source_id"`
	I18n     map[string]TagLabel `json:"i18n"`
}

func (c Circle) Display(lang string) string {
	for _, key := range i18nOrder(lang) {
		if v := strings.TrimSpace(string(c.I18n[key])); v != "" {
			return v
		}
	}
	return c.Name
}

// VA 的 id 在上游是 UUID 字符串，早期接口为数字，这里统一按字符串保存。
type VA struct {
	ID    string              `json:"id"`
	Name  string              `json:"name"`
	Count int                 `json:"count"`
	I18n  map[string]TagLabel `json:"i18n"`
}

func (v VA) Display(lang string) string {
	for _, key := range i18nOrder(lang) {
		if s := strings.TrimSpace(string(v.I18n[key])); s != "" {
			return s
		}
	}
	return v.Name
}

type LanguageEdition struct {
	Lang         string `json:"lang"`
	Label        string `json:"label"`
	WorkNo       string `json:"workno"`
	EditionID    int    `json:"edition_id"`
	DisplayOrder int    `json:"display_order"`
}

// RankEntry 描述单个榜单名次，例如 day/voice 榜单第 3 名。
type RankEntry struct {
	Term     string `json:"term"`
	Category string `json:"category"`
	Rank     int    `json:"rank"`
	RankDate string `json:"rank_date"`
}

// RankEntries 兼容上游 rank 字段的多变形态：榜单为数组，部分作品为数字或 null。
// 未提供 rank 的作品保持为空切片，调用方无需判空。
type RankEntries []RankEntry

func (r *RankEntries) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*r = nil
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var entries []RankEntry
		if err := json.Unmarshal(data, &entries); err != nil {
			return err
		}
		*r = entries
		return nil
	}
	*r = nil
	return nil
}

type Work struct {
	ID                int               `json:"id"`
	Title             string            `json:"title"`
	CircleID          int               `json:"circle_id"`
	Name              string            `json:"name"`
	Circle            Circle            `json:"circle"`
	NSFW              bool              `json:"nsfw"`
	Release           string            `json:"release"`
	CreateDate        string            `json:"create_date"`
	DLCount           int               `json:"dl_count"`
	Price             int               `json:"price"`
	ReviewCount       int               `json:"review_count"`
	RateCount         int               `json:"rate_count"`
	RateAverage       float64           `json:"rate_average_2dp"`
	Rank              RankEntries       `json:"rank"`
	HasSubtitle       bool              `json:"has_subtitle"`
	Duration          int               `json:"duration"`
	AgeCategory       string            `json:"age_category_string"`
	SourceType        string            `json:"source_type"`
	SourceID          string            `json:"source_id"`
	VAs               []VA              `json:"vas"`
	Tags              []Tag             `json:"tags"`
	LanguageEditions  []LanguageEdition `json:"language_editions"`
	OriginalWorkNo    string            `json:"original_workno"`
	UserRating        float64           `json:"userRating"`
	ReviewText        string            `json:"review_text"`
	Progress          string            `json:"progress"`
	ThumbnailCoverURL string            `json:"thumbnailCoverUrl"`
	SamCoverURL       string            `json:"samCoverUrl"`
	MainCoverURL      string            `json:"mainCoverUrl"`
}

func (w Work) WorkNo() string {
	if s := strings.TrimSpace(w.SourceID); s != "" {
		return strings.ToUpper(s)
	}
	return fmt.Sprintf("RJ%08d", w.ID)
}

func (w Work) CircleName() string {
	if n := strings.TrimSpace(w.Name); n != "" {
		return n
	}
	return strings.TrimSpace(w.Circle.Name)
}

func (w Work) DurationSeconds() int {
	if w.Duration > 0 {
		return w.Duration
	}
	return 0
}

type Pagination struct {
	CurrentPage int `json:"currentPage"`
	PageSize    int `json:"pageSize"`
	TotalCount  int `json:"totalCount"`
}

func (p Pagination) HasMore() bool {
	if p.PageSize <= 0 {
		return false
	}
	return p.CurrentPage*p.PageSize < p.TotalCount
}

type Page struct {
	Works      []Work     `json:"works"`
	Pagination Pagination `json:"pagination"`
}

type TrackNode struct {
	Type             string      `json:"type"`
	Hash             string      `json:"hash"`
	Title            string      `json:"title"`
	Work             TrackWork   `json:"work"`
	WorkTitle        string      `json:"workTitle"`
	MediaStreamURL   string      `json:"mediaStreamUrl"`
	MediaDownloadURL string      `json:"mediaDownloadUrl"`
	StreamLowURL     string      `json:"streamLowQualityUrl"`
	Duration         float64     `json:"duration"`
	Size             int64       `json:"size"`
	Children         []TrackNode `json:"children"`
}

type TrackWork struct {
	ID       int    `json:"id"`
	SourceID string `json:"source_id"`
}

func decodeWorks(raw json.RawMessage, q ListQuery) (Page, error) {
	// 先按标准 {works, pagination} 信封解析。注意必须接受 works 为空数组的情况：
	// 上游对「无匹配结果」会返回 {"works":[],"pagination":{...,"totalCount":0}}，
	// 若用 len(works)>0 作为判定条件，空结果会被误判成无法识别的结构。
	var page Page
	if err := json.Unmarshal(raw, &page); err == nil && (page.Works != nil || page.Pagination != (Pagination{})) {
		return normalizePage(page, q), nil
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Page{}, &Error{Kind: KindParse, Endpoint: "/works", Cause: err}
	}
	for _, key := range []string{"data", "items", "list", "result"} {
		payload, ok := envelope[key]
		if !ok {
			continue
		}
		if err := json.Unmarshal(payload, &page); err == nil && page.Works != nil {
			return normalizePage(page, q), nil
		}
		var works []Work
		if err := json.Unmarshal(payload, &works); err == nil {
			return normalizePage(Page{Works: works}, q), nil
		}
	}

	var bare []Work
	if err := json.Unmarshal(raw, &bare); err == nil {
		return normalizePage(Page{Works: bare}, q), nil
	}
	return Page{}, &Error{Kind: KindParse, Endpoint: "/works", Message: "unrecognized payload shape"}
}

func normalizePage(p Page, q ListQuery) Page {
	if p.Works == nil {
		p.Works = []Work{}
	}
	if p.Pagination.PageSize == 0 {
		p.Pagination.PageSize = q.PageSize
		if p.Pagination.PageSize < 1 {
			p.Pagination.PageSize = DefaultPageSize
		}
	}
	if p.Pagination.CurrentPage == 0 {
		p.Pagination.CurrentPage = q.Page
		if p.Pagination.CurrentPage < 1 {
			p.Pagination.CurrentPage = 1
		}
	}
	if p.Pagination.TotalCount == 0 && len(p.Works) > 0 {
		p.Pagination.TotalCount = p.Pagination.CurrentPage*p.Pagination.PageSize - p.Pagination.PageSize + len(p.Works)
	}
	return p
}

func decodeTracks(raw json.RawMessage) ([]TrackNode, error) {
	var nodes []TrackNode
	if err := json.Unmarshal(raw, &nodes); err == nil {
		return nodes, nil
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, &Error{Kind: KindParse, Endpoint: "/tracks", Cause: err}
	}
	for _, key := range []string{"data", "tracks", "items", "children"} {
		if payload, ok := envelope[key]; ok {
			if err := json.Unmarshal(payload, &nodes); err == nil {
				return nodes, nil
			}
		}
	}
	return nil, &Error{Kind: KindParse, Endpoint: "/tracks", Message: "unrecognized payload shape"}
}

var audioExts = map[string]bool{
	".mp3": true, ".wav": true, ".flac": true, ".m4a": true,
	".ogg": true, ".opus": true, ".aac": true, ".wma": true,
}

var subtitleExts = map[string]bool{
	".vtt": true, ".lrc": true, ".srt": true, ".ass": true, ".ssa": true,
}

var lossyOrder = []string{".mp3", ".m4a", ".aac", ".ogg", ".opus"}
var losslessOrder = []string{".flac", ".wav"}

func extOf(name string) string {
	dot := strings.LastIndex(name, ".")
	if dot < 0 || dot == len(name)-1 {
		return ""
	}
	return strings.ToLower(name[dot:])
}

func stemOf(name string) string {
	dot := strings.LastIndex(name, ".")
	if dot < 0 {
		return name
	}
	return name[:dot]
}

func IsAudio(name string) bool    { return audioExts[extOf(name)] }
func IsSubtitle(name string) bool { return subtitleExts[extOf(name)] }

type QualityPref int

const (
	PrefLossy QualityPref = iota
	PrefLossless
)

type FlatTrack struct {
	Node         TrackNode
	Index        int
	DisplayTitle string
	Ext          string
	Subtitles    []TrackNode
}

func Flatten(nodes []TrackNode) []TrackNode {
	var out []TrackNode
	var walk func([]TrackNode)
	walk = func(list []TrackNode) {
		for _, n := range list {
			out = append(out, n)
			if len(n.Children) > 0 {
				walk(n.Children)
			}
		}
	}
	walk(nodes)
	return out
}

func BuildTracks(nodes []TrackNode, pref QualityPref, lang string) []FlatTrack {
	flat := Flatten(nodes)

	var audio, texts []TrackNode
	for _, n := range flat {
		switch {
		case n.Type == "audio" || (n.Type == "" && IsAudio(n.Title)):
			audio = append(audio, n)
		case n.Type == "text" && IsSubtitle(n.Title):
			texts = append(texts, n)
		}
	}

	audio = dedupeVersions(audio, pref)
	sort.SliceStable(audio, func(i, j int) bool {
		return naturalLess(audio[i].Title, audio[j].Title)
	})

	pairs := pairSubtitles(audio, texts)

	out := make([]FlatTrack, 0, len(audio))
	for i, n := range audio {
		out = append(out, FlatTrack{
			Node:         n,
			Index:        i,
			DisplayTitle: strings.TrimSpace(stemOf(n.Title)),
			Ext:          extOf(n.Title),
			Subtitles:    pairs[i],
		})
	}
	return out
}

func dedupeVersions(audio []TrackNode, pref QualityPref) []TrackNode {
	preferred := lossyOrder
	if pref == PrefLossless {
		preferred = append(append([]string{}, losslessOrder...), lossyOrder...)
	} else {
		preferred = append(append([]string{}, lossyOrder...), losslessOrder...)
	}
	rank := make(map[string]int, len(preferred))
	for i, e := range preferred {
		rank[e] = i
	}

	best := map[string]TrackNode{}
	order := []string{}
	for _, n := range audio {
		key := strings.ToLower(strings.TrimSpace(stemOf(n.Title)))
		cur, seen := best[key]
		if !seen {
			best[key] = n
			order = append(order, key)
			continue
		}
		if rank[extOf(n.Title)] < rank[extOf(cur.Title)] {
			best[key] = n
		}
	}

	out := make([]TrackNode, 0, len(order))
	for _, key := range order {
		out = append(out, best[key])
	}
	return out
}

func naturalLess(a, b string) bool {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		if isDigit(ca) && isDigit(cb) {
			sa := ia
			for ia < len(a) && isDigit(a[ia]) {
				ia++
			}
			sb := ib
			for ib < len(b) && isDigit(b[ib]) {
				ib++
			}
			na, _ := strconv.Atoi(strings.TrimLeft(a[sa:ia], "0"))
			nb, _ := strconv.Atoi(strings.TrimLeft(b[sb:ib], "0"))
			if na != nb {
				return na < nb
			}
			continue
		}
		if ca != cb {
			return ca < cb
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

const subtitleThreshold = 0.55

func pairSubtitles(audio, texts []TrackNode) map[int][]TrackNode {
	pairs := make(map[int][]TrackNode, len(audio))
	if len(texts) == 0 {
		return pairs
	}

	used := make([]bool, len(texts))
	for i, a := range audio {
		stem := strings.ToLower(strings.TrimSpace(stemOf(a.Title)))
		for j, t := range texts {
			if used[j] {
				continue
			}
			if strings.ToLower(strings.TrimSpace(stemOf(t.Title))) == stem {
				pairs[i] = append(pairs[i], t)
				used[j] = true
			}
		}
	}

	for i, a := range audio {
		if len(pairs[i]) > 0 {
			continue
		}
		bestScore, bestIdx := 0.0, -1
		for j, t := range texts {
			if used[j] {
				continue
			}
			score := 0.3*titleSimilarity(a.Title, t.Title) + 0.7*durationSimilarity(a.Duration, t.Duration)
			if score > bestScore {
				bestScore, bestIdx = score, j
			}
		}
		if bestIdx >= 0 && bestScore >= subtitleThreshold {
			pairs[i] = append(pairs[i], texts[bestIdx])
			used[bestIdx] = true
		}
	}
	return pairs
}

func titleSimilarity(a, b string) float64 {
	x := strings.ToLower(strings.TrimSpace(stemOf(a)))
	y := strings.ToLower(strings.TrimSpace(stemOf(b)))
	if x == "" || y == "" {
		return 0.5
	}
	if x == y {
		return 1
	}
	lcs := lcsLen(x, y)
	return float64(lcs) / float64(max(len(x), len(y)))
}

func lcsLen(a, b string) int {
	if a == "" || b == "" {
		return 0
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				cur[j] = prev[j-1] + 1
			} else if prev[j] >= cur[j-1] {
				cur[j] = prev[j]
			} else {
				cur[j] = cur[j-1]
			}
		}
		prev, cur = cur, prev
		for j := range cur {
			cur[j] = 0
		}
	}
	return prev[len(b)]
}

func durationSimilarity(a, b float64) float64 {
	if a <= 0 || b <= 0 {
		return 0.5
	}
	return 1 - math.Abs(a-b)/math.Max(a, b)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
