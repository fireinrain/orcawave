package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	ProgressMarked    = "marked"
	ProgressListening = "listening"
	ProgressListened  = "listened"
	ProgressReplay    = "replay"
	ProgressPostponed = "postponed"
)

var progressLabels = map[string]string{
	ProgressMarked:    "想听",
	ProgressListening: "在听",
	ProgressListened:  "听过",
	ProgressReplay:    "重听",
	ProgressPostponed: "搁置",
}

var validProgress = map[string]bool{
	ProgressMarked:    true,
	ProgressListening: true,
	ProgressListened:  true,
	ProgressReplay:    true,
	ProgressPostponed: true,
}

// NormalizeProgress 校验五档进度取值。
// 上游不接受空串（400 progress: Invalid value），清空必须用 DELETE 或传 null，
// 因此这里空串视为非法输入，由调用方显式走 ClearReview。
func NormalizeProgress(p string) (string, bool) {
	trimmed := strings.TrimSpace(strings.ToLower(p))
	if validProgress[trimmed] {
		return trimmed, true
	}
	return "", false
}

// ProgressLabel 返回进度的中文标签，未知取值返回空串。
func ProgressLabel(p string) string {
	return progressLabels[strings.TrimSpace(p)]
}

// ProgressValues 列出全部合法进度，供前端下拉与文档使用。
func ProgressValues() []string {
	return []string{ProgressMarked, ProgressListening, ProgressListened, ProgressReplay, ProgressPostponed}
}

// ReviewUpdate 描述一次 PUT /api/review 的写入意图。
// 每个字段是三态：零值省略、Set(v) 写入、Clear() 发 null。
// 上游不接受空串（400），清空必须显式发 null，故不能用 *T 表达。
type ReviewUpdate struct {
	Rating     Optional[float64]
	ReviewText Optional[string]
	Progress   Optional[string]
}

// Empty 报告本次更新是否没有任何字段，避免发出无意义的空请求。
func (u ReviewUpdate) Empty() bool {
	return !u.Rating.Present && !u.ReviewText.Present && !u.Progress.Present
}

type reviewBody struct {
	WorkID     int               `json:"work_id"`
	Rating     Optional[float64] `json:"rating,omitzero"`
	ReviewText Optional[string]  `json:"review_text,omitzero"`
	Progress   Optional[string]  `json:"progress,omitzero"`
}

// UpdateReview 写入评分、短评或进度。
// 上游只接受数字 work id（如 1709667），不接受 workno（RJ01709667）。
// 注意：不能 omitempty——清空字段必须显式发 null，omitempty 会把 nil 字段直接丢掉。
func (c *Client) UpdateReview(ctx context.Context, workID int, update ReviewUpdate) error {
	if workID <= 0 {
		return &Error{Kind: KindNotFound, Endpoint: "/review", Message: "invalid work id"}
	}
	if update.Empty() {
		return &Error{Kind: KindNotFound, Endpoint: "/review", Message: "empty review update"}
	}
	if update.Progress.Present && update.Progress.Value != nil {
		if _, ok := NormalizeProgress(*update.Progress.Value); !ok {
			return &Error{Kind: KindNotFound, Endpoint: "/review", Message: "invalid progress value"}
		}
	}
	if update.Rating.Present && update.Rating.Value != nil {
		if *update.Rating.Value < 0 || *update.Rating.Value > 5 {
			return &Error{Kind: KindNotFound, Endpoint: "/review", Message: "rating out of range"}
		}
	}

	payload, err := json.Marshal(reviewBody{
		WorkID:     workID,
		Rating:     update.Rating,
		ReviewText: update.ReviewText,
		Progress:   update.Progress,
	})
	if err != nil {
		return fmt.Errorf("encode review body: %w", err)
	}
	return c.do(ctx, http.MethodPut, "/review", payload, nil, true)
}

// ClearReview 删除整条标记（评分、短评、进度一起清掉）。
// 上游 DELETE 只接受 query 参数，放 body 会 400。
func (c *Client) ClearReview(ctx context.Context, workID int) error {
	if workID <= 0 {
		return &Error{Kind: KindNotFound, Endpoint: "/review", Message: "invalid work id"}
	}
	q := url.Values{}
	q.Set("work_id", strconv.Itoa(workID))
	return c.do(ctx, http.MethodDelete, "/review?"+q.Encode(), nil, nil, true)
}

// ListReviews 读取当前账号的全部标记/评价，按最近更新倒序。
// markedOnly 为 true 时附加 filter=marked，仅返回进度为「想听」的记录。
//
// 实测（guest 账号只读验证）：
//   - 无 filter      -> total 12279，进度混杂 listening/postponed/marked
//   - filter=marked  -> total 1390，全部为 marked
//   - filter=none    -> 400（该端点只接受 marked 这一种取值）
func (c *Client) ListReviews(ctx context.Context, page, pageSize int, markedOnly bool) (Page, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = DefaultPageSize
	}

	q := url.Values{}
	q.Set("order", "updated_at")
	q.Set("sort", "desc")
	q.Set("page", strconv.Itoa(page))
	q.Set("pageSize", strconv.Itoa(pageSize))
	if markedOnly {
		q.Set("filter", "marked")
	}

	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, "/review?"+q.Encode(), nil, &raw, true); err != nil {
		return Page{}, err
	}
	return decodeWorks(raw, ListQuery{Page: page, PageSize: pageSize})
}

type NeighborRequest struct {
	ItemID   string
	Keyword  string
	Page     int
	PageSize int
}

// ItemNeighbors 返回与指定作品相似的作品。
// 上游要求 itemId 为去掉 RJ 前缀的 workno（如 01709667），而非数字 id。
func (c *Client) ItemNeighbors(ctx context.Context, req NeighborRequest) (Page, error) {
	itemID := strings.TrimSpace(req.ItemID)
	itemID = strings.TrimPrefix(strings.TrimPrefix(itemID, "RJ"), "rj")
	if itemID == "" {
		return Page{}, &Error{Kind: KindNotFound, Endpoint: "/recommender/item-neighbors", Message: "empty item id"}
	}
	page := req.Page
	if page < 1 {
		page = 1
	}
	size := req.PageSize
	if size < 1 || size > 100 {
		size = DefaultPageSize
	}

	// 上游前端只发这四个字段，不接受 page/pageSize（带上会返回空列表）。
	// 分页能力由调用方按 pageSize 截断实现。
	body := map[string]any{
		"keyword":             strings.TrimSpace(req.Keyword),
		"itemId":              itemID,
		"localSubtitledWorks": []int{},
		"withPlaylistStatus":  []int{},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return Page{}, fmt.Errorf("encode neighbors body: %w", err)
	}

	var raw json.RawMessage
	if err := c.do(ctx, http.MethodPost, "/recommender/item-neighbors", payload, &raw, true); err != nil {
		return Page{}, err
	}
	p, err := decodeWorks(raw, ListQuery{Page: page, PageSize: size})
	if err != nil {
		return Page{}, err
	}
	// 上游一次返回全量，这里按 pageSize 做本地截断。
	if size > 0 && len(p.Works) > size {
		p.Works = p.Works[:size]
	}
	return p, nil
}

// FeedbackEvent 是站点推荐系统的收听行为事件名。
//
// 实测：上游前端在播放过程中按里程碑上报，枚举值包括
// start-listen / listen-5mins / listen-15mins / listen-30mins / listen-60mins
// listen-30percent / listen-60percent / open-detail。
// 传其它值会返回 400 type: Invalid value。
// 当前 MVP 由前端直接传事件名字符串，仅测试固定使用 start-listen。
type FeedbackEvent string

const (
	FeedbackStartListen FeedbackEvent = "start-listen"
)

// Feedback 上报一条推荐行为事件。
//
// 实测：POST /api/recommender/feedback，body 只有 {type, recommenderUuid, itemId} 三个字段，
// guest 账号可用并返回 1；itemId 用站点原样 work id（不带 RJ 前缀）。
func (c *Client) Feedback(ctx context.Context, event FeedbackEvent, recommenderUUID, itemID string) error {
	itemID = strings.TrimSpace(itemID)
	itemID = strings.TrimPrefix(strings.TrimPrefix(itemID, "RJ"), "rj")
	if itemID == "" {
		return &Error{Kind: KindNotFound, Endpoint: "/recommender/feedback", Message: "empty item id"}
	}
	body := map[string]any{
		"type":            string(event),
		"recommenderUuid": recommenderUUID,
		"itemId":          itemID,
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode feedback body: %w", err)
	}
	var raw json.RawMessage
	return c.do(ctx, http.MethodPost, "/recommender/feedback", payload, &raw, true)
}
