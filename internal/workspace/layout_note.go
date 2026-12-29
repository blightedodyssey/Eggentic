package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// layoutNote is what Omarchy will remember, ready to be put in its place. So a
// folder that can't be written shows before any window moves. Afterwards the
// space would have another layout than the one Omarchy reports, and an Undo
// would find nothing to change back.
type layoutNote struct {
	ready, file, own string
	usual            bool // Back to following the default, so that a later change of it counts.
}

func (l *LiveDesk) prepareNote(workspaceID int, layout string) (layoutNote, error) {
	name := strconv.Itoa(workspaceID) + ".lua"
	n := layoutNote{
		file: filepath.Join(l.omarchyState, "workspace-layouts", name),
		// A theme with a layout of its own gives the person's layouts back from here.
		own: filepath.Join(l.omarchyState, "theme-layout", "own", name),
	}
	usual, err := l.run("omarchy-hyprland-workspace-layout-default")
	n.usual = err == nil && strings.TrimSpace(string(usual)) == layout
	if err := os.MkdirAll(filepath.Dir(n.file), 0o755); err != nil {
		return n, err
	}
	n.ready, err = readyFile(n.file, fmt.Appendf(nil, "o.workspace_mode({ workspace = \"%d\", mode = \"%s\" })\n", workspaceID, layout), 0o644)
	return n, err
}

func (n layoutNote) drop() {
	if n.ready != "" {
		_ = os.Remove(n.ready) // Gone already after put.
	}
}

func (n layoutNote) put() error {
	if n.usual {
		for _, path := range []string{n.file, n.own} {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	line, err := os.ReadFile(n.ready)
	if err != nil {
		return err
	}
	if err := os.Rename(n.ready, n.file); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Dir(n.own)); err == nil {
		_ = replaceFile(n.own, line, 0o644)
	}
	return nil
}

// replaceFile swaps in the new content at once, so nobody reads half of it.
func replaceFile(path string, data []byte, mode os.FileMode) error {
	ready, err := readyFile(path, data, mode)
	if err == nil {
		err = os.Rename(ready, path)
	}
	if err != nil && ready != "" {
		_ = os.Remove(ready)
	}
	return err
}

// readyFile writes a file next to path that only has to be renamed to it.
func readyFile(path string, data []byte, mode os.FileMode) (string, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".borderline-*.tmp")
	if err != nil {
		return "", err
	}
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Chmod(mode), tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}
