package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const undoSchemaVersion = 1

// DefaultUndoPath returns the per-user state path for the single persisted
// Undo record ($XDG_STATE_HOME/borderline-panel/last-undo.json).
func DefaultUndoPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdg != "" {
		return filepath.Join(xdg, "borderline-panel", "last-undo.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory for undo state: %w", err)
	}
	return filepath.Join(home, ".local", "state", "borderline-panel", "last-undo.json"), nil
}

func (r undoRecord) validate() error {
	if r.SchemaVersion != undoSchemaVersion {
		return fmt.Errorf("unsupported undo schema_version %d (expected %d)", r.SchemaVersion, undoSchemaVersion)
	}
	if r.WorkspaceID < 1 {
		return fmt.Errorf("undo workspace_id must be >= 1 (got %d)", r.WorkspaceID)
	}
	if _, err := ParseMode(string(r.PriorMode)); err != nil {
		return fmt.Errorf("invalid undo prior_mode: %w", err)
	}
	return nil
}

func saveUndoRecord(path string, rec undoRecord) error {
	rec.SchemaVersion = undoSchemaVersion
	if err := rec.validate(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create undo state dir: %w", err)
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return fmt.Errorf("encode undo record: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".last-undo-*.tmp")
	if err != nil {
		return fmt.Errorf("create undo temp file: %w", err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("chmod undo temp file: %w", err)
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write undo temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("sync undo temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close undo temp file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename undo state file: %w", err)
	}
	return nil
}

func loadUndoRecord(path string) (*undoRecord, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read undo state: %w", err)
	}
	var rec undoRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, fmt.Errorf("parse undo state: %w", err)
	}
	if err := rec.validate(); err != nil {
		return nil, err
	}
	return &rec, nil
}

func removeUndoRecord(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("consume undo state: %w", err)
	}
	return nil
}
