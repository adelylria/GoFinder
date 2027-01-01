package ui

import (
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/adelylria/GoFinder/core/configuration"
	"github.com/adelylria/GoFinder/core/global"
	"github.com/adelylria/GoFinder/core/i18n"
	"github.com/adelylria/GoFinder/core/resource"
	"github.com/adelylria/GoFinder/core/search"
	"github.com/adelylria/GoFinder/core/singleinstance"
	"github.com/adelylria/GoFinder/core/usage"
	"github.com/adelylria/GoFinder/logic"
	"github.com/adelylria/GoFinder/models"

	hotkey "github.com/adelylria/GoFinder/core/hotkey"
)

// Launcher es el componente principal de la UI del lanzador.
// Ahora incorpora el ThemeConfig (core) para construir los widgets
// con apariencia y tamaños centralizados.
type Launcher struct {
	window         fyne.Window
	input          *hotkey.KeyEventInterceptor
	list           *widget.List
	appMap         map[string]models.Application
	index          *search.Index
	usage          *usage.Store
	state          *AppState
	launching      bool // hay un programa abriéndose
	filteredIDs    []string
	selectedIndex  int
	theme          *ThemeConfig
	config         configuration.Config
	startHidden    bool
	hotkeys        *hotkey.HotkeyManager
	dialogsMu      sync.Mutex
	settingsDialog dialog.Dialog
	aboutDialog    dialog.Dialog
	errorDialog    dialog.Dialog
	// prevContent stores the previous window content when navigating to settings
	prevContent fyne.CanvasObject
	// settingsOpen indicates whether the settings view is currently shown
	settingsOpen         bool
	settingsToast        fyne.CanvasObject
	settingsToastBg      *canvas.Rectangle
	settingsToastLabel   *widget.Label
	settingsToastVersion uint64

	// Solo los usa la goroutine que busca los programas.
	scanned  bool
	lastScan []models.Application
}

// NewLauncher crea el lanzador e inyecta el theme core.
func NewLauncher() *Launcher {
	myApp := app.New()

	cfg, err := configuration.Load()
	if err != nil {
		log.Printf("Error cargando configuración: %v", err)
		cfg = configuration.DefaultConfig()
	}
	applyAppTheme(cfg.ThemeName)

	myApp.SetIcon(resource.GetEmbedAppIcon())
	window := myApp.NewWindow("GoFinder")
	if err := configuration.ApplyAutoStart(cfg.AutoStart); err != nil {
		log.Printf("Error configurando inicio automático: %v", err)
	}

	// Theme central
	t := DefaultTheme()
	t.ApplyToWindow(window)

	appState := &AppState{
		Window:  window,
		Visible: !cfg.StartHidden,
	}

	singleinstance.SetActivationHandler(func() {
		setWindowVisible(appState, true)
	})
	startSystemTray(appState, resource.GetEmbedAppIconBytes())

	myApp.Lifecycle().SetOnEnteredForeground(func() { setWindowFocused(appState, true) })
	myApp.Lifecycle().SetOnExitedForeground(func() { setWindowFocused(appState, false) })

	used := loadUsage()
	l := &Launcher{
		window:      window,
		state:       appState,
		usage:       used,
		index:       createSearchIndex(nil, used),
		theme:       t,
		config:      cfg,
		startHidden: cfg.StartHidden,
	}
	l.hotkeys = hotkey.NewHotkeyManager(l.handleToggleHotkey, quitApplication, cfg.ToggleHotkey, cfg.QuitHotkey)
	return l
}

// Inicia y muestra la interfaz de usuario
func (l *Launcher) Run() {
	l.initializeUI()
	if !l.startHidden {
		l.window.Show()
	}
	l.applyNativeMenuPlatformHooks()
	go l.keepApplicationsUpdated()
	fyne.CurrentApp().Run()
}

// Configura todos los componentes de la interfaz
func (l *Launcher) initializeUI() {
	l.input = l.createInputField()
	l.list = l.createAppList()
	l.setupEventHandlers()

	content := l.theme.NewBorderWithInputTop(l.input, l.list)
	l.window.SetContent(content)
	l.configureNativeMenu()

	l.setupMenuHotkeys()

	if !l.startHidden {
		l.scheduleFocusInput()
	}
}

func (l *Launcher) setupMenuHotkeys() {
	if l.hotkeys == nil {
		return
	}

	l.hotkeys.ListenHotkeys()

	l.input.OnMenuQuit = quitApplication
	l.input.OnMenuPrefs = l.showSettingsDialog
	l.input.OnMenuAbout = l.showAboutDialog
}

// Crea y configura el campo de búsqueda usando el theme
func (l *Launcher) createInputField() *hotkey.KeyEventInterceptor {
	input := l.theme.NewStyledSearchEntry()
	input.SetPlaceHolder(i18n.T(i18n.SearchLoading))
	return input
}

// Crea la lista de aplicaciones usando el theme (create/update delegados)
func (l *Launcher) createAppList() *widget.List {
	return l.theme.NewStyledList(
		l.getItemCount,
		func() fyne.CanvasObject { return l.theme.CreateListItemDefault() },
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			// seguridad por si hay cambios en filteredIDs
			if id >= len(l.filteredIDs) {
				// limpiar item
				l.theme.UpdateListItemDefault(id, obj, "", nil, false)
				return
			}
			appID := l.filteredIDs[id]
			app := l.appMap[appID]
			res := logic.CachedAppIcon(app)
			selected := (id == l.selectedIndex)
			l.theme.UpdateListItemDefault(id, obj, app.Name, res, selected)
		},
	)
}

// Configura todos los manejadores de eventos
func (l *Launcher) setupEventHandlers() {
	// Configurar navegación con flechas
	l.input.OnKeyDown = l.handleKeyDown
	l.input.OnKeyUp = l.handleKeyUp
	l.input.OnEscape = l.hide

	// Eventos de cambio y envío
	l.input.OnChanged = l.handleInputChange
	l.input.OnSubmitted = l.handleInputSubmit

	// Eventos globales de teclado
	l.window.Canvas().SetOnTypedKey(l.handleGlobalKeyEvent)

	// Selección en lista
	l.list.OnSelected = l.handleListSelection
}

// Programa el enfoque en el campo de entrada
func (l *Launcher) scheduleFocusInput() {
	doLater(global.UIInteractionDelay, func() { l.window.Canvas().Focus(l.input) })
}

// --- Funciones para el widget.List ---

func (l *Launcher) getItemCount() int {
	return len(l.filteredIDs)
}

// --- Handlers de eventos ---

func (l *Launcher) handleKeyDown() {
	if l.selectedIndex < len(l.filteredIDs)-1 {
		l.selectedIndex++
		l.list.Refresh()
		l.list.ScrollTo(l.selectedIndex)
	}
}

func (l *Launcher) handleKeyUp() {
	if l.selectedIndex > 0 {
		l.selectedIndex--
		l.list.Refresh()
		l.list.ScrollTo(l.selectedIndex)
	}
}

func (l *Launcher) handleInputChange(text string) {
	l.filteredIDs = l.index.Search(text)
	l.selectedIndex = 0
	l.list.Refresh()
	l.list.ScrollToTop()
}

func (l *Launcher) handleInputSubmit(text string) {
	l.executeSelectedApp()
}

func (l *Launcher) handleGlobalKeyEvent(ev *fyne.KeyEvent) {
	switch ev.Name {
	case fyne.KeyReturn, fyne.KeyEnter:
		l.handleGlobalEnter()
	case fyne.KeyEscape:
		l.handleEscape()
	case fyne.KeyF1:
		l.showAboutDialog()
	}
}

// handleGlobalEnter recibe Intro cuando no se está escribiendo en la búsqueda.
func (l *Launcher) handleGlobalEnter() {
	switch {
	case l.errorDialog != nil:
		l.errorDialog.Hide()
	case l.aboutDialog == nil && !l.settingsOpen:
		l.executeSelectedApp()
	}
}

func (l *Launcher) handleListSelection(id widget.ListItemID) {
	l.selectedIndex = id
	l.executeSelectedApp()
	l.scheduleFocusInput()
}

// --- Funciones de lógica de aplicación ---

// executeSelectedApp abre el programa seleccionado. Lo hace fuera del hilo de la
// ventana porque Windows puede tardar, por ejemplo si pide permisos.
func (l *Launcher) executeSelectedApp() {
	if l.launching || len(l.filteredIDs) == 0 {
		return
	}
	l.selectedIndex = min(l.selectedIndex, len(l.filteredIDs)-1)
	app := l.appMap[l.filteredIDs[l.selectedIndex]]
	log.Printf(i18n.T(i18n.LogRunningApp), app.Name, app.Exec)

	l.launching = true
	go func() {
		err := logic.RunApplication(app)
		fyne.Do(func() {
			l.launching = false
			l.finishLaunch(app, err)
		})
	}()
}

// finishLaunch oculta GoFinder si el programa se ha abierto y avisa si no.
func (l *Launcher) finishLaunch(app models.Application, err error) {
	l.list.UnselectAll()
	switch {
	case err == nil:
		l.recordUse(app)
		l.hide()
	case logic.IsCancelled(err):
		// El usuario ha rechazado el permiso de administrador: no es un error.
	default:
		log.Printf(i18n.T(i18n.LogRunAppError), app.Name, err)
		l.showError(fmt.Errorf(i18n.T(i18n.LogRunAppError), app.Name, err))
	}
}

func (l *Launcher) showError(err error) {
	l.errorDialog = dialog.NewError(err, l.window)
	l.errorDialog.SetOnClosed(func() {
		l.errorDialog = nil
		l.window.Canvas().Focus(l.input)
	})
	l.errorDialog.Show()
}

// hide oculta la ventana y la deja lista para la siguiente búsqueda.
func (l *Launcher) hide() {
	if l.errorDialog != nil {
		l.errorDialog.Hide()
	}
	l.input.SetText("")
	l.handleInputChange("")
	setWindowVisible(l.state, false)
}

func (l *Launcher) handleEscape() {
	switch {
	case l.errorDialog != nil:
		l.errorDialog.Hide()
	case l.aboutDialog != nil:
		l.aboutDialog.Hide()
	case l.settingsOpen:
		l.closeSettingsView()
	default:
		l.hide()
	}
}

// handleToggleHotkey oculta la ventana solo si se está usando. Si está detrás de
// otra o minimizada, la trae al frente.
func (l *Launcher) handleToggleHotkey() {
	l.state.Mu.Lock()
	inUse := l.state.Visible && l.state.Focused
	l.state.Mu.Unlock()

	if inUse && !isMinimized(l.window) {
		l.hide()
		return
	}
	setWindowVisible(l.state, true)
}

// --- Funciones auxiliares ---

// doLater ejecuta fn en el hilo de la ventana después de una espera, sin bloquearlo.
func doLater(delay time.Duration, fn func()) {
	time.AfterFunc(delay, func() { fyne.Do(fn) })
}

// Punto de entrada para iniciar el lanzador
func RunLauncher() {
	NewLauncher().Run()
}

func toggleWindowVisibility(state *AppState) {
	state.Mu.Lock()
	shouldShow := !state.Visible
	state.Mu.Unlock()

	setWindowVisible(state, shouldShow)
}

func setWindowVisible(state *AppState, visible bool) {
	state.Mu.Lock()
	changed := state.Visible != visible
	state.Visible = visible
	state.Mu.Unlock()
	if !changed && !visible {
		return
	}

	fyne.Do(func() {
		if visible {
			state.Window.Show()
			restoreIfMinimized(state.Window)
			state.Window.RequestFocus()
		} else {
			state.Window.Hide()
		}
	})
}

func setWindowFocused(state *AppState, focused bool) {
	state.Mu.Lock()
	defer state.Mu.Unlock()
	state.Focused = focused
}

func quitApplication() {
	fmt.Println(i18n.T(i18n.AppExitMessage))
	singleinstance.Release()
	os.Exit(0)
}

func letterOptions() []string {
	letters := make([]string, 0, 26)
	for ch := 'A'; ch <= 'Z'; ch++ {
		letters = append(letters, string(ch))
	}
	return letters
}
