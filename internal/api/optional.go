package api

import "encoding/json"

// Optional 是「不修改 / 设置为某值 / 清空为 null」三态字段。
// 上游 PUT /api/review 要求：不修改的字段必须省略，清空的字段必须显式发 null，
// 而空串会被 400 拒绝。Go 的 *T 无法区分「不修改」与「清空」，故单独定义。
type Optional[T any] struct {
	Present bool
	Value   *T
}

// Set 表示把该字段设为给定值。
func Set[T any](v T) Optional[T] { return Optional[T]{Present: true, Value: &v} }

// Clear 表示把该字段清空（JSON 中显式 null）。
func Clear[T any]() Optional[T] { return Optional[T]{Present: true} }

// MarshalJSON 实现三态序列化。
func (o Optional[T]) MarshalJSON() ([]byte, error) {
	if !o.Present {
		return []byte("null"), nil
	}
	if o.Value == nil {
		return []byte("null"), nil
	}
	return json.Marshal(o.Value)
}

// IsZero 让外层 struct 的 omitempty 正确跳过「不修改」的字段。
func (o Optional[T]) IsZero() bool { return !o.Present }
