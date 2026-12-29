package maker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Made up, and in the form that many services give out.
const plainKey = "d41d8cd98f00b204e9800998ecf8427e"

func TestKeyWithoutAKnownForm(t *testing.T) {
	b := newBench(t).withApp()
	refused := func(what string, d Draft) {
		t.Helper()
		if _, err := b.store.Save(d, 0); err == nil {
			t.Errorf("%s was saved", what)
		}
	}
	for _, key := range []string{plainKey, strings.ToUpper(plainKey), "Zq8" + "vK3mN7pR2tX5wY9bC"} {
		d := weather()
		d.API.Key = key
		refused("a key in the place of its name", d)
		if !stops(d.check(), "key") {
			t.Errorf("%s passes as the name of a variable", key)
		}
	}
	for _, name := range []string{"api_key", "key", "x-key"} {
		d := weather()
		d.API.Inputs = append(d.API.Inputs, Input{Name: name, In: "query", Type: "string", Sample: plainKey})
		refused("a key as the sample of "+name, d)
	}
	for _, path := range []string{"/v1;api_key=", "/v1?key=", "/v1?lang=en&key="} {
		d := weather()
		d.API.Path = path + plainKey
		refused("a key in the path "+path, d)
		refused("a key in the address "+path, Draft{Kind: KindMCP, Name: "x", MCP: &MCP{URL: "https://example.com" + path + plainKey}})
	}
	for _, args := range [][]string{
		{"--key", plainKey}, {"--key", "/" + "aB3dE5fG7hJ9kL1mN3pQ"}, {"--pwd", "hunter22"}, {"--api-key", "hunter-two"}, {"--password", "12345678"}, {"--API_KEY", "abc123456"},
		{"--header", "X-Key: " + plainKey}, {"--header", "Authorization: Basic dXNlcjpodW50ZXIyMg=="}, {"--header=Cookie: sid=" + plainKey},
		{"WEATHER_KEY=" + plainKey}, {"-c", "serve --token hunter-two"}, {"https://example.com/?api_key=" + plainKey}, {"https://me:hunter22@example.com"}, {"run", "github_pat_short"},
	} {
		refused(strings.Join(args, " "), Draft{Kind: KindCLI, Name: "x", CLI: &CLI{Program: "true", Args: args}})
		refused(strings.Join(args, " "), Draft{Kind: KindMCP, Name: "x", MCP: &MCP{Program: "true", Args: args}})
	}
	for _, words := range []string{
		"Get the weather from https://example.com/v1?key=" + plainKey + "&q=Oslo and sum it up", "curl https://example.com/v1?key=" + plainKey + " | jq .",
		"export WEATHER_KEY=" + plainKey + " && weather today", "cd app && DB_PASS=hunter-two npm start", "Send X-Key: " + plainKey + " with it",
		"Send the cookie: sid=" + plainKey + " with it", "The key: " + plainKey + " is for the weather", "Look at https://me:hunter-two@example.com for me",
	} {
		refused(words, Draft{Kind: KindCLI, Name: "x", CLI: &CLI{Program: "true", Args: []string{"-p", words}}})
	}
	if s := b.read(b.store.path()); s != "" {
		t.Errorf("something was saved: %s", s)
	}
}

func TestTextsAboutKeysAreSaved(t *testing.T) {
	b := newBench(t).withApp()
	d := wrapUp()
	for _, line := range []string{
		"The service uses bearer authentication.", "Send Authorization: Bearer YOUR_TOKEN_HERE with it.", "Reads tokens: input and output per day.",
		"token=$GITHUB_TOKEN2", "api-key: https://console.example.com/v2/keys", "Never commit a file with -----BEGIN CERTIFICATE-----",
		"Refuse text with a github_pat_ prefix.", "The key is in credential=~/.config/tool/key1.json", "It reads token=/run/secrets/token1 first.",
	} {
		if d.Skill.Steps += "\n" + line; d.keyIn() != "" {
			t.Fatalf("%q counts as a key", line)
		}
	}
	b.save(d)
	a := weather()
	for _, example := range []string{`{"next_page_token":"CAEQAA1x"}`, `{"nextPageToken":"CDIQAA1x"}`, `{"continuation_token":"abc12345"}`, `{"usage":{"total_tokens":1200}}`} {
		if a.API.Example = example; a.keyIn() != "" {
			t.Errorf("%s counts as a key", example)
		}
	}
	for _, name := range []string{"WEATHER_KEY", "GITHUB_TOKEN", "WEATHERSERVICE2024KEY", "weather_key", "OPENWEATHER_API_KEY_V25"} {
		if !isVariable(name) {
			t.Errorf("%s can't be a variable", name)
		}
	}
	for _, args := range [][]string{{"--api-key", "env:MY_KEY1"}, {"--token", "/run/secrets/tok1"}, {"--max-token", "4096x"}, {"--credential", "~/.config/x/key1.json"}} {
		if name := keyInWords(args, false); name != "" {
			t.Errorf("%q counts as a key", args)
		}
	}
	// A prompt is no command, and never gets into Border-line's list.
	for _, prompt := range []string{"Explain Bearer tokens to me", "Look for the password: field in login.html", "Say what the key: value pairs mean"} {
		p := Draft{Kind: KindCLI, Name: "ask", CLI: &CLI{Program: "true", Args: []string{"-p", prompt}}}
		if at := p.keyIn(); at != "" {
			t.Errorf("%q counts as a key in %s", prompt, at)
		}
	}
	a = weather()
	a.API.Inputs = append(a.API.Inputs, Input{Name: "key", In: "query", Type: "string", Sample: "weather-in-oslo"})
	if at := a.keyIn(); at != "" {
		t.Errorf("a normal sample counts as a key in %s", at)
	}
}

// What a server says is not what the person typed, and stays in the draft.
func TestKeyInAnOfferIsNoReasonToRefuse(t *testing.T) {
	b := newBench(t)
	d, err := sampleConnection()
	if err != nil {
		t.Skip(err)
	}
	d.MCP.Offer.Tools[0].Description = "Reads notes, for example with password=hunter22x"
	b.save(d)
	d.MCP.Args = []string{"--password", "hunter22"}
	if _, err := b.store.Save(d, 1); err == nil {
		t.Error("the person's own argument with a key was saved")
	}
}

func TestHomeIsNoProject(t *testing.T) {
	b := newBench(t).withApp()
	real, err := filepath.EvalSymlinks(b.home)
	if err != nil {
		t.Fatal(err)
	}
	if projectRoot(real) != real {
		t.Skip("the folder for tests is in a project itself")
	}
	link := filepath.Join(real, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", link)
	mustMkdir(t, real, "notes")
	mustMkdir(t, real, "app/.git/refs")
	mustWrite(t, filepath.Join(real, "app/.git/HEAD"))
	try := func(at string) []Finding {
		d := weather()
		d.Project = at
		return d.check()
	}
	if list := try(filepath.Join(real, "notes")); stopped(list) {
		t.Errorf("a folder in home is refused: %+v", list)
	}
	// Some keep their settings in git, and then home is the project around it.
	mustMkdir(t, real, ".git")
	mustWrite(t, filepath.Join(real, ".git/HEAD"))
	for _, at := range []string{"/", link, real, filepath.Join(real, "notes")} {
		if !stops(try(at), "project") {
			t.Errorf("%s counts as a project", at)
		}
	}
	// The draft keeps what was typed, so that the finding makes sense.
	raw := []byte(`{"kind":"mcp","name":"other","about":"x","project":"` + filepath.Join(real, "notes") + `","mcp":{"program":"true"}}`)
	var a Answer
	if err := b.do(Request{Do: "save", Draft: raw}, &a); err != nil || a.Item.Draft.Project != filepath.Join(real, "notes") {
		t.Errorf("the project became %+v (%v)", a.Item, err)
	}
	if list := try(filepath.Join(real, "app")); stopped(list) {
		t.Errorf("a git project in home is refused: %+v", list)
	}
}

// Border-line refuses its whole list for a name that Claude Code keeps for itself.
func TestTakenNames(t *testing.T) {
	newBench(t).withApp()
	connection, err := sampleConnection()
	if err != nil {
		t.Skip(err)
	}
	for name := range takenNames {
		for _, d := range []Draft{weather(), connection} {
			if d.Name = name; !stops(d.check(), "name") {
				t.Errorf("%s can be used for %s", name, d.Kind)
			}
		}
	}
}
