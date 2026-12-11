// Package logging 实现规格书 §17.4 的本地日志：
// 日志写入用户应用数据目录，并在落盘前过滤完整媒体 URL、授权头、
// Cookie、Token 等敏感内容。
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
)

const fileName = "orcawave.log"

const redacted = "[redacted]"

var (
	urlPattern   = regexp.MustCompile(`(?:https?|wss?)://[^\s"'<>]+`)
	secretValue  = regexp.MustCompile(`(?i)(token|authorization|cookie|password|passwd|secret)=[^\s&"']+`)
	sensitiveKey = map[string]bool{
		"url":           true,
		"media_url":     true,
		"stream_url":    true,
		"cover_url":     true,
		"subtitle_url":  true,
		"token":         true,
		"authorization": true,
		"cookie":        true,
		"password":      true,
		"secret":        true,
	}
)

// Open 打开（或创建）日志文件，返回同时写入文件与 stderr 的日志器。
// 调用方负责关闭返回的 Closer。
func Open(dir string, level slog.Level) (*slog.Logger, io.Closer, error) {
	file, err := os.OpenFile(filepath.Join(dir, fileName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, nil, err
	}
	handler := slog.NewTextHandler(io.MultiWriter(file, os.Stderr), &slog.HandlerOptions{Level: level})
	return slog.New(redactHandler{Handler: handler}), file, nil
}

// Redact 移除文本中的完整 URL 与敏感键值，供日志字段复用。
func Redact(text string) string {
	cleaned := urlPattern.ReplaceAllString(text, redacted)
	return secretValue.ReplaceAllString(cleaned, redacted)
}

type redactHandler struct {
	slog.Handler
}

func (h redactHandler) Handle(ctx context.Context, record slog.Record) error {
	next := slog.NewRecord(record.Time, record.Level, Redact(record.Message), record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		next.AddAttrs(redactAttr(attr))
		return true
	})
	return h.Handler.Handle(ctx, next)
}

func (h redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	safe := make([]slog.Attr, 0, len(attrs))
	for _, attr := range attrs {
		safe = append(safe, redactAttr(attr))
	}
	return redactHandler{Handler: h.Handler.WithAttrs(safe)}
}

func (h redactHandler) WithGroup(name string) slog.Handler {
	return redactHandler{Handler: h.Handler.WithGroup(name)}
}

func redactAttr(attr slog.Attr) slog.Attr {
	if sensitiveKey[attr.Key] {
		return slog.String(attr.Key, redacted)
	}
	switch attr.Value.Kind() {
	case slog.KindString:
		return slog.String(attr.Key, Redact(attr.Value.String()))
	case slog.KindGroup:
		group := attr.Value.Group()
		safe := make([]any, 0, len(group)*2)
		for _, item := range group {
			next := redactAttr(item)
			safe = append(safe, next.Key, next.Value)
		}
		return slog.Group(attr.Key, safe...)
	default:
		return attr
	}
}
