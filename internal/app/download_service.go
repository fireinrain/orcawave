package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"orcawave/internal/api"
	"orcawave/internal/media"
	"orcawave/internal/netproxy"
	"orcawave/internal/store"
)

// DownloadTaskDTO 是规格书 §6.7「任务字段」的对外结构：
// 作品/Track、文件名、进度百分比、已下载/总大小、状态与操作。
type DownloadTaskDTO struct {
	ID              int64   `json:"id"`
	WorkID          string  `json:"workId"`
	NumericID       int     `json:"numericId"`
	WorkTitle       string  `json:"workTitle"`
	TrackID         string  `json:"trackId"`
	TrackIndex      int     `json:"trackIndex"`
	TrackTitle      string  `json:"trackTitle"`
	FileName        string  `json:"fileName"`
	FilePath        string  `json:"filePath"`
	TotalBytes      int64   `json:"totalBytes"`
	DownloadedBytes int64   `json:"downloadedBytes"`
	Progress        float64 `json:"progress"`
	Status          string  `json:"status"`
	Error           string  `json:"error"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
	Exists          bool    `json:"exists"`
}

// OfflineWorkDTO 是「本地库」条目：一部作品已完整保存到本机。
type OfflineWorkDTO struct {
	WorkID     string `json:"workId"`
	NumericID  int    `json:"numericId"`
	Title      string `json:"title"`
	DirPath    string `json:"dirPath"`
	TrackCount int    `json:"trackCount"`
	Bytes      int64  `json:"bytes"`
	CreatedAt  string `json:"createdAt"`
}

// DownloadService 负责用户主动发起的离线下载任务。
// 规格书 §13.4 要求：临时文件 + 校验 + 原子重命名，失败不得标记为完成。
type DownloadService struct {
	mu      sync.Mutex
	store   *store.Store
	library *LibraryService
	paths   Paths
	cancels map[int64]context.CancelFunc
	running map[int64]bool
	slots   chan struct{}
}

func NewDownloadService(st *store.Store, lib *LibraryService, p Paths) *DownloadService {
	return &DownloadService{
		store:   st,
		library: lib,
		paths:   p,
		cancels: map[int64]context.CancelFunc{},
		running: map[int64]bool{},
		slots:   make(chan struct{}, 3),
	}
}

func (s *DownloadService) DownloadDir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paths.DownloadDir
}

func toTaskDTO(t store.DownloadTask) DownloadTaskDTO {
	dto := DownloadTaskDTO{
		ID:              t.ID,
		WorkID:          t.WorkID,
		NumericID:       t.NumericID,
		WorkTitle:       t.WorkTitle,
		TrackID:         t.TrackID,
		TrackIndex:      t.TrackIndex,
		TrackTitle:      t.TrackTitle,
		FileName:        t.FileName,
		FilePath:        t.FilePath,
		TotalBytes:      t.TotalBytes,
		DownloadedBytes: t.DownloadedBytes,
		Progress:        t.ProgressPercent(),
		Status:          t.Status,
		Error:           t.Error,
		CreatedAt:       t.CreatedAt.Format(time.RFC3339),
		UpdatedAt:       t.UpdatedAt.Format(time.RFC3339),
	}
	if t.FilePath != "" {
		if info, err := os.Stat(t.FilePath); err == nil && !info.IsDir() {
			dto.Exists = true
		}
	}
	return dto
}

func emitDownloadEvent(name string, payload any) {
	if a := application.Get(); a != nil {
		a.Event.Emit(name, payload)
	}
}

// ListTasks 按 Tab 返回任务：active 含 pending/running/paused，completed，failed。
func (s *DownloadService) ListTasks(status string) ([]DownloadTaskDTO, error) {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return []DownloadTaskDTO{}, nil
	}
	var statuses []string
	switch status {
	case "completed":
		statuses = []string{store.DownloadCompleted}
	case "failed":
		statuses = []string{store.DownloadFailed, store.DownloadCanceled}
	case "active":
		statuses = []string{store.DownloadPending, store.DownloadRunning, store.DownloadPaused}
	}
	list, err := st.ListDownloadTasks(context.Background(), statuses...)
	if err != nil {
		return nil, err
	}
	out := make([]DownloadTaskDTO, 0, len(list))
	for _, t := range list {
		out = append(out, toTaskDTO(t))
	}
	return out, nil
}

// EnqueueWork 为作品的指定 Track（trackIDs 为空表示全部）创建下载任务。
// 规格书 §13.4：只有来源确实提供下载地址时才允许创建任务。
func (s *DownloadService) EnqueueWork(ctx context.Context, baseURL string, numericID int, trackIDs []string) (int, error) {
	s.mu.Lock()
	st, lib := s.store, s.library
	s.mu.Unlock()
	if st == nil || lib == nil {
		return 0, errors.New("download: service not wired")
	}

	work, err := lib.GetWork(ctx, baseURL, numericID)
	if err != nil {
		return 0, err
	}
	raw, err := lib.rawTracks(ctx, baseURL, numericID)
	if err != nil {
		return 0, err
	}

	want := map[string]bool{}
	for _, id := range trackIDs {
		want[id] = true
	}

	queued := 0
	for _, t := range raw {
		if len(want) > 0 && !want[t.Node.Hash] {
			continue
		}
		if t.Node.MediaDownloadURL == "" {
			continue
		}
		fileName := downloadFileName(t.Index, t.DisplayTitle, t.Node.MediaDownloadURL, t.Ext)
		dir := filepath.Join(s.DownloadDir(), work.ID)
		task := store.DownloadTask{
			WorkID:     work.ID,
			NumericID:  numericID,
			WorkTitle:  work.Title,
			TrackID:    t.Node.Hash,
			TrackIndex: t.Index,
			TrackTitle: t.DisplayTitle,
			SourceURL:  t.Node.MediaDownloadURL,
			FileName:   fileName,
			FilePath:   filepath.Join(dir, fileName),
			TotalBytes: t.Node.Size,
			Status:     store.DownloadPending,
		}
		id, err := st.UpsertDownloadTask(ctx, task)
		if err != nil {
			return queued, err
		}
		queued++
		go s.start(id)
	}
	return queued, nil
}

// Retry 重新排队一条失败/取消的任务。
func (s *DownloadService) Retry(id int64) error {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return errors.New("download: service not wired")
	}
	t, err := st.GetDownloadTask(context.Background(), id)
	if err != nil {
		return err
	}
	if t.Status == store.DownloadCompleted {
		return errors.New("download: task already completed")
	}
	if err := st.UpdateDownloadProgress(context.Background(), id, t.DownloadedBytes, t.TotalBytes, store.DownloadPending, ""); err != nil {
		return err
	}
	go s.start(id)
	return nil
}

// Resume 继续一条暂停的任务，沿用已写入的临时文件偏移。
func (s *DownloadService) Resume(id int64) error {
	return s.Retry(id)
}

// Pause 取消传输并保留临时文件，任务记录保留为 paused。
func (s *DownloadService) Pause(id int64) error {
	s.mu.Lock()
	cancel := s.cancels[id]
	st := s.store
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if st == nil {
		return nil
	}
	t, err := st.GetDownloadTask(context.Background(), id)
	if err != nil {
		return err
	}
	if t.Status != store.DownloadRunning && t.Status != store.DownloadPending {
		return nil
	}
	return st.UpdateDownloadProgress(context.Background(), id, t.DownloadedBytes, t.TotalBytes, store.DownloadPaused, "")
}

// Cancel 取消任务并删除临时文件（§13.4 要求取消后清理临时文件）。
func (s *DownloadService) Cancel(id int64) error {
	s.mu.Lock()
	cancel := s.cancels[id]
	st := s.store
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if st == nil {
		return nil
	}
	t, err := st.GetDownloadTask(context.Background(), id)
	if err != nil {
		return err
	}
	_ = os.Remove(t.FilePath + ".part")
	return st.UpdateDownloadProgress(context.Background(), id, 0, t.TotalBytes, store.DownloadCanceled, "已取消")
}

// RemoveTask 只删除任务记录；deleteFile 为 true 时同时删除本地文件。
// 规格书 §6.7 要求删除记录与删除文件必须分开询问。
func (s *DownloadService) RemoveTask(id int64, deleteFile bool) error {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return nil
	}
	t, err := st.GetDownloadTask(context.Background(), id)
	if err != nil {
		return err
	}
	if deleteFile && t.FilePath != "" {
		if rmErr := os.Remove(t.FilePath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return fmt.Errorf("delete file: %w", rmErr)
		}
	}
	_ = os.Remove(t.FilePath + ".part")
	return st.DeleteDownloadTask(context.Background(), id)
}

// ClearTasks 清空指定状态的任务记录；deleteFiles 为 true 时同时删除文件。
func (s *DownloadService) ClearTasks(status string, deleteFiles bool) error {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return nil
	}
	var statuses []string
	switch status {
	case "completed":
		statuses = []string{store.DownloadCompleted}
	case "failed":
		statuses = []string{store.DownloadFailed, store.DownloadCanceled}
	case "active":
		statuses = []string{store.DownloadPending, store.DownloadRunning, store.DownloadPaused}
	}
	list, err := st.ListDownloadTasks(context.Background(), statuses...)
	if err != nil {
		return err
	}
	for _, t := range list {
		if cancel := s.cancelFor(t.ID); cancel != nil {
			cancel()
		}
	}
	if deleteFiles {
		for _, t := range list {
			if t.FilePath != "" {
				_ = os.Remove(t.FilePath)
			}
			_ = os.Remove(t.FilePath + ".part")
		}
	}
	return st.ClearDownloadTasks(context.Background(), statuses...)
}

func (s *DownloadService) cancelFor(id int64) context.CancelFunc {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancels[id]
}

// OpenFileDir 在系统文件管理器中定位已完成文件，仅在文件确认存在时执行。
func (s *DownloadService) OpenFileDir(id int64) error {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return errors.New("download: service not wired")
	}
	t, err := st.GetDownloadTask(context.Background(), id)
	if err != nil {
		return err
	}
	if _, err := os.Stat(t.FilePath); err != nil {
		return errors.New("文件不存在，可能已被移动或删除")
	}
	return revealPath(t.FilePath)
}

// LocalLibrary 返回本机已完整保存的作品（按作品聚合已完成任务）。
func (s *DownloadService) LocalLibrary() ([]OfflineWorkDTO, error) {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return []OfflineWorkDTO{}, nil
	}
	list, err := st.ListDownloadTasks(context.Background(), store.DownloadCompleted)
	if err != nil {
		return nil, err
	}
	type agg struct {
		dto     OfflineWorkDTO
		created time.Time
	}
	groups := map[string]*agg{}
	for _, t := range list {
		g, ok := groups[t.WorkID]
		if !ok {
			g = &agg{
				dto: OfflineWorkDTO{
					WorkID:    t.WorkID,
					NumericID: t.NumericID,
					Title:     t.WorkTitle,
					DirPath:   filepath.Dir(t.FilePath),
				},
				created: t.CreatedAt,
			}
			groups[t.WorkID] = g
		}
		g.dto.TrackCount++
		g.dto.Bytes += t.DownloadedBytes
		if t.CreatedAt.Before(g.created) {
			g.created = t.CreatedAt
		}
	}
	out := make([]OfflineWorkDTO, 0, len(groups))
	for _, g := range groups {
		g.dto.CreatedAt = g.created.Format(time.RFC3339)
		out = append(out, g.dto)
	}
	return out, nil
}

// RemoveOfflineWork 删除整部作品的本地文件与任务记录。
func (s *DownloadService) RemoveOfflineWork(workID string, deleteFiles bool) error {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return nil
	}
	list, err := st.ListDownloadTasks(context.Background(), store.DownloadCompleted)
	if err != nil {
		return err
	}
	for _, t := range list {
		if t.WorkID != workID {
			continue
		}
		if deleteFiles {
			if t.FilePath != "" {
				if rmErr := os.Remove(t.FilePath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
					return fmt.Errorf("delete file: %w", rmErr)
				}
			}
		}
		if err := st.DeleteDownloadTask(context.Background(), t.ID); err != nil {
			return err
		}
	}
	return st.DeleteOfflineWork(context.Background(), workID)
}

// MarkInterrupted 在启动时把上次退出遗留的 running 任务标记为 paused，
// 避免出现「显示下载中但实际没有传输」的假状态（§13.4）。
func (s *DownloadService) MarkInterrupted(ctx context.Context) error {
	s.mu.Lock()
	st := s.store
	s.mu.Unlock()
	if st == nil {
		return nil
	}
	list, err := st.ListDownloadTasks(ctx, store.DownloadRunning)
	if err != nil {
		return err
	}
	for _, t := range list {
		if err := st.UpdateDownloadProgress(ctx, t.ID, t.DownloadedBytes, t.TotalBytes, store.DownloadPaused, "上次退出时中断，可继续下载"); err != nil {
			return err
		}
	}
	return nil
}

// RevealDownloadDir 打开下载目录，供「已完成」页面的入口使用。
func (s *DownloadService) RevealDownloadDir() error {
	dir := s.DownloadDir()
	if dir == "" {
		return errors.New("download: dir not configured")
	}
	if _, err := os.Stat(dir); err != nil {
		return errors.New("下载目录不存在")
	}
	return revealPath(dir)
}

func revealPath(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	case "windows":
		return exec.Command("explorer", "/select,", path).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(path)).Start()
	}
}

var unsafeFileName = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)

func sourceReferer(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "https://asmr.one/"
	}
	return u.Scheme + "://" + u.Host + "/"
}

func downloadFileName(index int, title, sourceURL, ext string) string {
	name := strings.TrimSpace(title)
	if name == "" {
		name = fmt.Sprintf("track-%02d", index+1)
	}
	name = unsafeFileName.ReplaceAllString(name, "_")
	if len(name) > 90 {
		name = name[:90]
	}
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		if u, err := url.Parse(sourceURL); err == nil {
			ext = filepath.Ext(u.Path)
		}
	}
	if ext == "" {
		ext = ".mp3"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return fmt.Sprintf("%02d - %s%s", index+1, name, ext)
}

func (s *DownloadService) start(id int64) {
	s.mu.Lock()
	if s.running[id] {
		s.mu.Unlock()
		return
	}
	st, lib := s.store, s.library
	s.running[id] = true
	ctx, cancel := context.WithCancel(context.Background())
	s.cancels[id] = cancel
	s.mu.Unlock()

	defer func() {
		cancel()
		s.mu.Lock()
		delete(s.cancels, id)
		delete(s.running, id)
		s.mu.Unlock()
	}()

	if st == nil || lib == nil {
		return
	}
	task, err := st.GetDownloadTask(ctx, id)
	if err != nil {
		return
	}
	if task.Status == store.DownloadCompleted {
		return
	}

	// 同时最多 3 个传输，避免一次性排队整部作品时把带宽与磁盘打满。
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return
	}

	_ = st.UpdateDownloadProgress(ctx, id, task.DownloadedBytes, task.TotalBytes, store.DownloadRunning, "")
	emitDownloadEvent("download:progress", toTaskDTO(mustTask(st, id)))

	if err := s.transfer(ctx, st, lib, task, true); err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		s.markFailed(st, id, task.TotalBytes, err)
		emitDownloadEvent("download:progress", toTaskDTO(mustTask(st, id)))
		return
	}
	emitDownloadEvent("download:progress", toTaskDTO(mustTask(st, id)))
}

// markFailed 记录失败原因，但不覆盖用户已主动触发的「暂停 / 取消」状态，
// 也保留临时文件已写入的字节数，方便重试时继续续传（§13.4）。
func (s *DownloadService) markFailed(st *store.Store, id int64, total int64, cause error) {
	ctx := context.Background()
	cur, err := st.GetDownloadTask(ctx, id)
	if err != nil {
		return
	}
	if cur.Status == store.DownloadPaused || cur.Status == store.DownloadCanceled || cur.Status == store.DownloadCompleted {
		return
	}
	written := cur.DownloadedBytes
	if info, statErr := os.Stat(cur.FilePath + ".part"); statErr == nil {
		written = info.Size()
	}
	_ = st.UpdateDownloadProgress(ctx, id, written, total, store.DownloadFailed, cause.Error())
}

func mustTask(st *store.Store, id int64) store.DownloadTask {
	t, err := st.GetDownloadTask(context.Background(), id)
	if err != nil {
		return store.DownloadTask{ID: id}
	}
	return t
}

func (s *DownloadService) transfer(ctx context.Context, st *store.Store, lib *LibraryService, task store.DownloadTask, allowResume bool) error {
	if task.SourceURL == "" {
		return errors.New("来源未提供可下载地址")
	}
	if err := os.MkdirAll(filepath.Dir(task.FilePath), 0o755); err != nil {
		return fmt.Errorf("创建下载目录失败: %w", err)
	}

	partPath := task.FilePath + ".part"
	var offset int64
	if allowResume {
		if info, err := os.Stat(partPath); err == nil {
			offset = info.Size()
		}
	}
	if task.TotalBytes > 0 && offset >= task.TotalBytes {
		return s.finalize(st, task, offset)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, task.SourceURL, nil)
	if err != nil {
		return fmt.Errorf("构建下载请求失败: %w", err)
	}
	req.Header.Set("Referer", sourceReferer(task.SourceURL))
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	if c := lib.currentClient(); c != nil && c.SameOrigin(task.SourceURL) {
		if tok, terr := c.Token(); terr == nil && tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}

	rt, err := netproxy.RoundTripper(func() *http.Transport {
		return &http.Transport{MaxIdleConnsPerHost: 4, IdleConnTimeout: 90 * time.Second}
	}, lib.ProxyURL())
	if err != nil {
		return fmt.Errorf("配置代理失败: %w", err)
	}
	client := &http.Client{Transport: rt}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("下载请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		// 服务端不认可续传偏移时，删除临时文件从头下载一次，避免无限递归。
		_ = os.Remove(partPath)
		if !allowResume {
			return errors.New("下载失败: 服务端不支持断点续传")
		}
		return s.transfer(ctx, st, lib, task, false)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("下载失败: 上游返回 %d", resp.StatusCode)
	}
	// §13.4：来源可能返回 HTML 错误页或 JSON 提示而不是音频流，
	// 这里必须拒绝非音频响应，避免把错误页当成音频保存。
	ct := resp.Header.Get("Content-Type")
	if ct != "" && !media.IsAudioContentType(ct) && !strings.HasPrefix(strings.ToLower(ct), "application/octet-stream") {
		return fmt.Errorf("下载失败: 上游返回的内容不是音频（%s）", ct)
	}

	appendMode := resp.StatusCode == http.StatusPartialContent && offset > 0
	if !appendMode {
		offset = 0
	}
	total := task.TotalBytes
	if resp.ContentLength > 0 {
		if appendMode {
			total = offset + resp.ContentLength
		} else {
			total = resp.ContentLength
		}
	}

	var out *os.File
	if appendMode {
		out, err = os.OpenFile(partPath, os.O_WRONLY|os.O_APPEND, 0o644)
	} else {
		out, err = os.OpenFile(partPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	}
	if err != nil {
		return fmt.Errorf("打开临时文件失败: %w", err)
	}

	written := offset
	lastSave := time.Now()
	lastEmit := time.Now()

	buf := make([]byte, 32*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				_ = out.Close()
				return fmt.Errorf("写入文件失败: %w", werr)
			}
			written += int64(n)
			now := time.Now()
			if now.Sub(lastEmit) > 300*time.Millisecond {
				lastEmit = now
				emitDownloadEvent("download:progress", toTaskDTO(store.DownloadTask{
					ID: task.ID, WorkID: task.WorkID, NumericID: task.NumericID, WorkTitle: task.WorkTitle,
					TrackID: task.TrackID, TrackIndex: task.TrackIndex, TrackTitle: task.TrackTitle,
					FileName: task.FileName, FilePath: task.FilePath, TotalBytes: total,
					DownloadedBytes: written, Status: store.DownloadRunning,
					CreatedAt: task.CreatedAt, UpdatedAt: now,
				}))
			}
			if now.Sub(lastSave) > 1*time.Second {
				lastSave = now
				_ = st.UpdateDownloadProgress(ctx, task.ID, written, total, store.DownloadRunning, "")
			}
		}
		if readErr != nil {
			break
		}
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}

	if total > 0 && written != total {
		_ = os.Remove(partPath)
		_ = st.UpdateDownloadProgress(context.Background(), task.ID, 0, total, store.DownloadFailed,
			fmt.Sprintf("文件大小不匹配（%d/%d），已丢弃不完整文件", written, total))
		return fmt.Errorf("文件校验失败（%d/%d），已丢弃不完整文件", written, total)
	}
	return s.finalize(st, task, written)
}

func (s *DownloadService) finalize(st *store.Store, task store.DownloadTask, written int64) error {
	partPath := task.FilePath + ".part"
	if _, err := os.Stat(task.FilePath); err == nil {
		_ = os.Remove(partPath)
		return st.FinishDownload(context.Background(), task.ID, task.FilePath, written, store.DownloadCompleted, "")
	}
	if err := os.Rename(partPath, task.FilePath); err != nil {
		return fmt.Errorf("重命名失败: %w", err)
	}
	ctx := context.Background()
	if err := st.FinishDownload(ctx, task.ID, task.FilePath, written, store.DownloadCompleted, ""); err != nil {
		return err
	}
	// 同步本地库记录：按作品聚合已完成任务的数量与体积，避免逐轨覆盖成 1。
	completed, err := st.ListDownloadTasks(ctx, store.DownloadCompleted)
	if err != nil {
		return err
	}
	var (
		trackCount int
		totalBytes int64
	)
	for _, t := range completed {
		if t.WorkID != task.WorkID {
			continue
		}
		trackCount++
		totalBytes += t.DownloadedBytes
	}
	if err := st.UpsertOfflineWork(ctx, store.OfflineWork{
		WorkID:     task.WorkID,
		NumericID:  task.NumericID,
		Title:      task.WorkTitle,
		DirPath:    filepath.Dir(task.FilePath),
		Bytes:      totalBytes,
		TrackCount: trackCount,
	}); err != nil {
		return err
	}
	return nil
}

// rawTracks 返回未经代理改写的曲目，供下载任务直接访问上游地址。
func (s *LibraryService) rawTracks(ctx context.Context, baseURL string, id int) ([]api.FlatTrack, error) {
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
	return api.BuildTracks(raw, pref, lang), nil
}
