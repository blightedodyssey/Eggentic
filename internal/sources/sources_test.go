package sources

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The first pause stays long enough to see that a list is stale.
func init() { pauses = []time.Duration{time.Second, time.Millisecond, time.Millisecond} }

// window plays an app with agents.
type window struct {
	*testing.T
	path string
	ln   *net.UnixListener

	mu    sync.Mutex
	conn  []net.Conn
	sick  bool          // It hangs up instead of answering.
	tried chan struct{} // Gets one for each time that it did.
}

func card(id, agent, state string, approval bool) string {
	return fmt.Sprintf(`{"id":%q,"project_id":"site","agent_name":%q,"state":%q,"summary":"","trusted_structured_approval":%v}`, id, agent, state, approval)
}

func frame(cards ...string) string {
	return fmt.Sprintf(`{"protocol":"borderline.ipc.v1","kind":"queue_snapshot","epoch":1,"stale":false,"items":[%s]}`, strings.Join(cards, ","))
}

const ack = `{"protocol":"borderline.ipc.v1","kind":"hello_ack","read_only":true}`

// open puts the socket of a window in its place once it answers. With an empty
// first answer it is sick.
func open(t *testing.T, dir, name string, answers ...string) *window {
	t.Helper()
	early := filepath.Join(dir, "."+name)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: early, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	ln.SetUnlinkOnClose(false)
	w := &window{T: t, path: filepath.Join(dir, name+".sock"), ln: ln, sick: answers[0] == "", tried: make(chan struct{}, 100)}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				r := bufio.NewReader(conn)
				if _, err := r.ReadString('\n'); err != nil {
					conn.Close()
					return // It only looked whether anybody is here.
				}
				_, _ = r.ReadString('\n')
				w.mu.Lock()
				defer w.mu.Unlock()
				if w.sick {
					conn.Close()
					w.tried <- struct{}{}
					return
				}
				w.conn = append(w.conn, conn)
				fmt.Fprintln(conn, strings.TrimSpace(strings.Join(answers, "\n")))
			}()
		}
	}()
	if err := os.Rename(early, w.path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.kill)
	return w
}

func (w *window) say(line string) {
	w.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.conn) == 0 {
		w.Fatal("nobody listens")
	}
	fmt.Fprintln(w.conn[len(w.conn)-1], line)
}

// hangUp ends all connections, but the window stays open.
func (w *window) hangUp() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range w.conn {
		c.Close()
	}
	w.conn = nil
}

// kill leaves the socket behind, as after a crash.
func (w *window) kill() { w.ln.Close(); w.hangUp() }

func (w *window) close() { _ = os.Remove(w.path); w.kill() }

// logTo writes to the test's log until the test ends. The service goes on for
// a moment after that.
func logTo(t *testing.T) func(string, ...any) {
	var mu sync.Mutex
	over := false
	t.Cleanup(func() { mu.Lock(); defer mu.Unlock(); over = true })
	return func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		if !over {
			t.Logf(format, args...)
		}
	}
}

// listen starts a service, and returns what it has told so far too.
func listen(t *testing.T) (*viewer, string, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var told []string
	dir := t.TempDir()
	s, err := Follow(t.Context(), dir, func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		told = append(told, fmt.Sprintf(format, args...))
	})
	if err != nil {
		t.Fatal(err)
	}
	return &viewer{t, s}, dir, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(told)
	}
}

type viewer struct {
	*testing.T
	*Set
}

func start(t *testing.T) (*viewer, string) {
	t.Helper()
	// The path to a socket has to be short.
	top, err := os.MkdirTemp("", "src")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(top) })
	dir := filepath.Join(top, "borderline", "sources")
	s, err := Follow(t.Context(), dir, logTo(t))
	if err != nil {
		t.Fatal(err)
	}
	return &viewer{t, s}, dir
}

// shows waits until the list is this one.
func (v *viewer) shows(want ...string) {
	v.Helper()
	timeout := time.After(20 * time.Second)
	for {
		changed := v.Changed()
		f := v.Snapshot()
		var got []string
		for _, it := range f.Items {
			s := it.ID + " " + it.AgentName + " " + it.State
			if it.TrustedStructuredApproval {
				s += " approval"
			}
			got = append(got, s)
		}
		if f.Stale {
			got = append(got, "stale")
		}
		if strings.Join(got, "\n") == strings.Join(want, "\n") {
			return
		}
		select {
		case <-changed:
		case <-timeout:
			v.Fatalf("the list is\n%s\nand not\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

func TestWindowsComeAndGo(t *testing.T) {
	v, dir := start(t)
	v.shows()
	a := open(t, dir, "a", ack, frame(card("1", "Claude", "idle", false), card("2", "Codex", "working", false)))
	v.shows("a/2 Codex working", "a/1 Claude idle")
	b := open(t, dir, "b", ack, frame(card("1", "Claude", "blocked", true)))
	v.shows("b/1 Claude blocked approval", "a/2 Codex working", "a/1 Claude idle")
	a.say(frame(card("1", "Claude", "blocked", false), card("2", "Codex", "done", false)))
	v.shows("a/1 Claude blocked", "b/1 Claude blocked approval", "a/2 Codex done")
	a.close()
	v.shows("b/1 Claude blocked approval")
	b.kill() // Its socket is still there.
	v.shows()
	open(t, dir, "b", ack, frame(card("1", "Claude", "working", false)))
	v.shows("b/1 Claude working")
}

func TestWindowsFromBeforeTheService(t *testing.T) {
	v, dir := start(t)
	open(t, dir, "a", ack, frame(card("1", "Claude", "idle", false)))
	v.shows("a/1 Claude idle")
	later, err := Follow(t.Context(), dir, logTo(t))
	if err != nil {
		t.Fatal(err)
	}
	(&viewer{t, later}).shows("a/1 Claude idle")
}

func TestConnectionBreaks(t *testing.T) {
	v, dir := start(t)
	a := open(t, dir, "a", ack, frame(card("1", "Claude", "working", false)))
	v.shows("a/1 Claude working")
	a.hangUp()
	v.shows("a/1 Claude working", "stale")
	v.shows("a/1 Claude working")
	// What makes no sense is not shown, and the last known state is stale.
	a.say(`{"protocol":"borderline.ipc.v1","kind":"approve"}`)
	v.shows("a/1 Claude working", "stale")
}

func TestStatesAreChecked(t *testing.T) {
	v, dir := start(t)
	open(t, dir, "a", ack, frame(card("1", "<b>A</b>", "working", true), card("2", "B", "approved", true)))
	v.shows("a/1 A working", "a/2 B unknown")
}

func TestOtherFilesAreLeftAlone(t *testing.T) {
	v, dir := start(t)
	for _, name := range []string{"notes.sock", "readme.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/dev/null", filepath.Join(dir, "link.sock")); err != nil {
		t.Fatal(err)
	}
	open(t, dir, "a", ack, frame(card("1", "Claude", "idle", false)))
	v.shows("a/1 Claude idle")
	if left, _ := os.ReadDir(dir); len(left) != 4 {
		t.Fatal("something was removed:", left)
	}
}

func TestFolderIsPrivateAndComesBack(t *testing.T) {
	v, dir := start(t)
	for _, d := range []string{dir, filepath.Dir(dir)} {
		if fi, err := os.Stat(d); err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatal(d, fi, err)
		}
	}
	if err := os.RemoveAll(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		if time.Now().After(limit) {
			t.Fatal("the folder did not come back")
		}
	}
	open(t, dir, "a", ack, frame(card("1", "Claude", "idle", false)))
	v.shows("a/1 Claude idle")
}

// hold has a file open until the test ends.
func hold(t *testing.T, path string) {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
}

// Somebody can put a new folder in its place at once, before the service looks.
func TestFolderIsReplaced(t *testing.T) {
	for name, remove := range map[string]func(t *testing.T, dir string) error{
		"removed": func(_ *testing.T, dir string) error { return os.RemoveAll(dir) },
		"moved":   func(_ *testing.T, dir string) error { return os.Rename(dir, dir+".old") },
		"removed while a program has it open": func(t *testing.T, dir string) error {
			hold(t, dir)
			return os.RemoveAll(dir)
		},
		"replaced in one step while a program has it open": func(t *testing.T, dir string) error {
			hold(t, dir)
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			v, dir := start(t)
			if err := os.Mkdir(dir+".new", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := remove(t, dir); err != nil {
				t.Fatal(err)
			}
			// The service may have made one by itself already, or the old one
			// is still there. (os.Rename replaces no folder.)
			if err := syscall.Rename(dir+".new", dir); err != nil {
				t.Fatal(err)
			}
			open(t, dir, "a", ack, frame(card("1", "Claude", "idle", false)))
			v.shows("a/1 Claude idle")
			open(t, dir, "b", ack, frame(card("1", "Codex", "idle", false)))
			v.shows("a/1 Claude idle", "b/1 Codex idle")
			if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
				t.Fatal(fi, err)
			}
		})
	}
}

func TestAbout(t *testing.T) {
	const above, here = 1, 2
	event := func(id, mask uint32, name string) []byte {
		b := binary.NativeEndian.AppendUint32(nil, id)
		b = binary.NativeEndian.AppendUint32(b, mask)
		b = binary.NativeEndian.AppendUint32(b, 0)
		b = binary.NativeEndian.AppendUint32(b, uint32(len(name)))
		return append(b, name...)
	}
	file := event(here, syscall.IN_DELETE, "a.sock\x00\x00")
	other := event(above, syscall.IN_DELETE, "borderline.sock\x00")
	for name, x := range map[string]struct {
		events        []byte
		changed, gone bool
	}{
		"nothing":            {nil, false, false},
		"a file":             {file, true, false},
		"a file above":       {other, false, false},
		"both":               {slices.Concat(file, other), true, false},
		"same name in it":    {event(here, syscall.IN_DELETE, "sources\x00"), true, false},
		"put in from above":  {event(above, syscall.IN_MOVED_TO|syscall.IN_ISDIR, "sources\x00"), false, true},
		"some were left out": {event(1<<32-1, syscall.IN_Q_OVERFLOW, ""), false, true},
		"removed from above": {slices.Concat(other, event(above, syscall.IN_DELETE|syscall.IN_ISDIR, "sources\x00")), false, true},
		"removed":            {event(here, syscall.IN_DELETE_SELF, ""), false, true},
		"moved":              {slices.Concat(file, file, event(here, syscall.IN_MOVE_SELF, "")), false, true},
		"ignored":            {slices.Concat(file, event(here, syscall.IN_IGNORED, ""), file), false, true},
	} {
		w := &watch{above: above, name: "sources"}
		if changed, gone := w.about(x.events); changed != x.changed || gone != x.gone {
			t.Errorf("%s: changed %t, gone %t", name, changed, gone)
		}
	}
}

// The folder above the sockets can be one that others use too.
func TestFolderAboveIsLeftAlone(t *testing.T) {
	above := t.TempDir()
	if err := os.Chmod(above, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Follow(t.Context(), filepath.Join(above, "sources"), logTo(t)); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(above); err != nil || fi.Mode().Perm() != 0o755 {
		t.Fatal(fi, err)
	}
}

// Being allowed through the folder above is enough. (Root always is.)
func TestFolderAboveCannotBeRead(t *testing.T) {
	above := t.TempDir()
	if err := os.Chmod(above, 0o300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(above, 0o700) }) // or it can't be cleared away
	if _, err := Follow(t.Context(), filepath.Join(above, "sources"), logTo(t)); err != nil {
		t.Fatal(err)
	}
}

// The path can be written in any way, such as with the slash that a shell puts
// at its end.
func TestPathIsWrittenInAnyWay(t *testing.T) {
	for _, form := range []string{"DIR/", "DIR//../sources/.", "."} {
		_, dir := start(t)
		t.Chdir(dir)
		s, err := Follow(t.Context(), strings.ReplaceAll(form, "DIR", dir), logTo(t))
		if err != nil {
			t.Fatal(err)
		}
		v := &viewer{t, s}
		v.shows()
		open(t, dir, "a", ack, frame(card("1", "Claude", "idle", false)))
		v.shows("a/1 Claude idle")
	}
}

// An app that can't be read for a long time comes back by itself.
func TestSickWindowComesBack(t *testing.T) {
	v, dir := start(t)
	open(t, dir, "a", ack, frame(card("1", "Claude", "idle", false)))
	b := open(t, dir, "b", "", ack, frame(card("1", "Codex", "working", false)))
	for range len(pauses) + 3 {
		select {
		case <-b.tried:
		case <-time.After(20 * time.Second):
			t.Fatal("the service gave up")
		}
	}
	v.shows("a/1 Claude idle", "stale")
	b.mu.Lock()
	b.sick = false
	b.mu.Unlock()
	v.shows("b/1 Codex working", "a/1 Claude idle")
}

// The pauses get longer, and each one is told once.
func TestPausesGrow(t *testing.T) {
	defer func(was []time.Duration) { pauses = was }(pauses)
	pauses = []time.Duration{time.Millisecond, 2 * time.Millisecond, 3 * time.Millisecond}
	v, dir, told := listen(t)
	b := open(t, dir, "b", "")
	for range 10 {
		select {
		case <-b.tried:
		case <-time.After(20 * time.Second):
			t.Fatal("the service gave up")
		}
	}
	b.close()
	v.shows() // Now nobody looks at the pauses any more.
	if l := told(); len(l) != 3 || !strings.Contains(l[0], "in 1ms:") || !strings.Contains(l[1], "in 2ms:") || !strings.Contains(l[2], "in 3ms:") {
		t.Errorf("told %q", l)
	}
}

// What happens to other apps has an app tried again at once, but it costs it
// none of its short pauses.
func TestNeighboursCostNoPause(t *testing.T) {
	defer func(was []time.Duration) { pauses = was }(pauses)
	pauses = []time.Duration{3 * time.Second, time.Hour}
	v, dir, told := listen(t)
	b := open(t, dir, "b", "", ack, frame(card("1", "Codex", "working", false)))
	again := func() {
		select {
		case <-b.tried:
		case <-time.After(20 * time.Second):
			t.Fatal("it was not tried again")
		}
	}
	again()
	for i := range 5 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		again()
	}
	v.shows("stale")
	b.mu.Lock()
	b.sick = false
	b.mu.Unlock()
	v.shows("b/1 Codex working")
	if l := told(); len(l) != 1 {
		t.Errorf("told %q", l)
	}
}

// The same state again is no news.
func TestOnlyChangesAreTold(t *testing.T) {
	v, dir := start(t)
	a := open(t, dir, "a", ack, frame(card("1", "Claude", "idle", false)))
	v.shows("a/1 Claude idle")
	before := v.Snapshot().Epoch
	for range 3 {
		a.say(frame(card("1", "Claude", "idle", false)))
	}
	a.say(frame(card("1", "Claude", "working", false)))
	v.shows("a/1 Claude working")
	if now := v.Snapshot().Epoch; now != before+1 {
		t.Fatalf("%d changes were told, not one", now-before)
	}
}
