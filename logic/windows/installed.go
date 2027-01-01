//go:build windows

package windows

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/adelylria/GoFinder/logic/common"
	"golang.org/x/sys/windows/registry"
)

// ---- Juegos de Steam ----

// Identificador de "Steamworks Common Redistributables", que no es un juego.
const steamRedistributables = "228980"

const steamFullyInstalled = 4

var (
	vdfPair   = regexp.MustCompile(`"([^"]+)"\s+"((?:[^"\\]|\\.)*)"`)
	steamTool = regexp.MustCompile(`^(Proton\b|Steam Linux Runtime)`)
)

// addSteamGames añade Steam y los juegos instalados en todas sus bibliotecas,
// tengan o no acceso directo.
func addSteamGames(c *catalog) {
	libraries := steamLibraries()
	if len(libraries) == 0 {
		return
	}

	client := newApplication("Steam", filepath.Join(libraries[0], "steam.exe"), "")
	client.IconPath = client.Exec
	c.addIfMissing(client)

	for _, library := range libraries {
		manifests, _ := filepath.Glob(filepath.Join(library, "steamapps", "appmanifest_*.acf"))
		for _, manifest := range manifests {
			addSteamGame(c, manifest)
		}
	}
}

// steamLibraries devuelve la carpeta de Steam, si está instalado, y después las
// demás carpetas donde guarda juegos.
func steamLibraries() []string {
	steam := registryString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath")
	if steam == "" {
		return nil
	}
	steam = filepath.FromSlash(steam)
	libraries := []string{steam}
	for _, pair := range readVDF(filepath.Join(steam, "steamapps", "libraryfolders.vdf")) {
		if pair.key == "path" && !strings.EqualFold(pair.value, steam) {
			libraries = append(libraries, pair.value)
		}
	}
	return libraries
}

func addSteamGame(c *catalog, manifest string) {
	game, ok := parseSteamManifest(readVDF(manifest))
	if !ok {
		return
	}
	app := newApplication(game.name, "steam://rungameid/"+game.id, "")
	app.Launch = app.Exec
	app.IconPath, _ = common.SplitIconLocation(steamIcon(game.id))
	c.add(app)
}

type steamGame struct{ id, name string }

// parseSteamManifest lee los datos de un juego y descarta lo que no está
// instalado por completo y las herramientas internas de Steam.
func parseSteamManifest(pairs []vdfEntry) (steamGame, bool) {
	var (
		game  steamGame
		state int
	)
	for _, pair := range pairs {
		switch {
		case pair.key == "appid" && game.id == "":
			game.id = pair.value
		case pair.key == "name" && game.name == "":
			game.name = pair.value
		case pair.key == "stateflags":
			state, _ = strconv.Atoi(pair.value)
		}
	}
	ok := game.id != "" && game.name != "" && game.id != steamRedistributables &&
		state&steamFullyInstalled != 0 && !steamTool.MatchString(game.name)
	return game, ok
}

func steamIcon(id string) string {
	return registryString(registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall\Steam App `+id, "DisplayIcon")
}

type vdfEntry struct{ key, value string }

// readVDF lee los pares clave-valor de un archivo de Valve, sin su jerarquía.
func readVDF(path string) []vdfEntry {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseVDF(string(data))
}

func parseVDF(data string) []vdfEntry {
	var entries []vdfEntry
	unescape := strings.NewReplacer(`\\`, `\`, `\"`, `"`)
	for _, m := range vdfPair.FindAllStringSubmatch(data, -1) {
		entries = append(entries, vdfEntry{strings.ToLower(m[1]), unescape.Replace(m[2])})
	}
	return entries
}

// ---- Programas instalados sin acceso directo ----

var uninstallKeys = []struct {
	root registry.Key
	path string
}{
	{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
}

var (
	supportName = regexp.MustCompile(`(?i)\b(service|runtime|redistributable|driver|sdk)\b`)
	supportExec = regexp.MustCompile(`(?i)(setup|install|unins|redist|updat|service)`)
)

// addInstalledPrograms añade lo que consta como instalado en Windows y no tiene
// acceso directo. El icono registrado suele ser el ejecutable del programa.
func addInstalledPrograms(c *catalog) {
	for _, location := range uninstallKeys {
		key, err := registry.OpenKey(location.root, location.path, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		names, _ := key.ReadSubKeyNames(-1)
		key.Close()
		for _, name := range names {
			addInstalledProgram(c, location.root, location.path+`\`+name)
		}
	}
}

func addInstalledProgram(c *catalog, root registry.Key, path string) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer key.Close()

	if hidden, _, err := key.GetIntegerValue("SystemComponent"); err == nil && hidden == 1 {
		return
	}
	name, _, _ := key.GetStringValue("DisplayName")
	icon, _, _ := key.GetStringValue("DisplayIcon")
	exec, _ := common.SplitIconLocation(strings.TrimSpace(icon))
	if name == "" || !isMainExecutable(name, exec) {
		return
	}

	app := newApplication(name, filepath.FromSlash(exec), "")
	app.IconPath = app.Exec
	c.addIfMissing(app)
}

// isMainExecutable descarta instaladores, servicios y componentes de apoyo.
func isMainExecutable(name, exec string) bool {
	return strings.EqualFold(filepath.Ext(exec), ".exe") &&
		filepath.IsAbs(filepath.FromSlash(exec)) &&
		!strings.Contains(strings.ToLower(exec), `\package cache\`) &&
		!supportName.MatchString(name) &&
		!supportExec.MatchString(filepath.Base(exec))
}

func registryString(root registry.Key, path, name string) string {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, err := key.GetStringValue(name)
	if err != nil {
		return ""
	}
	return value
}
