//go:build !windows

package ui

import "fyne.io/fyne/v2"

func (l *Launcher) applyNativeMenuPlatformHooks() {
	// No platform-specific menu hooks needed for non-Windows platforms in this version.
}

func restoreIfMinimized(fyne.Window) {
	// Mostrar la ventana ya la recupera en estos sistemas.
}

func isMinimized(fyne.Window) bool { return false }
