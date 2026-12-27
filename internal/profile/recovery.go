package profile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const manifestFilename = "recovery-manifest.json"
const filesSubdir = "files"

// FileEntry records hash-verified metadata for one file in a disposable profile backup.
type FileEntry struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Mode   uint32 `json:"mode"`
}

// Manifest is the hash-verified recovery manifest for a disposable profile snapshot.
type Manifest struct {
	SchemaVersion int                  `json:"schema_version"`
	CreatedAt     string               `json:"created_at"`
	Files         map[string]FileEntry `json:"files"`
}

// VerifyReport compares a live profile directory against a backup manifest.
type VerifyReport struct {
	Parity   bool              `json:"parity"`
	Matched  []string          `json:"matched"`
	Modified map[string]string `json:"modified,omitempty"`
	Missing  []string          `json:"missing,omitempty"`
	Extra    []string          `json:"extra,omitempty"`
}

// Conflict describes a file whose live contents drifted from both baseline and pilot state.
type Conflict struct {
	Path         string `json:"path"`
	BackupSHA256 string `json:"backup_sha256"`
	LiveSHA256   string `json:"live_sha256"`
	Diff         string `json:"diff"`
}

// RestoreOptions bounds a recovery operation to verified files and explicit pilot additions.
type RestoreOptions struct {
	// ExpectedPostInstall maps relative paths to the SHA-256 recorded right after pilot edits.
	// If a live file differs from both backup and ExpectedPostInstall, Restore refuses to
	// overwrite it and returns a Conflict with a diff instead.
	ExpectedPostInstall map[string]string
	// PilotAddedFiles lists relative paths created exclusively by the pilot (never user/vault files).
	PilotAddedFiles []string
}

// RestoreReport summarizes what Restore changed, preserved, or refused to overwrite.
type RestoreReport struct {
	Restored          []string   `json:"restored"`
	Unchanged         []string   `json:"unchanged"`
	RemovedPilotFiles []string   `json:"removed_pilot_files"`
	Conflicts         []Conflict `json:"conflicts,omitempty"`
	VerifiedParity    bool       `json:"verified_parity"`
}

// HashFile returns the hex-encoded SHA-256 digest of a regular file.
func HashFile(path string) (string, int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), int64(len(data)), nil
}

// Backup copies every regular file in profileDir into backupDir and writes a SHA-256 manifest.
// Symlinks are rejected so backup and restore stay strictly scoped inside the profile directory.
func Backup(profileDir, backupDir string) (*Manifest, error) {
	if profileDir == "" || backupDir == "" {
		return nil, errors.New("profile and backup directories are required")
	}
	absProfile, err := filepath.Abs(profileDir)
	if err != nil {
		return nil, err
	}
	absBackup, err := filepath.Abs(backupDir)
	if err != nil {
		return nil, err
	}
	if absProfile == absBackup || strings.HasPrefix(absBackup, absProfile+string(filepath.Separator)) {
		return nil, errors.New("backup directory must live outside profile directory")
	}

	filesRoot := filepath.Join(absBackup, filesSubdir)
	if err := os.MkdirAll(filesRoot, 0o700); err != nil {
		return nil, err
	}

	manifest := &Manifest{
		SchemaVersion: 1,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		Files:         make(map[string]FileEntry),
	}

	err = filepath.WalkDir(absProfile, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == absProfile {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			rel, _ := filepath.Rel(absProfile, path)
			return fmt.Errorf("refusing symlink in profile backup: %s", rel)
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(absProfile, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		srcSum := sha256.Sum256(data)
		srcHex := hex.EncodeToString(srcSum[:])

		dst := filepath.Join(filesRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, info.Mode().Perm()); err != nil {
			return err
		}
		dstHex, dstSize, err := HashFile(dst)
		if err != nil {
			return err
		}
		if dstHex != srcHex || dstSize != int64(len(data)) {
			return fmt.Errorf("backup hash parity check failed for %s", rel)
		}

		manifest.Files[rel] = FileEntry{
			SHA256: srcHex,
			Size:   dstSize,
			Mode:   uint32(info.Mode().Perm()),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(absBackup, manifestFilename), append(raw, '\n'), 0o600); err != nil {
		return nil, err
	}
	return manifest, nil
}

// LoadManifest reads recovery-manifest.json from backupDir.
func LoadManifest(backupDir string) (*Manifest, error) {
	raw, err := os.ReadFile(filepath.Join(backupDir, manifestFilename))
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m.SchemaVersion != 1 {
		return nil, fmt.Errorf("unsupported recovery manifest schema %d", m.SchemaVersion)
	}
	if m.Files == nil {
		m.Files = make(map[string]FileEntry)
	}
	return &m, nil
}

// Verify compares every file in profileDir against the baseline manifest.
func Verify(profileDir string, manifest *Manifest) (*VerifyReport, error) {
	absProfile, err := filepath.Abs(profileDir)
	if err != nil {
		return nil, err
	}
	live := make(map[string]string)
	err = filepath.WalkDir(absProfile, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == absProfile || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(absProfile, path)
		if err != nil {
			return err
		}
		sum, _, err := HashFile(path)
		if err != nil {
			return err
		}
		live[filepath.ToSlash(rel)] = sum
		return nil
	})
	if err != nil {
		return nil, err
	}

	rep := &VerifyReport{
		Modified: make(map[string]string),
	}
	for rel, entry := range manifest.Files {
		liveSum, ok := live[rel]
		if !ok {
			rep.Missing = append(rep.Missing, rel)
			continue
		}
		if liveSum == entry.SHA256 {
			rep.Matched = append(rep.Matched, rel)
		} else {
			rep.Modified[rel] = liveSum
		}
	}
	for rel := range live {
		if _, ok := manifest.Files[rel]; !ok {
			rep.Extra = append(rep.Extra, rel)
		}
	}
	sort.Strings(rep.Matched)
	sort.Strings(rep.Missing)
	sort.Strings(rep.Extra)
	rep.Parity = len(rep.Missing) == 0 && len(rep.Modified) == 0 && len(rep.Extra) == 0
	return rep, nil
}

// Restore rolls back verified backup files and removes explicit pilot-added paths.
// If any backed-up file changed unexpectedly since install, Restore leaves it intact
// and emits a Conflict containing a readable line diff.
func Restore(profileDir, backupDir string, opts RestoreOptions) (*RestoreReport, error) {
	manifest, err := LoadManifest(backupDir)
	if err != nil {
		return nil, err
	}
	absProfile, err := filepath.Abs(profileDir)
	if err != nil {
		return nil, err
	}
	filesRoot := filepath.Join(backupDir, filesSubdir)
	rep := &RestoreReport{}

	rels := make([]string, 0, len(manifest.Files))
	for rel := range manifest.Files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)

	for _, rel := range rels {
		entry := manifest.Files[rel]
		if err := validateRelPath(rel); err != nil {
			return nil, err
		}
		backupPath := filepath.Join(filesRoot, filepath.FromSlash(rel))
		backupData, err := os.ReadFile(backupPath)
		if err != nil {
			return nil, fmt.Errorf("missing backup copy for %s: %w", rel, err)
		}
		backupSum := sha256Hex(backupData)
		if backupSum != entry.SHA256 {
			return nil, fmt.Errorf("backup copy integrity check failed for %s", rel)
		}

		livePath := filepath.Join(absProfile, filepath.FromSlash(rel))
		liveData, liveErr := os.ReadFile(livePath)
		if liveErr == nil {
			liveSum := sha256Hex(liveData)
			if liveSum == entry.SHA256 {
				rep.Unchanged = append(rep.Unchanged, rel)
				continue
			}
			// Guard against overwriting an unexpected user edit after pilot install.
			if opts.ExpectedPostInstall != nil {
				expected, known := opts.ExpectedPostInstall[rel]
				if !known || liveSum != expected {
					rep.Conflicts = append(rep.Conflicts, Conflict{
						Path:         rel,
						BackupSHA256: entry.SHA256,
						LiveSHA256:   liveSum,
						Diff:         lineDiff(rel, backupData, liveData),
					})
					continue
				}
			}
		} else if !errors.Is(liveErr, os.ErrNotExist) {
			return nil, liveErr
		}

		if err := os.MkdirAll(filepath.Dir(livePath), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(livePath, backupData, fs.FileMode(entry.Mode)); err != nil {
			return nil, err
		}
		rep.Restored = append(rep.Restored, rel)
	}

	// Remove only explicitly tracked pilot additions that were not part of baseline.
	for _, rel := range opts.PilotAddedFiles {
		rel = filepath.ToSlash(filepath.Clean(rel))
		if err := validateRelPath(rel); err != nil {
			return nil, err
		}
		if _, inBaseline := manifest.Files[rel]; inBaseline {
			continue
		}
		target := filepath.Join(absProfile, filepath.FromSlash(rel))
		if err := os.Remove(target); err == nil {
			rep.RemovedPilotFiles = append(rep.RemovedPilotFiles, rel)
			pruneEmptyParents(filepath.Dir(target), absProfile)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}

	verify, err := Verify(absProfile, manifest)
	if err != nil {
		return nil, err
	}
	rep.VerifiedParity = verify.Parity && len(rep.Conflicts) == 0
	return rep, nil
}

func validateRelPath(rel string) error {
	clean := filepath.ToSlash(filepath.Clean(rel))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return fmt.Errorf("unsafe relative path: %q", rel)
	}
	return nil
}

func pruneEmptyParents(dir, stopAt string) {
	for dir != stopAt && strings.HasPrefix(dir, stopAt+string(filepath.Separator)) {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return
		}
		_ = os.Remove(dir)
		dir = filepath.Dir(dir)
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func lineDiff(path string, baseline, live []byte) string {
	a := strings.Split(strings.TrimRight(string(bytes.ReplaceAll(baseline, []byte("\r\n"), []byte("\n"))), "\n"), "\n")
	b := strings.Split(strings.TrimRight(string(bytes.ReplaceAll(live, []byte("\r\n"), []byte("\n"))), "\n"), "\n")
	var out strings.Builder
	fmt.Fprintf(&out, "--- backup/%s\n+++ live/%s\n", path, path)
	maxLen := len(a)
	if len(b) > maxLen {
		maxLen = len(b)
	}
	for i := 0; i < maxLen; i++ {
		var al, bl string
		hasA := i < len(a)
		hasB := i < len(b)
		if hasA {
			al = a[i]
		}
		if hasB {
			bl = b[i]
		}
		if hasA && hasB && al == bl {
			continue
		}
		if hasA {
			fmt.Fprintf(&out, "-%d: %s\n", i+1, al)
		}
		if hasB {
			fmt.Fprintf(&out, "+%d: %s\n", i+1, bl)
		}
	}
	return out.String()
}
