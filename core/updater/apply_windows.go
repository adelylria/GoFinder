//go:build windows

package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func ApplyDownloadedUpdate(downloadPath string) error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	return applyUpdate(downloadPath, exePath, os.Getpid())
}

// applyUpdate starts a hidden script that waits for the process pid to end,
// replaces target with source and opens target again.
func applyUpdate(source, target string, pid int) error {
	// Create a secure, unpredictable temporary script path.
	tmpScript, err := os.CreateTemp(os.TempDir(), "gofinder-apply-*.ps1")
	if err != nil {
		return err
	}
	scriptPath := tmpScript.Name()
	// Write the script content and close the file.
	if _, err := tmpScript.WriteString(updateScript()); err != nil {
		tmpScript.Close()
		_ = os.Remove(scriptPath)
		return err
	}
	if err := tmpScript.Close(); err != nil {
		_ = os.Remove(scriptPath)
		return err
	}
	// Attempt to set restrictive permissions; on Windows these calls are best-effort.
	_ = os.Chmod(scriptPath, 0o600)

	// Prefer the system PowerShell executable by full path (under %SystemRoot%\System32),
	// and ensure the child process gets a safe PATH containing only system directories
	systemRoot := os.Getenv("SystemRoot")
	powPath := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	powExe := "powershell"
	if _, err := os.Stat(powPath); err == nil {
		powExe = powPath
	}

	cmd := exec.Command(
		powExe,
		"-NoProfile",
		"-ExecutionPolicy",
		"Bypass",
		"-WindowStyle",
		"Hidden",
		"-File",
		scriptPath,
		source,
		target,
		strconv.Itoa(pid),
	)

	// Restrict PATH to System32 and PowerShell folder only (these are non-writable by standard users)
	if systemRoot == "" {
		systemRoot = "C:\\Windows"
	}
	safePath := filepath.Join(systemRoot, "System32") + ";" + filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0")
	// Keep the rest of the environment. When a variable is repeated the last one wins.
	cmd.Env = append(os.Environ(),
		"PATH="+safePath,
		"SystemRoot="+systemRoot,
	)
	// Start the process from temp dir
	cmd.Dir = os.TempDir()

	return cmd.Start()
}

func updateScript() string {
	lines := []string{
		// $Pid cannot be a parameter: PowerShell reserves that name and it is read-only.
		"param([string]$Source, [string]$Target, [int]$ProcessId)",
		"$ErrorActionPreference = 'Stop'",
		"Wait-Process -Id $ProcessId -ErrorAction SilentlyContinue",
		"Start-Sleep -Milliseconds 500",
		// Open the program again even if it could not be replaced.
		"try { Copy-Item -LiteralPath $Source -Destination $Target -Force }",
		"finally { Start-Process -FilePath $Target }",
		"Remove-Item -LiteralPath $Source -Force -ErrorAction SilentlyContinue",
		"Remove-Item -LiteralPath $MyInvocation.MyCommand.Path -Force -ErrorAction SilentlyContinue",
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}
