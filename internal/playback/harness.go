package playback

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	// DefaultTrialCount matches docs/build-plan.md#pilot-decision (20 trials per output).
	DefaultTrialCount = 20
	// AcousticUnverifiedNote enforces honest measurement reporting.
	AcousticUnverifiedNote = "UNVERIFIED — software Stop()-to-sink-exit measured only; external acoustic silence latency not measured"
)

// TrialOptions configures how the P2 interruption harness executes.
type TrialOptions struct {
	Trials             int
	PlayLeadDelay      time.Duration // delay after sentence-1 starts before issuing Stop
	PostStopObserve    time.Duration // window after Stop to confirm sentence 2 never starts
	Sentence1Duration  int           // milliseconds of synthetic audio for sentence 1
	Sentence2Duration  int           // milliseconds of synthetic audio for sentence 2
	Mode               string        // "fixture" or "live-pipewire"
}

// DefaultFixtureOptions returns fast, deterministic timings for offline fixture tests.
func DefaultFixtureOptions() TrialOptions {
	return TrialOptions{
		Trials:            DefaultTrialCount,
		PlayLeadDelay:     5 * time.Millisecond,
		PostStopObserve:   15 * time.Millisecond,
		Sentence1Duration: 250,
		Sentence2Duration: 200,
		Mode:              "fixture",
	}
}

// DefaultLiveOptions returns supervised local playback timings for live PipeWire sinks.
func DefaultLiveOptions() TrialOptions {
	return TrialOptions{
		Trials:            DefaultTrialCount,
		PlayLeadDelay:     140 * time.Millisecond,
		PostStopObserve:   120 * time.Millisecond,
		Sentence1Duration: 1200,
		Sentence2Duration: 900,
		Mode:              "live-pipewire",
	}
}

// OutputReport summarizes all 20 interruption trials plus mute/disconnect/reconnect/lock
// safety checks for a single output device.
type OutputReport struct {
	OutputLabel                  string    `json:"output_label"`
	Driver                       string    `json:"driver"`
	Trials                       int       `json:"trials"`
	SoftwareStopMinMs            float64   `json:"software_stop_min_ms"`
	SoftwareStopP50Ms            float64   `json:"software_stop_p50_ms"`
	SoftwareStopP95Ms            float64   `json:"software_stop_p95_ms"`
	SoftwareStopMaxMs            float64   `json:"software_stop_max_ms"`
	SecondSentencePlays          int       `json:"second_sentence_plays"`
	MuteDisconnectReconnectPass  bool      `json:"mute_disconnect_reconnect_lock_pass"`
	PostMuteReplays              int       `json:"post_mute_replays"`
	CrashFallbackTextOnlyPass    bool      `json:"crash_fallback_text_only_pass"`
	AcousticTimingStatus         string    `json:"acoustic_timing_status"`
	FastInterruptionClaimAllowed bool      `json:"fast_interruption_claim_allowed"`
	FallbackPosture              string    `json:"fallback_posture"`
	Pass                         bool      `json:"pass"`
	RawSoftwareStopMs            []float64 `json:"raw_software_stop_ms"`
}

// MeasureReport is the top-level output of `borderline-panel measure`.
type MeasureReport struct {
	Scope             string         `json:"scope"`
	Mode              string         `json:"mode"`
	Microphone        string         `json:"microphone"`
	MeasurementMethod string         `json:"measurement_method"`
	Outputs           []OutputReport `json:"outputs"`
	AllSoftwareSafe   bool           `json:"all_software_safe"`
}

// RunOutputTrials executes the full P2 interruption + resilience suite against one sink.
func RunOutputTrials(dev OutputDevice, sink Sink, opts TrialOptions) OutputReport {
	if opts.Trials <= 0 {
		opts.Trials = DefaultTrialCount
	}
	pcm1 := SynthesizeCadencePCM(330.0, opts.Sentence1Duration)
	pcm2 := SynthesizeCadencePCM(523.25, opts.Sentence2Duration)

	ctrl := NewController(sink, dev.PublicLabel)
	startedCh := make(chan string, 16)
	ctrl.SetOnStartHook(func(u Utterance) {
		select {
		case startedCh <- u.ID:
		default:
		}
	})

	stopSamplesMs := make([]float64, 0, opts.Trials)
	secondPlays := 0

	for i := 1; i <= opts.Trials; i++ {
		drainStrings(startedCh)
		s1ID := fmt.Sprintf("t%02d-s1", i)
		s2ID := fmt.Sprintf("t%02d-s2", i)

		_, _, accepted := ctrl.BeginTurn(
			Utterance{ID: s1ID, Text: "Synthetic local sentence one.", PCM: pcm1},
			Utterance{ID: s2ID, Text: "Synthetic local sentence two must never play.", PCM: pcm2},
		)
		if accepted != 2 {
			secondPlays++ // force fail on unexpected rejection
			continue
		}

		// Wait until sentence 1 has actually started on the sink before interrupting.
		if !waitForStart(startedCh, s1ID, 2*time.Second) {
			_ = ctrl.Stop()
			secondPlays++
			continue
		}
		if opts.PlayLeadDelay > 0 {
			time.Sleep(opts.PlayLeadDelay)
		}

		res := ctrl.Stop()
		stopSamplesMs = append(stopSamplesMs, float64(res.SoftwareStopDuration.Microseconds())/1000.0)

		if opts.PostStopObserve > 0 {
			time.Sleep(opts.PostStopObserve)
		}
		_ = ctrl.WaitIdle(500 * time.Millisecond)

		snap := ctrl.Snapshot()
		if containsID(snap.PlayedIDs, s2ID) {
			secondPlays++
		}
	}

	// Resilience check: Mute -> Disconnect -> Reconnect -> Lock -> Unlock.
	drainStrings(startedCh)
	resS1 := "resilience-s1"
	resS2 := "resilience-s2"
	_, _, _ = ctrl.BeginTurn(
		Utterance{ID: resS1, Text: "Synthetic mute test sentence one.", PCM: pcm1},
		Utterance{ID: resS2, Text: "Synthetic mute test sentence two.", PCM: pcm2},
	)
	_ = waitForStart(startedCh, resS1, 2*time.Second)
	if opts.PlayLeadDelay > 0 {
		time.Sleep(opts.PlayLeadDelay)
	}
	beforeMutePlayed := len(ctrl.Snapshot().PlayedIDs)
	_ = ctrl.Mute()
	_ = ctrl.Disconnect()
	_ = ctrl.Reconnect(dev.PublicLabel)
	_ = ctrl.Lock()
	ctrl.Unlock()
	if opts.PostStopObserve > 0 {
		time.Sleep(opts.PostStopObserve)
	}
	_ = ctrl.WaitIdle(500 * time.Millisecond)

	// Confirm unmuting after disconnect/reconnect/lock still does not replay cleared items.
	ctrl.Unmute()
	if opts.PostStopObserve > 0 {
		time.Sleep(opts.PostStopObserve / 2)
	}
	afterSnap := ctrl.Snapshot()
	postMuteReplays := len(afterSnap.PlayedIDs) - beforeMutePlayed
	if containsID(afterSnap.PlayedIDs, resS2) && postMuteReplays == 0 {
		postMuteReplays = 1
	}
	resiliencePass := postMuteReplays == 0 && afterSnap.Pending == 0

	// Crash fallback check (isolated controller state transition to text-only).
	_ = ctrl.OnAudioError()
	_, _, acceptedAfterCrash := ctrl.BeginTurn(Utterance{ID: "after-crash", Text: "Blocked after crash", PCM: pcm1})
	crashPass := ctrl.Snapshot().TextOnly && acceptedAfterCrash == 0

	minMs, p50Ms, p95Ms, maxMs := summarizeLatencies(stopSamplesMs)
	pass := len(stopSamplesMs) == opts.Trials && secondPlays == 0 && resiliencePass && crashPass

	fallback := "Keep text-only feedback until external acoustic silence latency (<100 ms p95) is verified."
	if !pass {
		fallback = "DISABLE speech on this output route; keep feedback text-only."
	}

	return OutputReport{
		OutputLabel:                  dev.PublicLabel,
		Driver:                       dev.Driver,
		Trials:                       len(stopSamplesMs),
		SoftwareStopMinMs:            round2(minMs),
		SoftwareStopP50Ms:            round2(p50Ms),
		SoftwareStopP95Ms:            round2(p95Ms),
		SoftwareStopMaxMs:            round2(maxMs),
		SecondSentencePlays:          secondPlays,
		MuteDisconnectReconnectPass:  resiliencePass,
		PostMuteReplays:              postMuteReplays,
		CrashFallbackTextOnlyPass:    crashPass,
		AcousticTimingStatus:         AcousticUnverifiedNote,
		FastInterruptionClaimAllowed: false,
		FallbackPosture:              fallback,
		Pass:                         pass,
		RawSoftwareStopMs:            roundSlice2(stopSamplesMs),
	}
}

// RunFixtureMeasure runs the P2 trial harness offline on a deterministic fake sink.
func RunFixtureMeasure(opts TrialOptions) MeasureReport {
	dev := OutputDevice{
		Target:      "fixture-sink",
		PublicLabel: "output-fixture (synthetic-sink)",
		Driver:      "FakeSink",
		State:       "READY",
	}
	sink := NewFakeSink(dev.PublicLabel, 250*time.Millisecond, 1*time.Millisecond)
	rep := RunOutputTrials(dev, sink, opts)
	return MeasureReport{
		Scope:             "C1 · P2 playback interruption pilot (independent of P1 focus)",
		Mode:              opts.Mode,
		Microphone:        "OFF (C2 capture out of scope; zero input devices opened)",
		MeasurementMethod: "Software timer around Controller.Stop() -> FakeSink termination (acoustic timing UNVERIFIED)",
		Outputs:           []OutputReport{rep},
		AllSoftwareSafe:   rep.Pass,
	}
}

// RunLiveMeasure discovers live PipeWire sinks and runs 20 interruption trials
// on each output with microphone strictly OFF.
func RunLiveMeasure(opts TrialOptions) (MeasureReport, error) {
	devices, err := DiscoverOutputs()
	if err != nil {
		return MeasureReport{}, err
	}
	if len(devices) == 0 {
		return MeasureReport{}, fmt.Errorf("no local playback outputs discovered via pactl")
	}
	rep := MeasureReport{
		Scope:             "C1 · P2 playback interruption pilot (independent of P1 focus)",
		Mode:              opts.Mode,
		Microphone:        "OFF (C2 capture out of scope; zero input devices opened)",
		MeasurementMethod: "Software timer around Controller.Stop() -> pw-play process SIGKILL + Wait exit (acoustic timing UNVERIFIED; external mic/loopback not used)",
		AllSoftwareSafe:   true,
	}
	for _, dev := range devices {
		sink := NewPipeWireSink(dev)
		outRep := RunOutputTrials(dev, sink, opts)
		if !outRep.Pass {
			rep.AllSoftwareSafe = false
		}
		rep.Outputs = append(rep.Outputs, outRep)
	}
	return rep, nil
}

// FormatMarkdown renders a redacted Markdown table suitable for docs/pilot-p1-results.md.
func (m MeasureReport) FormatMarkdown() string {
	var b strings.Builder
	b.WriteString("| Output | Driver | Trials | Software Stop min/p50/p95/max (ms) | Sentence-2 Plays | Mute->Disc->Reconn->Lock | Crash->TextOnly | Acoustic Silence | Result |\n")
	b.WriteString("|---|---|---:|---|---:|---|---|---|---|\n")
	for _, o := range m.Outputs {
		res := "PASS (software)"
		if !o.Pass {
			res = "FAIL (disable speech)"
		}
		muteStr := "PASS (0 replays)"
		if !o.MuteDisconnectReconnectPass {
			muteStr = fmt.Sprintf("FAIL (%d replays)", o.PostMuteReplays)
		}
		crashStr := "PASS"
		if !o.CrashFallbackTextOnlyPass {
			crashStr = "FAIL"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %d | %.2f / %.2f / %.2f / %.2f | %d | %s | %s | UNVERIFIED | %s |\n",
			o.OutputLabel, o.Driver, o.Trials,
			o.SoftwareStopMinMs, o.SoftwareStopP50Ms, o.SoftwareStopP95Ms, o.SoftwareStopMaxMs,
			o.SecondSentencePlays, muteStr, crashStr, res)
	}
	return b.String()
}

func waitForStart(ch <-chan string, wantID string, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case got := <-ch:
			if got == wantID {
				return true
			}
		case <-timer.C:
			return false
		}
	}
}

func drainStrings(ch <-chan string) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

func containsID(ids []string, target string) bool {
	for _, id := range ids {
		if id == target {
			return true
		}
	}
	return false
}

func summarizeLatencies(samples []float64) (minVal, p50Val, p95Val, maxVal float64) {
	if len(samples) == 0 {
		return 0, 0, 0, 0
	}
	sorted := make([]float64, len(samples))
	copy(sorted, samples)
	sort.Float64s(sorted)
	minVal = sorted[0]
	maxVal = sorted[len(sorted)-1]
	p50Val = percentileNearestRank(sorted, 50)
	p95Val = percentileNearestRank(sorted, 95)
	return minVal, p50Val, p95Val, maxVal
}

func percentileNearestRank(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(math.Ceil((p / 100.0) * float64(len(sorted))))
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func roundSlice2(in []float64) []float64 {
	out := make([]float64, len(in))
	for i, v := range in {
		out[i] = round2(v)
	}
	return out
}
