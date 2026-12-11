package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var ErrNotFound = errors.New("store: record not found")

type Progress struct {
	WorkID     string
	NumericID  int
	TrackIndex int
	PositionMS int64
	// Title / CoverURL / DurationMS 是规格书 §10.2 要求保留的最小元数据快照，
	// 保证「继续收听」在离线或元数据未刷新时仍能展示作品信息。
	Title      string
	CoverURL   string
	DurationMS int64
	Completed  bool
	UpdatedAt  time.Time
}

type HistoryEntry struct {
	ID         int64
	WorkID     string
	NumericID  int
	Title      string
	TrackIndex int
	PositionMS int64
	PlayedAt   time.Time
}

type OfflineWork struct {
	WorkID     string
	NumericID  int
	Title      string
	DirPath    string
	Bytes      int64
	TrackCount int
	CreatedAt  time.Time
}

func (s *Store) SaveProgress(ctx context.Context, p Progress) error {
	if p.WorkID == "" {
		return errors.New("store: empty work id")
	}
	ts := p.UpdatedAt
	if ts.IsZero() {
		ts = time.Now()
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO work_progress (work_id, numeric_id, track_index, position_ms, title, cover_url, duration_ms, completed, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(work_id) DO UPDATE SET
    numeric_id  = excluded.numeric_id,
    track_index = excluded.track_index,
    position_ms = excluded.position_ms,
    title       = CASE WHEN excluded.title <> '' THEN excluded.title ELSE work_progress.title END,
    cover_url   = CASE WHEN excluded.cover_url <> '' THEN excluded.cover_url ELSE work_progress.cover_url END,
    duration_ms = CASE WHEN excluded.duration_ms > 0 THEN excluded.duration_ms ELSE work_progress.duration_ms END,
    completed   = excluded.completed,
    updated_at  = excluded.updated_at`,
		p.WorkID, p.NumericID, p.TrackIndex, p.PositionMS, p.Title, p.CoverURL, p.DurationMS, boolToInt(p.Completed), ts.Unix())
	if err != nil {
		return fmt.Errorf("save progress for %s: %w", p.WorkID, err)
	}
	return nil
}

func (s *Store) LoadProgress(ctx context.Context, workID string) (Progress, error) {
	var (
		p         Progress
		ts        int64
		completed int
	)
	err := s.db.QueryRowContext(ctx, `
SELECT work_id, numeric_id, track_index, position_ms, title, cover_url, duration_ms, completed, updated_at
FROM work_progress WHERE work_id = ?`, workID).
		Scan(&p.WorkID, &p.NumericID, &p.TrackIndex, &p.PositionMS, &p.Title, &p.CoverURL, &p.DurationMS, &completed, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return Progress{}, ErrNotFound
	}
	if err != nil {
		return Progress{}, fmt.Errorf("load progress for %s: %w", workID, err)
	}
	p.Completed = completed != 0
	p.UpdatedAt = time.Unix(ts, 0)
	return p, nil
}

// ListProgress 返回全部作品的播放断点，按最近更新倒序，
// 供「继续收听」列表使用（§6.6）。
func (s *Store) ListProgress(ctx context.Context, limit int) ([]Progress, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT work_id, numeric_id, track_index, position_ms, title, cover_url, duration_ms, completed, updated_at
FROM work_progress ORDER BY updated_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list progress: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]Progress, 0, limit)
	for rows.Next() {
		var (
			p         Progress
			ts        int64
			completed int
		)
		if err := rows.Scan(&p.WorkID, &p.NumericID, &p.TrackIndex, &p.PositionMS, &p.Title, &p.CoverURL, &p.DurationMS, &completed, &ts); err != nil {
			return nil, fmt.Errorf("scan progress row: %w", err)
		}
		p.Completed = completed != 0
		p.UpdatedAt = time.Unix(ts, 0)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate progress: %w", err)
	}
	return out, nil
}

func (s *Store) AppendHistory(ctx context.Context, e HistoryEntry) error {
	if e.WorkID == "" {
		return errors.New("store: empty work id")
	}
	ts := e.PlayedAt
	if ts.IsZero() {
		ts = time.Now()
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO history (work_id, numeric_id, title, track_index, position_ms, played_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		e.WorkID, e.NumericID, e.Title, e.TrackIndex, e.PositionMS, ts.Unix())
	if err != nil {
		return fmt.Errorf("append history for %s: %w", e.WorkID, err)
	}
	return nil
}

func (s *Store) ListHistory(ctx context.Context, limit int) ([]HistoryEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, work_id, numeric_id, title, track_index, position_ms, played_at
FROM history ORDER BY played_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]HistoryEntry, 0, limit)
	for rows.Next() {
		var (
			e  HistoryEntry
			ts int64
		)
		if err := rows.Scan(&e.ID, &e.WorkID, &e.NumericID, &e.Title, &e.TrackIndex, &e.PositionMS, &ts); err != nil {
			return nil, fmt.Errorf("scan history row: %w", err)
		}
		e.PlayedAt = time.Unix(ts, 0)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate history: %w", err)
	}
	return out, nil
}

// DeleteHistoryItem 删除单条播放历史（§6.6），不影响收藏、下载与缓存。
func (s *Store) DeleteHistoryItem(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM history WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete history item %d: %w", id, err)
	}
	return nil
}

func (s *Store) ClearHistory(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM history`); err != nil {
		return fmt.Errorf("clear history: %w", err)
	}
	return nil
}

// MarkFavorite 记录本地收藏时间镜像（§6.5 需要按收藏时间排序）。
func (s *Store) MarkFavorite(ctx context.Context, workID string, numericID int) error {
	if workID == "" {
		return errors.New("store: empty work id")
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO favorite (work_id, numeric_id, created_at) VALUES (?, ?, ?)
ON CONFLICT(work_id) DO UPDATE SET numeric_id = excluded.numeric_id`,
		workID, numericID, time.Now().Unix())
	if err != nil {
		return fmt.Errorf("mark favorite %s: %w", workID, err)
	}
	return nil
}

// UnmarkFavorite 删除本地收藏时间镜像，取消收藏时调用。
func (s *Store) UnmarkFavorite(ctx context.Context, workID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM favorite WHERE work_id = ?`, workID); err != nil {
		return fmt.Errorf("unmark favorite %s: %w", workID, err)
	}
	return nil
}

// FavoriteTimes 返回本地记录的收藏时间，键为作品 ID。
func (s *Store) FavoriteTimes(ctx context.Context) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT work_id, created_at FROM favorite`)
	if err != nil {
		return nil, fmt.Errorf("list favorite times: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]time.Time)
	for rows.Next() {
		var (
			id string
			ts int64
		)
		if err := rows.Scan(&id, &ts); err != nil {
			return nil, fmt.Errorf("scan favorite row: %w", err)
		}
		out[id] = time.Unix(ts, 0)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate favorites: %w", err)
	}
	return out, nil
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	if key == "" {
		return errors.New("store: empty setting key")
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO setting (key, value) VALUES (?, ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("set setting %q: %w", key, err)
	}
	return nil
}

func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get setting %q: %w", key, err)
	}
	return value, nil
}

func (s *Store) UpsertOfflineWork(ctx context.Context, w OfflineWork) error {
	if w.WorkID == "" {
		return errors.New("store: empty work id")
	}
	ts := w.CreatedAt
	if ts.IsZero() {
		ts = time.Now()
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO offline_work (work_id, numeric_id, title, dir_path, bytes, track_count, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(work_id) DO UPDATE SET
    numeric_id  = excluded.numeric_id,
    title       = excluded.title,
    dir_path    = excluded.dir_path,
    bytes       = excluded.bytes,
    track_count = excluded.track_count,
    created_at  = excluded.created_at`,
		w.WorkID, w.NumericID, w.Title, w.DirPath, w.Bytes, w.TrackCount, ts.Unix())
	if err != nil {
		return fmt.Errorf("upsert offline work %s: %w", w.WorkID, err)
	}
	return nil
}

func (s *Store) ListOfflineWorks(ctx context.Context) ([]OfflineWork, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT work_id, numeric_id, title, dir_path, bytes, track_count, created_at
FROM offline_work ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list offline works: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]OfflineWork, 0, 16)
	for rows.Next() {
		var (
			w  OfflineWork
			ts int64
		)
		if err := rows.Scan(&w.WorkID, &w.NumericID, &w.Title, &w.DirPath, &w.Bytes, &w.TrackCount, &ts); err != nil {
			return nil, fmt.Errorf("scan offline work row: %w", err)
		}
		w.CreatedAt = time.Unix(ts, 0)
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate offline works: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteOfflineWork(ctx context.Context, workID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM offline_work WHERE work_id = ?`, workID); err != nil {
		return fmt.Errorf("delete offline work %s: %w", workID, err)
	}
	return nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
