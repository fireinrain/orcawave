package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"orcawave/internal/keychain"
	"orcawave/internal/netproxy"
	"orcawave/internal/store"
)

type Settings struct {
	BaseURL        string `json:"baseUrl"`
	Language       string `json:"language"`
	PreferLossless bool   `json:"preferLossless"`
	// PlaybackRate 是新播放的默认倍速（0.5–4），1 表示原速。
	PlaybackRate   float64 `json:"playbackRate"`
	Volume         float64 `json:"volume"`
	MediaMode      string  `json:"mediaMode"`
	SleepFadeSec   float64 `json:"sleepFadeSec"`
	ProxyURL       string  `json:"proxyUrl"`
	HistoryEnabled bool    `json:"historyEnabled"`

	// 以下为规格书 §16 设置项规格对齐新增字段。
	Theme                 string  `json:"theme"`
	StartPage             string  `json:"startPage"`
	CloseBehavior         string  `json:"closeBehavior"`
	RepeatMode            string  `json:"repeatMode"`
	AutoResume            string  `json:"autoResume"`
	KeepRateOnTrackChange bool    `json:"keepRateOnTrackChange"`
	SubtitleEnabled       bool    `json:"subtitleEnabled"`
	SubtitleFontSize      int     `json:"subtitleFontSize"`
	SubtitleOffsetMs      int     `json:"subtitleOffsetMs"`
	SubtitleBgOpacity     float64 `json:"subtitleBgOpacity"`
	RequestTimeoutSec     int     `json:"requestTimeoutSec"`
	CacheLimitMB          int     `json:"cacheLimitMB"`
	CoverProtection       bool    `json:"coverProtection"`
}

func DefaultSettings() Settings {
	return Settings{
		BaseURL:        "https://api.asmr.one",
		Language:       "zh-cn",
		PreferLossless: false,
		PlaybackRate:   1,
		Volume:         0.7,
		MediaMode:      "proxy",
		SleepFadeSec:   15,
		ProxyURL:       DefaultProxyURL,
		HistoryEnabled: true,

		Theme:                 "midnight",
		StartPage:             "discover",
		CloseBehavior:         "quit",
		RepeatMode:            "off",
		AutoResume:            "ask",
		KeepRateOnTrackChange: true,
		SubtitleEnabled:       true,
		SubtitleFontSize:      22,
		SubtitleOffsetMs:      0,
		SubtitleBgOpacity:     0.4,
		RequestTimeoutSec:     15,
		CacheLimitMB:          2048,
		CoverProtection:       false,
	}
}

// DefaultProxyURL 是首次启动时优先尝试的本地代理，不可达时会自动回退直连。
const DefaultProxyURL = "socks5://127.0.0.1:7890"

const settingsKey = "settings"

const appVersion = "0.1.0"

type SettingsService struct {
	mu       sync.Mutex
	store    *store.Store
	library  *LibraryService
	paths    Paths
	settings Settings
}

func NewSettingsService(s *store.Store, lib *LibraryService) *SettingsService {
	return &SettingsService{store: s, library: lib, settings: DefaultSettings()}
}

func (s *SettingsService) Load(ctx context.Context) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.store == nil {
		s.applyLocked()
		return s.settings, nil
	}
	raw, err := s.store.GetSetting(ctx, settingsKey)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.applyLocked()
			return s.settings, nil
		}
		return Settings{}, fmt.Errorf("load settings: %w", err)
	}
	loaded := DefaultSettings()
	if err := json.Unmarshal([]byte(raw), &loaded); err != nil {
		return Settings{}, fmt.Errorf("decode settings: %w", err)
	}
	s.settings = loaded
	s.applyLocked()
	return s.settings, nil
}

func (s *SettingsService) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

func (s *SettingsService) Save(ctx context.Context, next Settings) error {
	if next.BaseURL == "" {
		next.BaseURL = DefaultSettings().BaseURL
	}
	if next.Language == "" {
		next.Language = DefaultSettings().Language
	}
	if next.MediaMode == "" {
		next.MediaMode = DefaultSettings().MediaMode
	}
	if next.Volume < 0 {
		next.Volume = 0
	}
	if next.Volume > 1 {
		next.Volume = 1
	}
	// 倍速与播放器前端一致：允许 0.5–4 倍，0 视为未设置回落原速。
	if next.PlaybackRate <= 0 {
		next.PlaybackRate = 1
	}
	if next.PlaybackRate < 0.5 {
		next.PlaybackRate = 0.5
	}
	if next.PlaybackRate > 4 {
		next.PlaybackRate = 4
	}
	proxy, err := netproxy.Normalize(next.ProxyURL)
	if err != nil {
		return err
	}
	next.ProxyURL = proxy
	next = normalizeSettings(next)

	s.mu.Lock()
	s.settings = next
	s.applyLocked()
	s.mu.Unlock()

	if s.store == nil {
		return nil
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	if err := s.store.SetSetting(ctx, settingsKey, string(raw)); err != nil {
		return err
	}
	return nil
}

// normalizeSettings 把规格书 §16 中的枚举与数值区间收敛到合法范围，
// 避免旧配置或手工改动写入非法值。
func normalizeSettings(next Settings) Settings {
	switch next.Theme {
	case "midnight", "dim", "system":
	default:
		next.Theme = "midnight"
	}
	switch next.StartPage {
	case "discover", "search", "favorites", "history", "downloads", "last":
	default:
		next.StartPage = "discover"
	}
	switch next.CloseBehavior {
	case "quit", "tray":
	default:
		next.CloseBehavior = "quit"
	}
	switch next.RepeatMode {
	case "off", "one", "queue":
	default:
		next.RepeatMode = "off"
	}
	switch next.AutoResume {
	case "ask", "auto", "off":
	default:
		next.AutoResume = "ask"
	}
	if next.SubtitleFontSize < 12 {
		next.SubtitleFontSize = 22
	}
	if next.SubtitleFontSize > 48 {
		next.SubtitleFontSize = 48
	}
	if next.SubtitleOffsetMs < -30000 {
		next.SubtitleOffsetMs = -30000
	}
	if next.SubtitleOffsetMs > 30000 {
		next.SubtitleOffsetMs = 30000
	}
	if next.SubtitleBgOpacity < 0 {
		next.SubtitleBgOpacity = 0
	}
	if next.SubtitleBgOpacity > 1 {
		next.SubtitleBgOpacity = 1
	}
	if next.RequestTimeoutSec < 5 {
		next.RequestTimeoutSec = 15
	}
	if next.RequestTimeoutSec > 120 {
		next.RequestTimeoutSec = 120
	}
	switch next.CacheLimitMB {
	case 512, 1024, 2048, 5120, 10240:
	default:
		next.CacheLimitMB = 2048
	}
	return next
}

func (s *SettingsService) AttachPaths(p Paths) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paths = p
}

// CacheUsage 返回缓存目录占用字节数与目录路径，供设置页展示。
func (s *SettingsService) CacheUsage() (int64, string) {
	s.mu.Lock()
	cacheDir := s.paths.CacheDir
	s.mu.Unlock()
	if cacheDir == "" {
		return 0, ""
	}
	var total int64
	_ = filepath.WalkDir(cacheDir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total, cacheDir
}

// ClearCache 清空缓存目录内容但保留目录结构，避免下次启动重新创建失败。
func (s *SettingsService) ClearCache() error {
	s.mu.Lock()
	cacheDir := s.paths.CacheDir
	s.mu.Unlock()
	if cacheDir == "" {
		return nil
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return fmt.Errorf("clear cache: %w", err)
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(cacheDir, entry.Name())); err != nil {
			return fmt.Errorf("clear cache: %w", err)
		}
	}
	for _, dir := range []string{s.paths.CoverDir, s.paths.SubtitleDir, s.paths.MediaBufDir} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("recreate cache dir: %w", err)
		}
	}
	return nil
}

// Version 返回当前应用版本，供设置页「关于」分区展示。
func (s *SettingsService) Version() string { return appVersion }

// AppDataDir 返回本地数据目录，供设置页展示缓存与数据库位置。
func (s *SettingsService) AppDataDir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paths.AppDataDir
}

func (s *SettingsService) applyLocked() {
	if s.library != nil {
		s.library.SetLanguage(s.settings.Language)
		s.library.SetPreferLossless(s.settings.PreferLossless)
		s.library.SetMediaMode(s.settings.MediaMode)
		s.library.SetProxyURL(s.settings.ProxyURL)
		s.library.SetRequestTimeout(time.Duration(s.settings.RequestTimeoutSec) * time.Second)
	}
}

const accountASMROne = "asmr.one"

func (s *SettingsService) SaveCredentials(username, password string) error {
	if username == "" {
		return errors.New("settings: empty username")
	}
	payload, err := json.Marshal(struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{username, password})
	if err != nil {
		return fmt.Errorf("encode credentials: %w", err)
	}
	if err := keychain.Set(accountASMROne, string(payload)); err != nil {
		return err
	}
	if s.library != nil {
		s.library.SetCredentials(username, password)
	}
	return nil
}

func (s *SettingsService) LoadCredentials() (string, string, error) {
	raw, err := keychain.Get(accountASMROne)
	if err != nil {
		if errors.Is(err, keychain.ErrNotFound) {
			return "", "", nil
		}
		return "", "", err
	}
	var payload struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return "", "", fmt.Errorf("decode credentials: %w", err)
	}
	return payload.Username, payload.Password, nil
}

func (s *SettingsService) ClearCredentials() error {
	if s.library != nil {
		s.library.SetCredentials("", "")
	}
	return keychain.Delete(accountASMROne)
}
