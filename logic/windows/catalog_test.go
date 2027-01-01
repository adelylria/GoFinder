//go:build windows

package windows

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/adelylria/GoFinder/models"
)

// fakeExe crea un archivo vacío para que el programa cuente como instalado.
func fakeExe(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func names(apps []models.Application) []string {
	var out []string
	for _, app := range apps {
		out = append(out, app.Name)
	}
	return out
}

func TestCatalogKeepsSameExecutableWithDifferentArguments(t *testing.T) {
	vlc := fakeExe(t, "vlc.exe")
	c := newCatalog()
	c.add(newApplication("VLC media player - reset preferences", vlc, "--reset-config"))
	c.add(newApplication("VLC media player", vlc, ""))

	apps := c.applications()
	if len(apps) != 2 {
		t.Fatalf("apps = %q, want both entries", names(apps))
	}
	if slices.Contains(apps[0].Aliases, "vlc") {
		t.Errorf("the entry with arguments should not take the executable as alias: %q", apps[0].Aliases)
	}
	if !slices.Contains(apps[1].Aliases, "vlc") {
		t.Errorf("aliases = %q, want the executable name", apps[1].Aliases)
	}
}

func TestCatalogMergesDuplicates(t *testing.T) {
	taskmgr := fakeExe(t, "taskmgr.exe")
	c := newCatalog()
	c.add(newApplication("Administrador de tareas", taskmgr, "/7"))
	c.add(newApplication("Task Manager", taskmgr, "/7"))              // mismo destino, otro nombre
	c.add(newApplication("Administrador de tareas", "", ""))          // mismo nombre, destino desconocido
	c.add(newApplication("Administrador de tareas", "::{CLSID}", "")) // carpeta especial

	apps := c.applications()
	if len(apps) != 1 {
		t.Fatalf("apps = %q, want one", names(apps))
	}
	if !slices.Contains(apps[0].Aliases, "Task Manager") || !slices.Contains(apps[0].Aliases, "taskmgr") {
		t.Errorf("aliases = %q, want the English and executable names", apps[0].Aliases)
	}
}

func TestCatalogAddIfMissing(t *testing.T) {
	known, other := fakeExe(t, "opera.exe"), fakeExe(t, "gta_sa.exe")
	c := newCatalog()
	c.add(newApplication("Navegador Opera GX", known, ""))
	c.addIfMissing(newApplication("Opera GX Stable 142", known, ""))
	c.addIfMissing(newApplication("Grand Theft Auto: San Andreas", other, ""))

	if got, want := names(c.applications()), []string{"Navegador Opera GX", "Grand Theft Auto: San Andreas"}; !slices.Equal(got, want) {
		t.Errorf("apps = %q, want %q", got, want)
	}
}

func TestIsProgram(t *testing.T) {
	exe := fakeExe(t, "app.exe")
	tests := []struct {
		name, target, args string
		want               bool
	}{
		{"App", exe, "", true},
		{"Calculadora", "", "", true},
		{"Revo Uninstaller", exe, "", true},
		{"Servicios", fakeExe(t, "services.msc"), "", true},
		{"Hogwarts Legacy", "com.epicgames.launcher://apps/1?action=launch", "", true},
		{"AION 2", "steam://rungameid/3393110", "", true},
		{"Desinstalar App", exe, "", false},
		{"Uninstall Node.js", exe, "", false},
		{"Modify or Remove MinGW", exe, "", false},
		{"App", fakeExe(t, "unins000.exe"), "", false},
		{"App", fakeExe(t, "msiexec.exe"), "/x {1B257839-6CC3-4882-B2C2-E4C0E70B97EF}", false},
		{"Manual", fakeExe(t, "manual.pdf"), "", false},
		{"Web", "https://nodejs.org/", "", false},
		{"Carpeta", t.TempDir(), "", false},
		{"Roto", filepath.Join(t.TempDir(), "no-existe.exe"), "", false},
	}
	for _, tt := range tests {
		if got := isProgram(newApplication(tt.name, tt.target, tt.args)); got != tt.want {
			t.Errorf("isProgram(%q, %q, %q) = %v, want %v", tt.name, tt.target, tt.args, got, tt.want)
		}
	}
}

func TestPackageAlias(t *testing.T) {
	tests := map[string]string{
		"Microsoft.WindowsCalculator_8wekyb3d8bbwe!App":  "WindowsCalculator",
		"Claude_pzs8sxrjxfjjc!Claude":                    "Claude",
		`{6D809377-6AF0-444B-8957-A3773F02200E}\app.exe`: "",
		"com.squirrel.Discord.Discord":                   "",
	}
	for id, want := range tests {
		if got := packageAlias(id); got != want {
			t.Errorf("packageAlias(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestParseSteamFiles(t *testing.T) {
	library := parseVDF(`"libraryfolders" { "1" { "path"		"E:\\SteamLibrary" } }`)
	if want := (vdfEntry{"path", `E:\SteamLibrary`}); !slices.Contains(library, want) {
		t.Errorf("parseVDF = %v, want %v", library, want)
	}

	manifest := func(id, name, state string) []vdfEntry {
		return parseVDF(`"AppState" { "appid" "` + id + `" "name" "` + name + `" "StateFlags" "` + state + `" }`)
	}
	tests := []struct {
		id, name, state string
		want            bool
	}{
		{"1623730", "Palworld", "4", true},
		{"203160", "Tomb Raider", "1558", true}, // instalado y con una actualización pendiente
		{"1", "A medio descargar", "1026", false},
		{"228980", "Steamworks Common Redistributables", "4", false},
		{"2", "Proton Experimental", "4", false},
	}
	for _, tt := range tests {
		game, ok := parseSteamManifest(manifest(tt.id, tt.name, tt.state))
		if ok != tt.want || (ok && (game.id != tt.id || game.name != tt.name)) {
			t.Errorf("parseSteamManifest(%q) = %v, %v, want %v", tt.name, game, ok, tt.want)
		}
	}
}

func TestIsMainExecutable(t *testing.T) {
	tests := []struct {
		name, exec string
		want       bool
	}{
		{"Rockstar Games Launcher", `D:\Rockstar Games\Launcher\Launcher.exe`, true},
		{"League of Legends", `C:/ProgramData/league_of_legends.live.ico`, false},
		{"EA app", `C:\ProgramData\Package Cache\{5bc9fb28}\EAapp.exe`, false},
		{"Docker Desktop", `C:\Program Files\Docker\Docker Desktop Installer.exe`, false},
		{"ASUS Framework Service", `C:\ASUS\asus_framework.exe`, false},
	}
	for _, tt := range tests {
		if got := isMainExecutable(tt.name, tt.exec); got != tt.want {
			t.Errorf("isMainExecutable(%q, %q) = %v, want %v", tt.name, tt.exec, got, tt.want)
		}
	}
}

func TestListAppsFolder(t *testing.T) {
	var (
		entries []shellEntry
		err     error
	)
	onShellThread(func() { entries, err = listAppsFolder() })
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("Windows did not list any application")
	}
	for _, e := range entries {
		if e.name == "" || e.id == "" {
			t.Errorf("incomplete entry: %+v", e)
		}
	}
}
