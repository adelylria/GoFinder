//go:build windows

package windows

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/adelylria/GoFinder/models"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type WindowsAppFinder struct{}

// Find reúne los programas de todas las fuentes. Las primeras tienen prioridad:
// si un programa aparece en varias, las demás solo le añaden alias.
func (f WindowsAppFinder) Find() []models.Application {
	c := newCatalog()
	onShellThread(func() {
		addWindowsApps(c)
		for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms} {
			addShortcuts(c, folder, true)
		}
		for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_PublicDesktop} {
			addShortcuts(c, folder, false)
		}
	})
	addSteamGames(c)
	addInstalledPrograms(c)
	return c.applications()
}

// addWindowsApps añade la lista de aplicaciones del propio Windows, que incluye
// las de la Microsoft Store y los nombres en el idioma del sistema.
func addWindowsApps(c *catalog) {
	entries, err := listAppsFolder()
	if err != nil {
		fmt.Printf("Error leyendo la lista de aplicaciones de Windows: %v\n", err)
	}
	for _, e := range entries {
		app := newApplication(e.name, e.target, e.args)
		app.Launch = appsFolder + `\` + e.id
		app.IconPath = app.Launch
		if alias := packageAlias(e.id); alias != "" {
			app.Aliases = append(app.Aliases, alias)
		}
		c.add(app)
	}
}

// packageAlias saca un nombre buscable del identificador de una aplicación de
// la Microsoft Store: "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App" da
// "WindowsCalculator", que permite encontrar la Calculadora por su nombre en inglés.
func packageAlias(id string) string {
	family, _, ok := strings.Cut(id, "!")
	if !ok {
		return ""
	}
	name, _, ok := strings.Cut(family, "_")
	if !ok {
		return ""
	}
	if _, product, ok := strings.Cut(name, "."); ok {
		return product
	}
	return name
}

// addShortcuts añade los accesos directos (.lnk) y los de juegos (.url) de una carpeta.
func addShortcuts(c *catalog, folder *windows.KNOWNFOLDERID, recursive bool) {
	root, err := windows.KnownFolderPath(folder, windows.KF_FLAG_DEFAULT)
	if err != nil {
		fmt.Printf("Error buscando una carpeta de accesos directos: %v\n", err)
		return
	}
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			fmt.Printf("Error accediendo a %s: %v\n", path, err)
			return nil
		}
		if d.IsDir() {
			if path != root && !recursive {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".lnk":
			addShortcut(c, path)
		case ".url":
			addGameLink(c, path)
		}
		return nil
	})
	if err != nil {
		fmt.Printf("Error recorriendo %s: %v\n", root, err)
	}
}

func addShortcut(c *catalog, path string) {
	e, err := readShortcut(path)
	if err != nil {
		fmt.Printf("Error al analizar acceso directo: %v\n", err)
		return
	}
	// El nombre del archivo suele estar en inglés aunque Windows muestre otro.
	fileName := baseName(path)
	if e.name == "" {
		e.name = fileName
	}
	app := newApplication(e.name, e.target, e.args)
	app.Launch = path
	app.IconPath = path
	app.Aliases = append(app.Aliases, fileName)
	c.add(app)
}

func addGameLink(c *catalog, path string) {
	link := readInternetShortcut(path)
	if link == "" {
		return
	}
	app := newApplication(baseName(path), link, "")
	app.Launch = link
	app.IconPath = path
	c.add(app)
}

// readInternetShortcut devuelve la URL de un archivo .url.
func readInternetShortcut(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(data)) {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && strings.EqualFold(key, "URL") {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func baseName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func newApplication(name, target, args string) models.Application {
	app := models.NewApplication()
	app.Name = strings.TrimSpace(name)
	app.Exec = expandPath(target)
	app.Args = strings.TrimSpace(args)
	return app
}

// expandPath quita las comillas y resuelve variables como %windir%.
func expandPath(path string) string {
	path = strings.Trim(strings.TrimSpace(path), `"`)
	if expanded, err := registry.ExpandString(path); err == nil {
		return expanded
	}
	return path
}
