package dto

import "orcawave/internal/api"

// ProgressOption 是五档进度的展示项，供前端下拉菜单直接渲染。
type ProgressOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ProgressOptions 返回全部合法进度及其中文标签。
func ProgressOptions() []ProgressOption {
	values := api.ProgressValues()
	out := make([]ProgressOption, 0, len(values))
	for _, v := range values {
		out = append(out, ProgressOption{Value: v, Label: api.ProgressLabel(v)})
	}
	return out
}

// ReviewInput 是前端写入评分/短评/进度的入参。
// 每个字段为指针，语义三态：
//   - nil          → 本次不修改该项，请求体中省略
//   - 指向零值/空串 → 显式清空该项，上游要求发 JSON null
//   - 指向正常值    → 写入该项
//
// 注意：上游拒绝 progress 空串（400 Invalid value），清空进度请把 Progress 指向空串，
// 由 ToUpdate 转成 api.Clear；若要整条删除请改用 ClearReview。
type ReviewInput struct {
	WorkID     int      `json:"workId"`
	Rating     *float64 `json:"rating"`
	ReviewText *string  `json:"reviewText"`
	Progress   *string  `json:"progress"`
}

// ToUpdate 把前端入参转换成 api 层的三态更新意图。
func (r ReviewInput) ToUpdate() api.ReviewUpdate {
	var u api.ReviewUpdate
	if r.Rating != nil {
		if *r.Rating == 0 {
			u.Rating = api.Clear[float64]()
		} else {
			u.Rating = api.Set(*r.Rating)
		}
	}
	if r.ReviewText != nil {
		if *r.ReviewText == "" {
			u.ReviewText = api.Clear[string]()
		} else {
			u.ReviewText = api.Set(*r.ReviewText)
		}
	}
	if r.Progress != nil {
		if *r.Progress == "" {
			u.Progress = api.Clear[string]()
		} else {
			u.Progress = api.Set(*r.Progress)
		}
	}
	return u
}
