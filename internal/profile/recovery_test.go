package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDisposableProfileRecoveryParity(t *testing.T) {
	root := t.TempDir()
	profileDir := filepath.Join(root, "profile")
	backupDir := filepath.Join(root, "backup")

	// Seed a disposable Omarchy-shaped profile with shell.json and user bindings.
	mustWrite(t, filepath.Join(profileDir, "omarchy", "shell.json"), `{"version":1,"bar":{"layout":{"right":[{"id":"omarchy.agents"}]}},"plugins":[]}`+"\n")
	mustWrite(t, filepath.Join(profileDir, "hypr", "bindings.lua"), `o.bind("SUPER + D", "Agent dialogue", "omarchy-voice toggle")`+"\n")

	manifest, err := Backup(profileDir, backupDir)
	if err != nil {
		t.Fatalf("Backup failed: %v", err)
	}
	if len(manifest.Files) != 2 {
		t.Fatalf("expected 2 backed-up files, got %d", len(manifest.Files))
	}

	// Simulate isolated pilot install: update shell.json and add borderline.panel plugin file.
	pilotShellPath := filepath.Join(profileDir, "omarchy", "shell.json")
	mustWrite(t, pilotShellPath, `{"version":1,"bar":{"layout":{"right":[{"id":"omarchy.agents"},{"id":"borderline.panel"}]}},"plugins":["borderline.panel"]}`+"\n")
	pilotManifest := filepath.Join(profileDir, "omarchy", "plugins", "borderline.panel", "manifest.json")
	mustWrite(t, pilotManifest, `{"schemaVersion":1,"id":"borderline.panel"}`+"\n")

	postShellHash, _, err := HashFile(pilotShellPath)
	if err != nil {
		t.Fatalf("HashFile failed: %v", err)
	}

	beforeRestore, err := Verify(profileDir, manifest)
	if err != nil {
		t.Fatalf("Verify before restore failed: %v", err)
	}
	if beforeRestore.Parity {
		t.Fatalf("expected parity=false after pilot mutations")
	}

	report, err := Restore(profileDir, backupDir, RestoreOptions{
		ExpectedPostInstall: map[string]string{
			"omarchy/shell.json": postShellHash,
		},
		PilotAddedFiles: []string{
			"omarchy/plugins/borderline.panel/manifest.json",
		},
	})
	if err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	if !report.VerifiedParity {
		t.Fatalf("expected verified parity after rollback, got %+v", report)
	}
	if len(report.Restored) != 1 || report.Restored[0] != "omarchy/shell.json" {
		t.Fatalf("unexpected restored list: %v", report.Restored)
	}
	if len(report.RemovedPilotFiles) != 1 || report.RemovedPilotFiles[0] != "omarchy/plugins/borderline.panel/manifest.json" {
		t.Fatalf("unexpected removed pilot files: %v", report.RemovedPilotFiles)
	}
	if _, err := os.Stat(filepath.Join(profileDir, "omarchy", "plugins")); !os.IsNotExist(err) {
		t.Fatalf("expected empty pilot plugin directory to be pruned")
	}
}

func TestRestoreRefusesSilentOverwriteOnUserDrift(t *testing.T) {
	root := t.TempDir()
	profileDir := filepath.Join(root, "profile")
	backupDir := filepath.Join(root, "backup")

	shellPath := filepath.Join(profileDir, "omarchy", "shell.json")
	mustWrite(t, shellPath, `{"version":1,"bar":{"position":"top"}}`+"\n")

	if _, err := Backup(profileDir, backupDir); err != nil {
		t.Fatalf("Backup failed: %v", err)
	}

	// Record pilot install state, then simulate a later manual user edit.
	mustWrite(t, shellPath, `{"version":1,"bar":{"position":"top"},"plugins":["borderline.panel"]}`+"\n")
	pilotHash, _, _ := HashFile(shellPath)
	userEdited := `{"version":1,"bar":{"position":"bottom"},"plugins":["borderline.panel"]}` + "\n"
	mustWrite(t, shellPath, userEdited)

	report, err := Restore(profileDir, backupDir, RestoreOptions{
		ExpectedPostInstall: map[string]string{
			"omarchy/shell.json": pilotHash,
		},
	})
	if err != nil {
		t.Fatalf("Restore returned error: %v", err)
	}
	if report.VerifiedParity {
		t.Fatalf("expected parity=false when a user edit conflicts with rollback")
	}
	if len(report.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %d", len(report.Conflicts))
	}
	if !strings.Contains(report.Conflicts[0].Diff, "bottom") {
		t.Fatalf("expected conflict diff to show user change, got:\n%s", report.Conflicts[0].Diff)
	}
	liveAfter, _ := os.ReadFile(shellPath)
	if string(liveAfter) != userEdited {
		t.Fatalf("Restore silently overwrote user-edited file")
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
