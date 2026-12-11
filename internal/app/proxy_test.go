package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"orcawave/internal/store"
)

func TestLibraryServiceSetProxyURLRebuildsClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"works":[]}`))
	}))
	t.Cleanup(srv.Close)

	lib := NewLibraryService()
	ctx := context.Background()

	first, err := lib.ensureClient(ctx, srv.URL)
	if err != nil {
		t.Fatalf("ensure client: %v", err)
	}
	cached, err := lib.ensureClient(ctx, srv.URL)
	if err != nil {
		t.Fatalf("ensure client: %v", err)
	}
	if cached != first {
		t.Fatal("client should be reused while base url and proxy stay unchanged")
	}

	lib.SetProxyURL("socks5://127.0.0.1:7890")
	if lib.ProxyURL() != "socks5://127.0.0.1:7890" {
		t.Fatalf("proxy url not stored: %q", lib.ProxyURL())
	}
	afterProxy, err := lib.ensureClient(ctx, srv.URL)
	if err != nil {
		t.Fatalf("ensure client: %v", err)
	}
	if afterProxy == first {
		t.Fatal("client must be rebuilt after the proxy changes")
	}

	lib.SetProxyURL("")
	if lib.ProxyURL() != "" {
		t.Fatalf("proxy url not cleared: %q", lib.ProxyURL())
	}
	afterClear, err := lib.ensureClient(ctx, srv.URL)
	if err != nil {
		t.Fatalf("ensure client: %v", err)
	}
	if afterClear == afterProxy {
		t.Fatal("client must be rebuilt after the proxy is cleared")
	}
}

func TestLibraryServiceSetProxyURLIsIdempotent(t *testing.T) {
	lib := NewLibraryService()
	lib.SetProxyURL("")
	lib.SetProxyURL("")
	if lib.ProxyURL() != "" {
		t.Fatalf("unexpected proxy url: %q", lib.ProxyURL())
	}
}

func TestSettingsSaveRejectsUnsupportedProxyScheme(t *testing.T) {
	svc := NewSettingsService(nil, NewLibraryService())
	next := DefaultSettings()
	next.ProxyURL = "ftp://127.0.0.1:21"
	if err := svc.Save(context.Background(), next); err == nil {
		t.Fatal("expected error for unsupported proxy scheme")
	}
	if got := svc.Get().ProxyURL; got != DefaultProxyURL {
		t.Fatalf("settings must stay unchanged on rejected save, got %q", got)
	}
}

func TestSettingsSaveNormalizesProxyURL(t *testing.T) {
	lib := NewLibraryService()
	svc := NewSettingsService(nil, lib)
	next := DefaultSettings()
	next.ProxyURL = "  127.0.0.1:7890  "
	if err := svc.Save(context.Background(), next); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if got := svc.Get().ProxyURL; got != "http://127.0.0.1:7890" {
		t.Fatalf("proxy url not normalized: %q", got)
	}
	if lib.ProxyURL() != "http://127.0.0.1:7890" {
		t.Fatalf("library proxy not applied: %q", lib.ProxyURL())
	}
}

func TestSettingsLoadWithoutRecordAppliesDefaultProxy(t *testing.T) {
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "settings.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	lib := NewLibraryService()
	svc := NewSettingsService(db, lib)
	if _, err := svc.Load(context.Background()); err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if got := lib.ProxyURL(); got != DefaultProxyURL {
		t.Fatalf("first launch must push the default proxy to the library, got %q", got)
	}
	if got := svc.Get().ProxyURL; got != DefaultProxyURL {
		t.Fatalf("first launch settings must keep the default proxy, got %q", got)
	}
}

func TestSettingsLoadWithoutStoreAppliesDefaultProxy(t *testing.T) {
	lib := NewLibraryService()
	svc := NewSettingsService(nil, lib)
	if _, err := svc.Load(context.Background()); err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if got := lib.ProxyURL(); got != DefaultProxyURL {
		t.Fatalf("store-less load must push the default proxy, got %q", got)
	}
}

func TestSettingsLoadAppliesPersistedProxy(t *testing.T) {
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "settings.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	lib := NewLibraryService()
	svc := NewSettingsService(db, lib)
	next := DefaultSettings()
	next.ProxyURL = "http://127.0.0.1:1080"
	if err := svc.Save(context.Background(), next); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	reloaded := NewSettingsService(db, lib)
	if _, err := reloaded.Load(context.Background()); err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if got := lib.ProxyURL(); got != "http://127.0.0.1:1080" {
		t.Fatalf("persisted proxy must reach the library, got %q", got)
	}
}

func TestDefaultSettingsPrefersLocalProxy(t *testing.T) {
	loaded := DefaultSettings()
	if loaded.ProxyURL != DefaultProxyURL {
		t.Fatalf("default settings must prefer the local proxy, got %q", loaded.ProxyURL)
	}
}
