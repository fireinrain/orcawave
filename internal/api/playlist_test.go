package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestPlaylistsDecodesAndDefaultsFilter(t *testing.T) {
	var gotFilter string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/playlist/get-playlists" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		gotFilter = r.URL.Query().Get("filterBy")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"playlists": []map[string]any{
				{"id": "marked", "name": SystemPlaylistMarked, "works_count": 2570},
				{"id": "custom", "name": "深夜向", "works_count": 12},
			},
			"pagination": map[string]any{"page": 1, "pageSize": 20, "totalCount": 2},
		})
	}))

	list, page, err := c.Playlists(context.Background(), "", 1, 20)
	if err != nil {
		t.Fatalf("playlists: %v", err)
	}
	if gotFilter != "all" {
		t.Fatalf("expected filterBy=all, got %q", gotFilter)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 playlists, got %d", len(list))
	}
	if !list[0].IsSystem() {
		t.Fatal("expected system playlist detection")
	}
	if list[1].IsSystem() {
		t.Fatal("custom playlist must not be system")
	}
	if page.EffectivePage() != 1 || page.TotalCount != 2 {
		t.Fatalf("unexpected pagination %+v", page)
	}
}

func TestPlaylistsKeepsExplicitFilter(t *testing.T) {
	var gotFilter string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotFilter = r.URL.Query().Get("filterBy")
		_ = json.NewEncoder(w).Encode(map[string]any{"playlists": []any{}})
	}))

	if _, _, err := c.Playlists(context.Background(), "owned", 1, 20); err != nil {
		t.Fatalf("playlists: %v", err)
	}
	if gotFilter != "owned" {
		t.Fatalf("expected filterBy=owned, got %q", gotFilter)
	}
}

func TestPlaylistWorksDecodesPage(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.URL.Query().Get("id"); id != "marked" {
			t.Errorf("expected playlist id, got %q", id)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"works": []map[string]any{
				{"id": 1233310, "title": "四十九日えっち。"},
			},
			"pagination": map[string]any{"page": 1, "pageSize": 20, "totalCount": 2570},
		})
	}))

	page, err := c.PlaylistWorks(context.Background(), "marked", 1, 20)
	if err != nil {
		t.Fatalf("playlist works: %v", err)
	}
	if len(page.Works) != 1 {
		t.Fatalf("expected 1 work, got %d", len(page.Works))
	}
	if page.Works[0].WorkNo() != "RJ01233310" {
		t.Fatalf("unexpected work no %q", page.Works[0].WorkNo())
	}
	if page.Pagination.TotalCount != 2570 {
		t.Fatalf("unexpected total %d", page.Pagination.TotalCount)
	}
}

func TestPlaylistWorksRejectsEmptyID(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("upstream must not be called for empty id")
	}))
	if _, err := c.PlaylistWorks(context.Background(), "  ", 1, 20); err == nil {
		t.Fatal("expected error for empty playlist id")
	}
}

func TestPlaylistMembershipReportsExist(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v := r.URL.Query().Get("version"); v != "2" {
			t.Errorf("expected version=2, got %q", v)
		}
		if id := r.URL.Query().Get("workID"); id != "1699648" {
			t.Errorf("expected workID, got %q", id)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"playlists": []map[string]any{
				{"id": "liked", "name": SystemPlaylistLiked, "exist": false},
				{"id": "marked", "name": SystemPlaylistMarked, "exist": true},
			},
		})
	}))

	list, err := c.PlaylistMembership(context.Background(), 1699648, 1, 20)
	if err != nil {
		t.Fatalf("membership: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 playlists, got %d", len(list))
	}
	if !list[1].Exist {
		t.Fatal("expected marked playlist to report exist=true")
	}
}

func TestAddAndRemoveWorksBody(t *testing.T) {
	cases := []struct {
		name   string
		call   func(c *Client) error
		path   string
		expect []int
	}{
		{"add", func(c *Client) error { return c.AddWorksToPlaylist(context.Background(), "marked", []int{1233310}) }, "/api/playlist/add-works-to-playlist", []int{1233310}},
		{"remove", func(c *Client) error {
			return c.RemoveWorksFromPlaylist(context.Background(), "marked", []int{1233310})
		}, "/api/playlist/remove-works-from-playlist", []int{1233310}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body playlistWorksBody
			c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path {
					t.Errorf("unexpected path %q", r.URL.Path)
				}
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"id": body.ID, "rowCount": 1})
			}))
			if err := tc.call(c); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if body.ID != "marked" {
				t.Fatalf("unexpected body id %q", body.ID)
			}
			if len(body.Works) != 1 || body.Works[0] != tc.expect[0] {
				t.Fatalf("unexpected works %v", body.Works)
			}
		})
	}
}

func TestMutatePlaylistWorksRejectsEmptyInput(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("upstream must not be called for empty input")
	}))
	if err := c.AddWorksToPlaylist(context.Background(), "", []int{1}); err == nil {
		t.Fatal("expected error for empty playlist id")
	}
	if err := c.AddWorksToPlaylist(context.Background(), "marked", nil); err == nil {
		t.Fatal("expected error for empty works list")
	}
}

func TestCreatePlaylistReturnsUpstreamID(t *testing.T) {
	var body createPlaylistBody
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/playlist/create-playlist" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "new-id"})
	}))

	id, err := c.CreatePlaylist(context.Background(), "  深夜合集  ", "睡前听", 1, "zh-cn")
	if err != nil {
		t.Fatalf("create playlist: %v", err)
	}
	if id != "new-id" {
		t.Fatalf("unexpected id %q", id)
	}
	if body.Name != "深夜合集" {
		t.Fatalf("expected trimmed name, got %q", body.Name)
	}
	if body.Privacy != 1 || body.Description != "睡前听" || body.Locale != "zh-cn" {
		t.Fatalf("unexpected body %+v", body)
	}
}

func TestCreatePlaylistResolvesIDByNameWhenResponseOmitsIt(t *testing.T) {
	calls := 0
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/playlist/create-playlist":
			calls++
			_, _ = w.Write([]byte(`{"message":"ok"}`))
		case "/api/playlist/get-playlists":
			if got := r.URL.Query().Get("filterBy"); got != "owned" {
				t.Errorf("expected filterBy=owned, got %q", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"playlists": []map[string]any{
					{"id": "other-id", "name": "别的列表"},
					{"id": "resolved-id", "name": "深夜合集"},
				},
				"pagination": map[string]any{"page": 1, "pageSize": 100, "totalCount": 2},
			})
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))

	id, err := c.CreatePlaylist(context.Background(), "深夜合集", "", 0, "")
	if err != nil {
		t.Fatalf("create playlist: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 create call, got %d", calls)
	}
	if id != "resolved-id" {
		t.Fatalf("unexpected resolved id %q", id)
	}
}

func TestCreatePlaylistRejectsEmptyName(t *testing.T) {
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("upstream must not be called for empty name")
	}))
	if _, err := c.CreatePlaylist(context.Background(), "   ", "", 0, "zh-cn"); err == nil {
		t.Fatal("expected error for empty playlist name")
	}
}

func TestEditPlaylistMetadataBody(t *testing.T) {
	cases := []struct {
		name     string
		id       string
		privacy  int
		wantID   string
		wantPriv int
	}{
		{"normal", "custom-id", 2, "custom-id", 2},
		{"clamps invalid privacy", "custom-id", 9, "custom-id", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body editPlaylistBody
			c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/playlist/edit-playlist-metadata" {
					t.Errorf("unexpected path %q", r.URL.Path)
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				_, _ = w.Write([]byte(`{"message":"ok"}`))
			}))
			if err := c.EditPlaylistMetadata(context.Background(), tc.id, " 新名字 ", "简介", tc.privacy); err != nil {
				t.Fatalf("edit playlist: %v", err)
			}
			if body.ID != tc.wantID {
				t.Fatalf("unexpected body id %q", body.ID)
			}
			if body.Data.Name != "新名字" || body.Data.Description != "简介" {
				t.Fatalf("unexpected metadata %+v", body.Data)
			}
			if body.Data.Privacy != tc.wantPriv {
				t.Fatalf("expected privacy %d, got %d", tc.wantPriv, body.Data.Privacy)
			}
		})
	}
}

func TestDeletePlaylistBodyAndEmptyID(t *testing.T) {
	var body deletePlaylistBody
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/playlist/delete-playlist" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		_, _ = w.Write([]byte(`{"message":"ok"}`))
	}))
	if err := c.DeletePlaylist(context.Background(), " custom-id "); err != nil {
		t.Fatalf("delete playlist: %v", err)
	}
	if body.ID != "custom-id" {
		t.Fatalf("expected trimmed id, got %q", body.ID)
	}

	guard := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("upstream must not be called for empty id")
	}))
	if err := guard.DeletePlaylist(context.Background(), "  "); err == nil {
		t.Fatal("expected error for empty playlist id")
	}
}

func TestDefaultMarkTargetPlaylistUsesGet(t *testing.T) {
	var gotMethod string
	c := newAuthClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/playlist/get-default-mark-target-playlist" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		// 实测：该端点只接受 GET，POST 会 404。
		gotMethod = r.Method
		_ = json.NewEncoder(w).Encode(Playlist{
			ID:       "620db9dd-f5ad-48b0-a10a-d46bb046bf76",
			UserName: "guest",
			Name:     SystemPlaylistMarked,
		})
	}))

	p, err := c.DefaultMarkTargetPlaylist(context.Background())
	if err != nil {
		t.Fatalf("default mark target: %v", err)
	}
	if gotMethod != http.MethodGet {
		t.Fatalf("method = %s, want GET", gotMethod)
	}
	if p.Name != SystemPlaylistMarked {
		t.Fatalf("playlist name = %s, want %s", p.Name, SystemPlaylistMarked)
	}
	if !p.IsSystem() {
		t.Fatal("marked playlist must be recognised as a system playlist")
	}
}
