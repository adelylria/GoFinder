//go:build windows

package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The new version writes a file next to itself to prove that it was opened.
const fakeUpdate = `package main

import "os"

func main() {
	exe, _ := os.Executable()
	_ = os.WriteFile(exe+".opened", nil, 0o600)
}
`

func TestApplyUpdateReplacesAndOpensProgram(t *testing.T) {
	dir := t.TempDir()
	code := filepath.Join(dir, "main.go")
	source := filepath.Join(dir, "new version.exe")
	target := filepath.Join(dir, "installed program.exe")
	if err := os.WriteFile(code, []byte(fakeUpdate), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-ldflags=-H=windowsgui", "-o", source, code).CombinedOutput(); err != nil {
		t.Fatalf("building the fake update: %v\n%s", err, out)
	}
	if err := os.WriteFile(target, []byte("old version"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The running program is a process that has already ended.
	running := exec.Command("go", "version")
	if err := running.Run(); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdate(source, target, running.Process.Pid); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the new version to open", func() bool { return exists(target + ".opened") })
	waitFor(t, "the download to be removed", func() bool { return !exists(source) })
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !done(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
