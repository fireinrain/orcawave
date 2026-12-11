package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDownloadTaskUpsertAndProgress(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	task := DownloadTask{
		WorkID:     "RJ00000001",
		NumericID:  1,
		WorkTitle:  "示例作品",
		TrackID:    "hash-a",
		TrackIndex: 0,
		TrackTitle: "第一轨",
		SourceURL:  "https://example.invalid/a.mp3",
		FileName:   "01 - 第一轨.mp3",
		FilePath:   "/tmp/a.mp3",
		TotalBytes: 1000,
	}
	id, err := s.UpsertDownloadTask(ctx, task)
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero id")
	}

	again, err := s.UpsertDownloadTask(ctx, task)
	if err != nil {
		t.Fatalf("upsert again: %v", err)
	}
	if again != id {
		t.Fatalf("expected same id %d, got %d", id, again)
	}

	if err := s.UpdateDownloadProgress(ctx, id, 400, 1000, DownloadRunning, ""); err != nil {
		t.Fatalf("update progress: %v", err)
	}
	got, err := s.GetDownloadTask(ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.DownloadedBytes != 400 || got.Status != DownloadRunning {
		t.Fatalf("unexpected task: %+v", got)
	}
	if p := got.ProgressPercent(); p != 40 {
		t.Fatalf("expected 40%%, got %v", p)
	}

	if p := (DownloadTask{TotalBytes: 0, DownloadedBytes: 500}).ProgressPercent(); p != 0 {
		t.Fatalf("expected 0 for unknown total, got %v", p)
	}
}

func TestDownloadTaskListByStatusAndClear(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	base := DownloadTask{WorkID: "RJ00000002", NumericID: 2, WorkTitle: "作品二"}

	rows := []DownloadTask{
		{TrackID: "t1", Status: DownloadCompleted},
		{TrackID: "t2", Status: DownloadFailed},
		{TrackID: "t3", Status: DownloadRunning},
	}
	for _, r := range rows {
		task := base
		task.TrackID = r.TrackID
		task.Status = r.Status
		if _, err := s.UpsertDownloadTask(ctx, task); err != nil {
			t.Fatalf("upsert %s: %v", r.TrackID, err)
		}
	}

	completed, err := s.ListDownloadTasks(ctx, DownloadCompleted)
	if err != nil {
		t.Fatalf("list completed: %v", err)
	}
	if len(completed) != 1 || completed[0].TrackID != "t1" {
		t.Fatalf("unexpected completed: %+v", completed)
	}

	if err := s.ClearDownloadTasks(ctx, DownloadFailed); err != nil {
		t.Fatalf("clear failed: %v", err)
	}
	all, err := s.ListDownloadTasks(ctx)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 remaining, got %d", len(all))
	}
}

func TestDownloadTaskNotFound(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.GetDownloadTask(context.Background(), 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestDownloadTaskRequiresIDs(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.UpsertDownloadTask(context.Background(), DownloadTask{TrackID: "x"}); err == nil {
		t.Fatal("expected error for missing work id")
	}
}

func TestDownloadTaskTimestamps(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	id, err := s.UpsertDownloadTask(ctx, DownloadTask{WorkID: "RJ00000003", TrackID: "t"})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := s.GetDownloadTask(ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Fatalf("expected timestamps, got %+v", got)
	}
	if got.Status != DownloadPending {
		t.Fatalf("expected pending default, got %q", got.Status)
	}
	if time.Since(got.UpdatedAt) > time.Minute {
		t.Fatalf("updated_at too old: %v", got.UpdatedAt)
	}
}
