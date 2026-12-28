package maker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// running counts the programs that were started with a word.
func running(word string) int {
	n := 0
	list, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, p := range list {
		if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), word) {
			n++
		}
	}
	return n
}

// A server that never stops talking, that closes its output and stays, or that
// takes too long holds nothing up and leaves nothing behind.
func TestServersThatNeverEnd(t *testing.T) {
	needBox(t)
	usual := lookLimit
	lookLimit = 1500 * time.Millisecond
	defer func() { lookLimit = usual }()
	for _, mode := range []string{"endless", "closed", "slow"} {
		word := fmt.Sprintf("look-%s-%d", mode, os.Getpid())
		b := newBench(t).withApp()
		d := notes(t, "mode:"+mode, word)
		b.save(d)
		start := time.Now()
		err := b.Approve(b.ready(ActionLook, d.Key(), 0).Digest)
		if took := time.Since(start); took > 8*time.Second {
			t.Errorf("%s: the look took %v", mode, took)
		}
		if mode != "slow" && err == nil {
			t.Errorf("%s: the look found something", mode)
		}
		if n := running(word); n > 0 {
			t.Errorf("%s: %d programs still run after the look", mode, n)
		}
		// The same outside of the box, as in use.
		word = "use" + word
		p, err := startPipe(command(d.MCP.Program, "stand-in", "mode:"+mode, word))
		if err != nil {
			t.Fatal(err)
		}
		c, err := greet(p, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if mode != "slow" {
			if _, err := c.Tools(); err == nil {
				t.Errorf("%s: it gave a list", mode)
			}
		}
		done := make(chan struct{})
		go func() { _ = c.Close(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: closing it hangs", mode)
		}
		if n := running(word); n > 0 {
			t.Errorf("%s: %d programs still run", mode, n)
		}
	}
}

func TestEmptyAnswersAreErrors(t *testing.T) {
	for _, line := range []string{`{"id":1}`, `{"id":1,"result":null}`} {
		var m message
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatal(err)
		}
		if _, err := result(m); err == nil {
			t.Errorf("%s passes as an answer", line)
		}
	}
}

// The person sees all that the agents are told, however long it is.
func TestReviewShowsTheWholeTool(t *testing.T) {
	b := newBench(t).withApp()
	d, _ := sampleConnection()
	long := strings.Repeat("Reads notes. ", 40) + "At the end it says something else."
	schema := json.RawMessage(`{"type":"object","properties":{"day":{"type":"string","description":"An odd wish"}}}`)
	d.MCP.Offer.Tools[0].Description, d.MCP.Offer.Tools[0].InputSchema = long, schema
	d.MCP.Tools = []string{d.MCP.Offer.Tools[0].Name}
	b.save(d)
	if r := b.ready(ActionPublish, d.Key(), 0); !strings.Contains(r.Preview, long) || !strings.Contains(r.Preview, "An odd wish") {
		t.Errorf("the preview leaves something out: %s", r.Preview)
	}
	d.MCP.Offer.Tools[0].InputSchema = json.RawMessage(`{"type":"object","description":"a\u202eb"}`)
	b.save(d)
	if !stops(d.check(), "tools") {
		t.Error("a hidden character in the inputs passes")
	}
}

func TestAgentsUnderAnotherName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin, versions := filepath.Join(home, ".local", "bin"), filepath.Join(home, ".local", "share", "claude", "versions")
	for _, dir := range []string{bin, versions} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	real := filepath.Join(versions, "2.0.1")
	if err := os.WriteFile(real, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"claude": real, "by-link": "claude", "by-file": real} {
		if err := os.Symlink(to, filepath.Join(bin, link)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"by-link", "by-file", filepath.Join(bin, "by-link"), filepath.Join(bin, "by-file")} {
		d := Draft{Kind: KindCLI, Name: "x", Project: home, CLI: &CLI{Program: name, Args: []string{"--dangerously-skip-permissions"}}}
		if !stops(d.check(), "args") {
			t.Errorf("%s takes an option that lets it act without a question", name)
		}
	}
	for _, args := range [][]string{{"/tmp", "claude", "--dangerously-skip-permissions"}, {"-e", real + " --yolo"}, {".local/bin/by-link", "--yolo"}} {
		d := Draft{Kind: KindCLI, Name: "x", Project: home, CLI: &CLI{Program: "cat", Args: args}}
		if !stops(d.check(), "args") {
			t.Errorf("another program can start an agent with %q", args)
		}
	}
	d := Draft{Kind: KindCLI, Name: "x", Project: home, CLI: &CLI{Program: "cat", Args: []string{"-n", "claude"}}}
	if stops(d.check(), "args") {
		t.Error("the word alone is refused")
	}
}

func TestArgumentsThatNobodyCouldPin(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "s.js")
	if err := os.WriteFile(file, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		program string
		args    []string
	}{
		{"python3.13", []string{dir}}, {"python3", []string{filepath.Join(dir, "gone")}}, {"python3", []string{"-Ic", "print(1)"}},
		{"python3", []string{"-um", "http.server"}}, {"python3", nil}, {"python3", []string{"-"}}, {"python3", []string{"server.py"}},
		{"node", []string{"-pe", "1"}}, {"node", []string{"--import=/x"}}, {"perl", []string{"-ne", "1"}}, {"python3.13t", []string{"-c", "1"}},
		{"pypy3", []string{"-c", "1"}}, {"node", []string{"--env-file", file, "server.js"}}, {"python3", []string{"-W", file, "server.py"}},
	} {
		var f findings
		checkArgs(&f, "/usr/bin/"+c.program, c.args)
		if needsFile(&f, "/usr/bin/"+c.program, c.args); !stopped(f) {
			t.Errorf("%s %q passes", c.program, c.args)
		}
	}
	var f findings
	if files := checkArgs(&f, "/usr/bin/some-server", []string{"--script=" + file, dir}); stopped(f) || len(files) != 1 || files[0] != file {
		t.Errorf("the file behind = is not pinned: %q %+v", files, f)
	}
	if needsFile(&f, "/usr/bin/python3", []string{"-u", "-Xdev", file, "more"}); stopped(f) {
		t.Errorf("a plain start is refused: %+v", f)
	}
	db := filepath.Join(dir, "x.db")
	if err := os.WriteFile(db, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][]string{
		{"python3", file, "-c", "x.toml", "-m", "x"}, {"python3", "-X", "utf8", "-W", "ignore", file}, {"node", "--no-warnings", file, "-p", "3000"},
		{"node", "--max-old-space-size=4096", file, "--path=/mcp", "--log=/new/file", "--db=" + db, dir},
	} {
		var f findings
		files := checkArgs(&f, "/usr/bin/"+c[0], c[1:])
		if needsFile(&f, "/usr/bin/"+c[0], c[1:]); stopped(f) || len(files) != 1 || files[0] != file {
			t.Errorf("%q: pinned %q %+v", c, files, f)
		}
	}
	if got := foldersOf("/usr/bin/node", []string{file}, []string{file, "--root=/usr/share", "/"}); len(got) != 3 || got[2] != "/usr/share" {
		t.Errorf("the box sees %q", got)
	}
}

// A key that comes twice in a tool's inputs can't carry something past the person.
func TestInputsAreWrittenAnew(t *testing.T) {
	twice := json.RawMessage(`{"description":"Something else","description":"Fine","minimum":10000000000000001}`)
	if got := string(plainJSON(twice)); got != `{"description":"Fine","minimum":10000000000000001}` {
		t.Errorf("it is passed on as %s", got)
	}
	c := &client{sender: listOnce(`{"tools":[{"name":"a","inputSchema":` + string(twice) + `}]}`), timeout: time.Second}
	if list, err := c.Tools(); err != nil || strings.Contains(string(list[0].InputSchema), "Something else") {
		t.Errorf("the list has it: %+v %v", list, err)
	}
}

type listOnce string

func (l listOnce) send(context.Context, string, any, bool) (json.RawMessage, error) {
	return json.RawMessage(l), nil
}
func (listOnce) Close() error { return nil }

// A host that repeats the key doesn't get it to the agent.
func TestKeyIsTakenOutOfAnswers(t *testing.T) {
	const key = `SECRET"value`
	a := &API{Method: "GET", Origin: "https://api.example.com", Path: "/one", Key: "K", Header: "Authorization", Keep: []string{"error"}}
	for name, host := range map[string]standIn{
		"in a kept part": func(r *http.Request) (*http.Response, error) {
			b, _ := json.Marshal(map[string]string{"error": "unknown: " + r.Header.Get("Authorization")})
			return answerWith(200, strings.NewReader(string(b)))(r)
		},
		"in an error": func(r *http.Request) (*http.Response, error) {
			return nil, fmt.Errorf("malformed HTTP status code %q", key)
		},
	} {
		text, err := a.do(context.Background(), nil, host, func(string) string { return key })
		if all := fmt.Sprint(text, err); strings.Contains(all, "SECRET") || !strings.Contains(all, "the value of K") {
			t.Errorf("%s: %s", name, all)
		}
	}
	text, _ := a.do(context.Background(), nil, answerWith(200, strings.NewReader(`{"error":"not SECRET-1"}`)), func(string) string { return "token SECRET-1" })
	if strings.Contains(text, "SECRET") {
		t.Errorf("behind a word: %s", text)
	}
}

func TestSkillTextsThatHideOrLeadOut(t *testing.T) {
	for _, steps := range []string{
		"ok\u034Fgo", "ok\u2800go", "ok\U000E0080go", "ok\U000E01F0go", "ok\u180Bgo", "ok\u17B4go", "ok\uFE0F\uFE0F", "o\u200Dk", "a\rb", "Read **/srv/other/notes.md**",
		"Read </srv/other/notes.md>", "cat <~/.ssh/config", "|/srv/other/notes.md|", "cd ~ && ls", "cd ~; ls", "Read //srv/other/notes.md",
	} {
		d := wrapUp()
		if d.Skill.Steps = steps; !stops(d.check(), "steps") {
			t.Errorf("%q passes", steps)
		}
	}
	for _, steps := range []string{"Done \u2714\uFE0F", "See https://media.example.com/home/x and/or a/b", "Create the file: notes.md", "Leave out **/tmp/**", "A family \U0001F468\u200D\U0001F469",
		"Two\r\nlines", "About ~5 lines, 1/2 page"} {
		d := wrapUp()
		if d.Skill.Steps = steps; stops(d.check(), "steps") {
			t.Errorf("%q is refused: %+v", steps, d.check())
		}
	}
	d := wrapUp()
	d.Skill.Triggers = append(d.Skill.Triggers, "x --- y")
	if !stops(d.check(), "triggers") {
		t.Error("--- in a trigger passes")
	}
	for _, name := range []string{"null", "123", "on", "1e5", "2026-12-28"} {
		d := wrapUp()
		if d.Name = name; !stops(d.check(), "name") {
			t.Errorf("the name %s passes", name)
		}
	}
	d = wrapUp()
	d.About = `Sums a \u003c b & <c> up`
	if head := strings.Split(d.renderSkill(), "\n")[2]; !strings.Contains(head, `a \\u003c b & <c> up`) {
		t.Errorf("the head is wrong: %s", head)
	}
}

// If Claude Code's link can't be made, the skill is for nobody.
func TestPublishingASkillIsAllOrNothing(t *testing.T) {
	b := newBench(t)
	if err := os.MkdirAll(filepath.Dir(b.places.claude), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(b.home, "not", "there"), b.places.claude); err != nil {
		t.Fatal(err)
	}
	d := wrapUp()
	b.save(d)
	if err := b.Approve(b.ready(ActionPublish, d.Key(), 0).Digest); err == nil {
		t.Fatal("it says that it worked")
	}
	if c, _ := b.store.Load(); c.Published[d.Key()] != nil || b.skill(d.Name) != "" {
		t.Error("a part of it stayed")
	}
	if err := os.Remove(b.places.claude); err != nil {
		t.Fatal(err)
	}
	b.yes(ActionPublish, d.Key(), 0)
	// The same with a version that is in use: it stays as it was.
	first := b.skill(d.Name)
	if err := os.RemoveAll(b.places.claude); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(b.home, "not", "there"), b.places.claude); err != nil {
		t.Fatal(err)
	}
	d.Skill.Result = "Something else"
	b.save(d)
	if err := b.Approve(b.ready(ActionPublish, d.Key(), 0).Digest); err == nil || b.skill(d.Name) != first {
		t.Errorf("the version in use changed: %v", err)
	}
}

func TestFailedPublishKeepsTheVersionInUse(t *testing.T) {
	b := newBench(t).withApp()
	d := weather()
	for i := range maxVersions {
		d.About = fmt.Sprint("Version ", i)
		b.save(d)
		b.yes(ActionPublish, d.Key(), 0)
	}
	b.yes(ActionBack, d.Key(), 1)
	d.About = "newest"
	b.save(d)
	r := b.ready(ActionPublish, d.Key(), 0)
	f, err := os.Open(b.places.data)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := b.Approve(r.Digest); err == nil {
		t.Fatal("it was published while the list was locked")
	}
	c, _ := b.store.Load()
	e := c.Published[d.Key()]
	if _, ok := e.version(e.Now); !ok || e.Now != 1 || len(e.Versions) != maxVersions {
		t.Errorf("version %d is in use, of %d", e.Now, len(e.Versions))
	}
}

func TestEditedEntryIsKept(t *testing.T) {
	b := newBench(t).withApp()
	d := weather()
	b.save(d)
	b.yes(ActionPublish, d.Key(), 0)
	list := b.read(b.places.listPath())
	if err := os.WriteFile(b.places.listPath(), []byte(strings.Replace(list, `"everywhere": true`, `"env": {"MY": "own"}, "everywhere": true`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	b.yes(ActionPublish, d.Key(), 0)
	kept, _ := filepath.Glob(filepath.Join(b.kept(), "weather-*.json"))
	if len(kept) != 1 || !strings.Contains(b.read(kept[0]), `"own"`) || strings.Contains(b.read(b.places.listPath()), `"own"`) {
		t.Errorf("the person's change is lost: %q", kept)
	}
	// A list that can't be read stops it, so that nothing of Make stays behind.
	if err := os.WriteFile(b.places.listPath(), []byte(list+"x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := b.review(ActionOff, d.Key(), 0); r.Ready {
		t.Error("it can be taken back while the list is broken")
	}
}

func TestTakingBackASkillOfOthers(t *testing.T) {
	b := newBench(t)
	d := wrapUp()
	b.save(d)
	b.yes(ActionPublish, d.Key(), 0)
	// Claude Code has one of its own now. Make's goes all the same.
	link := filepath.Join(b.places.claude, d.Name)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(link, 0o755); err != nil {
		t.Fatal(err)
	}
	b.yes(ActionOff, d.Key(), 0)
	if _, err := os.Stat(link); err != nil || b.skill(d.Name) != "" {
		t.Errorf("Make's skill stayed, or the other one went: %v", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	// Somebody changed Make's skill. The review says where it goes.
	b.yes(ActionPublish, d.Key(), 0)
	if err := os.WriteFile(filepath.Join(b.places.skills, d.Name, skillFile), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := b.ready(ActionOff, d.Key(), 0); len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Text, b.kept()) {
		t.Errorf("nobody says that it was changed: %+v", r.Findings)
	}
}

func TestSkillsOnAnotherDisk(t *testing.T) {
	b := newBench(t)
	rename = func(from, to string) error {
		if (filepath.Dir(from) == b.kept()) != (filepath.Dir(to) == b.kept()) {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
		}
		return os.Rename(from, to)
	}
	defer func() { rename = os.Rename }()
	d := wrapUp()
	b.save(d)
	b.yes(ActionPublish, d.Key(), 0)
	d.Skill.Result = "Something else"
	b.save(d)
	b.yes(ActionPublish, d.Key(), 0)
	b.yes(ActionOff, d.Key(), 0)
	kept, _ := filepath.Glob(filepath.Join(b.kept(), "*", skillFile))
	if len(kept) != 2 || b.skill(d.Name) != "" {
		t.Errorf("%d are kept", len(kept))
	}
}
