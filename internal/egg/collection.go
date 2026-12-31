package egg

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Kept is one kind in the collection: how often it hatched, first and last.
type Kept struct {
	Name  string    `json:"name"`
	Count int       `json:"count"`
	First time.Time `json:"first"`
	Last  time.Time `json:"last"`
}

// Collection is every kind that has hatched so far. It stays small: one entry
// per kind, however many logins there are.
type Collection struct {
	Version int    `json:"version"`
	Hatches int    `json:"hatches"`
	Kept    []Kept `json:"kept"`
}

// Today is the creature of this login. It lives in the runtime folder, which
// is empty again after the next login, so each login hatches once.
type Today struct {
	Name  string `json:"name"`
	At    int64  `json:"at"` // when it hatched, in Unix milliseconds
	Kinds int    `json:"kinds"`
	Of    int    `json:"of"`
	New   bool   `json:"new"` // the first of its kind
}

// Places are the two files.
type Places struct {
	Collection string // in the state folder, kept across logins
	Today      string // in the runtime folder, gone at logout
}

// DefaultPlaces follows XDG: $XDG_STATE_HOME/eggentic/collection.json and
// $XDG_RUNTIME_DIR/eggentic/today.json.
func DefaultPlaces() (Places, error) {
	home, _ := os.UserHomeDir()
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		if home == "" {
			return Places{}, errors.New("no state folder: neither XDG_STATE_HOME nor HOME is set")
		}
		state = filepath.Join(home, ".local", "state")
	}
	run := os.Getenv("XDG_RUNTIME_DIR")
	if run == "" {
		return Places{}, errors.New("no runtime folder: XDG_RUNTIME_DIR is not set")
	}
	return Places{
		Collection: filepath.Join(state, "eggentic", "collection.json"),
		Today:      filepath.Join(run, "eggentic", "today.json"),
	}, nil
}

// LoadCollection reads the collection. A missing file is an empty collection.
// A file it can't read is an error and is never written over.
func LoadCollection(path string) (Collection, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Collection{Version: 1}, nil
	}
	if err != nil {
		return Collection{}, err
	}
	var c Collection
	if err := json.Unmarshal(b, &c); err != nil {
		return Collection{}, fmt.Errorf("%s can't be read (%v); it was left as it is", path, err)
	}
	if c.Version != 1 {
		return Collection{}, fmt.Errorf("%s is version %d, which this egg doesn't know; it was left as it is", path, c.Version)
	}
	return c, nil
}

// Add counts one hatch of that kind and says whether it was the first.
func (c *Collection) Add(name string, at time.Time) bool {
	c.Hatches++
	for i := range c.Kept {
		if c.Kept[i].Name == name {
			c.Kept[i].Count++
			c.Kept[i].Last = at
			return false
		}
	}
	c.Kept = append(c.Kept, Kept{Name: name, Count: 1, First: at, Last: at})
	sort.SliceStable(c.Kept, func(i, j int) bool { return order(c.Kept[i].Name) < order(c.Kept[j].Name) })
	return true
}

// Has says whether that kind has hatched at least once.
func (c Collection) Has(name string) (Kept, bool) {
	for _, k := range c.Kept {
		if k.Name == name {
			return k, true
		}
	}
	return Kept{}, false
}

// Kinds counts the known kinds in the collection.
func (c Collection) Kinds() int {
	n := 0
	for _, k := range c.Kept {
		if _, ok := Find(k.Name); ok {
			n++
		}
	}
	return n
}

func order(name string) int {
	for i, c := range Creatures {
		if c.Name == name {
			return i
		}
	}
	return len(Creatures)
}

// writeFile replaces path in one step, so that no reader ever sees half a file.
func writeFile(path string, v any, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".egg-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
