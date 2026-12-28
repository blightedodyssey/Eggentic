package maker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
)

func command(name string, args ...string) *exec.Cmd { return exec.Command(name, args...) }

func weather() Draft {
	return Draft{Kind: KindAPI, Name: "weather", About: "Tells the weather of a town.", API: &API{
		Method: "GET", Origin: "https://api.example.com", Path: "/v1/{town}/now",
		Inputs: []Input{
			{Name: "town", In: "path", Type: "string", Required: true, Sample: "St. Paul"},
			{Name: "days", In: "query", Type: "integer", Sample: "2"},
		},
		Key: "WEATHER_KEY", Header: "X-Key",
		Keep: []string{"now.degrees", "days[].sky"}, Example: `{"now":{"degrees":-12,"secret":"hidden"},"days":[{"sky":"clear","id":1},{"sky":"snow"}]}`,
	}}
}

func TestAPIFromDraftToTheAgent(t *testing.T) {
	b := newBench(t).withApp()
	d := weather()
	b.save(d)
	r := b.ready(ActionPublish, d.Key(), 0)
	if !strings.Contains(r.Preview, "GET https://api.example.com/v1/St.%20Paul/now?days=2") || !strings.Contains(r.Preview, "the value of WEATHER_KEY") {
		t.Fatalf("the sample request is wrong:\n%s", r.Preview)
	}
	if err := b.Approve(r.Digest); err != nil {
		t.Fatal(err)
	}
	usual := remoteTransport
	defer func() { remoteTransport = usual }()
	t.Setenv("WEATHER_KEY", "the-real-value")
	var asked []string
	remoteTransport = standIn(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.String()+" "+r.Header.Get("X-Key"))
		return answerWith(200, strings.NewReader(d.API.Example))(r)
	})
	out, err := b.talk(d.Key(), listTools,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"weather","arguments":{"town":"St. Paul?x=#y","days":3}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "https://api.example.com/v1/St.%20Paul%3Fx=%23y/now?days=3 the-real-value" {
		t.Errorf("the request is wrong: %q", asked)
	}
	if !strings.Contains(out, "degrees") || strings.Contains(out, "hidden") || strings.Contains(out, "the-real-value") {
		t.Errorf("the answer is wrong: %s", out)
	}
	for _, town := range []string{"../../admin", `..\\..\\admin`, "%2e%2e%2fadmin", "a/b"} {
		out, _ = b.talk(d.Key(), `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"weather","arguments":{"town":"`+town+`"}}}`)
		if len(asked) != 1 || !strings.Contains(out, "one part of the path") {
			t.Errorf("%s went out: %q %s", town, asked, out)
		}
	}
	t.Setenv("WEATHER_KEY", "")
	out, _ = b.talk(d.Key(), `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"weather","arguments":{"town":"x"}}}`)
	if len(asked) != 1 || !strings.Contains(out, "WEATHER_KEY is not set") {
		t.Errorf("without its key it asked anyway: %s", out)
	}
}

func TestAPIChecks(t *testing.T) {
	for name, c := range map[string]struct {
		field  string
		change func(*API)
	}{
		"no https":            {"origin", func(a *API) { a.Origin = "http://api.example.com" }},
		"a path in the host":  {"origin", func(a *API) { a.Origin = "https://api.example.com/v1" }},
		"up in the path":      {"path", func(a *API) { a.Path = "/v1/{town}/../x" }},
		"a query in the path": {"path", func(a *API) { a.Path = "/v1/{town}?a=b" }},
		"a blank without one": {"path", func(a *API) { a.Path = "/v1/{town}/{other}" }},
		"a method":            {"method", func(a *API) { a.Method = "CONNECT" }},
		"a header":            {"header", func(a *API) { a.Header = "Host" }},
		"a key as its name":   {"key", func(a *API) { a.Key = "sk-" + strings.Repeat("a1", 12) }},
		"nothing kept":        {"keep", func(a *API) { a.Keep = nil }},
		"the example":         {"example", func(a *API) { a.Example = "{" }},
		"the limit":           {"max_bytes", func(a *API) { a.MaxBytes = maxBytes + 1 }},
		"a wrong sample":      {"inputs", func(a *API) { a.Inputs[1].Sample = "two" }},
	} {
		d := weather()
		c.change(d.API)
		if list := d.check(); !stops(list, c.field) {
			t.Errorf("%s: nothing stops it: %+v", name, list)
		}
	}
	d := weather()
	d.API.Keep = []string{"nothing.there"}
	if cases := d.testAPI(); cases[0].Pass {
		t.Error("a part that the example doesn't have passes")
	}
}

func TestAPIFollowsOnlyItsOwnHost(t *testing.T) {
	a := weather().API
	for to, want := range map[string]bool{
		"https://api.example.com/v2": true, "https://API.example.com:443/v2": true,
		"http://api.example.com/v2": false, "https://api.example.com:8443/v2": false, "https://api.example.com.evil.invalid/": false,
	} {
		var keys []string
		_, err := a.do(context.Background(), a.samples(), standIn(func(r *http.Request) (*http.Response, error) {
			if strings.HasPrefix(r.URL.Path, "/v1") {
				return answerWith(302, strings.NewReader(""), "Location", to)(r)
			}
			keys = append(keys, r.Header.Get("X-Key"))
			return answerWith(200, strings.NewReader(a.Example))(r)
		}), func(string) string { return "k" })
		if (err == nil) != want || !want && len(keys) > 0 {
			t.Errorf("%s: followed %v, want %v", to, err == nil, want)
		}
	}
}

func TestOpenAPI(t *testing.T) {
	file := filepath.Join(t.TempDir(), "api.json")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const good = `{"openapi":"3.1.0","servers":[{"url":"https://api.example.com/v1"}],
	"paths":{"/towns/{town}":{"parameters":[{"name":"town","in":"path","required":true,"schema":{"type":"string"}}],
	"get":{"summary":"One town","parameters":[{"$ref":"#/components/parameters/Days"},{"name":"X-Trace","in":"header","schema":{"type":"string"}}]},
	"post":{"summary":"New","requestBody":{"content":{"application/json":{"schema":{"type":"object","required":["name"],"properties":{"name":{"type":"string"},"tags":{"type":"array"}}}}}}}}},
	"components":{"parameters":{"Days":{"name":"days","in":"query","schema":{"$ref":"#/components/schemas/Count"}}},"schemas":{"Count":{"type":"integer"}}}}`
	write(good)
	ops, err := Operations(file)
	if err != nil || len(ops) != 2 || ops[0].ID != "GET /towns/{town}" {
		t.Fatalf("%+v %v", ops, err)
	}
	d, err := FromOpenAPI(file, "GET /towns/{town}")
	if err != nil {
		t.Fatal(err)
	}
	want := []Input{{Name: "town", In: "path", Type: "string", Required: true}, {Name: "days", In: "query", Type: "integer"}}
	if d.API.Origin != "https://api.example.com" || d.API.Path != "/v1/towns/{town}" || !slices.Equal(d.API.Inputs, want) {
		t.Fatalf("%+v", d.API)
	}
	if d, err = FromOpenAPI(file, "POST /towns/{town}"); err != nil || !slices.Contains(d.API.Inputs, Input{Name: "name", In: "body", Type: "string", Required: true}) {
		t.Fatalf("%+v %v", d.API, err)
	}
	for name, s := range map[string]string{
		"elsewhere": strings.Replace(good, "#/components/schemas/Count", "https://somewhere-else.invalid/x.json", 1),
		"file":      strings.Replace(good, "#/components/parameters/Days", "other.json#/Days", 1),
		"itself":    strings.Replace(good, `"Count":{"type":"integer"}`, `"Count":{"$ref":"#/components/schemas/Count"}`, 1),
	} {
		write(s)
		if _, err := FromOpenAPI(file, "GET /towns/{town}"); err == nil {
			t.Errorf("%s: the reference was taken", name)
		}
	}
}

func reviewsIOwe() Draft {
	return Draft{Kind: KindView, Name: "reviews", About: "The reviews I owe.", View: &View{
		Title: "Reviews I owe", Layout: "table", Source: "queue", Fields: []string{"project", "summary"},
		Rows: []map[string]string{{"project": "forge", "summary": "Which branch?", "agent": "codex"}, {"project": "tide", "summary": "Merge?"}},
	}}
}

func TestViewShowsOnlyChosenFieldsAsText(t *testing.T) {
	d := reviewsIOwe()
	for _, layout := range layouts {
		d.View.Layout = layout
		cases, err := d.testView()
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if !c.Pass {
				t.Errorf("%s: %+v", layout, c)
			}
		}
	}
	d.View.Fields = append(d.View.Fields, "prompt")
	if !stops(d.check(), "fields") {
		t.Error("a field that the service doesn't tell can be chosen")
	}
	rows, stale := queueRows(ipc.QueueSnapshotFrame{}, errors.New("gone"))
	if page, _ := d.View.render(rows, stale); !strings.Contains(string(page), "answer") {
		t.Error("the page doesn't say that the service is gone")
	}
	// The test for active parts has to find some.
	if active.FindString(hostileText) == "" || active.FindString(`<p onclick="x()">`) == "" {
		t.Error("the search for active parts finds nothing")
	}
}

func TestProfile(t *testing.T) {
	b := newBench(t)
	d := Draft{Kind: KindCLI, Name: "lister", Project: b.home, CLI: &CLI{Program: "ls", Args: []string{"-l", "a b;$(c)"}}}
	b.save(d)
	r := b.ready(ActionPublish, d.Key(), 0)
	if !strings.HasSuffix(r.Preview, "ls -l 'a b;$(c)'") {
		t.Fatalf("the command is wrong: %s", r.Preview)
	}
	if err := b.store.RunProfile("lister"); err == nil {
		t.Fatal("it runs before it was published")
	}
	if err := b.Approve(r.Digest); err != nil {
		t.Fatal(err)
	}
	usual := execProgram
	here, _ := os.Getwd()
	defer func() { execProgram = usual; _ = os.Chdir(here) }()
	var argv []string
	var where string
	execProgram = func(_ string, a, _ []string) error {
		argv = a
		where, _ = os.Getwd()
		return nil
	}
	if err := b.store.RunProfile("lister"); err != nil {
		t.Fatal(err)
	}
	home, _ := filepath.EvalSymlinks(b.home)
	if len(argv) != 3 || argv[2] != "a b;$(c)" || where != home {
		t.Errorf("it ran %q in %s", argv, where)
	}
}

// An agent that updates itself points its link at another file. Its profile
// still starts it.
func TestProfileAfterAnUpdate(t *testing.T) {
	b := newBench(t)
	dir := t.TempDir()
	usual, run := approvedDirs, execProgram
	here, _ := os.Getwd()
	defer func() { approvedDirs, execProgram = usual, run; _ = os.Chdir(here) }()
	approvedDirs = func() []string { return []string{dir} }
	link := filepath.Join(dir, "pi")
	point := func(version string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, version), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(link)
		if err := os.Symlink(version, link); err != nil {
			t.Fatal(err)
		}
	}
	point("1.0")
	d := Draft{Kind: KindCLI, Name: "pi", Project: b.home, CLI: &CLI{Program: link}}
	b.save(d)
	if err := b.Approve(b.ready(ActionPublish, d.Key(), 0).Digest); err != nil {
		t.Fatal(err)
	}
	point("2.0")
	var ran string
	execProgram = func(path string, _, _ []string) error {
		ran = filepath.Base(path)
		return nil
	}
	if err := b.store.RunProfile("pi"); err != nil || ran != "2.0" {
		t.Errorf("it ran %q: %v", ran, err)
	}
}

func TestProfilesOfAgents(t *testing.T) {
	dir := t.TempDir()
	usual := approvedDirs
	defer func() { approvedDirs = usual }()
	approvedDirs = func() []string { return append(usual(), dir) }
	want := map[string]string{
		"claude": "--continue --model m", "codex": "resume --last --model m", "agy": "--continue --model m",
		"pi": "--continue --model m", "hermes": "--continue --model m", "opencode": "--continue",
	}
	if len(agentCLIs) != len(want) {
		t.Fatalf("there are %d agents", len(agentCLIs))
	}
	for name, args := range want {
		at := filepath.Join(dir, name)
		if err := os.WriteFile(at, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		d := Draft{Kind: KindCLI, Name: "x", Project: dir, CLI: &CLI{Program: at, Resume: true, Model: "m"}}
		if agentCLIs[name].noModel {
			if !stops(d.check(), "model") {
				t.Errorf("%s takes a model that it doesn't know", name)
			}
			d.CLI.Model = ""
		}
		if argv, err := d.CLI.argv(); err != nil || strings.Join(argv, " ") != at+" "+args {
			t.Errorf("%s: %q %v", name, argv, err)
		}
		if list := d.check(); stopped(list) {
			t.Errorf("%s: %+v", name, list)
		}
		d.CLI.Args = []string{"--dangerously-skip-permissions"}
		if !stops(d.check(), "args") {
			t.Errorf("%s takes an option that lets it act without a question", name)
		}
		d.CLI.Args, d.CLI.Model = nil, "m --yolo"
		if !stops(d.check(), "model") {
			t.Errorf("%s takes an option as its model", name)
		}
	}
}

// Whoever talks to the maker gets one answer to each request, and nothing that
// it didn't ask for.
func TestPipe(t *testing.T) {
	b := newBench(t)
	d, _ := json.Marshal(wrapUp())
	ask := func(line string) Answer {
		t.Helper()
		var out strings.Builder
		if err := b.Run(strings.NewReader(line+"\n"), &out); err != nil {
			t.Fatal(err)
		}
		var a Answer
		if err := strict([]byte(out.String()), &a); err != nil {
			t.Fatalf("%v: %s", err, out.String())
		}
		return a
	}
	pre := `{"protocol":"borderline.make.v1","id":7,"do":`
	for _, bad := range []string{`nonsense`, pre + `"run"}`, pre + `"list","yes":true}`, `{"protocol":"borderline.ipc.v1","id":1,"do":"list"}`,
		pre + `"approve"}`, pre + `"save","draft":{"kind":"skill","name":"../x","about":"","skill":{}}}`, pre + `"save","draft":{"kind":"skill","name":"x","about":""}}`} {
		if a := ask(bad); a.OK || a.Error == "" {
			t.Errorf("%s was taken: %+v", bad, a)
		}
	}
	a := ask(pre + `"save","draft":` + string(d) + `}`)
	if !a.OK || a.ID != 7 || a.Item == nil || a.Item.Rev != 1 || a.Item.Brief == "" {
		t.Fatalf("%+v", a)
	}
	a = ask(pre + `"review","action":"publish","key":"skill/wrap-up"}`)
	if !a.OK || !a.Review.Ready {
		t.Fatalf("%+v", a)
	}
	digest := a.Review.Digest
	if a = ask(pre + `"list"}`); len(a.List) != 1 || a.List[0].Now != 0 {
		t.Fatalf("%+v", a)
	}
	if a = ask(pre + `"approve","digest":"` + digest + `"}`); a.OK {
		t.Error("a preview that was left can still be approved")
	}
	a = ask(pre + `"review","action":"publish","key":"skill/wrap-up"}`)
	if a = ask(pre + `"approve","digest":"` + a.Review.Digest + `"}`); !a.OK || a.List[0].Now != 1 {
		t.Fatalf("%+v", a)
	}
}

func TestWhoIsAtTheOtherEnd(t *testing.T) {
	if got := surface(os.Getpid()); got == "trusted_review_surface" {
		t.Error("any program counts as the panel")
	}
	if got := surface(-1); got == "trusted_review_surface" {
		t.Error("nobody counts as the panel")
	}
}

func TestIsolationMatrixAllPass(t *testing.T) {
	rep, err := RunIsolationMatrix()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rep.Cases {
		if !c.Pass {
			t.Errorf("%s (%s): want %s, got %s", c.ID, c.Name, c.Want, c.Got)
		}
	}
	if rep.Total != 18 || !rep.MakeSafe {
		t.Errorf("%d of %d cases passed", rep.Passed, rep.Total)
	}
}
