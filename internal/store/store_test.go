package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Fatalf("close store: %v", err)
		}
	})
	return s
}

func TestOpenCreatesSchema(t *testing.T) {
	s := openTestStore(t)
	rows, err := s.DB().QueryContext(context.Background(),
		`SELECT name FROM sqlite_master WHERE type='table' ORDER BY name`)
	if err != nil {
		t.Fatalf("query tables: %v", err)
	}
	defer func() { _ = rows.Close() }()

	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		names = append(names, n)
	}
	want := map[string]bool{
		"work_progress": true, "history": true, "setting": true, "offline_work": true,
		"work": true, "edition": true, "track": true,
		"favorite": true, "play_queue": true, "listen_event": true,
	}
	seen := map[string]bool{}
	for _, n := range names {
		if want[n] {
			seen[n] = true
		}
	}
	for table := range want {
		if !seen[table] {
			t.Fatalf("missing table %q, got %v", table, names)
		}
	}
}

func TestWorkEditionTrackRelation(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	now := time.Now().Unix()

	if _, err := s.DB().ExecContext(ctx,
		`INSERT INTO work(work_id, numeric_id, title, updated_at) VALUES (?, ?, ?, ?)`,
		"RJ00000001", 1, "示例作品", now); err != nil {
		t.Fatalf("insert work: %v", err)
	}
	if _, err := s.DB().ExecContext(ctx,
		`INSERT INTO edition(edition_id, work_id, kind, track_count, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"RJ00000001-zh", "RJ00000001", "translated", 2, now); err != nil {
		t.Fatalf("insert edition: %v", err)
	}
	if _, err := s.DB().ExecContext(ctx,
		`INSERT INTO track(track_id, edition_id, work_id, track_index, title, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		"RJ00000001-zh-01", "RJ00000001-zh", "RJ00000001", 1, "第一轨", now); err != nil {
		t.Fatalf("insert track: %v", err)
	}

	// 删除作品应级联清除其版本与曲目，保证三层关系不留孤儿行
	if _, err := s.DB().ExecContext(ctx, `DELETE FROM work WHERE work_id = ?`, "RJ00000001"); err != nil {
		t.Fatalf("delete work: %v", err)
	}
	var count int
	if err := s.DB().QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM edition) + (SELECT COUNT(*) FROM track)`).Scan(&count); err != nil {
		t.Fatalf("count cascade rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected cascade delete to clear edition/track, got %d rows", count)
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	dsn := filepath.Join(dir, "test.db")
	for i := 0; i < 3; i++ {
		s, err := Open(context.Background(), dsn)
		if err != nil {
			t.Fatalf("open attempt %d: %v", i, err)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("close attempt %d: %v", i, err)
		}
	}
}

func TestProgressRoundTrip(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	at := time.Unix(1700000000, 0)

	if err := s.SaveProgress(ctx, Progress{
		WorkID: "RJ01707990", NumericID: 1707990, TrackIndex: 3, PositionMS: 12345, UpdatedAt: at,
	}); err != nil {
		t.Fatalf("save progress: %v", err)
	}

	got, err := s.LoadProgress(ctx, "RJ01707990")
	if err != nil {
		t.Fatalf("load progress: %v", err)
	}
	if got.TrackIndex != 3 || got.PositionMS != 12345 || got.NumericID != 1707990 {
		t.Fatalf("unexpected progress: %+v", got)
	}
	if !got.UpdatedAt.Equal(at) {
		t.Fatalf("updated_at mismatch: %v", got.UpdatedAt)
	}

	if err := s.SaveProgress(ctx, Progress{
		WorkID: "RJ01707990", NumericID: 1707990, TrackIndex: 4, PositionMS: 999,
	}); err != nil {
		t.Fatalf("upsert progress: %v", err)
	}
	got, err = s.LoadProgress(ctx, "RJ01707990")
	if err != nil {
		t.Fatalf("load after upsert: %v", err)
	}
	if got.TrackIndex != 4 || got.PositionMS != 999 {
		t.Fatalf("upsert did not update: %+v", got)
	}
}

func TestLoadProgressMissing(t *testing.T) {
	s := openTestStore(t)
	_, err := s.LoadProgress(context.Background(), "RJ99999999")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestSaveProgressRejectsEmptyID(t *testing.T) {
	s := openTestStore(t)
	if err := s.SaveProgress(context.Background(), Progress{}); err == nil {
		t.Fatal("expected error for empty work id")
	}
}

func TestHistoryOrderAndLimit(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	base := time.Unix(1700000000, 0)

	for i := 0; i < 5; i++ {
		if err := s.AppendHistory(ctx, HistoryEntry{
			WorkID:     "RJ" + string(rune('A'+i)),
			NumericID:  i,
			Title:      "作品",
			TrackIndex: i,
			PositionMS: int64(i * 100),
			PlayedAt:   base.Add(time.Duration(i) * time.Minute),
		}); err != nil {
			t.Fatalf("append history %d: %v", i, err)
		}
	}

	list, err := s.ListHistory(ctx, 3)
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(list))
	}
	if list[0].NumericID != 4 || list[2].NumericID != 2 {
		t.Fatalf("expected newest first, got %+v", list)
	}

	if err := s.ClearHistory(ctx); err != nil {
		t.Fatalf("clear history: %v", err)
	}
	empty, err := s.ListHistory(ctx, 10)
	if err != nil {
		t.Fatalf("list after clear: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected empty history, got %d", len(empty))
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	if err := s.SetSetting(ctx, "theme", "dark"); err != nil {
		t.Fatalf("set setting: %v", err)
	}
	if err := s.SetSetting(ctx, "theme", "light"); err != nil {
		t.Fatalf("update setting: %v", err)
	}
	got, err := s.GetSetting(ctx, "theme")
	if err != nil {
		t.Fatalf("get setting: %v", err)
	}
	if got != "light" {
		t.Fatalf("expected light, got %q", got)
	}

	if _, err := s.GetSetting(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestOfflineWorkLifecycle(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	if err := s.UpsertOfflineWork(ctx, OfflineWork{
		WorkID: "RJ01707990", NumericID: 1707990, Title: "作品",
		DirPath: "/tmp/x", Bytes: 1024, TrackCount: 2,
	}); err != nil {
		t.Fatalf("upsert offline: %v", err)
	}

	list, err := s.ListOfflineWorks(ctx)
	if err != nil {
		t.Fatalf("list offline: %v", err)
	}
	if len(list) != 1 || list[0].TrackCount != 2 {
		t.Fatalf("unexpected offline list: %+v", list)
	}

	if err := s.DeleteOfflineWork(ctx, "RJ01707990"); err != nil {
		t.Fatalf("delete offline: %v", err)
	}
	list, err = s.ListOfflineWorks(ctx)
	if err != nil {
		t.Fatalf("list after delete: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty list, got %d", len(list))
	}
}
