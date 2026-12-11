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
	// SystemPlaylistMarked is the reserved playlist backing the favourite heart.
	SystemPlaylistMarked = "__SYS_PLAYLIST_MARKED"
	// SystemPlaylistLiked is the reserved playlist backing the like button.
	SystemPlaylistLiked = "__SYS_PLAYLIST_LIKED"
)

type Playlist struct {
	ID            string `json:"id"`
	UserName      string `json:"user_name"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Privacy       int    `json:"privacy"`
	Locale        string `json:"locale"`
	PlaybackCount int    `json:"playback_count"`
	WorksCount    int    `json:"works_count"`
	LatestWorkID  int    `json:"latestWorkID"`
	MainCoverURL  string `json:"mainCoverUrl"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	Exist         bool   `json:"exist"`
}

// IsSystem reports whether the playlist is a reserved system playlist,
// which must never be renamed or deleted from the client.
func (p Playlist) IsSystem() bool {
	return strings.HasPrefix(p.Name, "__SYS_PLAYLIST_")
}

// PlaylistPagination mirrors the playlist endpoints, which report "page"
// instead of the "currentPage" used by the works endpoints.
type PlaylistPagination struct {
	Page        int `json:"page"`
	CurrentPage int `json:"currentPage"`
	PageSize    int `json:"pageSize"`
	TotalCount  int `json:"totalCount"`
}

// EffectivePage resolves the current page across both response shapes.
func (p PlaylistPagination) EffectivePage() int {
	if p.Page > 0 {
		return p.Page
	}
	if p.CurrentPage > 0 {
		return p.CurrentPage
	}
	return 1
}

type playlistEnvelope struct {
	Playlists  []Playlist         `json:"playlists"`
	Pagination PlaylistPagination `json:"pagination"`
}

// Playlists lists the current user's playlists. filter is one of
// "all", "owned" or "liked"; an empty value defaults to "all".
func (c *Client) Playlists(ctx context.Context, filter string, page, pageSize int) ([]Playlist, PlaylistPagination, error) {
	switch filter {
	case "owned", "liked":
	default:
		filter = "all"
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = DefaultPageSize
	}

	q := url.Values{}
	q.Set("page", strconv.Itoa(page))
	q.Set("pageSize", strconv.Itoa(pageSize))
	q.Set("filterBy", filter)

	var out playlistEnvelope
	if err := c.do(ctx, http.MethodGet, "/playlist/get-playlists?"+q.Encode(), nil, &out, true); err != nil {
		return nil, PlaylistPagination{}, err
	}
	if out.Playlists == nil {
		out.Playlists = []Playlist{}
	}
	return out.Playlists, out.Pagination, nil
}

// DefaultMarkTargetPlaylist 返回当前账号收藏（心形）默认落入的目标歌单。
//
// 实测：GET /api/playlist/get-default-mark-target-playlist，guest 返回
// __SYS_PLAYLIST_MARKED 系统歌单；该方法必须用 GET，POST 会 404。
func (c *Client) DefaultMarkTargetPlaylist(ctx context.Context) (Playlist, error) {
	var out Playlist
	if err := c.do(ctx, http.MethodGet, "/playlist/get-default-mark-target-playlist", nil, &out, true); err != nil {
		return Playlist{}, err
	}
	return out, nil
}

// PlaylistWorks returns the works contained in a playlist.
func (c *Client) PlaylistWorks(ctx context.Context, id string, page, pageSize int) (Page, error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return Page{}, &Error{Kind: KindNotFound, Endpoint: "/playlist/get-playlist-works", Message: "empty playlist id"}
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = DefaultPageSize
	}

	q := url.Values{}
	q.Set("id", trimmed)
	q.Set("page", strconv.Itoa(page))
	q.Set("pageSize", strconv.Itoa(pageSize))

	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, "/playlist/get-playlist-works?"+q.Encode(), nil, &raw, true); err != nil {
		return Page{}, err
	}
	return decodeWorks(raw, ListQuery{Page: page, PageSize: pageSize})
}

// PlaylistMembership reports which playlists already contain the given work.
func (c *Client) PlaylistMembership(ctx context.Context, workID int, page, pageSize int) ([]Playlist, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = DefaultPageSize
	}

	q := url.Values{}
	q.Set("workID", strconv.Itoa(workID))
	q.Set("page", strconv.Itoa(page))
	q.Set("pageSize", strconv.Itoa(pageSize))
	q.Set("version", "2")

	var out playlistEnvelope
	if err := c.do(ctx, http.MethodGet, "/playlist/get-work-exist-status-in-my-playlists?"+q.Encode(), nil, &out, true); err != nil {
		return nil, err
	}
	if out.Playlists == nil {
		out.Playlists = []Playlist{}
	}
	return out.Playlists, nil
}

type createPlaylistBody struct {
	Name        string `json:"name"`
	Privacy     int    `json:"privacy"`
	Locale      string `json:"locale"`
	Description string `json:"description"`
	Works       []int  `json:"works"`
}

type playlistMetadata struct {
	Name        string `json:"name"`
	Privacy     int    `json:"privacy"`
	Description string `json:"description"`
}

type editPlaylistBody struct {
	ID   string           `json:"id"`
	Data playlistMetadata `json:"data"`
}

type deletePlaylistBody struct {
	ID string `json:"id"`
}

// CreatePlaylist creates a playlist and returns its id. The upstream endpoint
// may answer with only a success message, so the id is resolved by re-reading
// the owned playlist list and matching the name.
func (c *Client) CreatePlaylist(ctx context.Context, name, description string, privacy int, locale string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", &Error{Kind: KindNotFound, Endpoint: "/playlist/create-playlist", Message: "empty playlist name"}
	}
	if privacy < 0 || privacy > 2 {
		privacy = 0
	}
	if locale == "" {
		locale = "zh-cn"
	}

	payload, err := json.Marshal(createPlaylistBody{
		Name: trimmed, Privacy: privacy, Locale: locale, Description: description, Works: []int{},
	})
	if err != nil {
		return "", fmt.Errorf("encode create playlist body: %w", err)
	}

	var out struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, http.MethodPost, "/playlist/create-playlist", payload, &out, true); err != nil {
		return "", err
	}
	if out.ID != "" {
		return out.ID, nil
	}
	return c.findPlaylistByName(ctx, trimmed)
}

// EditPlaylistMetadata renames a playlist or updates its privacy/description.
func (c *Client) EditPlaylistMetadata(ctx context.Context, id, name, description string, privacy int) error {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return &Error{Kind: KindNotFound, Endpoint: "/playlist/edit-playlist-metadata", Message: "empty playlist id"}
	}
	if privacy < 0 || privacy > 2 {
		privacy = 0
	}

	payload, err := json.Marshal(editPlaylistBody{
		ID:   trimmed,
		Data: playlistMetadata{Name: strings.TrimSpace(name), Privacy: privacy, Description: description},
	})
	if err != nil {
		return fmt.Errorf("encode edit playlist body: %w", err)
	}
	return c.do(ctx, http.MethodPost, "/playlist/edit-playlist-metadata", payload, nil, true)
}

// DeletePlaylist removes a playlist. Callers must filter system playlists out
// before calling so the reserved favourites backing store is never destroyed.
func (c *Client) DeletePlaylist(ctx context.Context, id string) error {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return &Error{Kind: KindNotFound, Endpoint: "/playlist/delete-playlist", Message: "empty playlist id"}
	}

	payload, err := json.Marshal(deletePlaylistBody{ID: trimmed})
	if err != nil {
		return fmt.Errorf("encode delete playlist body: %w", err)
	}
	return c.do(ctx, http.MethodPost, "/playlist/delete-playlist", payload, nil, true)
}

func (c *Client) findPlaylistByName(ctx context.Context, name string) (string, error) {
	playlists, _, err := c.Playlists(ctx, "owned", 1, 100)
	if err != nil {
		return "", err
	}
	for _, p := range playlists {
		if p.Name == name {
			return p.ID, nil
		}
	}
	return "", &Error{Kind: KindNotFound, Endpoint: "/playlist/create-playlist", Message: "created playlist not found"}
}

type playlistWorksBody struct {
	ID    string `json:"id"`
	Works []int  `json:"works"`
}

// AddWorksToPlaylist adds works to a playlist. The upstream endpoint is
// idempotent: adding an existing work reports rowCount 0 and still returns 200.
func (c *Client) AddWorksToPlaylist(ctx context.Context, id string, works []int) error {
	return c.mutatePlaylistWorks(ctx, "/playlist/add-works-to-playlist", id, works)
}

// RemoveWorksFromPlaylist removes works from a playlist.
func (c *Client) RemoveWorksFromPlaylist(ctx context.Context, id string, works []int) error {
	return c.mutatePlaylistWorks(ctx, "/playlist/remove-works-from-playlist", id, works)
}

func (c *Client) mutatePlaylistWorks(ctx context.Context, path, id string, works []int) error {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return &Error{Kind: KindNotFound, Endpoint: path, Message: "empty playlist id"}
	}
	if len(works) == 0 {
		return &Error{Kind: KindNotFound, Endpoint: path, Message: "empty works list"}
	}

	payload, err := json.Marshal(playlistWorksBody{ID: trimmed, Works: works})
	if err != nil {
		return fmt.Errorf("encode playlist works body: %w", err)
	}
	return c.do(ctx, http.MethodPost, path, payload, nil, true)
}
