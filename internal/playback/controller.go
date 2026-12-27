package playback

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrSuperseded indicates an utterance was invalidated before or during playback.
var ErrSuperseded = errors.New("utterance superseded by generation change")

// Utterance is one local speech unit tagged with the turn and output-device
// generation active when it was queued.
type Utterance struct {
	ID        string
	TurnID    uint64
	DeviceGen uint64
	Route     string
	Text      string
	PCM       []byte // 48kHz mono s16le synthetic local audio
}

// Sink abstracts a local audio output stream. Implementations must never open
// a microphone or capture device (C2 is strictly out of scope).
type Sink interface {
	Name() string
	Play(ctx context.Context, u Utterance, onStarted func()) error
	Stop() error
}

// StopResult records the software-side stop transition.
// SoftwareStopDuration measures Stop() request to sink termination only — it
// does NOT measure acoustic silence at the listener's ears.
type StopResult struct {
	TurnID               uint64        `json:"turn_id"`
	DeviceGen            uint64        `json:"device_generation"`
	ClearedQueued        int           `json:"cleared_queued"`
	WasPlaying           bool          `json:"was_playing"`
	SoftwareStopDuration time.Duration `json:"software_stop_ns"`
}

// Snapshot exposes read-only controller state for verification and reporting.
type Snapshot struct {
	TurnID      uint64 `json:"turn_id"`
	DeviceGen   uint64 `json:"device_generation"`
	Route       string `json:"route"`
	Connected   bool   `json:"connected"`
	Muted       bool   `json:"muted"`
	Locked      bool   `json:"locked"`
	TextOnly    bool   `json:"text_only"`
	Pending     int    `json:"pending"`
	PlayingID   string `json:"playing_id,omitempty"`
	PlayedIDs   []string `json:"played_ids"`
}

// Controller manages generation-tagged local playback with hard stop, mute,
// lock, route-change, and crash-to-text-only guarantees.
type Controller struct {
	mu             sync.Mutex
	sink           Sink
	turnID         uint64
	deviceGen      uint64
	route          string
	connected      bool
	muted          bool
	locked         bool
	textOnly       bool
	disabledRoutes map[string]bool

	queue          []Utterance
	playing        *Utterance
	playingCancel  context.CancelFunc
	playingDone    chan struct{}
	workerRunning  bool
	playedIDs      []string
	onStartHook    func(u Utterance)
}

// NewController creates a playback controller bound to a single local sink.
func NewController(sink Sink, initialRoute string) *Controller {
	return &Controller{
		sink:           sink,
		turnID:         1,
		deviceGen:      1,
		route:          initialRoute,
		connected:      true,
		disabledRoutes: make(map[string]bool),
	}
}

// SetOnStartHook registers an optional callback invoked when the sink reports
// that playback of an utterance has started.
func (c *Controller) SetOnStartHook(fn func(u Utterance)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onStartHook = fn
}

// BeginTurn starts a fresh turn if speech is currently permitted, invalidating
// any prior turn and queuing the provided utterances under the new generation.
// Returns the assigned (turnID, deviceGen, acceptedCount).
func (c *Controller) BeginTurn(utterances ...Utterance) (uint64, uint64, int) {
	c.mu.Lock()
	if !c.canSpeakLocked() {
		turn, gen := c.turnID, c.deviceGen
		c.mu.Unlock()
		return turn, gen, 0
	}
	c.turnID++
	turn := c.turnID
	gen := c.deviceGen
	c.queue = nil
	for _, u := range utterances {
		u.TurnID = turn
		u.DeviceGen = gen
		u.Route = c.route
		c.queue = append(c.queue, u)
	}
	accepted := len(c.queue)
	c.ensureWorkerLocked()
	c.mu.Unlock()
	return turn, gen, accepted
}

// EnqueueTagged attempts to append an utterance carrying caller-supplied tags.
// Any utterance whose tags do not match the current (turnID, deviceGen), or
// arrives while muted/locked/disconnected/text-only, is rejected immediately.
func (c *Controller) EnqueueTagged(u Utterance) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.canSpeakLocked() {
		return false
	}
	if u.TurnID != c.turnID || u.DeviceGen != c.deviceGen {
		return false
	}
	u.Route = c.route
	c.queue = append(c.queue, u)
	c.ensureWorkerLocked()
	return true
}

// Stop invalidates the active turn and device generation, clears all pending
// queued utterances, and synchronously terminates any active sink playback.
func (c *Controller) Stop() StopResult {
	return c.invalidateAndStop(true, true, nil)
}

// Mute silences playback, invalidates both turn and device generation, clears
// all queued utterances, and prevents any replay across disconnect/reconnect/lock.
func (c *Controller) Mute() StopResult {
	return c.invalidateAndStop(true, true, func() {
		c.muted = true
	})
}

// Unmute clears the mute flag without replaying any previously cleared audio.
func (c *Controller) Unmute() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.muted = false
}

// Disconnect marks the active audio route absent, bumps device_generation,
// clears queued audio, and stops active playback.
func (c *Controller) Disconnect() StopResult {
	return c.invalidateAndStop(true, true, func() {
		c.connected = false
	})
}

// Reconnect attaches an output route under a bumped device_generation.
// Previously queued or muted utterances remain invalidated and never replay.
func (c *Controller) Reconnect(route string) StopResult {
	return c.invalidateAndStop(true, true, func() {
		c.connected = true
		if route != "" {
			c.route = route
		}
	})
}

// Lock enters session-lock silence, invalidating turn + device generation and
// stopping active playback.
func (c *Controller) Lock() StopResult {
	return c.invalidateAndStop(true, true, func() {
		c.locked = true
	})
}

// Unlock exits session-lock state without replaying cleared audio.
func (c *Controller) Unlock() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.locked = false
}

// DisableRoute marks a specific output route unsafe for speech (fallback to text-only).
func (c *Controller) DisableRoute(route string) StopResult {
	return c.invalidateAndStop(true, true, func() {
		c.disabledRoutes[route] = true
	})
}

// OnAudioError enforces the build-plan safety rule: begin text-only after an
// audio crash and invalidate all pending speech.
func (c *Controller) OnAudioError() StopResult {
	return c.invalidateAndStop(true, true, func() {
		c.textOnly = true
	})
}

// Snapshot returns a consistent copy of the controller state.
func (c *Controller) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	played := make([]string, len(c.playedIDs))
	copy(played, c.playedIDs)
	playingID := ""
	if c.playing != nil {
		playingID = c.playing.ID
	}
	return Snapshot{
		TurnID:    c.turnID,
		DeviceGen: c.deviceGen,
		Route:     c.route,
		Connected: c.connected,
		Muted:     c.muted,
		Locked:    c.locked,
		TextOnly:  c.textOnly,
		Pending:   len(c.queue),
		PlayingID: playingID,
		PlayedIDs: played,
	}
}

// WaitIdle blocks until the worker drains or exits (or timeout elapses).
func (c *Controller) WaitIdle(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		c.mu.Lock()
		idle := !c.workerRunning && c.playing == nil && len(c.queue) == 0
		c.mu.Unlock()
		if idle {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (c *Controller) canSpeakLocked() bool {
	if c.muted || c.locked || !c.connected || c.textOnly {
		return false
	}
	if c.disabledRoutes[c.route] {
		return false
	}
	return true
}

func (c *Controller) invalidateAndStop(bumpTurn, bumpDevice bool, mutate func()) StopResult {
	start := time.Now()
	c.mu.Lock()
	if mutate != nil {
		mutate()
	}
	if bumpTurn {
		c.turnID++
	}
	if bumpDevice {
		c.deviceGen++
	}
	cleared := len(c.queue)
	c.queue = nil
	cancel := c.playingCancel
	done := c.playingDone
	wasPlaying := c.playing != nil
	turn := c.turnID
	gen := c.deviceGen
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if wasPlaying && c.sink != nil {
		_ = c.sink.Stop()
	}
	if done != nil {
		<-done
	}
	return StopResult{
		TurnID:               turn,
		DeviceGen:            gen,
		ClearedQueued:        cleared,
		WasPlaying:           wasPlaying,
		SoftwareStopDuration: time.Since(start),
	}
}

func (c *Controller) ensureWorkerLocked() {
	if c.workerRunning {
		return
	}
	c.workerRunning = true
	go c.runWorker()
}

func (c *Controller) runWorker() {
	for {
		c.mu.Lock()
		if len(c.queue) == 0 || !c.canSpeakLocked() {
			c.queue = nil
			c.workerRunning = false
			c.mu.Unlock()
			return
		}
		u := c.queue[0]
		c.queue = c.queue[1:]

		// Generation guard: refuse any stale utterance even under goroutine races.
		if u.TurnID != c.turnID || u.DeviceGen != c.deviceGen {
			c.mu.Unlock()
			continue
		}

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		uCopy := u
		c.playing = &uCopy
		c.playingCancel = cancel
		c.playingDone = done
		c.playedIDs = append(c.playedIDs, u.ID)
		hook := c.onStartHook
		c.mu.Unlock()

		err := c.sink.Play(ctx, u, func() {
			if hook != nil {
				hook(u)
			}
		})

		c.mu.Lock()
		c.playing = nil
		c.playingCancel = nil
		c.playingDone = nil
		close(done)
		// Any unexpected non-cancellation sink error triggers text-only fallback.
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, ErrSuperseded) {
			c.textOnly = true
			c.turnID++
			c.deviceGen++
			c.queue = nil
		}
		c.mu.Unlock()
		cancel()
	}
}

// FakeSink is a deterministic in-memory sink for unit tests and fixture runs.
type FakeSink struct {
	mu           sync.Mutex
	name         string
	playDuration time.Duration
	stopDelay    time.Duration
	failOnPlay   error
	stopCh       chan struct{}
	played       []Utterance
	stopCalls    int
}

// NewFakeSink builds a deterministic sink with configurable duration and stop delay.
func NewFakeSink(name string, playDuration, stopDelay time.Duration) *FakeSink {
	return &FakeSink{
		name:         name,
		playDuration: playDuration,
		stopDelay:    stopDelay,
	}
}

// SetFailOnPlay injects a sink error to test crash-to-text-only fallback.
func (f *FakeSink) SetFailOnPlay(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failOnPlay = err
}

func (f *FakeSink) Name() string { return f.name }

func (f *FakeSink) Play(ctx context.Context, u Utterance, onStarted func()) error {
	f.mu.Lock()
	if f.failOnPlay != nil {
		err := f.failOnPlay
		f.mu.Unlock()
		return err
	}
	f.played = append(f.played, u)
	ch := make(chan struct{})
	f.stopCh = ch
	dur := f.playDuration
	f.mu.Unlock()

	if onStarted != nil {
		onStarted()
	}

	timer := time.NewTimer(dur)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return context.Canceled
	case <-ch:
		return ErrSuperseded
	case <-timer.C:
		return nil
	}
}

func (f *FakeSink) Stop() error {
	if f.stopDelay > 0 {
		time.Sleep(f.stopDelay)
	}
	f.mu.Lock()
	f.stopCalls++
	if f.stopCh != nil {
		select {
		case <-f.stopCh:
		default:
			close(f.stopCh)
		}
		f.stopCh = nil
	}
	f.mu.Unlock()
	return nil
}

// Played returns a copy of all utterances that reached the sink.
func (f *FakeSink) Played() []Utterance {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Utterance, len(f.played))
	copy(out, f.played)
	return out
}
