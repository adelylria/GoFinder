//go:build windows

package logic

import (
	"bytes"
	"image/png"

	"fyne.io/fyne/v2"
	"github.com/adelylria/GoFinder/logic/common"
	"github.com/adelylria/GoFinder/logic/windows"
	"github.com/adelylria/GoFinder/models"
)

const iconSize = 48

// LoadAppIcon devuelve el icono que Windows muestra para el programa, o nil si
// no tiene. El icono se guarda para no volver a pedirlo.
func LoadAppIcon(app models.Application) fyne.Resource {
	key := iconKey(app)
	if cached, ok := common.CacheGet(key); ok {
		return cached
	}

	for _, source := range []string{app.IconPath, app.Exec} {
		if source == "" {
			continue
		}
		if res := loadShellIcon(source, app.Name); res != nil {
			common.CacheSet(key, res)
			return res
		}
	}
	return nil
}

// CachedAppIcon devuelve el icono si LoadAppIcon ya lo ha cargado, sin esperar.
func CachedAppIcon(app models.Application) fyne.Resource {
	res, _ := common.CacheGet(iconKey(app))
	return res
}

func iconKey(app models.Application) string {
	return app.IconPath + "|" + app.Exec
}

func loadShellIcon(source, name string) fyne.Resource {
	img, err := windows.ShellIcon(source, iconSize)
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return fyne.NewStaticResource(common.SanitizeResourceName(name)+".png", buf.Bytes())
}
