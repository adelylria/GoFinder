package common

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/adelylria/GoFinder/models"
)

// GetAppDirs devuelve las carpetas con archivos .desktop.
func GetAppDirs() []string {
	return []string{
		"/usr/share/applications",
		filepath.Join(os.Getenv("HOME"), ".local/share/applications"),
	}
}

// IsValidApp verifica si una aplicación tiene los campos mínimos requeridos
func IsValidApp(app models.Application) bool {
	return app.Name != "" && app.Exec != ""
}

func SplitIconLocation(iconLoc string) (string, int) {
	if iconLoc == "" {
		return "", 0
	}

	if strings.HasPrefix(iconLoc, `"`) {
		endQuote := strings.Index(iconLoc[1:], `"`)
		if endQuote != -1 {
			pathPart := iconLoc[1 : endQuote+1]
			remaining := strings.TrimSpace(iconLoc[endQuote+2:])

			if strings.HasPrefix(remaining, ",") {
				indexPart := strings.TrimSpace(remaining[1:])
				idx, _ := strconv.Atoi(indexPart)
				return pathPart, idx
			}
			return pathPart, 0
		}
	}

	lastComma := strings.LastIndex(iconLoc, ",")
	if lastComma == -1 {
		return iconLoc, 0
	}

	pathPart := strings.TrimSpace(iconLoc[:lastComma])
	indexPart := strings.TrimSpace(iconLoc[lastComma+1:])

	idx, err := strconv.Atoi(indexPart)
	if err != nil {
		return pathPart, 0
	}

	return pathPart, idx
}

func SanitizeResourceName(s string) string {
	if s == "" {
		return "icon"
	}
	s = filepath.Base(s)
	s = strings.TrimSuffix(s, filepath.Ext(s))
	return strings.Map(func(r rune) rune {
		if r < 32 || r == '\\' || r == '/' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return -1
		}
		return r
	}, s)
}
