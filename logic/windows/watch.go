//go:build windows

package windows

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// watchSource es un aviso de Windows: handle se activa cuando hay un cambio y
// rearm lo prepara para el siguiente.
type watchSource struct {
	handle windows.Handle
	rearm  func() error
}

// Watch llama a onChange cada vez que se añade o se quita algo en los sitios
// donde se registran los programas. No consume nada mientras no hay cambios.
func Watch(onChange func()) {
	ready := make(chan struct{})
	go func() {
		// Los avisos del registro dejan de funcionar si termina el hilo que los pidió.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		sources := openWatchSources()
		close(ready)
		waitForChanges(sources, onChange)
	}()
	<-ready
}

func openWatchSources() []watchSource {
	var sources []watchSource
	add := func(source watchSource, err error) {
		if err != nil {
			fmt.Printf("Error vigilando los programas instalados: %v\n", err)
			return
		}
		sources = append(sources, source)
	}

	const (
		files = windows.FILE_NOTIFY_CHANGE_FILE_NAME
		dirs  = windows.FILE_NOTIFY_CHANGE_DIR_NAME
	)
	for _, folder := range []struct {
		id        *windows.KNOWNFOLDERID
		sub       string
		recursive bool
		filter    uint32
	}{
		{windows.FOLDERID_Programs, "", true, files | dirs},
		{windows.FOLDERID_CommonPrograms, "", true, files | dirs},
		{windows.FOLDERID_Desktop, "", false, files},
		{windows.FOLDERID_PublicDesktop, "", false, files},
		// Cada aplicación de la Microsoft Store tiene aquí su carpeta.
		{windows.FOLDERID_LocalAppData, "Packages", false, dirs},
	} {
		root, err := windows.KnownFolderPath(folder.id, windows.KF_FLAG_DEFAULT)
		if err != nil {
			add(watchSource{}, err)
			continue
		}
		add(watchFolder(filepath.Join(root, folder.sub), folder.recursive, folder.filter))
	}
	for _, library := range steamLibraries() {
		add(watchFolder(filepath.Join(library, "steamapps"), false, files))
	}
	for _, location := range uninstallKeys {
		source, err := watchRegistry(location.root, location.path)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		add(source, err)
	}
	return sources
}

func watchFolder(path string, recursive bool, filter uint32) (watchSource, error) {
	handle, err := windows.FindFirstChangeNotification(path, recursive, filter)
	if err != nil {
		return watchSource{}, fmt.Errorf("%s: %w", path, err)
	}
	return watchSource{handle, func() error { return windows.FindNextChangeNotification(handle) }}, nil
}

func watchRegistry(root registry.Key, path string) (watchSource, error) {
	key, err := registry.OpenKey(root, path, registry.NOTIFY)
	if err != nil {
		return watchSource{}, err
	}
	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		key.Close()
		return watchSource{}, err
	}
	rearm := func() error {
		return windows.RegNotifyChangeKeyValue(windows.Handle(key), true, windows.REG_NOTIFY_CHANGE_NAME, event, true)
	}
	if err := rearm(); err != nil {
		key.Close()
		_ = windows.CloseHandle(event)
		return watchSource{}, fmt.Errorf("%s: %w", path, err)
	}
	return watchSource{event, rearm}, nil
}

func waitForChanges(sources []watchSource, onChange func()) {
	for len(sources) > 0 {
		handles := make([]windows.Handle, len(sources))
		for i, source := range sources {
			handles[i] = source.handle
		}
		event, err := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
		i := int(event - windows.WAIT_OBJECT_0)
		if err != nil || i >= len(sources) {
			fmt.Printf("Error esperando cambios en los programas: %v\n", err)
			return
		}
		if err := sources[i].rearm(); err != nil {
			// Por ejemplo, una biblioteca de Steam en un disco que se ha quitado.
			sources = append(sources[:i], sources[i+1:]...)
		}
		onChange()
	}
}
