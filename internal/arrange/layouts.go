package arrange

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/blightedodyssey/Eggentic/internal/preview"
	"github.com/blightedodyssey/Eggentic/internal/workspace"
)

const (
	maxLayouts = 24
	beforeTail = "-before"
)

var layoutID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Layouts is the folder with the saved spaces, one workspace.LayoutSnapshot in
// each file. Files that were written by hand count too.
type Layouts struct{ Dir string }

// DefaultLayoutsDir returns $XDG_STATE_HOME/borderline-panel/layouts.
func DefaultLayoutsDir() (string, error) {
	undo, err := workspace.DefaultUndoPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(undo), "layouts"), nil
}

// list returns the saved layouts, those of space first, then the newest. Files
// that are not a valid layout are left out.
func (l Layouts) list(space int) []savedLayout {
	files, _ := filepath.Glob(filepath.Join(l.Dir, "*.json"))
	out := []savedLayout{}
	for _, f := range files {
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		fi, err := os.Stat(f)
		if err != nil || !layoutID.MatchString(id) {
			continue
		}
		snap, _, err := l.load(id)
		if err != nil {
			continue
		}
		out = append(out, savedLayout{
			ID: id, Name: preview.SanitizePlainText(snap.Name, 60), Space: snap.WorkspaceID,
			Windows: len(snap.Roles), SavedAt: fi.ModTime().Unix(), Before: strings.HasSuffix(id, beforeTail),
		})
	}
	slices.SortFunc(out, func(a, b savedLayout) int {
		if (a.Space == space) != (b.Space == space) {
			if a.Space == space {
				return -1
			}
			return 1
		}
		if a.SavedAt != b.SavedAt {
			return int(b.SavedAt - a.SavedAt)
		}
		return strings.Compare(b.ID, a.ID)
	})
	return out[:min(len(out), maxLayouts)]
}

// load reads one layout. The digest changes with its content.
func (l Layouts) load(id string) (workspace.LayoutSnapshot, string, error) {
	if !layoutID.MatchString(id) {
		return workspace.LayoutSnapshot{}, "", refuse(reasonNoLayout)
	}
	path := filepath.Join(l.Dir, id+".json")
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() || fi.Size() > 256*1024 {
		return workspace.LayoutSnapshot{}, "", refuse(reasonNoLayout)
	}
	snap, err := workspace.LoadSnapshot(path)
	if err != nil {
		return workspace.LayoutSnapshot{}, "", refuse(reasonNoLayout)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return workspace.LayoutSnapshot{}, "", err
	}
	sum := sha256.Sum256(raw)
	return snap, hex.EncodeToString(sum[:]), nil
}

// save keeps the layout of one space. The one it replaces stays as "before",
// so a save that was a mistake loses nothing. Saving the same again leaves the
// one before alone.
func (l Layouts) save(snap workspace.LayoutSnapshot) error {
	if err := os.MkdirAll(l.Dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(l.Dir, fmt.Sprintf("space-%d.json", snap.WorkspaceID))
	fresh := path + ".new"
	if err := workspace.SaveSnapshot(fresh, snap); err != nil {
		return err
	}
	if sameFile(path, fresh) {
		return os.Rename(fresh, path)
	}
	if err := os.Rename(path, strings.TrimSuffix(path, ".json")+beforeTail+".json"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.Join(err, os.Remove(fresh))
	}
	return os.Rename(fresh, path)
}

func sameFile(a, b string) bool {
	old, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	fresh, err := os.ReadFile(b)
	return err == nil && bytes.Equal(old, fresh)
}
