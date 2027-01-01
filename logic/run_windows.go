//go:build windows

// run_windows.go
package logic

import (
	"path/filepath"

	"github.com/adelylria/GoFinder/logic/windows"
	"github.com/adelylria/GoFinder/models"
)

// RunApplication abre el programa. Launch ya incluye los argumentos y la carpeta
// de trabajo del acceso directo; Exec es para los programas que no tienen uno.
func RunApplication(app models.Application) error {
	switch {
	case app.Launch != "":
		return windows.Open(app.Launch, "", "")
	case app.Exec != "":
		return windows.Open(app.Exec, app.Args, filepath.Dir(app.Exec))
	default:
		return nil
	}
}
