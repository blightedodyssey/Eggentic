package maker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// places are where published tools go. Tests put others in their stead.
type places struct {
	skills  string // The set of skills that Codex, Antigravity and others read.
	claude  string // Claude Code only looks here, so it gets a link.
	hermes  string // So does Hermes. It gets one where it is set up.
	config  string // Border-line's settings, with its list of MCP servers.
	data    string // Its data, with the list of the skills it added.
	program string // This program, as agents start it.
	askers  []asker
}

func defaultPlaces() (places, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return places{}, errors.New("there is no home folder")
	}
	dir := func(name, other string) string {
		if d := os.Getenv(name); filepath.IsAbs(d) {
			return d
		}
		return filepath.Join(home, other)
	}
	self, err := os.Executable()
	if err != nil {
		return places{}, err
	}
	return places{
		skills:  filepath.Join(home, ".agents", "skills"),
		claude:  filepath.Join(dir("CLAUDE_CONFIG_DIR", ".claude"), "skills"),
		hermes:  filepath.Join(dir("HERMES_HOME", ".hermes"), "skills"),
		config:  filepath.Join(dir("XDG_CONFIG_HOME", ".config"), "borderline"),
		data:    filepath.Join(dir("XDG_DATA_HOME", ".local/share"), "borderline"),
		program: self,
		askers:  askers,
	}, nil
}

// target is one thing outside of the catalogue that publishing changes. text is
// what is there, "" for nothing.
type target struct {
	path string
	text string
	ours bool // It is what Make put there last.
}

// errTaken marks a name that somebody else uses.
var errTaken = errors.New("choose another name")

// skillFile is what a skill consists of.
const skillFile = "SKILL.md"

// skillAt looks at the place of a skill in the shared set.
func (p places) skillAt(name string, last *Version) (target, error) {
	dir := filepath.Join(p.skills, name)
	t := target{path: filepath.Join(dir, skillFile)}
	if fi, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		t.ours = true
		return t, nil
	} else if err != nil {
		return t, err
	} else if last == nil || !fi.IsDir() {
		return t, fmt.Errorf("there is already a skill %s in %s that Make didn't put there, so %w", name, p.skills, errTaken)
	}
	b, err := readSmall(t.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return t, err
	}
	t.text = string(b)
	files, err := os.ReadDir(dir)
	if err != nil {
		return t, err
	}
	t.ours = t.text == last.Draft.renderSkill() && len(files) == 1
	return t, nil
}

func readSmall(path string) ([]byte, error) {
	if fi, err := os.Lstat(path); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() || fi.Size() > 1<<20 {
		return nil, fmt.Errorf("%s is not a small plain file", path)
	}
	return os.ReadFile(path)
}

// linkDirs are the folders of agents that don't read the shared set.
func (p places) linkDirs() []string {
	dirs := []string{p.claude}
	if fi, err := os.Stat(filepath.Dir(p.hermes)); p.hermes != "" && err == nil && fi.IsDir() {
		dirs = append(dirs, p.hermes)
	}
	return dirs
}

// linkIn says whether a skill still needs a link in one of these folders. It is
// an error if the agent has a skill of its own with this name.
func (p places) linkIn(dir, name string) (needed bool, err error) {
	if a, err := os.Stat(dir); err == nil {
		if b, err := os.Stat(p.skills); err == nil && os.SameFile(a, b) {
			return false, nil
		}
	}
	at := filepath.Join(dir, name)
	if _, err := os.Lstat(at); errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if to, err := os.Readlink(at); err == nil && to == filepath.Join(p.skills, name) {
		return false, nil
	}
	return false, fmt.Errorf("there is already another skill %s in %s, so %w", name, dir, errTaken)
}

// takenByApp reports a skill that Border-line itself added.
func (p places) takenByApp(name string) error {
	b, err := os.ReadFile(filepath.Join(p.data, "skills.json"))
	if err != nil {
		return nil
	}
	var list map[string]json.RawMessage
	if json.Unmarshal(b, &list) == nil && list[name] != nil {
		return fmt.Errorf("Border-line shares a skill %s already, so %w", name, errTaken)
	}
	return nil
}

// putSkill writes a skill as a whole. What was there goes to kept.
func (p places) putSkill(name, text, kept string) error {
	if err := os.MkdirAll(p.skills, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(p.skills, ".borderline-make-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := errors.Join(os.Chmod(tmp, 0o755), os.WriteFile(filepath.Join(tmp, skillFile), []byte(text), 0o644)); err != nil {
		return err
	}
	dir := filepath.Join(p.skills, name)
	old, err := keep(dir, kept)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return errors.Join(err, putBack(old, dir))
	}
	var links []string
	// A skill that only some agents can see is none. Then it is as before.
	undo := func(err error) error {
		for _, l := range links {
			err = errors.Join(err, os.Remove(l))
		}
		return errors.Join(err, os.RemoveAll(dir), putBack(old, dir))
	}
	for _, to := range p.linkDirs() {
		need, err := p.linkIn(to, name)
		if err != nil {
			return undo(err)
		}
		if !need {
			continue
		}
		link := filepath.Join(to, name)
		if err := os.MkdirAll(to, 0o755); err != nil {
			return undo(err)
		}
		if err := os.Symlink(dir, link); err != nil {
			return undo(err)
		}
		links = append(links, link)
	}
	return nil
}

// dropSkill takes a skill away from the agents and keeps it.
func (p places) dropSkill(name, kept string) error {
	dir := filepath.Join(p.skills, name)
	if _, err := keep(dir, kept); err != nil {
		return err
	}
	for _, in := range p.linkDirs() {
		link := filepath.Join(in, name)
		if to, err := os.Readlink(link); err == nil && to == dir {
			if err := os.Remove(link); err != nil {
				return err
			}
		}
	}
	return nil
}

func putBack(old, dir string) error {
	if old == "" {
		return nil
	}
	return move(old, dir)
}

// move also works when the two places are on different disks.
func move(from, to string) error {
	err := rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	if fi, err := os.Lstat(from); err != nil {
		return err
	} else if !fi.IsDir() {
		return fmt.Errorf("%s is not a folder, so it can't be moved to another disk", from)
	}
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		return errors.Join(err, os.RemoveAll(to))
	}
	return os.RemoveAll(from)
}

var rename = os.Rename // A variable for the tests.

// keep moves something aside instead of deleting it.
func keep(path, kept string) (string, error) {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err := os.MkdirAll(kept, 0o700); err != nil {
		return "", err
	}
	base := filepath.Join(kept, filepath.Base(path)+"-"+time.Now().Format("20060102-150405"))
	for n, to := 2, base; ; n++ {
		if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			return to, move(path, to)
		}
		to = fmt.Sprintf("%s-%d", base, n)
	}
}

// hasApp reports whether Border-line is set up here. If it isn't, there is no
// shared list, and a connection only gets a brief to copy.
func (p places) hasApp() bool {
	for _, dir := range []string{p.config, p.data} {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return true
		}
	}
	return false
}

// serverList is Border-line's list of MCP servers. Every other entry is passed
// on as it is.
type serverList struct {
	Servers map[string]json.RawMessage `json:"servers"`
}

func (p places) listPath() string { return filepath.Join(p.config, "mcp.json") }

func (p places) readList() (serverList, error) {
	l := serverList{}
	b, err := readSmall(p.realList())
	if err == nil {
		if err = strict(b, &l); err != nil {
			err = fmt.Errorf("Border-line's list %s has a form that Make doesn't know, so it is left alone: %w", p.listPath(), err)
		}
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if l.Servers == nil {
		l.Servers = map[string]json.RawMessage{}
	}
	return l, err
}

// realList follows a link, for people who keep their settings elsewhere.
func (p places) realList() string {
	if to, err := filepath.EvalSymlinks(p.listPath()); err == nil {
		return to
	}
	return p.listPath()
}

// listEntry is how the agents start a published connection or action. They get
// this program and not the server itself, so that the grant holds in use too.
func (p places) listEntry(d Draft) string {
	e := struct {
		Command    string   `json:"command"`
		Args       []string `json:"args"`
		Pass       []string `json:"pass,omitempty"`
		Everywhere bool     `json:"everywhere,omitempty"`
		Projects   []string `json:"projects,omitempty"`
	}{Command: p.program, Args: []string{"tool", "serve", d.Key()}, Pass: d.passes()}
	if d.Project == "" {
		e.Everywhere = true
	} else {
		e.Projects = []string{d.Project}
	}
	b, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		panic(err) // Only strings.
	}
	return string(b)
}

func (d Draft) passes() []string {
	switch {
	case d.Kind == KindMCP:
		return clean(d.MCP.Pass)
	case d.Kind == KindAPI && d.API.Key != "":
		return []string{d.API.Key}
	}
	return nil
}

// serverAt looks at the entry with this name.
func (p places) serverAt(name string, last *Version) (target, error) {
	t := target{path: p.listPath(), ours: true}
	if !p.hasApp() {
		return t, nil
	}
	l, err := p.readList()
	if err != nil {
		return t, err
	}
	raw, there := l.Servers[name]
	if !there {
		return t, nil
	}
	t.text = indented(raw)
	var e struct {
		Args []string `json:"args"`
	}
	_ = json.Unmarshal(raw, &e)
	if last == nil || strings.Join(e.Args, " ") != "tool serve "+last.Draft.Key() {
		return t, fmt.Errorf("Border-line already shares a server %s that Make didn't add, so %w", name, errTaken)
	}
	t.ours = t.text == p.listEntry(last.Draft)
	return t, nil
}

func indented(raw json.RawMessage) string {
	var v json.RawMessage = raw
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return string(raw)
	}
	return string(b)
}

// setServer puts one entry into the list, or takes it out if text is "". What it
// takes the place of goes to kept, because somebody may have changed it.
func (p places) setServer(name, text, kept string) error {
	if !p.hasApp() {
		return nil
	}
	for _, dir := range []string{p.data, p.config} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	// Border-line holds the same lock while it writes the list.
	return locked(p.data, func() error {
		l, err := p.readList()
		if err != nil {
			return err
		}
		if old := l.Servers[name]; old != nil && indented(old) != text {
			at := filepath.Join(kept, name+"-"+time.Now().Format("20060102-150405.000000")+".json")
			if err := errors.Join(os.MkdirAll(kept, 0o700), writeFile(at, append([]byte(indented(old)), '\n'), 0o600)); err != nil {
				return err
			}
		}
		if text == "" {
			delete(l.Servers, name)
		} else {
			l.Servers[name] = json.RawMessage(text)
		}
		b, err := json.MarshalIndent(l, "", "  ")
		if err != nil {
			return err
		}
		return writeFile(p.realList(), append(b, '\n'), 0o600)
	})
}
