package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"orcawave/internal/store"
)

func newDownloadService(t *testing.T) (*DownloadService, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	lib := NewLibraryService()
	lib.AttachStore(st)
	return NewDownloadService(st, lib, Paths{DownloadDir: t.TempDir()}), st
}

func enqueueTask(t *testing.T, st *store.Store, dir, url string, total int64) store.DownloadTask {
	t.Helper()
	id, err := st.UpsertDownloadTask(context.Background(), store.DownloadTask{
		WorkID:     "RJ00000001",
		NumericID:  1,
		WorkTitle:  "示例作品",
		TrackID:    "hash-1",
		TrackIndex: 0,
		TrackTitle: "第一轨",
		SourceURL:  url,
		FileName:   "01 - 第一轨.mp3",
		FilePath:   filepath.Join(dir, "01 - 第一轨.mp3"),
		TotalBytes: total,
		Status:     store.DownloadPending,
	})
	if err != nil {
		t.Fatalf("upsert task: %v", err)
	}
	task, err := st.GetDownloadTask(context.Background(), id)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	return task
}

// §13.4：完整下载必须走临时文件 + 原子重命名，完成后不留 .part。
func TestTransferCompletesWithAtomicRename(t *testing.T) {
	svc, st := newDownloadService(t)
	payload := []byte("fake-audio-payload")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	task := enqueueTask(t, st, svc.DownloadDir(), srv.URL+"/a.mp3", int64(len(payload)))
	if err := svc.transfer(context.Background(), st, svc.library, task, true); err != nil {
		t.Fatalf("transfer: %v", err)
	}

	if _, err := os.Stat(task.FilePath + ".part"); !os.IsNotExist(err) {
		t.Fatalf("expected temp file removed, got %v", err)
	}
	info, err := os.Stat(task.FilePath)
	if err != nil {
		t.Fatalf("expected final file: %v", err)
	}
	if info.Size() != int64(len(payload)) {
		t.Fatalf("expected %d bytes, got %d", len(payload), info.Size())
	}

	done, err := st.GetDownloadTask(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if done.Status != store.DownloadCompleted {
		t.Fatalf("expected completed, got %q", done.Status)
	}
	if p := done.ProgressPercent(); p != 100 {
		t.Fatalf("expected 100%%, got %v", p)
	}

	works, err := st.ListOfflineWorks(context.Background())
	if err != nil {
		t.Fatalf("list offline works: %v", err)
	}
	if len(works) != 1 || works[0].TrackCount != 1 {
		t.Fatalf("expected one offline work with 1 track, got %+v", works)
	}
}

// §13.4：上游返回 HTML 错误页时不得当成音频保存。
func TestTransferRejectsNonAudioContent(t *testing.T) {
	svc, st := newDownloadService(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html>error</html>"))
	}))
	defer srv.Close()

	task := enqueueTask(t, st, svc.DownloadDir(), srv.URL+"/a.mp3", 0)
	err := svc.transfer(context.Background(), st, svc.library, task, true)
	if err == nil {
		t.Fatal("expected error for non-audio content")
	}
	if _, statErr := os.Stat(task.FilePath); !os.IsNotExist(statErr) {
		t.Fatalf("must not write final file, got %v", statErr)
	}
}

// §13.4：大小不匹配不得标记完成，临时文件要被丢弃。
func TestTransferRejectsTruncatedFile(t *testing.T) {
	svc, st := newDownloadService(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		// 声明 4096 字节却只写 5 字节，模拟传输中断导致的截断。
		w.Header().Set("Content-Length", "4096")
		_, _ = w.Write([]byte("short"))
	}))
	defer srv.Close()

	task := enqueueTask(t, st, svc.DownloadDir(), srv.URL+"/a.mp3", 4096)
	if err := svc.transfer(context.Background(), st, svc.library, task, true); err == nil {
		t.Fatal("expected size mismatch error")
	}
	if _, statErr := os.Stat(task.FilePath); !os.IsNotExist(statErr) {
		t.Fatalf("must not promote truncated file, got %v", statErr)
	}
	if _, statErr := os.Stat(task.FilePath + ".part"); !os.IsNotExist(statErr) {
		t.Fatalf("must drop temp file, got %v", statErr)
	}
	failed, err := st.GetDownloadTask(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if failed.Status != store.DownloadFailed || failed.Error == "" {
		t.Fatalf("expected failed with reason, got %+v", failed)
	}
}

// §13.4：取消任务后必须清理临时文件，状态记为取消。
func TestCancelRemovesTempFile(t *testing.T) {
	svc, st := newDownloadService(t)
	task := enqueueTask(t, st, svc.DownloadDir(), "https://example.invalid/a.mp3", 1024)
	if err := os.WriteFile(task.FilePath+".part", []byte("partial"), 0o644); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := svc.Cancel(task.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := os.Stat(task.FilePath + ".part"); !os.IsNotExist(err) {
		t.Fatalf("expected temp file removed, got %v", err)
	}
	got, err := st.GetDownloadTask(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if got.Status != store.DownloadCanceled {
		t.Fatalf("expected canceled, got %q", got.Status)
	}
}

// §13.4：暂停保留临时文件，便于继续下载。
func TestPauseKeepsTempFile(t *testing.T) {
	svc, st := newDownloadService(t)
	task := enqueueTask(t, st, svc.DownloadDir(), "https://example.invalid/a.mp3", 1024)
	if err := os.WriteFile(task.FilePath+".part", []byte("partial"), 0o644); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := svc.Pause(task.ID); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if _, err := os.Stat(task.FilePath + ".part"); err != nil {
		t.Fatalf("expected temp file kept, got %v", err)
	}
	got, err := st.GetDownloadTask(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if got.Status != store.DownloadPaused {
		t.Fatalf("expected paused, got %q", got.Status)
	}
}

// §6.7：删除记录与删除本地文件必须分开。
func TestRemoveTaskFileOption(t *testing.T) {
	svc, st := newDownloadService(t)
	task := enqueueTask(t, st, svc.DownloadDir(), "https://example.invalid/a.mp3", 1024)
	if err := os.WriteFile(task.FilePath, []byte("done"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	if err := svc.RemoveTask(task.ID, false); err != nil {
		t.Fatalf("remove record only: %v", err)
	}
	if _, err := os.Stat(task.FilePath); err != nil {
		t.Fatalf("file must survive record-only removal, got %v", err)
	}
	if _, err := st.GetDownloadTask(context.Background(), task.ID); err == nil {
		t.Fatal("expected task record removed")
	}

	id, err := st.UpsertDownloadTask(context.Background(), store.DownloadTask{
		WorkID: "RJ00000002", TrackID: "hash-2", FilePath: task.FilePath,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if err := svc.RemoveTask(id, true); err != nil {
		t.Fatalf("remove with file: %v", err)
	}
	if _, err := os.Stat(task.FilePath); !os.IsNotExist(err) {
		t.Fatalf("expected file deleted, got %v", err)
	}
}

// §13.4：启动时把遗留的 running 标记为 paused，避免假进度。
func TestMarkInterrupted(t *testing.T) {
	svc, st := newDownloadService(t)
	task := enqueueTask(t, st, svc.DownloadDir(), "https://example.invalid/a.mp3", 2048)
	if err := st.UpdateDownloadProgress(context.Background(), task.ID, 512, 2048, store.DownloadRunning, ""); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := svc.MarkInterrupted(context.Background()); err != nil {
		t.Fatalf("mark interrupted: %v", err)
	}
	got, err := st.GetDownloadTask(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if got.Status != store.DownloadPaused {
		t.Fatalf("expected paused, got %q", got.Status)
	}
	if got.DownloadedBytes != 512 {
		t.Fatalf("expected progress preserved, got %d", got.DownloadedBytes)
	}
}

// 无来源地址不得创建下载（§13.4 入口只在来源提供时出现）。
func TestTransferRejectsEmptySource(t *testing.T) {
	svc, st := newDownloadService(t)
	task := enqueueTask(t, st, svc.DownloadDir(), "", 1024)
	err := svc.transfer(context.Background(), st, svc.library, task, true)
	if err == nil {
		t.Fatal("expected error for empty source url")
	}
	if time.Since(task.CreatedAt) > time.Hour {
		t.Fatal("unexpected clock skew")
	}
}
