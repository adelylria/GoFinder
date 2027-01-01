//go:build !windows

package logic

// WatchApplications solo está implementado en Windows.
func WatchApplications(func()) {
	// En otros sistemas la lista se lee una vez, al iniciar.
}
