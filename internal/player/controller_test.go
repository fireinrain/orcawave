package player

import (
	"testing"
	"time"
)

func sampleQueue() []Track {
	return []Track{
		{WorkID: "RJ01", WorkTitle: "作品一", Title: "01 开场", StreamURL: "https://x/1.mp3", Duration: 100},
		{WorkID: "RJ01", WorkTitle: "作品一", Title: "02 正篇", StreamURL: "https://x/2.mp3", Duration: 200},
		{WorkID: "RJ01", WorkTitle: "作品一", Title: "03 尾声", StreamURL: "https://x/3.mp3", Duration: 150},
	}
}

func TestPlayIndexSetsState(t *testing.T) {
	c := NewController()
	defer c.Close()
	if err := c.SetQueue(sampleQueue()); err != nil {
		t.Fatalf("set queue: %v", err)
	}
	if err := c.PlayIndex(1); err != nil {
		t.Fatalf("play index: %v", err)
	}
	s := c.Snapshot()
	if !s.Playing || s.TrackTitle != "02 正篇" || s.Duration != 200 {
		t.Fatalf("unexpected state: %+v", s)
	}
	if s.QueueLength != 3 || s.QueueIndex != 1 {
		t.Fatalf("unexpected queue info: %+v", s)
	}
}

func TestPlayIndexOutOfRange(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	if err := c.PlayIndex(5); err == nil {
		t.Fatal("expected out-of-range error")
	}
	if err := c.PlayIndex(-1); err == nil {
		t.Fatal("expected out-of-range error")
	}
}

func TestPlayEmptyQueue(t *testing.T) {
	c := NewController()
	defer c.Close()
	if err := c.Play(); err != ErrEmptyQueue {
		t.Fatalf("expected ErrEmptyQueue, got %v", err)
	}
}

func TestSetQueueRejectsEmpty(t *testing.T) {
	c := NewController()
	defer c.Close()
	if err := c.SetQueue(nil); err != ErrEmptyQueue {
		t.Fatalf("expected ErrEmptyQueue, got %v", err)
	}
}

func TestNextAdvances(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(0)
	if err := c.Next(); err != nil {
		t.Fatalf("next: %v", err)
	}
	if s := c.Snapshot(); s.QueueIndex != 1 || s.TrackTitle != "02 正篇" {
		t.Fatalf("unexpected state after next: %+v", s)
	}
}

func TestNextStopsAtEndWithoutRepeat(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(2)
	if err := c.Next(); err != nil {
		t.Fatalf("next at end: %v", err)
	}
	if s := c.Snapshot(); s.Playing {
		t.Fatalf("expected playback to stop at queue end: %+v", s)
	}
}

func TestNextWrapsWithRepeatQueue(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	c.SetRepeat(RepeatQueue)
	_ = c.PlayIndex(2)
	if err := c.Next(); err != nil {
		t.Fatalf("next: %v", err)
	}
	if s := c.Snapshot(); s.QueueIndex != 0 || !s.Playing {
		t.Fatalf("expected wrap to first track: %+v", s)
	}
}

func TestRepeatOneReplaysSameTrack(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	c.SetRepeat(RepeatOne)
	_ = c.PlayIndex(1)
	if err := c.Next(); err != nil {
		t.Fatalf("next: %v", err)
	}
	if s := c.Snapshot(); s.QueueIndex != 1 {
		t.Fatalf("repeat one should stay on same index: %+v", s)
	}
}

func TestPreviousRestartsWhenPastThreshold(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(1)
	c.Seek(10)
	if err := c.Previous(); err != nil {
		t.Fatalf("previous: %v", err)
	}
	s := c.Snapshot()
	if s.QueueIndex != 1 || s.Position != 0 {
		t.Fatalf("expected restart of current track: %+v", s)
	}
}

func TestPreviousGoesBackWhenNearStart(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(1)
	c.Seek(1)
	if err := c.Previous(); err != nil {
		t.Fatalf("previous: %v", err)
	}
	if s := c.Snapshot(); s.QueueIndex != 0 {
		t.Fatalf("expected previous track: %+v", s)
	}
}

func TestSeekClamps(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(0)
	c.Seek(-5)
	if s := c.Snapshot(); s.Position != 0 {
		t.Fatalf("expected clamp to 0, got %v", s.Position)
	}
	c.Seek(500)
	if s := c.Snapshot(); s.Position != 100 {
		t.Fatalf("expected clamp to duration, got %v", s.Position)
	}
}

func TestVolumeClamps(t *testing.T) {
	c := NewController()
	defer c.Close()
	c.SetVolume(-0.5)
	if s := c.Snapshot(); s.Volume != 0 {
		t.Fatalf("expected 0, got %v", s.Volume)
	}
	c.SetVolume(3)
	if s := c.Snapshot(); s.Volume != 1 {
		t.Fatalf("expected 1, got %v", s.Volume)
	}
}

func TestTogglePause(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(0)
	c.Toggle()
	if s := c.Snapshot(); s.Playing {
		t.Fatal("expected paused after toggle")
	}
	c.Toggle()
	if s := c.Snapshot(); !s.Playing {
		t.Fatal("expected playing after second toggle")
	}
}

func TestSubscribeReceivesEvents(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	id, ch := c.Subscribe()
	defer c.Unsubscribe(id)

	_ = c.PlayIndex(0)
	select {
	case evt := <-ch:
		if evt.Type != EventTrackChanged {
			t.Fatalf("expected track event, got %q", evt.Type)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for event")
	}
}

func TestUnsubscribeIsIdempotent(t *testing.T) {
	c := NewController()
	defer c.Close()
	id, _ := c.Subscribe()
	c.Unsubscribe(id)
	c.Unsubscribe(id)
}

func TestSleepTimerFires(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(0)

	id, ch := c.Subscribe()
	defer c.Unsubscribe(id)

	c.SetSleepTimer(80*time.Millisecond, 0)
	deadline := time.After(3 * time.Second)
	for {
		select {
		case evt := <-ch:
			if evt.Type == EventSleepEnded {
				snap := c.Snapshot()
				if snap.Playing {
					t.Fatalf("expected playback stopped after sleep: %+v", snap)
				}
				if snap.SleepEndsAt != 0 {
					t.Fatalf("expected sleep cleared, got %d", snap.SleepEndsAt)
				}
				return
			}
		case <-deadline:
			t.Fatal("sleep timer did not fire")
		}
	}
}

func TestSleepTimerCancelKeepsPlaying(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(0)

	c.SetSleepTimer(60*time.Millisecond, 0)
	c.CancelSleepTimer()
	time.Sleep(200 * time.Millisecond)
	if s := c.Snapshot(); !s.Playing {
		t.Fatalf("cancel should keep playing: %+v", s)
	}
}

func TestSleepTimerExposesEndsAt(t *testing.T) {
	c := NewController()
	defer c.Close()
	c.SetSleepTimer(30*time.Second, 5)
	s := c.Snapshot()
	if s.SleepEndsAt == 0 {
		t.Fatal("expected sleep deadline exposed")
	}
	if s.FadeSeconds != 5 {
		t.Fatalf("expected fade 5, got %v", s.FadeSeconds)
	}
	if until := time.Until(time.Unix(s.SleepEndsAt, 0)); until < 25*time.Second {
		t.Fatalf("deadline too close: %v", until)
	}
	c.CancelSleepTimer()
	if s := c.Snapshot(); s.SleepEndsAt != 0 || s.FadeSeconds != 0 {
		t.Fatalf("expected cleared sleep: %+v", s)
	}
}

func TestZeroDurationSleepClears(t *testing.T) {
	c := NewController()
	defer c.Close()
	c.SetSleepTimer(0, 0)
	if s := c.Snapshot(); s.SleepEndsAt != 0 {
		t.Fatalf("expected no deadline: %+v", s)
	}
}

func TestSetQueueResetsOutOfRangeIndex(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(2)
	_ = c.SetQueue(sampleQueue()[:1])
	if s := c.Snapshot(); s.QueueIndex != 0 || s.QueueLength != 1 {
		t.Fatalf("expected index reset, got %+v", s)
	}
}

func TestQueueReturnsCopy(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	q := c.Queue()
	q[0].Title = "mutated"
	if c.Queue()[0].Title == "mutated" {
		t.Fatal("Queue must return a copy")
	}
}

func TestAppendToQueue(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	extra := Track{WorkID: "RJ02", WorkTitle: "作品二", Title: "04 追加", StreamURL: "https://x/4.mp3", Duration: 60}
	size, err := c.AppendToQueue([]Track{extra})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if size != 4 {
		t.Fatalf("expected size 4, got %d", size)
	}
	q := c.Queue()
	if q[3].Title != "04 追加" {
		t.Fatalf("expected appended track, got %+v", q[3])
	}
}

func TestAppendToQueueEmptyIsNoop(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	size, err := c.AppendToQueue(nil)
	if err != nil {
		t.Fatalf("append nil: %v", err)
	}
	if size != 0 || len(c.Queue()) != 3 {
		t.Fatalf("nil append must not change queue, size=%d len=%d", size, len(c.Queue()))
	}
}

func TestRemoveFromQueue(t *testing.T) {
	tests := []struct {
		name        string
		playIndex   int
		removeIndex int
		wantLen     int
		wantCurrent int
	}{
		{name: "移除当前之前的曲目", playIndex: 1, removeIndex: 0, wantLen: 2, wantCurrent: 0},
		{name: "移除当前之后的曲目", playIndex: 1, removeIndex: 2, wantLen: 2, wantCurrent: 1},
		{name: "移除当前曲目且后面还有", playIndex: 1, removeIndex: 1, wantLen: 2, wantCurrent: 1},
		{name: "移除最后一轨", playIndex: 2, removeIndex: 2, wantLen: 2, wantCurrent: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewController()
			defer c.Close()
			_ = c.SetQueue(sampleQueue())
			_ = c.PlayIndex(tc.playIndex)
			cur, err := c.RemoveFromQueue(tc.removeIndex)
			if err != nil {
				t.Fatalf("remove: %v", err)
			}
			s := c.Snapshot()
			if s.QueueLength != tc.wantLen {
				t.Fatalf("expected len %d, got %d", tc.wantLen, s.QueueLength)
			}
			if cur != tc.wantCurrent || s.QueueIndex != tc.wantCurrent {
				t.Fatalf("expected current %d, got cur=%d state=%d", tc.wantCurrent, cur, s.QueueIndex)
			}
		})
	}
}

func TestRemoveFromQueueOutOfRange(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	if _, err := c.RemoveFromQueue(9); err == nil {
		t.Fatal("expected out-of-range error")
	}
}

func TestMoveInQueue(t *testing.T) {
	tests := []struct {
		name        string
		playIndex   int
		from        int
		to          int
		wantCurrent int
		wantFirst   string
	}{
		{name: "当前曲目被移动", playIndex: 0, from: 0, to: 2, wantCurrent: 2, wantFirst: "02 正篇"},
		{name: "移动其他曲目到当前之前", playIndex: 2, from: 1, to: 0, wantCurrent: 2, wantFirst: "02 正篇"},
		{name: "移动当前之后的曲目到当前之前", playIndex: 1, from: 2, to: 0, wantCurrent: 2, wantFirst: "03 尾声"},
		{name: "位置不变", playIndex: 1, from: 1, to: 1, wantCurrent: 1, wantFirst: "01 开场"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewController()
			defer c.Close()
			_ = c.SetQueue(sampleQueue())
			_ = c.PlayIndex(tc.playIndex)
			cur, err := c.MoveInQueue(tc.from, tc.to)
			if err != nil {
				t.Fatalf("move: %v", err)
			}
			if cur != tc.wantCurrent || c.Snapshot().QueueIndex != tc.wantCurrent {
				t.Fatalf("expected current %d, got cur=%d state=%d", tc.wantCurrent, cur, c.Snapshot().QueueIndex)
			}
			if q := c.Queue(); q[0].Title != tc.wantFirst {
				t.Fatalf("expected first track %q, got %q", tc.wantFirst, q[0].Title)
			}
		})
	}
}

func TestMoveInQueueOutOfRange(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	if _, err := c.MoveInQueue(0, 5); err == nil {
		t.Fatal("expected out-of-range error")
	}
}

func TestClearQueue(t *testing.T) {
	c := NewController()
	defer c.Close()
	_ = c.SetQueue(sampleQueue())
	_ = c.PlayIndex(1)
	c.ClearQueue()
	s := c.Snapshot()
	if s.QueueLength != 0 || s.Playing || s.StreamURL != "" || s.Duration != 0 {
		t.Fatalf("unexpected state after clear: %+v", s)
	}
}
