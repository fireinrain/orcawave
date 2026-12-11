package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// DownloadStatus 对应规格书 §6.7 的三个 Tab：进行中 / 已完成 / 失败。
const (
	DownloadPending   = "pending"
	DownloadRunning   = "running"
	DownloadPaused    = "paused"
	DownloadCompleted = "completed"
	DownloadFailed    = "failed"
	DownloadCanceled  = "canceled"
)

// DownloadTask 是规格书 §6.7「任务字段」的本地落地：
// 作品/Track、文件名、进度、总大小、状态与操作。
type DownloadTask struct {
	ID              int64
	WorkID          string
	NumericID       int
	WorkTitle       string
	TrackID         string
	TrackIndex      int
	TrackTitle      string
	SourceURL       string
	FileName        string
	FilePath        string
	TotalBytes      int64
	DownloadedBytes int64
	Status          string
	Error           string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (t DownloadTask) ProgressPercent() float64 {
	if t.TotalBytes <= 0 {
		return 0
	}
	p := float64(t.DownloadedBytes) / float64(t.TotalBytes) * 100
	if p > 100 {
		return 100
	}
	return p
}

func (s *Store) UpsertDownloadTask(ctx context.Context, t DownloadTask) (int64, error) {
	if t.WorkID == "" || t.TrackID == "" {
		return 0, errors.New("store: download task needs work id and track id")
	}
	now := time.Now()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	status := t.Status
	if status == "" {
		status = DownloadPending
	}
	res, err := s.db.ExecContext(ctx, `
INSERT INTO download_task (work_id, numeric_id, work_title, track_id, track_index, track_title,
    source_url, file_name, file_path, total_bytes, downloaded_bytes, status, error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(work_id, track_id) DO UPDATE SET
    numeric_id       = excluded.numeric_id,
    work_title       = excluded.work_title,
    track_index      = excluded.track_index,
    track_title      = excluded.track_title,
    source_url       = CASE WHEN excluded.source_url <> '' THEN excluded.source_url ELSE download_task.source_url END,
    file_name        = CASE WHEN excluded.file_name <> '' THEN excluded.file_name ELSE download_task.file_name END,
    file_path        = CASE WHEN excluded.file_path <> '' THEN excluded.file_path ELSE download_task.file_path END,
    total_bytes      = CASE WHEN excluded.total_bytes > 0 THEN excluded.total_bytes ELSE download_task.total_bytes END,
    downloaded_bytes = excluded.downloaded_bytes,
    status           = excluded.status,
    error            = excluded.error,
    updated_at       = excluded.updated_at`,
		t.WorkID, t.NumericID, t.WorkTitle, t.TrackID, t.TrackIndex, t.TrackTitle,
		t.SourceURL, t.FileName, t.FilePath, t.TotalBytes, t.DownloadedBytes,
		status, t.Error, t.CreatedAt.Unix(), t.UpdatedAt.Unix())
	if err != nil {
		return 0, fmt.Errorf("upsert download task %s/%s: %w", t.WorkID, t.TrackID, err)
	}
	id, _ := res.LastInsertId()
	if id == 0 {
		_ = s.db.QueryRowContext(ctx,
			`SELECT id FROM download_task WHERE work_id = ? AND track_id = ?`, t.WorkID, t.TrackID).Scan(&id)
	}
	return id, nil
}

func (s *Store) UpdateDownloadProgress(ctx context.Context, id int64, downloaded, total int64, status, errMsg string) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE download_task
SET downloaded_bytes = ?, total_bytes = CASE WHEN ? > 0 THEN ? ELSE total_bytes END,
    status = ?, error = ?, updated_at = ?
WHERE id = ?`,
		downloaded, total, total, status, errMsg, time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("update download progress %d: %w", id, err)
	}
	return nil
}

func (s *Store) FinishDownload(ctx context.Context, id int64, filePath string, bytes int64, status, errMsg string) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE download_task
SET file_path = ?, downloaded_bytes = ?, total_bytes = CASE WHEN total_bytes = 0 THEN ? ELSE total_bytes END,
    status = ?, error = ?, updated_at = ?
WHERE id = ?`,
		filePath, bytes, bytes, status, errMsg, time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("finish download %d: %w", id, err)
	}
	return nil
}

func (s *Store) ListDownloadTasks(ctx context.Context, statuses ...string) ([]DownloadTask, error) {
	query := `SELECT id, work_id, numeric_id, work_title, track_id, track_index, track_title,
    source_url, file_name, file_path, total_bytes, downloaded_bytes, status, error, created_at, updated_at
FROM download_task`
	args := make([]any, 0, len(statuses))
	if len(statuses) > 0 {
		query += " WHERE status IN ("
		for i, st := range statuses {
			if i > 0 {
				query += ","
			}
			query += "?"
			args = append(args, st)
		}
		query += ")"
	}
	query += " ORDER BY created_at DESC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list download tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]DownloadTask, 0, 16)
	for rows.Next() {
		var (
			t       DownloadTask
			created int64
			updated int64
		)
		if err := rows.Scan(&t.ID, &t.WorkID, &t.NumericID, &t.WorkTitle, &t.TrackID, &t.TrackIndex,
			&t.TrackTitle, &t.SourceURL, &t.FileName, &t.FilePath, &t.TotalBytes, &t.DownloadedBytes,
			&t.Status, &t.Error, &created, &updated); err != nil {
			return nil, fmt.Errorf("scan download task: %w", err)
		}
		t.CreatedAt = time.Unix(created, 0)
		t.UpdatedAt = time.Unix(updated, 0)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate download tasks: %w", err)
	}
	return out, nil
}

func (s *Store) GetDownloadTask(ctx context.Context, id int64) (DownloadTask, error) {
	var (
		t       DownloadTask
		created int64
		updated int64
	)
	err := s.db.QueryRowContext(ctx, `
SELECT id, work_id, numeric_id, work_title, track_id, track_index, track_title,
    source_url, file_name, file_path, total_bytes, downloaded_bytes, status, error, created_at, updated_at
FROM download_task WHERE id = ?`, id).
		Scan(&t.ID, &t.WorkID, &t.NumericID, &t.WorkTitle, &t.TrackID, &t.TrackIndex,
			&t.TrackTitle, &t.SourceURL, &t.FileName, &t.FilePath, &t.TotalBytes, &t.DownloadedBytes,
			&t.Status, &t.Error, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return DownloadTask{}, ErrNotFound
	}
	if err != nil {
		return DownloadTask{}, fmt.Errorf("get download task %d: %w", id, err)
	}
	t.CreatedAt = time.Unix(created, 0)
	t.UpdatedAt = time.Unix(updated, 0)
	return t, nil
}

func (s *Store) DeleteDownloadTask(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM download_task WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete download task %d: %w", id, err)
	}
	return nil
}

// ClearDownloadTasks 只清理任务记录，不删除本地文件（§6.7 要求分开询问）。
func (s *Store) ClearDownloadTasks(ctx context.Context, statuses ...string) error {
	if len(statuses) == 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM download_task`)
		if err != nil {
			return fmt.Errorf("clear download tasks: %w", err)
		}
		return nil
	}
	query := `DELETE FROM download_task WHERE status IN (`
	args := make([]any, 0, len(statuses))
	for i, st := range statuses {
		if i > 0 {
			query += ","
		}
		query += "?"
		args = append(args, st)
	}
	query += ")"
	if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("clear download tasks: %w", err)
	}
	return nil
}
