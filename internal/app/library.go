package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"orcawave/internal/api"
	"orcawave/internal/dto"
	"orcawave/internal/store"
)

type LibraryService struct {
	mu             sync.Mutex
	store          *store.Store
	client         *api.Client
	clientKey      string
	lang           string
	preferLossless bool
	mediaMode      string
	proxyRaw       string
	requestTimeout time.Duration
	username       string
	password       string
	systemPlaylist map[string]string
}

func NewLibraryService() *LibraryService {
	return &LibraryService{
		lang:           "zh-cn",
		mediaMode:      MediaModeProxy,
		systemPlaylist: map[string]string{},
	}
}

// AttachStore 注入本地存储，用于记录收藏时间等本地镜像数据。
func (s *LibraryService) AttachStore(st *store.Store) {
	s.mu.Lock()
	s.store = st
	s.mu.Unlock()
}

// SetProxyURL 更新出口代理地址并丢弃已缓存的 API 客户端，
// 让后续请求按新代理重建连接。空字符串表示直连。
func (s *LibraryService) SetProxyURL(raw string) {
	s.mu.Lock()
	if s.proxyRaw == raw {
		s.mu.Unlock()
		return
	}
	s.proxyRaw = raw
	s.client = nil
	s.clientKey = ""
	s.systemPlaylist = map[string]string{}
	s.mu.Unlock()
}

// ProxyURL 返回当前生效的出口代理地址，空字符串表示直连。
func (s *LibraryService) ProxyURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.proxyRaw
}

const (
	MediaModeProxy  = "proxy"
	MediaModeDirect = "direct"
)

func (s *LibraryService) SetMediaMode(mode string) {
	s.mu.Lock()
	if mode == MediaModeDirect {
		s.mediaMode = MediaModeDirect
	} else {
		s.mediaMode = MediaModeProxy
	}
	s.mu.Unlock()
}

// proxyURL 把上游媒体地址转换成前端可安全使用的地址。
// 默认走 /media/ 代理（token 只留在 Go 侧）；同源之外的上游地址原样返回。
func (s *LibraryService) proxyURL(raw string) string {
	if raw == "" {
		return ""
	}
	s.mu.Lock()
	mode := s.mediaMode
	c := s.client
	s.mu.Unlock()

	if mode == MediaModeDirect || c == nil || !c.SameOrigin(raw) {
		return raw
	}
	return "/media?u=" + url.QueryEscape(raw)
}

// coverProxyURL 把封面地址转换成前端可安全使用的地址。
func (s *LibraryService) coverProxyURL(raw string) string {
	if raw == "" {
		return ""
	}
	s.mu.Lock()
	mode := s.mediaMode
	c := s.client
	s.mu.Unlock()

	if mode == MediaModeDirect || c == nil || !c.SameOrigin(raw) {
		return raw
	}
	return "/cover?u=" + url.QueryEscape(raw)
}

func (s *LibraryService) proxyPage(p dto.Page) dto.Page {
	for i := range p.Works {
		p.Works[i].CoverURL = s.coverProxyURL(p.Works[i].CoverURL)
	}
	return p
}

func (s *LibraryService) proxyWork(w dto.Work) dto.Work {
	w.CoverURL = s.coverProxyURL(w.CoverURL)
	return w
}

// SetCredentials 更新登录凭据并丢弃已缓存的 API 客户端，
// 让后续请求用新账号重新获取 token。空用户名表示回到 guest 默认账号。
func (s *LibraryService) SetCredentials(username, password string) {
	s.mu.Lock()
	if s.username == username && s.password == password {
		s.mu.Unlock()
		return
	}
	s.username = username
	s.password = password
	s.client = nil
	s.clientKey = ""
	s.systemPlaylist = map[string]string{}
	s.mu.Unlock()
}

func (s *LibraryService) ensureClient(ctx context.Context, baseURL string) (*api.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	origin := normalizedOrRaw(defaultIfEmpty(baseURL, api.DefaultBaseURL))
	key := origin + "\x00" + s.proxyRaw + "\x00" + s.username + "\x00" + s.password + "\x00" + s.requestTimeout.String()
	if s.client != nil && s.clientKey == key {
		return s.client, nil
	}
	opts := []api.Option{api.WithProxy(s.proxyRaw)}
	if s.requestTimeout > 0 {
		opts = append(opts, api.WithTimeout(s.requestTimeout))
	}
	if s.username != "" {
		opts = append(opts, api.WithCredentials(s.username, s.password))
	}
	c, err := api.NewClient(origin, opts...)
	if err != nil {
		return nil, fmt.Errorf("create api client: %w", err)
	}
	s.client = c
	s.clientKey = key
	return c, nil
}

func normalizedOrRaw(baseURL string) string {
	if u, err := api.NormalizeBaseURL(baseURL); err == nil {
		return u.String()
	}
	return baseURL
}

func defaultIfEmpty(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// currentClient 仅用于进程内的媒体代理取 token，不暴露给 Wails 绑定。
func (s *LibraryService) currentClient() *api.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.client
}

// SetRequestTimeout 更新上游请求超时，非正值表示使用默认 30s。
func (s *LibraryService) SetRequestTimeout(d time.Duration) {
	s.mu.Lock()
	if s.requestTimeout == d {
		s.mu.Unlock()
		return
	}
	s.requestTimeout = d
	s.client = nil
	s.clientKey = ""
	s.mu.Unlock()
}

func (s *LibraryService) SetLanguage(lang string) {
	s.mu.Lock()
	s.lang = lang
	s.mu.Unlock()
}

func (s *LibraryService) Language() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lang
}

func (s *LibraryService) SetPreferLossless(v bool) {
	s.mu.Lock()
	s.preferLossless = v
	s.mu.Unlock()
}

func (s *LibraryService) ListWorks(ctx context.Context, baseURL string, page, pageSize int, order, sort string, subtitle bool) (dto.Page, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Page{}, err
	}
	p, err := c.ListWorks(ctx, api.ListQuery{
		Page: page, PageSize: pageSize, Order: order, Sort: sort, Subtitle: subtitle,
	})
	if err != nil {
		return dto.Page{}, err
	}
	return s.proxyPage(dto.PageFromAPI(c, p, s.Language())), nil
}

func (s *LibraryService) Search(ctx context.Context, baseURL, keyword string, page, pageSize int, order, sort string, subtitle bool) (dto.Page, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Page{}, err
	}
	p, err := c.Search(ctx, keyword, api.SearchOptions{
		Page: page, PageSize: pageSize, Order: order, Sort: sort,
		Subtitle: subtitle, IncludeTranslationWorks: true,
	})
	if err != nil {
		return dto.Page{}, err
	}
	return s.proxyPage(dto.PageFromAPI(c, p, s.Language())), nil
}

func (s *LibraryService) Popular(ctx context.Context, baseURL, keyword string, page, pageSize int, subtitle bool) (dto.Page, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Page{}, err
	}
	p, err := c.Popular(ctx, api.RecommenderRequest{
		Keyword: keyword, Page: page, PageSize: pageSize, Subtitle: subtitle,
	})
	if err != nil {
		return dto.Page{}, err
	}
	return s.proxyPage(dto.PageFromAPI(c, p, s.Language())), nil
}

// Recommend 返回站点个性化推荐。
//
// 实测：该端点必须带 recommenderUuid（浏览器本地生成的 UUID），
// 缺失时上游返回 401/400；带上后 guest 账号同样可用（200，total 100）。
// uuid 由前端生成并持久化，后端只透传。
func (s *LibraryService) Recommend(ctx context.Context, baseURL, keyword, recommenderUUID string, page, pageSize int, subtitle bool) (dto.Page, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Page{}, err
	}
	if recommenderUUID == "" {
		return dto.Page{}, errors.New("recommend: empty recommenderUuid")
	}
	p, err := c.RecommendForUser(ctx, api.RecommenderRequest{
		Keyword: keyword, Page: page, PageSize: pageSize, Subtitle: subtitle,
		RecommenderUUID: recommenderUUID,
	})
	if err != nil {
		return dto.Page{}, err
	}
	return s.proxyPage(dto.PageFromAPI(c, p, s.Language())), nil
}

func (s *LibraryService) RandomWork(ctx context.Context, baseURL, seed string, page int) (dto.Work, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Work{}, err
	}
	if page < 1 {
		page = 1
	}
	p, err := c.ListWorks(ctx, api.ListQuery{
		Page: page, PageSize: 1, Order: "random", Seed: seed,
	})
	if err != nil {
		return dto.Work{}, err
	}
	if len(p.Works) == 0 {
		return dto.Work{}, errors.New("library: no works returned")
	}
	return s.proxyWork(dto.WorkFromAPI(c, p.Works[0], s.Language())), nil
}

func (s *LibraryService) GetWork(ctx context.Context, baseURL string, id int) (dto.Work, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Work{}, err
	}
	w, err := c.GetWork(ctx, id)
	if err != nil {
		return dto.Work{}, err
	}
	return s.proxyWork(dto.WorkFromAPI(c, w, s.Language())), nil
}

func (s *LibraryService) GetTracks(ctx context.Context, baseURL string, id int) ([]dto.Track, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return nil, err
	}
	raw, err := c.GetTracks(ctx, id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	pref := api.PrefLossy
	if s.preferLossless {
		pref = api.PrefLossless
	}
	lang := s.lang
	s.mu.Unlock()

	flat := api.BuildTracks(raw, pref, lang)
	tracks := dto.TracksFromAPI(fmt.Sprintf("RJ%08d", id), flat)
	for i := range tracks {
		tracks[i].MediaURL = s.proxyURL(tracks[i].MediaURL)
		tracks[i].LowQualityURL = s.proxyURL(tracks[i].LowQualityURL)
		tracks[i].DownloadURL = s.proxyURL(tracks[i].DownloadURL)
		tracks[i].SubtitleURL = s.proxyURL(tracks[i].SubtitleURL)
	}
	return tracks, nil
}

func (s *LibraryService) Health(ctx context.Context, baseURL string) error {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return err
	}
	return c.Health(ctx)
}

// VerifyCredentials 用传入的账号密码做一次登录验证，不改变当前生效的客户端，
// 让前端可以先确认凭据有效再落盘。
//
// 实测 /api/auth/me 返回 { user: { loggedIn, name, group, email, recommenderUuid } }，
// 这里把 name/group 一并带回，供设置页账号区展示。
func (s *LibraryService) VerifyCredentials(ctx context.Context, baseURL, username, password string) (dto.Account, error) {
	if username == "" {
		return dto.Account{}, errors.New("login: empty username")
	}
	s.mu.Lock()
	proxy := s.proxyRaw
	s.mu.Unlock()

	origin := normalizedOrRaw(defaultIfEmpty(baseURL, api.DefaultBaseURL))
	c, err := api.NewClient(origin, api.WithProxy(proxy), api.WithCredentials(username, password))
	if err != nil {
		return dto.Account{}, fmt.Errorf("create api client: %w", err)
	}
	resp, err := c.Login(ctx)
	if err != nil {
		if api.IsKind(err, api.KindUnauthorized) {
			return dto.Account{}, errors.New("用户名或密码错误")
		}
		return dto.Account{}, err
	}
	return dto.Account{
		Name:   resp.User.Name,
		Group:  resp.User.Group,
		Logged: resp.User.LoggedIn,
	}, nil
}

// systemPlaylistID resolves the reserved playlist id for the given name and
// caches it per client, so the favourite toggle costs a single request.
func (s *LibraryService) systemPlaylistID(ctx context.Context, c *api.Client, name string) (string, error) {
	key := c.Origin() + "\x00" + name
	s.mu.Lock()
	if id, ok := s.systemPlaylist[key]; ok && id != "" {
		s.mu.Unlock()
		return id, nil
	}
	s.mu.Unlock()

	playlists, _, err := c.Playlists(ctx, "all", 1, 100)
	if err != nil {
		return "", err
	}
	for _, p := range playlists {
		if p.Name != name {
			continue
		}
		s.mu.Lock()
		if s.systemPlaylist == nil {
			s.systemPlaylist = map[string]string{}
		}
		s.systemPlaylist[key] = p.ID
		s.mu.Unlock()
		return p.ID, nil
	}
	return "", fmt.Errorf("system playlist %s not found", name)
}

// Favorites lists the works marked as favourite through the reserved playlist.
func (s *LibraryService) Favorites(ctx context.Context, baseURL string, page, pageSize int) (dto.Page, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Page{}, err
	}
	id, err := s.systemPlaylistID(ctx, c, api.SystemPlaylistMarked)
	if err != nil {
		return dto.Page{}, err
	}
	p, err := c.PlaylistWorks(ctx, id, page, pageSize)
	if err != nil {
		return dto.Page{}, err
	}
	return s.proxyPage(dto.PageFromAPI(c, p, s.Language())), nil
}

// FavoriteTimes 返回本地记录的收藏时间（键为作品 ID），供收藏页按收藏时间排序。
func (s *LibraryService) FavoriteTimes(ctx context.Context) (map[string]string, error) {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return map[string]string{}, nil
	}
	times, err := st.FavoriteTimes(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(times))
	for id, t := range times {
		out[id] = t.Format(time.RFC3339)
	}
	return out, nil
}

// FavoriteStatus reports whether the given work is currently marked.
func (s *LibraryService) FavoriteStatus(ctx context.Context, baseURL string, numericID int) (dto.FavoriteStatus, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.FavoriteStatus{}, err
	}
	playlists, err := c.PlaylistMembership(ctx, numericID, 1, 100)
	if err != nil {
		return dto.FavoriteStatus{}, err
	}
	for _, p := range playlists {
		if p.Name == api.SystemPlaylistMarked && p.Exist {
			return dto.FavoriteStatus{Favorite: true, PlaylistID: p.ID}, nil
		}
	}
	return dto.FavoriteStatus{}, nil
}

// SetFavorite adds or removes a work from the reserved marked playlist.
func (s *LibraryService) SetFavorite(ctx context.Context, baseURL string, numericID int, favorite bool) error {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return err
	}
	id, err := s.systemPlaylistID(ctx, c, api.SystemPlaylistMarked)
	if err != nil {
		return err
	}
	if favorite {
		if err := c.AddWorksToPlaylist(ctx, id, []int{numericID}); err != nil {
			return err
		}
		if s.store != nil {
			work, werr := s.GetWork(ctx, baseURL, numericID)
			workID := fmt.Sprintf("rj%08d", numericID)
			if werr == nil && work.ID != "" {
				workID = work.ID
			}
			_ = s.store.MarkFavorite(ctx, workID, numericID)
		}
		return nil
	}
	if err := c.RemoveWorksFromPlaylist(ctx, id, []int{numericID}); err != nil {
		return err
	}
	if s.store != nil {
		_ = s.store.UnmarkFavorite(ctx, fmt.Sprintf("rj%08d", numericID))
	}
	return nil
}

// Playlists lists the current user's playlists.
func (s *LibraryService) Playlists(ctx context.Context, baseURL, filter string, page, pageSize int) ([]dto.Playlist, int, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return nil, 0, err
	}
	raw, pagination, err := c.Playlists(ctx, filter, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]dto.Playlist, 0, len(raw))
	for _, p := range raw {
		out = append(out, dto.PlaylistFromAPI(p))
	}
	return out, pagination.TotalCount, nil
}

// PlaylistWorks lists the works contained in a playlist.
// DefaultMarkTargetPlaylist 返回收藏默认落入的目标歌单，供设置页展示「默认收藏目标歌单」。
func (s *LibraryService) DefaultMarkTargetPlaylist(ctx context.Context, baseURL string) (dto.Playlist, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Playlist{}, err
	}
	p, err := c.DefaultMarkTargetPlaylist(ctx)
	if err != nil {
		return dto.Playlist{}, err
	}
	return dto.PlaylistFromAPI(p), nil
}

func (s *LibraryService) PlaylistWorks(ctx context.Context, baseURL, id string, page, pageSize int) (dto.Page, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Page{}, err
	}
	p, err := c.PlaylistWorks(ctx, id, page, pageSize)
	if err != nil {
		return dto.Page{}, err
	}
	return s.proxyPage(dto.PageFromAPI(c, p, s.Language())), nil
}

// assertUserPlaylist rejects mutations on the reserved system playlists,
// whose names back the favourite and like stores. The ids come from the
// per-client cache, so this guard costs no extra request after first use.
func (s *LibraryService) assertUserPlaylist(ctx context.Context, c *api.Client, id string) error {
	for _, name := range []string{api.SystemPlaylistMarked, api.SystemPlaylistLiked} {
		sysID, err := s.systemPlaylistID(ctx, c, name)
		if err != nil || sysID == "" {
			continue
		}
		if sysID == id {
			return fmt.Errorf("cannot modify system playlist %s", name)
		}
	}
	return nil
}

// CreatePlaylist creates a user playlist and returns its upstream id.
func (s *LibraryService) CreatePlaylist(ctx context.Context, baseURL, name, description string, privacy int) (string, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return "", err
	}
	return c.CreatePlaylist(ctx, name, description, privacy, s.Language())
}

// EditPlaylist renames a playlist or updates its privacy/description.
// System playlists are protected from client-side mutation.
func (s *LibraryService) EditPlaylist(ctx context.Context, baseURL, id, name, description string, privacy int) error {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return err
	}
	if err := s.assertUserPlaylist(ctx, c, id); err != nil {
		return err
	}
	return c.EditPlaylistMetadata(ctx, id, name, description, privacy)
}

// DeletePlaylist removes a user playlist. System playlists are protected.
func (s *LibraryService) DeletePlaylist(ctx context.Context, baseURL, id string) error {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return err
	}
	if err := s.assertUserPlaylist(ctx, c, id); err != nil {
		return err
	}
	return c.DeletePlaylist(ctx, id)
}

// AddWorksToPlaylist appends works to an existing playlist.
func (s *LibraryService) AddWorksToPlaylist(ctx context.Context, baseURL, id string, numericIDs []int) error {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return err
	}
	if err := s.assertUserPlaylist(ctx, c, id); err != nil {
		return err
	}
	return c.AddWorksToPlaylist(ctx, id, numericIDs)
}

// RemoveWorksFromPlaylist removes works from an existing playlist.
func (s *LibraryService) RemoveWorksFromPlaylist(ctx context.Context, baseURL, id string, numericIDs []int) error {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return err
	}
	if err := s.assertUserPlaylist(ctx, c, id); err != nil {
		return err
	}
	return c.RemoveWorksFromPlaylist(ctx, id, numericIDs)
}

// Taxonomies returns the full tag, circle and voice actor lists in one call,
// so the category picker never pays three round trips.
func (s *LibraryService) Taxonomies(ctx context.Context, baseURL string) ([]dto.TaxonomyItem, []dto.TaxonomyItem, []dto.TaxonomyItem, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return nil, nil, nil, err
	}
	lang := s.Language()

	tags, err := c.Tags(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	circles, err := c.Circles(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	vas, err := c.VAs(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	return dto.TagsFromAPI(tags, lang), dto.CirclesFromAPI(circles, lang), dto.VAsFromAPI(vas, lang), nil
}

// CategoryWorks lists the works under one tag, circle or voice actor.
func (s *LibraryService) CategoryWorks(ctx context.Context, baseURL, kind, id string, page, pageSize int, order, sort string, subtitle bool) (dto.Page, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Page{}, err
	}
	p, err := c.CategoryWorks(ctx, kind, id, api.ListQuery{
		Page: page, PageSize: pageSize, Order: order, Sort: sort, Subtitle: subtitle,
	})
	if err != nil {
		return dto.Page{}, err
	}
	return s.proxyPage(dto.PageFromAPI(c, p, s.Language())), nil
}

// ProgressOptions 返回五档进度选项，供前端下拉菜单渲染。
func (s *LibraryService) ProgressOptions() []dto.ProgressOption {
	return dto.ProgressOptions()
}

// UpdateReview 写入评分、短评或进度。nil 字段表示本次不修改该项。
func (s *LibraryService) UpdateReview(ctx context.Context, baseURL string, input dto.ReviewInput) error {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return err
	}
	return c.UpdateReview(ctx, input.WorkID, input.ToUpdate())
}

// ClearReview 删除整条标记（评分、短评、进度一并清空）。
func (s *LibraryService) ClearReview(ctx context.Context, baseURL string, workID int) error {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return err
	}
	return c.ClearReview(ctx, workID)
}

// Neighbors 返回与指定作品相似的作品，workNo 支持带或不带 RJ 前缀。
// Feedback 上报收听里程碑事件（start-listen / listen-5mins / open-detail 等）。
//
// 站点用它给推荐系统积累行为数据，guest 同样可上报。
func (s *LibraryService) Feedback(ctx context.Context, baseURL, event, workNo, recommenderUUID string) error {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return err
	}
	return c.Feedback(ctx, api.FeedbackEvent(event), recommenderUUID, workNo)
}

func (s *LibraryService) Neighbors(ctx context.Context, baseURL, workNo string, page, pageSize int) (dto.Page, error) {
	c, err := s.ensureClient(ctx, baseURL)
	if err != nil {
		return dto.Page{}, err
	}
	p, err := c.ItemNeighbors(ctx, api.NeighborRequest{
		ItemID: workNo, Page: page, PageSize: pageSize,
	})
	if err != nil {
		return dto.Page{}, err
	}
	return s.proxyPage(dto.PageFromAPI(c, p, s.Language())), nil
}
