package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"orcawave/internal/api"
)

// favoriteServer mimics the playlist endpoints used by the favourite feature.
type favoriteServer struct {
	listCalls   atomic.Int32
	memberCalls atomic.Int32
	addCalls    atomic.Int32
	removeCalls atomic.Int32
	editCalls   atomic.Int32
	deleteCalls atomic.Int32
	exist       atomic.Bool
}

func (f *favoriteServer) handler(t *testing.T) http.Handler {
	t.Helper()
	markedID := "marked-id"

	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"token":"` + testJWT() + `","user":{"name":"guest","loggedIn":true}}`))
	})
	mux.HandleFunc("/api/playlist/get-playlists", func(w http.ResponseWriter, r *http.Request) {
		f.listCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"playlists": []map[string]any{
				{"id": "liked-id", "name": api.SystemPlaylistLiked, "works_count": 10},
				{"id": markedID, "name": api.SystemPlaylistMarked, "works_count": 2570},
			},
			"pagination": map[string]any{"page": 1, "pageSize": 20, "totalCount": 2},
		})
	})
	mux.HandleFunc("/api/playlist/get-work-exist-status-in-my-playlists", func(w http.ResponseWriter, r *http.Request) {
		f.memberCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"playlists": []map[string]any{
				{"id": "liked-id", "name": api.SystemPlaylistLiked, "exist": false},
				{"id": markedID, "name": api.SystemPlaylistMarked, "exist": f.exist.Load()},
			},
		})
	})
	mux.HandleFunc("/api/playlist/add-works-to-playlist", func(w http.ResponseWriter, r *http.Request) {
		f.addCalls.Add(1)
		f.exist.Store(true)
		_, _ = w.Write([]byte(`{"id":"marked-id","rowCount":1}`))
	})
	mux.HandleFunc("/api/playlist/remove-works-from-playlist", func(w http.ResponseWriter, r *http.Request) {
		f.removeCalls.Add(1)
		f.exist.Store(false)
		_, _ = w.Write([]byte(`{"id":"marked-id","rowCount":1}`))
	})
	mux.HandleFunc("/api/playlist/create-playlist", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"custom-id"}`))
	})
	mux.HandleFunc("/api/playlist/edit-playlist-metadata", func(w http.ResponseWriter, r *http.Request) {
		f.editCalls.Add(1)
		_, _ = w.Write([]byte(`{"message":"ok"}`))
	})
	mux.HandleFunc("/api/playlist/delete-playlist", func(w http.ResponseWriter, r *http.Request) {
		f.deleteCalls.Add(1)
		_, _ = w.Write([]byte(`{"message":"ok"}`))
	})
	mux.HandleFunc("/api/playlist/get-playlist-works", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"works":      []map[string]any{{"id": 1233310, "title": "四十九日えっち。"}},
			"pagination": map[string]any{"page": 1, "pageSize": 20, "totalCount": 2570},
		})
	})
	return mux
}

func testJWT() string {
	// A syntactically valid JWT with a far-future exp; signature is not verified.
	return "eyJhbGciOiJIUzI1NiJ9." + "eyJleHAiOjQwOTk2NDQ4MDB9" + ".sig"
}

func TestFavoriteStatusTracksMarkedPlaylist(t *testing.T) {
	fs := &favoriteServer{}
	srv := httptest.NewServer(fs.handler(t))
	t.Cleanup(srv.Close)

	lib := NewLibraryService()
	ctx := context.Background()

	status, err := lib.FavoriteStatus(ctx, srv.URL, 1233310)
	if err != nil {
		t.Fatalf("favorite status: %v", err)
	}
	if status.Favorite {
		t.Fatal("expected work to be unmarked initially")
	}

	if err := lib.SetFavorite(ctx, srv.URL, 1233310, true); err != nil {
		t.Fatalf("set favorite: %v", err)
	}
	if fs.addCalls.Load() != 1 {
		t.Fatalf("expected 1 add call, got %d", fs.addCalls.Load())
	}

	status, err = lib.FavoriteStatus(ctx, srv.URL, 1233310)
	if err != nil {
		t.Fatalf("favorite status: %v", err)
	}
	if !status.Favorite {
		t.Fatal("expected work to be marked after toggle")
	}
	if status.PlaylistID != "marked-id" {
		t.Fatalf("unexpected playlist id %q", status.PlaylistID)
	}

	if err := lib.SetFavorite(ctx, srv.URL, 1233310, false); err != nil {
		t.Fatalf("unset favorite: %v", err)
	}
	if fs.removeCalls.Load() != 1 {
		t.Fatalf("expected 1 remove call, got %d", fs.removeCalls.Load())
	}

	status, err = lib.FavoriteStatus(ctx, srv.URL, 1233310)
	if err != nil {
		t.Fatalf("favorite status: %v", err)
	}
	if status.Favorite {
		t.Fatal("expected work to be unmarked after removal")
	}
}

func TestSystemPlaylistIDIsCached(t *testing.T) {
	fs := &favoriteServer{}
	srv := httptest.NewServer(fs.handler(t))
	t.Cleanup(srv.Close)

	lib := NewLibraryService()
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if _, err := lib.Favorites(ctx, srv.URL, 1, 20); err != nil {
			t.Fatalf("favorites %d: %v", i, err)
		}
	}
	// The reserved id is resolved once, then reused across list requests.
	if got := fs.listCalls.Load(); got != 1 {
		t.Fatalf("expected playlist list to be cached after 3 calls, got %d calls", got)
	}
}

func TestSetFavoriteClearsCacheOnProxyChange(t *testing.T) {
	fs := &favoriteServer{}
	srv := httptest.NewServer(fs.handler(t))
	t.Cleanup(srv.Close)

	lib := NewLibraryService()
	ctx := context.Background()

	if _, err := lib.Favorites(ctx, srv.URL, 1, 20); err != nil {
		t.Fatalf("favorites: %v", err)
	}
	if got := fs.listCalls.Load(); got != 1 {
		t.Fatalf("expected 1 list call, got %d", got)
	}

	lib.SetProxyURL("socks5://127.0.0.1:7890")
	if _, err := lib.Favorites(ctx, srv.URL, 1, 20); err != nil {
		t.Fatalf("favorites after proxy change: %v", err)
	}
	if got := fs.listCalls.Load(); got != 2 {
		t.Fatalf("expected cache reset after proxy change, got %d list calls", got)
	}
}

func TestFavoritesReturnsProxiedPage(t *testing.T) {
	fs := &favoriteServer{}
	srv := httptest.NewServer(fs.handler(t))
	t.Cleanup(srv.Close)

	lib := NewLibraryService()
	ctx := context.Background()

	page, err := lib.Favorites(ctx, srv.URL, 1, 20)
	if err != nil {
		t.Fatalf("favorites: %v", err)
	}
	if len(page.Works) != 1 {
		t.Fatalf("expected 1 work, got %d", len(page.Works))
	}
	if page.TotalCount != 2570 {
		t.Fatalf("unexpected total %d", page.TotalCount)
	}
	if page.Works[0].WorkNo != "RJ01233310" {
		t.Fatalf("unexpected work no %q", page.Works[0].WorkNo)
	}
}

func TestPlaylistsExposeSystemFlag(t *testing.T) {
	fs := &favoriteServer{}
	srv := httptest.NewServer(fs.handler(t))
	t.Cleanup(srv.Close)

	lib := NewLibraryService()
	list, total, err := lib.Playlists(context.Background(), srv.URL, "all", 1, 20)
	if err != nil {
		t.Fatalf("playlists: %v", err)
	}
	if total != 2 {
		t.Fatalf("unexpected total %d", total)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 playlists, got %d", len(list))
	}
	for _, p := range list {
		if !p.IsSystem {
			t.Fatalf("expected system flag for %q", p.Name)
		}
	}
}

func TestPlaylistMutationsRejectSystemPlaylist(t *testing.T) {
	fs := &favoriteServer{}
	srv := httptest.NewServer(fs.handler(t))
	t.Cleanup(srv.Close)

	lib := NewLibraryService()
	ctx := context.Background()

	if err := lib.EditPlaylist(ctx, srv.URL, "marked-id", "改名", "", 0); err == nil {
		t.Fatal("expected edit on system playlist to be rejected")
	}
	if err := lib.DeletePlaylist(ctx, srv.URL, "marked-id"); err == nil {
		t.Fatal("expected delete on system playlist to be rejected")
	}
	if err := lib.AddWorksToPlaylist(ctx, srv.URL, "marked-id", []int{1233310}); err == nil {
		t.Fatal("expected add works on system playlist to be rejected")
	}
	if err := lib.RemoveWorksFromPlaylist(ctx, srv.URL, "marked-id", []int{1233310}); err == nil {
		t.Fatal("expected remove works on system playlist to be rejected")
	}
	if got := fs.editCalls.Load(); got != 0 {
		t.Fatalf("system playlist edit must not reach upstream, got %d calls", got)
	}
	if got := fs.deleteCalls.Load(); got != 0 {
		t.Fatalf("system playlist delete must not reach upstream, got %d calls", got)
	}
}

func TestPlaylistMutationsAllowUserPlaylist(t *testing.T) {
	fs := &favoriteServer{}
	srv := httptest.NewServer(fs.handler(t))
	t.Cleanup(srv.Close)

	lib := NewLibraryService()
	ctx := context.Background()

	id, err := lib.CreatePlaylist(ctx, srv.URL, " 深夜合集 ", "睡前听", 0)
	if err != nil {
		t.Fatalf("create playlist: %v", err)
	}
	if id != "custom-id" {
		t.Fatalf("unexpected created id %q", id)
	}
	if err := lib.EditPlaylist(ctx, srv.URL, id, "新名字", "", 1); err != nil {
		t.Fatalf("edit playlist: %v", err)
	}
	if got := fs.editCalls.Load(); got != 1 {
		t.Fatalf("expected 1 edit call, got %d", got)
	}
	if err := lib.DeletePlaylist(ctx, srv.URL, id); err != nil {
		t.Fatalf("delete playlist: %v", err)
	}
	if got := fs.deleteCalls.Load(); got != 1 {
		t.Fatalf("expected 1 delete call, got %d", got)
	}
}
