package errs

import (
	"encoding/json"
	"errors"
	"regexp"

	"orcawave/internal/api"
)

type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
	Details   any    `json:"details"`
}

func (e Error) Error() string { return e.Message }

const (
	CodeNetwork             = "NETWORK_UNAVAILABLE"
	CodeTimeout             = "REQUEST_TIMEOUT"
	CodeUnauthorized        = "AUTH_UNAUTHORIZED"
	CodeForbidden           = "AUTH_FORBIDDEN"
	CodeNotFound            = "RESOURCE_NOT_FOUND"
	CodeRateLimited         = "RATE_LIMITED"
	CodeServer              = "SOURCE_SERVER_ERROR"
	CodeParse               = "SOURCE_PARSE_FAILED"
	CodeMediaExpired        = "MEDIA_RESOURCE_EXPIRED"
	CodeFormatUnsupported   = "MEDIA_FORMAT_UNSUPPORTED"
	CodeDecodeFailed        = "MEDIA_DECODE_FAILED"
	CodeSubtitleParseFailed = "SUBTITLE_PARSE_FAILED"
	CodeDatabase            = "DATABASE_ERROR"
	CodeDiskFull            = "DISK_FULL"
	CodeUnknown             = "UNKNOWN_ERROR"
)

type rule struct {
	code      string
	message   string
	retryable bool
	test      *regexp.Regexp
}

var rules = []rule{
	{CodeDiskFull, "缓存/下载空间不足，请打开缓存设置。", false, regexp.MustCompile(`no space left|disk full|ENOSPC`)},
	{CodeSubtitleParseFailed, "字幕文件无法读取，请重新选择文件。", false, regexp.MustCompile(`subtitle.*(parse|read)|字幕.*(解析|读取)`)},
	{CodeMediaExpired, "播放地址已失效，请重新获取并播放。", true, regexp.MustCompile(`expired|invalid signature|资源已失效`)},
	{CodeFormatUnsupported, "当前音频格式无法播放。", false, regexp.MustCompile(`unsupported|not supported|无法播放`)},
	{CodeDecodeFailed, "音频解码失败，请重试或换一条音轨。", true, regexp.MustCompile(`decode|解码`)},
	{CodeDatabase, "本地数据读取失败，已记录日志，未改动你的数据。", false, regexp.MustCompile(`sqlite|database|本地数据`)},
	{CodeUnauthorized, "登录状态已失效，请重新登录。", false, regexp.MustCompile(`status 401|unauthorized|token .*(expired|invalid)`)},
	{CodeForbidden, "没有访问该内容的权限。", false, regexp.MustCompile(`status 403|forbidden`)},
	{CodeNotFound, "内容不存在或已下架。", false, regexp.MustCompile(`status 404|not found`)},
	{CodeRateLimited, "请求过于频繁，请稍后重试。", true, regexp.MustCompile(`status 429|too many requests|请求过于频繁|rate limit`)},
	{CodeServer, "内容来源暂时不可用，请稍后重试。", true, regexp.MustCompile(`status 5\d\d|server error|bad gateway|service unavailable`)},
	{CodeTimeout, "请求超时，请重试。", true, regexp.MustCompile(`timeout|timed out|deadline exceeded|请求超时`)},
	{
		CodeNetwork,
		"当前无法连接内容来源，请检查网络或代理设置后重试。",
		true,
		regexp.MustCompile(`no such host|connection refused|connection reset|network is unreachable|dial tcp|proxyconnect|EOF`),
	},
	{CodeParse, "内容来源返回了无法识别的数据。", false, regexp.MustCompile(`unrecognized payload|invalid character|unmarshal|parse error`)},
}

func From(err error) Error {
	if err == nil {
		return Error{Code: CodeUnknown, Message: "操作失败，请重试。", Retryable: true}
	}

	if code, message, retryable, ok := fromKind(err); ok {
		return Error{Code: code, Message: message, Retryable: retryable}
	}

	raw := err.Error()
	for _, r := range rules {
		if r.test.MatchString(raw) {
			return Error{Code: r.code, Message: r.message, Retryable: r.retryable}
		}
	}

	return Error{Code: CodeUnknown, Message: "操作失败，请重试。", Retryable: true}
}

func fromKind(err error) (string, string, bool, bool) {
	switch {
	case api.IsKind(err, api.KindNetwork):
		return CodeNetwork, "当前无法连接内容来源，请检查网络或代理设置后重试。", true, true
	case api.IsKind(err, api.KindTimeout):
		return CodeTimeout, "请求超时，请重试。", true, true
	case api.IsKind(err, api.KindUnauthorized):
		return CodeUnauthorized, "登录状态已失效，请重新登录。", false, true
	case api.IsKind(err, api.KindForbidden):
		return CodeForbidden, "没有访问该内容的权限。", false, true
	case api.IsKind(err, api.KindNotFound):
		return CodeNotFound, "内容不存在或已下架。", false, true
	case api.IsKind(err, api.KindRateLimited):
		return CodeRateLimited, "请求过于频繁，请稍后重试。", true, true
	case api.IsKind(err, api.KindServer):
		return CodeServer, "内容来源暂时不可用，请稍后重试。", true, true
	case api.IsKind(err, api.KindParse):
		return CodeParse, "内容来源返回了无法识别的数据。", false, true
	}

	var structured Error
	if errors.As(err, &structured) {
		return structured.Code, structured.Message, structured.Retryable, true
	}
	return "", "", false, false
}

func Marshal(err error) []byte {
	data, jsonErr := json.Marshal(From(err))
	if jsonErr != nil {
		return nil
	}
	return data
}
