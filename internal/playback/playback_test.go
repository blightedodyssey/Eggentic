package playback

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestStopCancelsFirstSentenceAndNeverPlaysSecond(t *testing.T) {
	sink := NewFakeSink("output-test", 400*time.Millisecond, 1*time.Millisecond)
	ctrl := NewController(sink, "output-test")

	started := make(chan string, 4)
	ctrl.SetOnStartHook(func(u Utterance) { started <- u.ID })

	turn, gen, accepted := ctrl.BeginTurn(
		Utterance{ID: "s1", Text: "First synthetic sentence"},
		Utterance{ID: "s2", Text: "Second synthetic sentence"},
	)
	if accepted != 2 || turn != 2 || gen != 1 {
		t.Fatalf("unexpected BeginTurn result: turn=%d gen=%d accepted=%d", turn, gen, accepted)
	}

	if !waitForStart(started, "s1", time.Second) {
		t.Fatal("timed out waiting for s1 to start")
	}

	res := ctrl.Stop()
	if !res.WasPlaying || res.ClearedQueued != 1 {
		t.Fatalf("expected WasPlaying=true ClearedQueued=1, got %+v", res)
	}
	if res.TurnID <= turn || res.DeviceGen <= gen {
		t.Fatalf("Stop must invalidate both turn_id and device_generation: before=(%d,%d) after=(%d,%d)",
			turn, gen, res.TurnID, res.DeviceGen)
	}
	if !ctrl.WaitIdle(time.Second) {
		t.Fatal("controller did not become idle after Stop")
	}

	for _, u := range sink.Played() {
		if u.ID == "s2" {
			t.Fatal("second queued sentence played after Stop")
		}
	}
}

func TestStaleTaggedUtteranceRejected(t *testing.T) {
	sink := NewFakeSink("output-test", 50*time.Millisecond, 0)
	ctrl := NewController(sink, "output-test")

	turn, gen, _ := ctrl.BeginTurn(Utterance{ID: "s1", Text: "Active"})
	_ = ctrl.Stop()

	if ok := ctrl.EnqueueTagged(Utterance{ID: "stale-s2", TurnID: turn, DeviceGen: gen}); ok {
		t.Fatal("stale (turn_id, device_generation) utterance was accepted")
	}
	if !ctrl.WaitIdle(time.Second) {
		t.Fatal("controller did not reach idle")
	}
	for _, u := range sink.Played() {
		if u.ID == "stale-s2" {
			t.Fatal("stale utterance reached sink")
		}
	}
}

func TestMuteDisconnectReconnectLockNeverReplays(t *testing.T) {
	sink := NewFakeSink("output-test", 400*time.Millisecond, 1*time.Millisecond)
	ctrl := NewController(sink, "output-test")
	started := make(chan string, 4)
	ctrl.SetOnStartHook(func(u Utterance) { started <- u.ID })

	_, _, _ = ctrl.BeginTurn(
		Utterance{ID: "s1", Text: "Before mute"},
		Utterance{ID: "s2", Text: "Queued before mute"},
	)
	if !waitForStart(started, "s1", time.Second) {
		t.Fatal("s1 did not start")
	}

	_ = ctrl.Mute()
	_ = ctrl.Disconnect()
	_ = ctrl.Reconnect("output-test-reconnected")
	_ = ctrl.Lock()

	// Enqueue while locked/muted must be dropped.
	if _, _, acc := ctrl.BeginTurn(Utterance{ID: "during-lock"}); acc != 0 {
		t.Fatalf("expected 0 accepted while muted+locked, got %d", acc)
	}

	ctrl.Unlock()
	ctrl.Unmute()
	time.Sleep(25 * time.Millisecond)

	for _, u := range sink.Played() {
		if u.ID == "s2" || u.ID == "during-lock" {
			t.Fatalf("forbidden replay after mute/disconnect/reconnect/lock: %s", u.ID)
		}
	}
}

func TestAudioCrashFallsBackToTextOnly(t *testing.T) {
	sink := NewFakeSink("output-crash", 50*time.Millisecond, 0)
	sink.SetFailOnPlay(errors.New("pipewire disconnected"))
	ctrl := NewController(sink, "output-crash")

	_, _, acc := ctrl.BeginTurn(
		Utterance{ID: "boom-1", Text: "Triggers crash"},
		Utterance{ID: "boom-2", Text: "Must not play after crash"},
	)
	if acc != 2 {
		t.Fatalf("expected initial turn accepted, got %d", acc)
	}
	if !ctrl.WaitIdle(time.Second) {
		t.Fatal("controller did not reach idle after sink error")
	}
	snap := ctrl.Snapshot()
	if !snap.TextOnly {
		t.Fatal("expected controller to enter text-only mode after sink crash")
	}
	for _, u := range sink.Played() {
		if u.ID == "boom-2" {
			t.Fatal("second sentence played after sink crash")
		}
	}
	if _, _, acc2 := ctrl.BeginTurn(Utterance{ID: "after-crash"}); acc2 != 0 {
		t.Fatalf("expected speech rejected in text-only mode, got accepted=%d", acc2)
	}
}

func TestRunFixtureMeasure20TrialsAndHonestAcousticStatus(t *testing.T) {
	rep := RunFixtureMeasure(DefaultFixtureOptions())
	if !rep.AllSoftwareSafe {
		t.Fatalf("expected fixture P2 measure to pass, got %+v", rep)
	}
	if len(rep.Outputs) != 1 {
		t.Fatalf("expected 1 fixture output, got %d", len(rep.Outputs))
	}
	o := rep.Outputs[0]
	if o.Trials != 20 {
		t.Fatalf("expected 20 trials, got %d", o.Trials)
	}
	if o.SecondSentencePlays != 0 || o.PostMuteReplays != 0 || !o.MuteDisconnectReconnectPass || !o.CrashFallbackTextOnlyPass {
		t.Fatalf("safety invariant failed: %+v", o)
	}
	if o.FastInterruptionClaimAllowed {
		t.Fatal("software-only stop timing must never authorize a fast-interruption acoustic claim")
	}
	if !strings.Contains(o.AcousticTimingStatus, "UNVERIFIED") {
		t.Fatalf("expected UNVERIFIED acoustic status, got %q", o.AcousticTimingStatus)
	}
	md := rep.FormatMarkdown()
	if !strings.Contains(md, "UNVERIFIED") || !strings.Contains(md, "| 20 |") {
		t.Fatalf("unexpected markdown output:\n%s", md)
	}
}
