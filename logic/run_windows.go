//go:build windows

// run_windows.go
package logic

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/adelylria/GoFinder/logic/windows"
	"github.com/adelylria/GoFinder/models"
	syswindows "golang.org/x/sys/windows"
)

// RunApplication abre el programa. Launch ya incluye los argumentos y la carpeta
// de trabajo del acceso directo; Exec es para los programas que no tienen uno.
func RunApplication(app models.Application) error {
	switch {
	case app.Launch != "":
		return explainCancelled(app, windows.Open(app.Launch, "", ""))
	case app.Exec != "":
		return windows.Open(app.Exec, app.Args, filepath.Dir(app.Exec))
	default:
		return nil
	}
}

// explainCancelled distingue un acceso directo roto de un permiso rechazado,
// porque Windows responde a los dos que el usuario ha cancelado la operación.
func explainCancelled(app models.Application, err error) error {
	if !IsCancelled(err) || !filepath.IsAbs(app.Exec) {
		return err
	}
	if _, statErr := os.Stat(app.Exec); errors.Is(statErr, fs.ErrNotExist) {
		return fmt.Errorf("%s: %w", app.Exec, syswindows.ERROR_FILE_NOT_FOUND)
	}
	return err
}

// IsCancelled indica si el usuario rechazó el permiso de administrador.
func IsCancelled(err error) bool {
	return errors.Is(err, syswindows.ERROR_CANCELLED)
}
