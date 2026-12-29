package maker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"
)

// Case is one thing that was tried, with what should happen and what did.
type Case struct {
	Name string `json:"name"`
	Want string `json:"want"`
	Got  string `json:"got"`
	Pass bool   `json:"pass"`
}

func check(name, want, got string) Case {
	return Case{Name: name, Want: want, Got: got, Pass: want == got}
}

// Grant is what a yes covered. A tool in use may do this and no more.
type Grant struct {
	Pins    []Pin        `json:"pins,omitempty"`    // What may be started, as it was.
	Tools   []PinnedTool `json:"tools,omitempty"`   // What may be called, as it was.
	Address string       `json:"address,omitempty"` // Where data may go.
	Argv    []string     `json:"argv,omitempty"`    // What a profile runs.
}

// Version is one published state of a tool.
type Version struct {
	N        int       `json:"n"`
	Draft    Draft     `json:"draft"`
	Grant    Grant     `json:"grant"`
	Approved time.Time `json:"approved"`
	Digest   string    `json:"digest"` // Of the proposal that got the yes.
}

// Entry is a published tool with its older versions. Now is the one in use, or
// 0 while the tool is taken back.
type Entry struct {
	Now      int       `json:"now"`
	Versions []Version `json:"versions"`
}

// SavedDraft counts how often a draft was saved, so that two panels notice when
// they change the same one.
type SavedDraft struct {
	Draft Draft     `json:"draft"`
	Rev   int       `json:"rev"`
	Saved time.Time `json:"saved"`
}

// Catalogue is the one document that holds everything Make knows.
type Catalogue struct {
	Format    int                   `json:"format"`
	Drafts    map[string]SavedDraft `json:"drafts"`
	Published map[string]*Entry     `json:"published"`
}

const (
	format      = 1
	maxDrafts   = 200
	maxVersions = 20 // Of one tool. The oldest go first.
)

// Store keeps the catalogue in a folder of its own.
type Store struct {
	dir string
	now func() time.Time
}

// DefaultDir is $XDG_DATA_HOME/borderline-make. It is not in the folders of the
// agent app or of Omarchy's theme app, which both belong to other programs.
func DefaultDir() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("there is no home folder")
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "borderline-make"), nil
}

// Open makes the folder and lets nobody else use it.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir, now: time.Now}, nil
}

func (s *Store) path() string { return filepath.Join(s.dir, "make.json") }

// Load reads the catalogue. One that can't be read is an error and is never
// replaced by an empty one.
func (s *Store) Load() (*Catalogue, error) {
	c := &Catalogue{}
	b, err := os.ReadFile(s.path())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.Format = format
	case err != nil:
		return nil, err
	default:
		if err := strict(b, c); err != nil {
			return nil, fmt.Errorf("%s can't be read: %w. The state before it is beside it, in make.before.json", s.path(), err)
		}
		if c.Format != format {
			return nil, fmt.Errorf("%s comes from another version of this program", s.path())
		}
	}
	if c.Drafts == nil {
		c.Drafts = map[string]SavedDraft{}
	}
	if c.Published == nil {
		c.Published = map[string]*Entry{}
	}
	return c, nil
}

// Change makes one change to the catalogue as it is now, and keeps the state
// before it.
func (s *Store) Change(change func(*Catalogue) error) error {
	return locked(s.dir, func() error {
		c, err := s.Load()
		if err != nil {
			return err
		}
		if err := change(c); err != nil {
			return err
		}
		b, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			return err
		}
		if old, err := os.ReadFile(s.path()); err == nil {
			if err := writeFile(filepath.Join(s.dir, "make.before.json"), old, 0o600); err != nil {
				return err
			}
		}
		return writeFile(s.path(), append(b, '\n'), 0o600)
	})
}

// locked holds a lock on a folder while change runs.
func locked(dir string, change func() error) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return change()
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return err
		}
		if time.Now().After(end) {
			return fmt.Errorf("another program is writing in %s and doesn't get done with that", dir)
		}
	}
}

// writeFile replaces a file in one step, so nobody reads half of it.
func writeFile(path string, b []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".borderline-make-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	err = errors.Join(err, f.Chmod(perm), f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Conflict says that somebody else saved the draft meanwhile. It holds theirs.
type Conflict struct{ Theirs SavedDraft }

func (*Conflict) Error() string {
	return "this draft was changed elsewhere while you had it open"
}

// Save keeps a draft. rev is the one that was read before, or 0 for a new one.
func (s *Store) Save(d Draft, rev int) (saved SavedDraft, err error) {
	if err := d.shape(); err != nil {
		return saved, err
	}
	// Not even in a draft: the file with the state before it would keep it.
	if at := d.keyIn(); at != "" {
		return saved, fmt.Errorf("this looks like a password or key (under %q), so nothing was saved. Take it out and give only the name of the variable that holds it", at)
	}
	err = s.Change(func(c *Catalogue) error {
		old, there := c.Drafts[d.Key()]
		if there && old.Rev != rev {
			return &Conflict{Theirs: old}
		}
		if !there && len(c.Drafts) >= maxDrafts {
			return fmt.Errorf("there are %d drafts already. Delete one first", maxDrafts)
		}
		saved = SavedDraft{Draft: d, Rev: old.Rev + 1, Saved: s.now().UTC()}
		c.Drafts[d.Key()] = saved
		return nil
	})
	return saved, err
}

// Drop deletes a draft. What is published stays.
func (s *Store) Drop(key string) error {
	return s.Change(func(c *Catalogue) error {
		if _, ok := c.Drafts[key]; !ok {
			return errors.New("there is no such draft")
		}
		delete(c.Drafts, key)
		return nil
	})
}

// version returns one version of an entry.
func (e *Entry) version(n int) (Version, bool) {
	if e == nil {
		return Version{}, false
	}
	for _, v := range e.Versions {
		if v.N == n {
			return v, true
		}
	}
	return Version{}, false
}

// before is the number of the version that "go back" leads to: the newest one
// older than the one in use, or the last one if the tool is taken back.
func (e *Entry) before() int {
	best := 0
	if e == nil {
		return 0
	}
	for _, v := range e.Versions {
		if (e.Now == 0 || v.N < e.Now) && v.N > best {
			best = v.N
		}
	}
	return best
}

// current is the version of a tool that is in use.
func (s *Store) current(kind Kind, name string) (Version, error) {
	c, err := s.Load()
	if err != nil {
		return Version{}, err
	}
	v, ok := c.Published[string(kind)+"/"+name].version(c.now(kind, name))
	if !ok {
		return Version{}, fmt.Errorf("nothing called %s is published here", oneLine(name, 60))
	}
	return v, nil
}

func (c *Catalogue) now(kind Kind, name string) int {
	if e := c.Published[string(kind)+"/"+name]; e != nil {
		return e.Now
	}
	return 0
}

// skills are the published skills in use.
func (c *Catalogue) skills() []Draft {
	var out []Draft
	for _, e := range c.Published {
		if v, ok := e.version(e.Now); ok && v.Draft.Kind == KindSkill {
			out = append(out, v.Draft)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
