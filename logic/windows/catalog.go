//go:build windows

package windows

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/adelylria/GoFinder/core/search"
	"github.com/adelylria/GoFinder/models"
)

// catalog junta programas de varias fuentes sin repetirlos.
type catalog struct {
	apps     []models.Application
	byTarget map[string]int // destino y argumentos -> posición en apps
	byExec   map[string]int // solo el destino -> posición en apps
	byName   map[string]int // nombre normalizado -> posición en apps
}

func newCatalog() *catalog {
	return &catalog{
		byTarget: make(map[string]int),
		byExec:   make(map[string]int),
		byName:   make(map[string]int),
	}
}

// add añade un programa. Si ya está, solo guarda sus otros nombres. Dos accesos
// al mismo ejecutable con argumentos distintos son programas distintos.
func (c *catalog) add(app models.Application) {
	if !isKnownTarget(app.Exec) {
		app.Exec = ""
	}
	if app.Name == "" || !isProgram(app) {
		return
	}

	target := targetKey(app)
	if i, ok := c.byTarget[target]; ok && target != "" {
		c.addAliases(i, append(app.Aliases, app.Name))
		return
	}
	name := search.Key(app.Name)
	if i, ok := c.byName[name]; ok && sameProgramName(c.apps[i], app) {
		c.addAliases(i, app.Aliases)
		return
	}

	i := len(c.apps)
	c.apps = append(c.apps, app)
	if target != "" {
		c.byTarget[target] = i
		if _, ok := c.byExec[strings.ToLower(app.Exec)]; !ok {
			c.byExec[strings.ToLower(app.Exec)] = i
		}
	}
	if _, ok := c.byName[name]; !ok {
		c.byName[name] = i
	}
}

// addIfMissing añade un programa solo si no hay ya otro con el mismo ejecutable
// o el mismo nombre.
func (c *catalog) addIfMissing(app models.Application) {
	if i, ok := c.byExec[strings.ToLower(app.Exec)]; ok && app.Exec != "" {
		if c.apps[i].Args == "" {
			c.addAliases(i, []string{app.Name})
		}
		return
	}
	if _, ok := c.byName[search.Key(app.Name)]; ok {
		return
	}
	c.add(app)
}

func (c *catalog) addAliases(i int, aliases []string) {
	app := &c.apps[i]
	for _, alias := range aliases {
		if alias != "" && alias != app.Name && !slices.Contains(app.Aliases, alias) {
			app.Aliases = append(app.Aliases, alias)
		}
	}
}

// applications devuelve los programas con el nombre de su ejecutable como alias
// ("regedit", "devenv"), salvo cuando varios programas lo comparten y ese alias
// no distingue cuál es.
func (c *catalog) applications() []models.Application {
	uses := make(map[string]int)
	for _, app := range c.apps {
		uses[strings.ToLower(app.Exec)]++
	}
	for i, app := range c.apps {
		if app.Exec == "" || isURL(app.Exec) {
			continue
		}
		if app.Args == "" || uses[strings.ToLower(app.Exec)] == 1 {
			c.addAliases(i, []string{baseName(app.Exec)})
		}
	}
	return c.apps
}

func targetKey(app models.Application) string {
	if app.Exec == "" {
		return ""
	}
	return strings.ToLower(app.Exec) + "\x00" + app.Args
}

// sameProgramName indica si dos programas con el mismo nombre son el mismo. Si
// los dos tienen ejecutable conocido, también debe llamarse igual.
func sameProgramName(a, b models.Application) bool {
	if a.Exec == "" || b.Exec == "" {
		return true
	}
	return strings.EqualFold(filepath.Base(a.Exec), filepath.Base(b.Exec))
}

// ---- Qué cuenta como programa ----

var (
	uninstallerName = regexp.MustCompile(`(?i)^(uninstall|desinstalar|desinstal·lar|désinstaller|disinstalla|deinstallieren)\b|\b(uninstall|desinstalar|deinstallieren)$|^modify or remove\b`)
	uninstallerExec = regexp.MustCompile(`(?i)^(unins\d*|uninst|uninstall|uninstaller)\.exe$`)
	msiUninstall    = regexp.MustCompile(`(?i)(^|\s)[/-]x\s*\{`)

	documentExts = []string{
		".chm", ".css", ".csv", ".doc", ".docx", ".hlp", ".htm", ".html", ".ini",
		".log", ".md", ".mht", ".pdf", ".rtf", ".txt", ".xml",
	}
	webSchemes = []string{"http", "https", "ftp", "file", "mailto"}
)

// isProgram descarta lo que aparece junto a los programas pero no lo es:
// desinstaladores, documentación, páginas web, carpetas y accesos rotos.
func isProgram(app models.Application) bool {
	target := app.Exec
	if uninstallerName.MatchString(app.Name) {
		return false
	}
	if target == "" {
		return true // por ejemplo, las aplicaciones de la Microsoft Store
	}
	if scheme, ok := urlScheme(target); ok {
		return !slices.Contains(webSchemes, scheme)
	}

	base := strings.ToLower(filepath.Base(target))
	ext := filepath.Ext(base)
	switch {
	case uninstallerExec.MatchString(base):
		return false
	case base == "msiexec.exe" && msiUninstall.MatchString(app.Args):
		return false
	case base == "explorer.exe" && isDir(strings.Trim(app.Args, `"`)):
		return false
	case slices.Contains(documentExts, ext):
		return false
	case ext == ".url":
		scheme, ok := urlScheme(readInternetShortcut(target))
		return ok && !slices.Contains(webSchemes, scheme)
	}

	info, err := os.Stat(target)
	if err != nil {
		// Sin permiso para mirarlo no significa que no exista.
		return !os.IsNotExist(err)
	}
	return !info.IsDir()
}

// isKnownTarget indica si el destino identifica al programa. No sirven los nombres
// de carpetas especiales ("::{CLSID}") ni los accesos de Windows Installer, que
// apuntan al icono guardado por el instalador en vez de al programa.
func isKnownTarget(target string) bool {
	if isURL(target) {
		return true
	}
	installer := filepath.Join(os.Getenv("SystemRoot"), "Installer") + `\`
	return filepath.IsAbs(target) && !strings.HasPrefix(strings.ToLower(target), strings.ToLower(installer))
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return path != "" && err == nil && info.IsDir()
}

func isURL(s string) bool {
	_, ok := urlScheme(s)
	return ok
}

// urlScheme devuelve el esquema de una URL. Una sola letra es una unidad de disco.
func urlScheme(s string) (string, bool) {
	scheme, _, ok := strings.Cut(s, ":")
	if !ok || len(scheme) < 2 || strings.ContainsAny(scheme, `\/ {`) {
		return "", false
	}
	return strings.ToLower(scheme), true
}
