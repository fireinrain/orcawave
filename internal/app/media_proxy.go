package app

import (
	"context"
	"net/http"
	"net/url"

	"orcawave/internal/media"
)

// NewMediaProxyHandler 返回供 AssetServer 中间件使用的代理处理器。
// 仅导出包级函数，避免把内部 Client 暴露进 Wails 绑定。
func NewMediaProxyHandler(s *LibraryService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/media" && r.URL.Path != "/cover" {
			http.NotFound(w, r)
			return
		}
		raw := r.URL.Query().Get("u")
		if raw == "" {
			http.Error(w, "missing media target", http.StatusBadRequest)
			return
		}
		target, err := url.QueryUnescape(raw)
		if err != nil {
			http.Error(w, "bad media target", http.StatusBadRequest)
			return
		}
		parsed, err := url.Parse(target)
		if err != nil || !parsed.IsAbs() {
			http.Error(w, "bad media target", http.StatusBadRequest)
			return
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			http.Error(w, "unsupported media scheme", http.StatusBadRequest)
			return
		}

		opts := []media.Option{
			media.WithReferer("https://asmr.one/"),
			media.WithProxy(s.ProxyURL()),
		}
		if c := s.currentClient(); c != nil && c.SameOrigin(parsed.String()) {
			opts = append(opts, media.WithTokenSource(func(context.Context) (string, error) {
				return c.Token()
			}))
		}

		proxy, err := media.NewProxy(parsed.String(), opts...)
		if err != nil {
			http.Error(w, "cannot build proxy", http.StatusBadGateway)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}
