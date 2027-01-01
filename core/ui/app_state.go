package ui

import (
	"sync"

	"fyne.io/fyne/v2"
)

type AppState struct {
	Window  fyne.Window
	Visible bool
	Focused bool // la ventana tiene el foco, no solo está a la vista
	Mu      sync.Mutex
}
