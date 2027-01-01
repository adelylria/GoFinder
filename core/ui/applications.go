package ui

import (
	"log"
	"maps"
	"reflect"
	"slices"
	"time"

	"fyne.io/fyne/v2"

	"github.com/adelylria/GoFinder/core/configuration"
	"github.com/adelylria/GoFinder/core/global"
	"github.com/adelylria/GoFinder/core/i18n"
	"github.com/adelylria/GoFinder/core/search"
	"github.com/adelylria/GoFinder/core/usage"
	"github.com/adelylria/GoFinder/logic"
	"github.com/adelylria/GoFinder/models"
)

// keepApplicationsUpdated busca los programas al iniciar y otra vez cada vez
// que se instala o desinstala algo.
func (l *Launcher) keepApplicationsUpdated() {
	changes := make(chan struct{}, 1)
	logic.WatchApplications(func() {
		select {
		case changes <- struct{}{}:
		default: // ya hay un aviso pendiente
		}
	})

	l.refreshApplications()
	for range changes {
		for _, delay := range global.RescanDelays {
			time.Sleep(delay)
			l.refreshApplications()
		}
	}
}

// refreshApplications busca los programas y actualiza la lista si han cambiado.
func (l *Launcher) refreshApplications() {
	apps := logic.FindApplications()
	if l.scanned && len(apps) == 0 {
		return // Windows no ha respondido esta vez
	}
	changed := !l.scanned || !reflect.DeepEqual(apps, l.lastScan)
	l.scanned, l.lastScan = true, apps

	var ids []string
	fyne.DoAndWait(func() {
		if changed {
			l.setApplications(apps)
		}
		ids = l.index.Search("")
	})
	// También sin cambios: durante una instalación puede que faltase algún icono.
	l.loadIcons(ids, createAppMap(apps))
}

// setApplications cambia la lista de programas sin perder lo que el usuario ha
// escrito ni lo que tiene seleccionado.
func (l *Launcher) setApplications(apps []models.Application) {
	selected := ""
	if l.selectedIndex < len(l.filteredIDs) && l.selectedIndex > 0 {
		selected = l.filteredIDs[l.selectedIndex]
	}

	l.appMap = createAppMap(apps)
	l.index = createSearchIndex(apps, l.usage)
	l.filteredIDs = l.index.Search(l.input.Text)
	l.selectedIndex = max(slices.Index(l.filteredIDs, selected), 0)
	l.input.SetPlaceHolder(i18n.T(i18n.SearchPlaceholder))
	l.list.Refresh()
}

// recordUse apunta que se ha abierto un programa y reordena la lista.
func (l *Launcher) recordUse(app models.Application) {
	if err := l.usage.Record(app.ID); err != nil {
		log.Printf("Error guardando los programas más usados: %v", err)
	}
	l.index = createSearchIndex(slices.Collect(maps.Values(l.appMap)), l.usage)
}

// loadIcons carga los iconos en segundo plano, porque pedirlos todos a Windows
// tarda varios segundos, y refresca la lista a medida que llegan.
func (l *Launcher) loadIcons(ids []string, apps map[string]models.Application) {
	lastRefresh := time.Now()
	for _, id := range ids {
		logic.LoadAppIcon(apps[id])
		if time.Since(lastRefresh) >= global.IconRefreshInterval {
			fyne.Do(l.list.Refresh)
			lastRefresh = time.Now()
		}
	}
	fyne.Do(l.list.Refresh)
}

func createAppMap(apps []models.Application) map[string]models.Application {
	appMap := make(map[string]models.Application, len(apps))
	for _, app := range apps {
		appMap[app.ID] = app
	}
	return appMap
}

func createSearchIndex(apps []models.Application, used *usage.Store) *search.Index {
	items := make([]search.Item, len(apps))
	for i, app := range apps {
		items[i] = search.Item{ID: app.ID, Name: app.Name, Aliases: app.Aliases, Weight: used.Score(app.ID)}
	}
	return search.New(items)
}

func loadUsage() *usage.Store {
	path, err := configuration.FilePath("usage.json")
	if err != nil {
		log.Printf("Error buscando la carpeta de datos: %v", err)
	}
	store, err := usage.Load(path)
	if err != nil {
		log.Printf("Error leyendo los programas más usados: %v", err)
	}
	return store
}
