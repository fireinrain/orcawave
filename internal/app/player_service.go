package app

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"time"

	"orcawave/internal/dto"
	"orcawave/internal/player"
	"orcawave/internal/store"
)

type PlayerService struct {
	controller     *player.Controller
	store          *store.Store
	library        *LibraryService
	historyEnabled func() bool
	autoResumeFn   func() bool
}

// NewPlayerService 注入播放控制器、本地存储与作品服务。
// historyEnabled 读取「历史记录」开关，为 nil 时视为开启。
func NewPlayerService(c *player.Controller, s *store.Store, lib *LibraryService, historyEnabled func() bool) *PlayerService {
	return &PlayerService{controller: c, store: s, library: lib, historyEnabled: historyEnabled}
}

// SetAutoResume 注入「自动续播」策略读取函数，为 nil 时默认恢复断点。
func (s *PlayerService) SetAutoResume(fn func() bool) {
	s.autoResumeFn = fn
}

func (s *PlayerService) historyRecording() bool {
	if s.historyEnabled == nil {
		return true
	}
	return s.historyEnabled()
}

// autoResume 读取「自动续播」策略，默认开启断点恢复。
func (s *PlayerService) autoResume() bool {
	if s.autoResumeFn == nil {
		return true
	}
	return s.autoResumeFn()
}

func (s *PlayerService) State() player.State {
	return s.controller.Snapshot()
}

// ReportPlaybackError 按规格书 §17.4 记录播放错误：
// 只写 Track ID、错误码、播放器状态与平台信息，不写完整媒体 URL。
func (s *PlayerService) ReportPlaybackError(code string, playerState string) {
	snapshot := s.controller.Snapshot()
	attrs := []any{
		"code", code,
		"player_state", playerState,
		"work_id", snapshot.WorkID,
		"track_index", snapshot.TrackIndex,
		"track_id", fmt.Sprintf("%s#%d", snapshot.WorkID, snapshot.TrackIndex),
		"playing", snapshot.Playing,
		"position", snapshot.Position,
		"duration", snapshot.Duration,
		"queue_index", snapshot.QueueIndex,
		"queue_length", snapshot.QueueLength,
		"platform", runtime.GOOS,
		"arch", runtime.GOARCH,
	}
	slog.Warn("playback error", attrs...)
}

func (s *PlayerService) SetQueue(tracks []dto.Track, workTitle string) error {
	internal := make([]player.Track, 0, len(tracks))
	for _, t := range tracks {
		internal = append(internal, player.Track{
			WorkID:        t.WorkID,
			WorkTitle:     workTitle,
			Title:         t.Title,
			StreamURL:     t.MediaURL,
			SubtitleURL:   t.SubtitleURL,
			Duration:      t.DurationSec,
			LowQualityURL: t.LowQualityURL,
		})
	}
	return s.controller.SetQueue(internal)
}

// PlayWork 一次性完成「取作品 → 取曲目 → 建队列 → 播放第一轨」，
// 让前端只发一次调用就能进入播放闭环。
func (s *PlayerService) PlayWork(ctx context.Context, baseURL string, numericID int) error {
	if s.library == nil {
		return fmt.Errorf("player: library not wired")
	}
	work, err := s.library.GetWork(ctx, baseURL, numericID)
	if err != nil {
		return err
	}
	tracks, err := s.library.GetTracks(ctx, baseURL, numericID)
	if err != nil {
		return err
	}
	if len(tracks) == 0 {
		return player.ErrEmptyQueue
	}
	queue := make([]player.Track, 0, len(tracks))
	for _, t := range tracks {
		queue = append(queue, player.Track{
			WorkID:        t.WorkID,
			WorkTitle:     work.Title,
			CoverURL:      work.CoverURL,
			Title:         t.Title,
			StreamURL:     t.MediaURL,
			SubtitleURL:   t.SubtitleURL,
			Duration:      t.DurationSec,
			LowQualityURL: t.LowQualityURL,
		})
	}
	if err := s.controller.SetQueue(queue); err != nil {
		return err
	}

	startIndex := 0
	startPos := 0.0
	// 规格书 §16「自动续播」：关闭时从头播放，其余情况沿用上次断点。
	if s.store != nil && s.autoResume() {
		if p, perr := s.store.LoadProgress(ctx, work.ID); perr == nil {
			if p.TrackIndex >= 0 && p.TrackIndex < len(queue) {
				startIndex = p.TrackIndex
				if p.PositionMS > 0 {
					startPos = float64(p.PositionMS) / 1000
				}
			}
		}
	}
	if err := s.controller.PlayIndex(startIndex); err != nil {
		return err
	}
	if startPos > 0 {
		s.controller.Seek(startPos)
	}

	if s.store != nil && s.historyRecording() {
		_ = s.store.AppendHistory(ctx, store.HistoryEntry{
			WorkID: work.ID, NumericID: work.NumericID, Title: work.Title,
			TrackIndex: startIndex, PositionMS: int64(startPos * 1000),
		})
	}
	return nil
}

func (s *PlayerService) Queue() []player.Track { return s.controller.Queue() }

// AppendQueue 把某一部作品的全部曲目追加到现有队列，用于「加入队列」。
func (s *PlayerService) AppendQueue(ctx context.Context, baseURL string, numericID int) (int, error) {
	if s.library == nil {
		return 0, fmt.Errorf("player: library not wired")
	}
	work, err := s.library.GetWork(ctx, baseURL, numericID)
	if err != nil {
		return 0, err
	}
	tracks, err := s.library.GetTracks(ctx, baseURL, numericID)
	if err != nil {
		return 0, err
	}
	if len(tracks) == 0 {
		return 0, player.ErrEmptyQueue
	}
	items := make([]player.Track, 0, len(tracks))
	for _, t := range tracks {
		items = append(items, player.Track{
			WorkID:        t.WorkID,
			WorkTitle:     work.Title,
			CoverURL:      work.CoverURL,
			Title:         t.Title,
			StreamURL:     t.MediaURL,
			SubtitleURL:   t.SubtitleURL,
			Duration:      t.DurationSec,
			LowQualityURL: t.LowQualityURL,
		})
	}
	return s.controller.AppendToQueue(items)
}

// AppendWorkTrack 把某一部作品中的单条曲目追加到队列尾部，用于曲目行内「加入队列」。
func (s *PlayerService) AppendWorkTrack(ctx context.Context, baseURL string, numericID, trackIndex int) (int, error) {
	if s.library == nil {
		return 0, fmt.Errorf("player: library not wired")
	}
	work, err := s.library.GetWork(ctx, baseURL, numericID)
	if err != nil {
		return 0, err
	}
	tracks, err := s.library.GetTracks(ctx, baseURL, numericID)
	if err != nil {
		return 0, err
	}
	if trackIndex < 0 || trackIndex >= len(tracks) {
		return 0, fmt.Errorf("player: track index %d out of range", trackIndex)
	}
	t := tracks[trackIndex]
	return s.controller.AppendToQueue([]player.Track{{
		WorkID:        t.WorkID,
		WorkTitle:     work.Title,
		CoverURL:      work.CoverURL,
		Title:         t.Title,
		StreamURL:     t.MediaURL,
		SubtitleURL:   t.SubtitleURL,
		Duration:      t.DurationSec,
		LowQualityURL: t.LowQualityURL,
	}})
}

// InsertNextWorkTrack 把某一部作品中的单条曲目插入到当前曲目之后，用于「下一首播放」。
func (s *PlayerService) InsertNextWorkTrack(ctx context.Context, baseURL string, numericID, trackIndex int) (int, error) {
	if s.library == nil {
		return 0, fmt.Errorf("player: library not wired")
	}
	work, err := s.library.GetWork(ctx, baseURL, numericID)
	if err != nil {
		return 0, err
	}
	tracks, err := s.library.GetTracks(ctx, baseURL, numericID)
	if err != nil {
		return 0, err
	}
	if trackIndex < 0 || trackIndex >= len(tracks) {
		return 0, fmt.Errorf("player: track index %d out of range", trackIndex)
	}
	t := tracks[trackIndex]
	return s.controller.InsertNext([]player.Track{{
		WorkID:        t.WorkID,
		WorkTitle:     work.Title,
		CoverURL:      work.CoverURL,
		Title:         t.Title,
		StreamURL:     t.MediaURL,
		SubtitleURL:   t.SubtitleURL,
		Duration:      t.DurationSec,
		LowQualityURL: t.LowQualityURL,
	}})
}

func (s *PlayerService) RemoveFromQueue(index int) (int, error) {
	return s.controller.RemoveFromQueue(index)
}

func (s *PlayerService) MoveInQueue(from, to int) (int, error) {
	return s.controller.MoveInQueue(from, to)
}

func (s *PlayerService) ClearQueue() { s.controller.ClearQueue() }

// ClearUpcoming 只清空待播放曲目，当前音轨继续播放（规格书 §7.6）。
func (s *PlayerService) ClearUpcoming() (int, error) { return s.controller.ClearUpcoming() }

func (s *PlayerService) UpdatePosition(seconds float64) { s.controller.UpdatePosition(seconds) }

func (s *PlayerService) PlayIndex(index int) error { return s.controller.PlayIndex(index) }

func (s *PlayerService) Toggle() { s.controller.Toggle() }

func (s *PlayerService) Next() error { return s.controller.Next() }

func (s *PlayerService) Previous() error { return s.controller.Previous() }

func (s *PlayerService) Seek(seconds float64) { s.controller.Seek(seconds) }

func (s *PlayerService) SetVolume(v float64) { s.controller.SetVolume(v) }

func (s *PlayerService) SetRepeat(mode string) error {
	switch player.RepeatMode(mode) {
	case player.RepeatOff, player.RepeatOne, player.RepeatQueue:
		s.controller.SetRepeat(player.RepeatMode(mode))
		return nil
	default:
		return fmt.Errorf("player: unknown repeat mode %q", mode)
	}
}

func (s *PlayerService) SetSleepTimer(minutes int, fadeSeconds float64) {
	d := time.Duration(minutes) * time.Minute
	s.controller.SetSleepTimer(d, fadeSeconds)
}

func (s *PlayerService) CancelSleepTimer() { s.controller.CancelSleepTimer() }

// SaveProgress 写入播放断点，同时保存作品标题/封面/总时长快照，
// 让「继续收听」不依赖远端元数据也能展示（§6.6、§10.2）。
func (s *PlayerService) SaveProgress(ctx context.Context, workID string, numericID, trackIndex int, positionMS int64) error {
	if s.store == nil {
		return nil
	}
	state := s.controller.Snapshot()
	return s.store.SaveProgress(ctx, store.Progress{
		WorkID: workID, NumericID: numericID,
		TrackIndex: trackIndex, PositionMS: positionMS,
		Title:      state.WorkTitle,
		CoverURL:   state.CoverURL,
		DurationMS: int64(state.Duration * 1000),
		Completed:  state.Duration > 0 && positionMS >= int64(state.Duration*1000)-2000,
	})
}

// ListResume 返回可继续收听的断点列表：过滤掉已完成项（§6.6）。
func (s *PlayerService) ListResume(ctx context.Context, limit int) ([]store.Progress, error) {
	if s.store == nil {
		return nil, nil
	}
	items, err := s.store.ListProgress(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]store.Progress, 0, len(items))
	for _, p := range items {
		if p.Completed {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *PlayerService) ListHistory(ctx context.Context, limit int) ([]store.HistoryEntry, error) {
	if s.store == nil {
		return nil, nil
	}
	return s.store.ListHistory(ctx, limit)
}

func (s *PlayerService) DeleteHistoryItem(ctx context.Context, id int64) error {
	if s.store == nil {
		return nil
	}
	return s.store.DeleteHistoryItem(ctx, id)
}

func (s *PlayerService) ClearHistory(ctx context.Context) error {
	if s.store == nil {
		return nil
	}
	return s.store.ClearHistory(ctx)
}
