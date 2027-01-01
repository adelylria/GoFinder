package logic

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/adelylria/GoFinder/models"
)

type AppFinder interface {
	Find() []models.Application
}

var appFinders = make(map[string]AppFinder)

func RegisterAppFinder(os string, finder AppFinder) {
	appFinders[os] = finder
}

func FindApplications() []models.Application {
	finder, exists := appFinders[runtime.GOOS]
	if !exists {
		fmt.Printf("Sistema operativo no soportado: %s\n", runtime.GOOS)
		return []models.Application{}
	}
	return withIDs(finder.Find())
}

// withIDs da a cada programa un ID que depende solo de lo que abre, para poder
// reconocerlo en la siguiente búsqueda, y descarta los repetidos.
func withIDs(found []models.Application) []models.Application {
	apps := make([]models.Application, 0, len(found))
	seen := make(map[string]bool)
	for _, app := range found {
		app.ID = applicationID(app)
		if !seen[app.ID] {
			seen[app.ID] = true
			apps = append(apps, app)
		}
	}
	return apps
}

func applicationID(app models.Application) string {
	if app.Launch != "" {
		return strings.ToLower(app.Launch)
	}
	return strings.TrimSpace(strings.ToLower(app.Exec) + " " + app.Args)
}
