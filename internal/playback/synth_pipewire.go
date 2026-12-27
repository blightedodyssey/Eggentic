package playback

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"sync"
	"syscall"
)

const (
	// SampleRate is the native PipeWire playback sample rate used for synthetic local PCM.
	SampleRate = 48000
	// DefaultVolume keeps C1 test tones gentle and safe on desktop outputs.
	DefaultVolume = 0.12
)

// OutputDevice describes one discovered local audio output without exposing
// raw hardware addresses in public reports.
type OutputDevice struct {
	Target      string `json:"-"`            // internal PipeWire/PulseAudio sink name (never serialized publicly)
	PublicLabel string `json:"public_label"` // redacted label such as "output-1 (analog)"
	Driver      string `json:"driver"`       // e.g. "PipeWire"
	State       string `json:"state"`        // e.g. "SUSPENDED", "IDLE", "RUNNING"
}

// SynthesizeCadencePCM generates deterministic, zero-dependency 48kHz mono
// s16le PCM shaped like a short local spoken sentence (syllable bursts with
// smooth fade envelopes so stops are audible without harsh clicks).
func SynthesizeCadencePCM(baseFreqHz float64, durationMs int) []byte {
	totalSamples := (SampleRate * durationMs) / 1000
	buf := make([]byte, totalSamples*2)
	const amplitude = 0.28 * 32767.0
	const syllableSamples = SampleRate / 5 // 200ms cadence bursts
	const fadeSamples = SampleRate / 100   // 10ms envelope

	for i := 0; i < totalSamples; i++ {
		t := float64(i) / float64(SampleRate)
		posInSyl := i % syllableSamples
		env := 1.0
		if posInSyl < fadeSamples {
			env = float64(posInSyl) / float64(fadeSamples)
		} else if posInSyl > syllableSamples-fadeSamples {
			env = float64(syllableSamples-posInSyl) / float64(fadeSamples)
		}
		// Subtle harmonic blend so sentences 1 and 2 are clearly distinct.
		sample := (0.75*math.Sin(2*math.Pi*baseFreqHz*t) +
			0.25*math.Sin(2*math.Pi*(baseFreqHz*1.5)*t)) * env * amplitude
		if sample > 32767 {
			sample = 32767
		} else if sample < -32768 {
			sample = -32768
		}
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(int16(sample)))
	}
	return buf
}

// DiscoverOutputs enumerates local playback sinks via `pactl list short sinks`.
// It never probes sources/microphones and redacts PCI/USB addresses into
// anonymous output labels for safe public reporting.
func DiscoverOutputs() ([]OutputDevice, error) {
	out, err := exec.Command("pactl", "list", "short", "sinks").Output()
	if err != nil {
		return nil, fmt.Errorf("pactl sink discovery failed: %w", err)
	}
	var devices []OutputDevice
	idx := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		idx++
		target := fields[1]
		driver := fields[2]
		state := fields[len(fields)-1]
		devices = append(devices, OutputDevice{
			Target:      target,
			PublicLabel: fmt.Sprintf("output-%d (%s)", idx, classifySinkKind(target)),
			Driver:      driver,
			State:       state,
		})
	}
	return devices, nil
}

func classifySinkKind(target string) string {
	lower := strings.ToLower(target)
	switch {
	case strings.Contains(lower, "bluez"):
		return "bluetooth"
	case strings.Contains(lower, "usb"):
		return "usb-audio"
	case strings.Contains(lower, "hdmi") || strings.Contains(lower, "displayport"):
		return "hdmi"
	case strings.Contains(lower, "analog"):
		return "built-in-analog"
	default:
		return "local-output"
	}
}

// PipeWireSink streams raw 48kHz mono s16le PCM to a single output via `pw-play`.
// Stop immediately terminates the child process with SIGKILL so PipeWire tears
// down the playback node without draining buffered PCM.
type PipeWireSink struct {
	mu      sync.Mutex
	label   string
	target  string
	volume  float64
	latency string
	cmd     *exec.Cmd
}

// NewPipeWireSink builds a local PipeWire playback sink for one output target.
func NewPipeWireSink(dev OutputDevice) *PipeWireSink {
	return &PipeWireSink{
		label:   dev.PublicLabel,
		target:  dev.Target,
		volume:  DefaultVolume,
		latency: "20ms",
	}
}

func (p *PipeWireSink) Name() string { return p.label }

func (p *PipeWireSink) Play(ctx context.Context, u Utterance, onStarted func()) error {
	args := []string{
		"--raw",
		"--rate", fmt.Sprintf("%d", SampleRate),
		"--channels", "1",
		"--format", "s16",
		"--latency", p.latency,
		"--volume", fmt.Sprintf("%.2f", p.volume),
		"--media-role", "Accessibility",
	}
	if p.target != "" {
		args = append(args, "--target", p.target)
	}
	args = append(args, "-")

	cmd := exec.Command("pw-play", args...)
	cmd.Stdin = bytes.NewReader(u.PCM)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("pw-play start failed: %w", err)
	}

	p.mu.Lock()
	p.cmd = cmd
	p.mu.Unlock()

	if onStarted != nil {
		onStarted()
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var err error
	select {
	case <-ctx.Done():
		_ = p.killProcess(cmd)
		<-waitCh
		err = context.Canceled
	case err = <-waitCh:
	}

	p.mu.Lock()
	if p.cmd == cmd {
		p.cmd = nil
	}
	p.mu.Unlock()
	return err
}

func (p *PipeWireSink) Stop() error {
	p.mu.Lock()
	cmd := p.cmd
	p.mu.Unlock()
	if cmd == nil {
		return nil
	}
	return p.killProcess(cmd)
}

func (p *PipeWireSink) killProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	// Kill process group immediately to avoid any queued PCM drain.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
	return nil
}
