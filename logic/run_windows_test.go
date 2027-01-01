//go:build windows

package logic

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/adelylria/GoFinder/models"
	syswindows "golang.org/x/sys/windows"
)

func TestExplainCancelled(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name string
		exec string
		err  error
		want error
	}{
		{"opened", filepath.Join(dir, "missing.exe"), nil, nil},
		{"permission refused", dir, syswindows.ERROR_CANCELLED, syswindows.ERROR_CANCELLED},
		{"broken shortcut", filepath.Join(dir, "missing.exe"), syswindows.ERROR_CANCELLED, syswindows.ERROR_FILE_NOT_FOUND},
		{"unknown target", "", syswindows.ERROR_CANCELLED, syswindows.ERROR_CANCELLED},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := explainCancelled(models.Application{Exec: tt.exec}, tt.err)
			if !errors.Is(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
