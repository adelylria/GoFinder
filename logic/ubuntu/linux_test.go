package ubuntu

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseExec(t *testing.T) {
	tests := []struct {
		line string
		want []string
	}{
		{"firefox %u", []string{"firefox"}},
		{"/usr/bin/code --unity-launch %F", []string{"/usr/bin/code", "--unity-launch"}},
		{`"/opt/Mi App/app" --name "a \"b\"" 100%%`, []string{"/opt/Mi App/app", "--name", `a "b"`, "100%"}},
		{`env VAR= "" app`, []string{"env", "VAR=", "", "app"}},
		{"", nil},
	}
	for _, tt := range tests {
		if got := ParseExec(tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("ParseExec(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestParseDesktopFile(t *testing.T) {
	tests := map[string]bool{
		"[Desktop Entry]\nName=Firefox\nExec=firefox %u\n":                     true,
		"[Desktop Entry]\nName=Oculto\nExec=helper\nNoDisplay=true\n":          false,
		"[Desktop Entry]\nName=Borrado\nExec=old\nHidden=true\n":               false,
		"[Desktop Entry]\nName=Sin Exec\n[Desktop Action new]\nExec=firefox\n": false,
	}
	for content, want := range tests {
		path := filepath.Join(t.TempDir(), "app.desktop")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ok := parseDesktopFile(path); ok != want {
			t.Errorf("parseDesktopFile(%q) = %v, want %v", content, ok, want)
		}
	}
}
