package maker

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func mustMkdir(t *testing.T, base, dir string) string {
	t.Helper()
	at := filepath.Join(base, dir)
	if err := os.MkdirAll(at, 0o700); err != nil {
		t.Fatal(err)
	}
	return at
}

func mustWrite(t *testing.T, at string) {
	t.Helper()
	if err := os.WriteFile(at, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// The program that the panel starts asks the two agents that Border-line tells
// about a server, with the words that Border-line uses.
func TestWhoIsAskedForReal(t *testing.T) {
	p, err := defaultPlaces()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range p.askers {
		got = append(got, a.name+": "+a.command+" "+strings.Join(a.args("weather"), " "))
	}
	if want := []string{"Claude Code: claude mcp get weather", "Codex: codex mcp get weather --json"}; !slices.Equal(got, want) {
		t.Errorf("asked: %q", got)
	}
}

func TestAgentIsAskedInTheProject(t *testing.T) {
	b := newBench(t).withApp()
	t.Setenv("CLAUDE_CONFIG_DIR", "/srv/claude")
	t.Setenv("CODEX_HOME", "/srv/codex")
	t.Setenv("OTHER_TOKEN", "not-named")
	one, two := mustMkdir(t, b.home, "one"), mustMkdir(t, b.home, "two")
	tells := b.agent("Tells", "{ pwd -P; env; } >>'"+b.home+"/told'\nexit 1\n")
	b.places.askers = []asker{tells}
	d := weather()
	for _, at := range []string{one, two, two, ""} {
		d.Project = at
		b.save(d)
		b.ready(ActionPublish, d.Key(), 0)
	}
	told := b.read(filepath.Join(b.home, "told"))
	// The second look at the same project has its answer already.
	if n := strings.Count(b.read(tells.command+".asked"), "\n"); n != 3 {
		t.Errorf("asked %d times for two projects and all of them", n)
	}
	for _, at := range []string{one, two, b.store.dir} {
		real, err := filepath.EvalSymlinks(at)
		if err != nil || !strings.Contains(told, real+"\n") {
			t.Errorf("nobody was asked in %s (%v): %s", at, err, told)
		}
	}
	if !strings.Contains(told, "CLAUDE_CONFIG_DIR=/srv/claude") || !strings.Contains(told, "CODEX_HOME=/srv/codex") || strings.Contains(told, "not-named") {
		t.Errorf("it sees other variables than it should: %s", told)
	}
}

// Omarchy can put a program in front that picks one of several accounts.
func TestTheAgentThatPathFindsIsAsked(t *testing.T) {
	b := newBench(t)
	front, installed := mustMkdir(t, b.home, "front"), mustMkdir(t, b.home, "installed")
	for at, script := range map[string]string{front: "exit 0\n", installed: "exit 1\n"} {
		if err := os.WriteFile(filepath.Join(at, "agent-x"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	usual := approvedDirs
	defer func() { approvedDirs = usual }()
	approvedDirs = func() []string { return []string{installed, installed} }
	a := asker{"X", "agent-x", func(string) []string { return nil }}
	t.Setenv("PATH", front+":/usr/bin:/bin")
	if has, err := a.has("weather", b.home, time.Minute); !has || err != nil {
		t.Errorf("the one behind it was asked: %v %v", has, err)
	}
	t.Setenv("PATH", "/usr/bin:/bin") // As short as a panel's can be.
	if has, err := a.has("weather", b.home, time.Minute); has || err != nil {
		t.Errorf("without it in PATH: %v %v", has, err)
	}
}

func TestNameThatBecomesFree(t *testing.T) {
	b := newBench(t).withApp()
	flag := filepath.Join(b.home, "flag")
	mustWrite(t, flag)
	b.places.askers = []asker{b.agent("Has", "[ -e '"+flag+"' ]\n")}
	d := weather()
	b.save(d)
	for range 2 { // It is asked again each time, and never taken for free.
		if b.review(ActionPublish, d.Key(), 0).Ready {
			t.Fatal("the name is taken")
		}
	}
	if err := os.Remove(flag); err != nil {
		t.Fatal(err)
	}
	b.ready(ActionPublish, d.Key(), 0)
}

// An agent that hangs ends with everything it started.
func TestHangingAgentLeavesNothing(t *testing.T) {
	b := newBench(t)
	word := "left-by-" + b.home
	hangs := b.agent("Hangs", "sh -c 'sleep 1000; : "+word+"' &\necho >'"+b.home+"/up'\nwait\n")
	done := make(chan error, 1)
	go func() { _, err := hangs.has("weather", b.home, 2*time.Second); done <- err }()
	if err := <-done; !errors.Is(err, errSlow) {
		t.Fatalf("no answer counts as one: %v", err)
	}
	if b.read(b.home+"/up") == "" {
		t.Skip("it had no time to start its child")
	}
	for range 100 {
		if running(word) == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("its child goes on")
}

// A connection goes into the same list as an action, so the same is asked.
func TestConnectionIsCheckedLikeAnAction(t *testing.T) {
	b := newBench(t).withApp()
	d, err := sampleConnection()
	if err != nil {
		t.Skip(err)
	}
	d.MCP.Pass = []string{"OPENAI_API_KEY"}
	if !stops(d.check(), "key") {
		t.Error("a variable that no agent gets is taken")
	}
	d.MCP.Pass = nil
	b.places.askers = []asker{b.agent("Has", "exit 0\n")}
	b.save(d)
	if r := b.review(ActionPublish, d.Key(), 0); r.Ready || !stops(r.Findings, "name") {
		t.Errorf("an agent has a server with this name: %+v", r.Findings)
	}
	root := mustMkdir(t, b.home, "app")
	mustMkdir(t, root, ".git")
	mustWrite(t, filepath.Join(root, ".git", "HEAD"))
	real, err := filepath.EvalSymlinks(root)
	raw := []byte(`{"kind":"mcp","name":"other","about":"x","project":"` + mustMkdir(t, root, "docs") + `","mcp":{"program":"true"}}`)
	var a Answer
	if err = errors.Join(err, b.do(Request{Do: "save", Draft: raw}, &a)); err != nil || a.Item.Draft.Project != real {
		t.Errorf("the project became %+v (%v)", a.Item, err)
	}
}

// The end of a look counts for each page of a list, not only for the first.
func TestEndOfALookCountsForLaterPages(t *testing.T) {
	usual := remoteTransport
	defer func() { remoteTransport = usual }()
	var r *remote
	pages := 0
	r = newRemote("https://example.com/mcp", standIn(func(q *http.Request) (*http.Response, error) {
		if err := q.Context().Err(); err != nil {
			return nil, err
		}
		var m message
		if err := json.NewDecoder(q.Body).Decode(&m); err != nil {
			return nil, err
		}
		result := `{}`
		if m.Method == "tools/list" {
			pages++
			result = `{"tools":[{"name":"t"}],"nextCursor":"more"}`
			r.until = time.Now().Add(-time.Second) // It is over after the first page.
		}
		return answerWith(200, strings.NewReader(`{"jsonrpc":"2.0","id":`+string(m.ID)+`,"result":`+result+`}`), "Content-Type", "application/json")(q)
	}))
	r.until = time.Now().Add(time.Hour)
	c, err := greet(r, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Tools(); err == nil || pages != 1 {
		t.Errorf("it read %d pages: %v", pages, err)
	}
}
