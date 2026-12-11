package player

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type RepeatMode string

const (
	RepeatOff   RepeatMode = "off"
	RepeatOne   RepeatMode = "one"
	RepeatQueue RepeatMode = "queue"
)

type State struct {
	WorkID      string
	WorkTitle   string
	CoverURL    string
	TrackIndex  int
	TrackTitle  string
	StreamURL   string
	SubtitleURL string
	Duration    float64
	Position    float64
	Playing     bool
	Volume      float64
	Muted       bool
	Repeat      RepeatMode
	QueueLength int
	QueueIndex  int
	SleepEndsAt int64
	FadeSeconds float64
}

type Track struct {
	WorkID        string
	WorkTitle     string
	CoverURL      string
	Title         string
	StreamURL     string
	SubtitleURL   string
	Duration      float64
	LowQualityURL string
}

type Event struct {
	Type  string
	State State
}

const (
	EventStateChanged = "player:state"
	EventTrackChanged = "player:track"
	EventSleepEnded   = "player:sleep-ended"
)

type Controller struct {
	mu        sync.RWMutex
	state     State
	queue     []Track
	subs      map[int]chan Event
	nextSub   int
	sleepAt   time.Time
	fadeSec   float64
	sleepCtx  context.CancelFunc
	sleepBase float64
	now       func() time.Time
}

func NewController() *Controller {
	return &Controller{
		state: State{
			Volume: 0.8,
			Repeat: RepeatOff,
		},
		subs: make(map[int]chan Event),
		now:  time.Now,
	}
}

func (c *Controller) Snapshot() State {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snapshotLocked()
}

func (c *Controller) Subscribe() (int, <-chan Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := c.nextSub
	c.nextSub++
	ch := make(chan Event, 8)
	c.subs[id] = ch
	return id, ch
}

func (c *Controller) Unsubscribe(id int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.subs[id]
	if !ok {
		return
	}
	delete(c.subs, id)
	close(ch)
}

func (c *Controller) broadcastLocked(evt Event) {
	for id, ch := range c.subs {
		select {
		case ch <- evt:
		default:
			delete(c.subs, id)
			close(ch)
		}
	}
}

func (c *Controller) emit(evtType string) State {
	c.mu.Lock()
	s := c.snapshotLocked()
	c.broadcastLocked(Event{Type: evtType, State: s})
	c.mu.Unlock()
	return s
}

func (c *Controller) snapshotLocked() State {
	s := c.state
	s.QueueLength = len(c.queue)
	if !c.sleepAt.IsZero() {
		s.SleepEndsAt = c.sleepAt.Unix()
	}
	s.FadeSeconds = c.fadeSec
	return s
}

var ErrEmptyQueue = errors.New("player: queue is empty")

func (c *Controller) SetQueue(tracks []Track) error {
	if len(tracks) == 0 {
		return ErrEmptyQueue
	}
	c.mu.Lock()
	c.queue = append([]Track(nil), tracks...)
	if c.state.QueueIndex >= len(c.queue) {
		c.state.QueueIndex = 0
	}
	c.mu.Unlock()
	c.emit(EventStateChanged)
	return nil
}

func (c *Controller) Queue() []Track {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]Track(nil), c.queue...)
}

// AppendToQueue 在队列尾部追加曲目，返回追加后的队列长度。
func (c *Controller) AppendToQueue(tracks []Track) (int, error) {
	if len(tracks) == 0 {
		return 0, nil
	}
	c.mu.Lock()
	c.queue = append(c.queue, tracks...)
	size := len(c.queue)
	c.mu.Unlock()
	c.emit(EventStateChanged)
	return size, nil
}

// InsertNext 把曲目插入到当前播放位置之后，用于「下一首播放」。
func (c *Controller) InsertNext(tracks []Track) (int, error) {
	if len(tracks) == 0 {
		return 0, nil
	}
	c.mu.Lock()
	if len(c.queue) == 0 {
		c.queue = append([]Track(nil), tracks...)
		c.state.QueueIndex = 0
		c.state.TrackIndex = 0
		size := len(c.queue)
		c.mu.Unlock()
		c.emit(EventStateChanged)
		return size, nil
	}
	pos := c.state.QueueIndex + 1
	if pos > len(c.queue) {
		pos = len(c.queue)
	}
	next := make([]Track, 0, len(c.queue)+len(tracks))
	next = append(next, c.queue[:pos]...)
	next = append(next, tracks...)
	next = append(next, c.queue[pos:]...)
	c.queue = next
	size := len(c.queue)
	c.mu.Unlock()
	c.emit(EventStateChanged)
	return size, nil
}

// RemoveFromQueue 移除指定曲目，返回移除后当前播放索引。
func (c *Controller) RemoveFromQueue(index int) (int, error) {
	c.mu.Lock()
	if index < 0 || index >= len(c.queue) {
		c.mu.Unlock()
		return 0, fmt.Errorf("player: track index %d out of range", index)
	}
	removingCurrent := index == c.state.QueueIndex
	c.queue = append(c.queue[:index], c.queue[index+1:]...)
	if index < c.state.QueueIndex {
		c.state.QueueIndex--
	} else if removingCurrent && c.state.QueueIndex >= len(c.queue) {
		c.state.QueueIndex = max(0, len(c.queue)-1)
	}
	c.state.TrackIndex = c.state.QueueIndex
	if len(c.queue) == 0 {
		c.state.Playing = false
	}
	cur := c.state.QueueIndex
	c.mu.Unlock()
	c.emit(EventStateChanged)
	return cur, nil
}

// MoveInQueue 将曲目从 from 移动到 to，返回移动后的当前播放索引。
func (c *Controller) MoveInQueue(from, to int) (int, error) {
	c.mu.Lock()
	if from < 0 || from >= len(c.queue) || to < 0 || to >= len(c.queue) {
		c.mu.Unlock()
		return 0, fmt.Errorf("player: move %d -> %d out of range", from, to)
	}
	if from == to {
		cur := c.state.QueueIndex
		c.mu.Unlock()
		return cur, nil
	}
	t := c.queue[from]
	c.queue = append(c.queue[:from], c.queue[from+1:]...)
	c.queue = append(c.queue[:to], append([]Track{t}, c.queue[to:]...)...)
	switch {
	case c.state.QueueIndex == from:
		c.state.QueueIndex = to
	case from < c.state.QueueIndex && to >= c.state.QueueIndex:
		c.state.QueueIndex--
	case from > c.state.QueueIndex && to <= c.state.QueueIndex:
		c.state.QueueIndex++
	}
	c.state.TrackIndex = c.state.QueueIndex
	cur := c.state.QueueIndex
	c.mu.Unlock()
	c.emit(EventStateChanged)
	return cur, nil
}

// ClearQueue 清空队列并停止播放。
func (c *Controller) ClearQueue() {
	c.mu.Lock()
	c.queue = nil
	c.state.QueueIndex = 0
	c.state.TrackIndex = 0
	c.state.Playing = false
	c.state.StreamURL = ""
	c.state.SubtitleURL = ""
	c.state.TrackTitle = ""
	c.state.Position = 0
	c.state.Duration = 0
	c.mu.Unlock()
	c.emit(EventStateChanged)
}

// ClearUpcoming 清空当前曲目之后的所有待播放曲目，当前音轨继续播放。
// 规格书 §7.6：清空待播放列表不得停止当前音轨，除非用户明确选择「停止并清空」。
func (c *Controller) ClearUpcoming() (int, error) {
	c.mu.Lock()
	if len(c.queue) == 0 {
		c.mu.Unlock()
		return 0, ErrEmptyQueue
	}
	keep := c.state.QueueIndex + 1
	if keep > len(c.queue) {
		keep = len(c.queue)
	}
	removed := len(c.queue) - keep
	c.queue = c.queue[:keep]
	c.state.QueueLength = len(c.queue)
	c.mu.Unlock()
	if removed > 0 {
		c.emit(EventStateChanged)
	}
	return removed, nil
}

func (c *Controller) PlayIndex(index int) error {
	c.mu.Lock()
	if index < 0 || index >= len(c.queue) {
		c.mu.Unlock()
		return fmt.Errorf("player: track index %d out of range", index)
	}
	t := c.queue[index]
	c.state.QueueIndex = index
	c.state.WorkID = t.WorkID
	c.state.WorkTitle = t.WorkTitle
	c.state.CoverURL = t.CoverURL
	c.state.TrackTitle = t.Title
	c.state.StreamURL = t.StreamURL
	c.state.SubtitleURL = t.SubtitleURL
	c.state.Duration = t.Duration
	c.state.TrackIndex = index
	c.state.Position = 0
	c.state.Playing = true
	c.mu.Unlock()

	c.emit(EventTrackChanged)
	return nil
}

func (c *Controller) Play() error {
	c.mu.Lock()
	if len(c.queue) == 0 {
		c.mu.Unlock()
		return ErrEmptyQueue
	}
	if c.state.StreamURL == "" {
		idx := c.state.QueueIndex
		t := c.queue[idx]
		c.state.WorkID = t.WorkID
		c.state.WorkTitle = t.WorkTitle
		c.state.CoverURL = t.CoverURL
		c.state.TrackTitle = t.Title
		c.state.StreamURL = t.StreamURL
		c.state.SubtitleURL = t.SubtitleURL
		c.state.Duration = t.Duration
	}
	c.state.Playing = true
	c.mu.Unlock()
	c.emit(EventStateChanged)
	return nil
}

func (c *Controller) Toggle() {
	c.mu.Lock()
	c.state.Playing = !c.state.Playing
	c.mu.Unlock()
	c.emit(EventStateChanged)
}

func (c *Controller) Seek(seconds float64) {
	c.mu.Lock()
	if seconds < 0 {
		seconds = 0
	}
	if c.state.Duration > 0 && seconds > c.state.Duration {
		seconds = c.state.Duration
	}
	c.state.Position = seconds
	c.mu.Unlock()
	c.emit(EventStateChanged)
}

func (c *Controller) Next() error {
	c.mu.Lock()
	if len(c.queue) == 0 {
		c.mu.Unlock()
		return ErrEmptyQueue
	}
	next := c.state.QueueIndex + 1
	switch c.state.Repeat {
	case RepeatOne:
		next = c.state.QueueIndex
	case RepeatQueue:
		if next >= len(c.queue) {
			next = 0
		}
	default:
		if next >= len(c.queue) {
			c.state.Playing = false
			c.mu.Unlock()
			c.emit(EventStateChanged)
			return nil
		}
	}
	t := c.queue[next]
	c.state.QueueIndex = next
	c.state.TrackIndex = next
	c.state.WorkID = t.WorkID
	c.state.WorkTitle = t.WorkTitle
	c.state.CoverURL = t.CoverURL
	c.state.TrackTitle = t.Title
	c.state.StreamURL = t.StreamURL
	c.state.SubtitleURL = t.SubtitleURL
	c.state.Duration = t.Duration
	c.state.Position = 0
	c.state.Playing = true
	c.mu.Unlock()
	c.emit(EventTrackChanged)
	return nil
}

func (c *Controller) Previous() error {
	c.mu.Lock()
	if len(c.queue) == 0 {
		c.mu.Unlock()
		return ErrEmptyQueue
	}
	if c.state.Position > 3 {
		c.state.Position = 0
		c.mu.Unlock()
		c.emit(EventStateChanged)
		return nil
	}
	prev := c.state.QueueIndex - 1
	if prev < 0 {
		if c.state.Repeat == RepeatQueue {
			prev = len(c.queue) - 1
		} else {
			prev = 0
		}
	}
	t := c.queue[prev]
	c.state.QueueIndex = prev
	c.state.TrackIndex = prev
	c.state.WorkID = t.WorkID
	c.state.WorkTitle = t.WorkTitle
	c.state.CoverURL = t.CoverURL
	c.state.TrackTitle = t.Title
	c.state.StreamURL = t.StreamURL
	c.state.SubtitleURL = t.SubtitleURL
	c.state.Duration = t.Duration
	c.state.Position = 0
	c.state.Playing = true
	c.mu.Unlock()
	c.emit(EventTrackChanged)
	return nil
}

func (c *Controller) SetVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	c.mu.Lock()
	c.state.Volume = v
	c.mu.Unlock()
	c.emit(EventStateChanged)
}

func (c *Controller) SetRepeat(m RepeatMode) {
	c.mu.Lock()
	c.state.Repeat = m
	c.mu.Unlock()
	c.emit(EventStateChanged)
}

func (c *Controller) UpdatePosition(seconds float64) {
	c.mu.Lock()
	c.state.Position = seconds
	s := c.snapshotLocked()
	c.broadcastLocked(Event{Type: EventStateChanged, State: s})
	c.mu.Unlock()
}

func (c *Controller) SetSleepTimer(d time.Duration, fadeSeconds float64) {
	c.mu.Lock()
	if c.sleepCtx != nil {
		c.sleepCtx()
		c.sleepCtx = nil
	}
	if d <= 0 {
		c.sleepAt = time.Time{}
		c.fadeSec = 0
		c.mu.Unlock()
		c.emit(EventStateChanged)
		return
	}
	if fadeSeconds < 0 {
		fadeSeconds = 0
	}
	c.sleepAt = c.now().Add(d)
	c.fadeSec = fadeSeconds
	c.sleepBase = c.state.Volume
	ctx, cancel := context.WithCancel(context.Background())
	c.sleepCtx = cancel
	c.mu.Unlock()

	go c.runSleepTimer(ctx, d, fadeSeconds)
	c.emit(EventStateChanged)
}

func (c *Controller) CancelSleepTimer() {
	c.mu.Lock()
	if c.sleepCtx != nil {
		c.sleepCtx()
		c.sleepCtx = nil
	}
	if c.sleepBase > 0 {
		c.state.Volume = c.sleepBase
	}
	c.sleepBase = 0
	c.sleepAt = time.Time{}
	c.fadeSec = 0
	c.mu.Unlock()
	c.emit(EventStateChanged)
}

func (c *Controller) runSleepTimer(ctx context.Context, d time.Duration, fadeSeconds float64) {
	fade := time.Duration(fadeSeconds * float64(time.Second))
	wait := d - fade
	if wait < 0 {
		wait = 0
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}

	if fade > 0 {
		const steps = 20
		ticker := time.NewTicker(fade / steps)
		defer ticker.Stop()

		var base float64
		c.mu.Lock()
		base = c.sleepBase
		c.mu.Unlock()

		for step := 1; step <= steps; step++ {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			v := base * float64(steps-step) / float64(steps)
			if v < 0 {
				v = 0
			}
			c.mu.Lock()
			c.state.Volume = v
			c.mu.Unlock()
			c.emit(EventStateChanged)
		}
	}

	c.mu.Lock()
	if c.sleepBase > 0 {
		c.state.Volume = c.sleepBase
	}
	c.sleepBase = 0
	c.state.Playing = false
	c.state.Position = 0
	c.sleepAt = time.Time{}
	c.sleepCtx = nil
	c.mu.Unlock()
	c.emit(EventSleepEnded)
}

func (c *Controller) Close() {
	c.mu.Lock()
	if c.sleepCtx != nil {
		c.sleepCtx()
		c.sleepCtx = nil
	}
	for id, ch := range c.subs {
		delete(c.subs, id)
		close(ch)
	}
	c.mu.Unlock()
}
