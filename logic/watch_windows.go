//go:build windows

package logic

import "github.com/adelylria/GoFinder/logic/windows"

// WatchApplications llama a onChange cuando se instala o desinstala algo.
func WatchApplications(onChange func()) {
	windows.Watch(onChange)
}
