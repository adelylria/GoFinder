//go:build windows

package windows

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// appsFolder es la carpeta virtual con la lista de aplicaciones de Windows, la
// misma que muestra el menú Inicio. Incluye las de la Microsoft Store.
const appsFolder = `shell:AppsFolder`

const (
	sigdnNormalDisplay         = 0
	sigdnParentRelativeParsing = 0x80018001

	siigbfBiggerSizeOK = 0x1
	siigbfIconOnly     = 0x4

	seeMaskNoAsync   = 0x100
	seeMaskNoErrorUI = 0x400
)

var (
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	procShellExecuteExW             = shell32.NewProc("ShellExecuteExW")

	iidShellItem2            = mustGUID("{7E9FB0D3-919F-4307-AB2E-9B1860310C93}")
	iidEnumShellItems        = mustGUID("{70629033-E363-4A28-A567-0DB78006E6D7}")
	iidShellItemImageFactory = mustGUID("{BCC18B79-BA16-442F-80C4-8A59C30C463B}")
	bhidEnumItems            = mustGUID("{94F60519-2850-4924-AA5A-D15E84868039}")

	pkeyLinkTarget    = propertyKey{mustGUID("{B9B4B3FC-2B51-4A42-B5D8-324146AFCF25}"), 2}
	pkeyLinkArguments = propertyKey{mustGUID("{436F2667-14E2-4FEB-B30A-146C53B5B674}"), 100}
)

type propertyKey struct {
	formatID windows.GUID
	id       uint32
}

func mustGUID(s string) windows.GUID {
	guid, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return guid
}

// ---- Hilo del shell ----

var (
	shellOnce  sync.Once
	shellQueue = make(chan func())
)

// onShellThread ejecuta fn en un hilo propio con COM iniciado y espera a que
// termine. Los objetos del shell solo se pueden usar en el hilo que los creó.
func onShellThread(fn func()) {
	shellOnce.Do(func() {
		go func() {
			defer initCOM()()
			for task := range shellQueue {
				task()
			}
		}()
	})
	done := make(chan struct{})
	shellQueue <- func() {
		defer close(done)
		fn()
	}
	<-done
}

// initCOM fija la goroutine a su hilo, inicia COM y devuelve cómo deshacerlo.
func initCOM() func() {
	runtime.LockOSThread()
	err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	// S_FALSE significa que ya estaba iniciado y también hay que cerrarlo.
	ok := err == nil || errors.Is(err, syscall.Errno(windows.S_FALSE))
	return func() {
		if ok {
			windows.CoUninitialize()
		}
		runtime.UnlockOSThread()
	}
}

// ---- Objetos COM ----

type comObject struct {
	vtbl *[32]uintptr
}

// Posiciones de los métodos en las tablas de cada interfaz.
const (
	methodQueryInterface = 0
	methodRelease        = 2

	shellItemBindToHandler  = 3
	shellItemGetDisplayName = 5
	shellItem2GetString     = 17

	enumShellItemsNext = 3

	imageFactoryGetImage = 3
)

//go:uintptrescapes
func (o *comObject) call(method int, args ...uintptr) error {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	hr, _, _ := syscall.SyscallN(o.vtbl[method], all...)
	return hresult(hr)
}

func (o *comObject) release() {
	_ = o.call(methodRelease)
}

func hresult(hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("HRESULT 0x%08X", uint32(hr))
	}
	return nil
}

func takeString(p *uint16) string {
	if p == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16PtrToString(p)
}

// openShellItem abre un archivo o un elemento del shell como IShellItem2.
func openShellItem(name string) (*comObject, error) {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	var item *comObject
	hr, _, _ := procSHCreateItemFromParsingName.Call(
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&iidShellItem2)),
		uintptr(unsafe.Pointer(&item)),
	)
	if err := hresult(hr); err != nil {
		return nil, fmt.Errorf("no se pudo abrir %s: %w", name, err)
	}
	return item, nil
}

func displayName(item *comObject, form uint32) string {
	var p *uint16
	if err := item.call(shellItemGetDisplayName, uintptr(form), uintptr(unsafe.Pointer(&p))); err != nil {
		return ""
	}
	return takeString(p)
}

func stringProperty(item *comObject, key *propertyKey) string {
	var p *uint16
	if err := item.call(shellItem2GetString, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&p))); err != nil {
		return ""
	}
	return takeString(p)
}

// shellEntry es lo que el shell sabe de una aplicación o de un acceso directo.
type shellEntry struct {
	name   string // nombre visible, en el idioma de Windows
	id     string // identificador dentro de su carpeta
	target string
	args   string
}

func readShellEntry(item *comObject) shellEntry {
	return shellEntry{
		name:   displayName(item, sigdnNormalDisplay),
		id:     displayName(item, sigdnParentRelativeParsing),
		target: stringProperty(item, &pkeyLinkTarget),
		args:   stringProperty(item, &pkeyLinkArguments),
	}
}

func readShortcut(path string) (shellEntry, error) {
	item, err := openShellItem(path)
	if err != nil {
		return shellEntry{}, err
	}
	defer item.release()
	return readShellEntry(item), nil
}

// listAppsFolder devuelve las aplicaciones de la lista de Windows.
func listAppsFolder() ([]shellEntry, error) {
	folder, err := openShellItem(appsFolder)
	if err != nil {
		return nil, err
	}
	defer folder.release()

	var enum *comObject
	err = folder.call(shellItemBindToHandler,
		0,
		uintptr(unsafe.Pointer(&bhidEnumItems)),
		uintptr(unsafe.Pointer(&iidEnumShellItems)),
		uintptr(unsafe.Pointer(&enum)),
	)
	if err != nil {
		return nil, fmt.Errorf("no se pudo recorrer %s: %w", appsFolder, err)
	}
	defer enum.release()

	var entries []shellEntry
	for {
		var (
			item    *comObject
			fetched uint32
		)
		err := enum.call(enumShellItemsNext, 1, uintptr(unsafe.Pointer(&item)), uintptr(unsafe.Pointer(&fetched)))
		if err != nil {
			return entries, err
		}
		if fetched == 0 || item == nil {
			return entries, nil
		}

		var item2 *comObject
		err = item.call(methodQueryInterface, uintptr(unsafe.Pointer(&iidShellItem2)), uintptr(unsafe.Pointer(&item2)))
		item.release()
		if err != nil {
			continue
		}
		entries = append(entries, readShellEntry(item2))
		item2.release()
	}
}

// ---- Iconos ----

// ShellIcon devuelve el icono que Windows muestra para un archivo o un
// elemento del shell, incluidas las aplicaciones de la Microsoft Store.
func ShellIcon(name string, size int) (image.Image, error) {
	var (
		img image.Image
		err error
	)
	onShellThread(func() { img, err = shellIcon(name, size) })
	return img, err
}

func shellIcon(name string, size int) (image.Image, error) {
	item, err := openShellItem(name)
	if err != nil {
		return nil, err
	}
	defer item.release()

	var factory *comObject
	if err := item.call(methodQueryInterface, uintptr(unsafe.Pointer(&iidShellItemImageFactory)), uintptr(unsafe.Pointer(&factory))); err != nil {
		return nil, err
	}
	defer factory.release()

	var (
		bitmap win.HBITMAP
		flags  = uintptr(siigbfBiggerSizeOK | siigbfIconOnly)
	)
	// SIZE se pasa por valor: cabe en un registro en 64 bits y ocupa dos
	// argumentos en 32 bits.
	if unsafe.Sizeof(uintptr(0)) == 8 {
		packed := uint64(uint32(size)) | uint64(uint32(size))<<32
		err = factory.call(imageFactoryGetImage, uintptr(packed), flags, uintptr(unsafe.Pointer(&bitmap)))
	} else {
		err = factory.call(imageFactoryGetImage, uintptr(size), uintptr(size), flags, uintptr(unsafe.Pointer(&bitmap)))
	}
	if err != nil {
		return nil, err
	}
	defer win.DeleteObject(win.HGDIOBJ(bitmap))
	return bitmapToImage(bitmap)
}

// bitmapToImage copia un mapa de bits de 32 bits con el alfa ya multiplicado.
func bitmapToImage(bitmap win.HBITMAP) (image.Image, error) {
	var bmp win.BITMAP
	if win.GetObject(win.HGDIOBJ(bitmap), unsafe.Sizeof(bmp), unsafe.Pointer(&bmp)) == 0 {
		return nil, errors.New("GetObject falló")
	}
	width, height := int(bmp.BmWidth), int(bmp.BmHeight)
	if height < 0 {
		height = -height
	}
	if width <= 0 || height == 0 {
		return nil, errors.New("icono vacío")
	}

	var info win.BITMAPINFO
	info.BmiHeader = win.BITMAPINFOHEADER{
		BiSize:        uint32(unsafe.Sizeof(win.BITMAPINFOHEADER{})),
		BiWidth:       int32(width),
		BiHeight:      -int32(height), // de arriba abajo
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: win.BI_RGB,
	}
	hdc := win.GetDC(0)
	if hdc == 0 {
		return nil, errors.New("GetDC falló")
	}
	defer win.ReleaseDC(0, hdc)

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	if win.GetDIBits(hdc, bitmap, 0, uint32(height), &img.Pix[0], &info, win.DIB_RGB_COLORS) == 0 {
		return nil, errors.New("GetDIBits falló")
	}

	opaque := true
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			opaque = false
			break
		}
	}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i] // BGRA -> RGBA
		if opaque {
			img.Pix[i+3] = 0xFF // el mapa de bits no trae canal alfa
		}
	}
	return img, nil
}

// ---- Abrir programas ----

type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	hwnd       uintptr
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instApp    uintptr
	idList     uintptr
	class      *uint16
	keyClass   uintptr
	hotKey     uint32
	icon       uintptr
	process    uintptr
}

// Open abre un programa, un acceso directo, una aplicación de Windows o una
// URL igual que si el usuario hiciera doble clic.
func Open(file, args, dir string) error {
	info := shellExecuteInfo{mask: seeMaskNoAsync | seeMaskNoErrorUI, show: windows.SW_SHOWNORMAL}
	info.size = uint32(unsafe.Sizeof(info))
	for _, field := range []struct {
		dst   **uint16
		value string
	}{{&info.verb, "open"}, {&info.file, file}, {&info.parameters, args}, {&info.directory, dir}} {
		if field.value == "" {
			continue
		}
		p, err := windows.UTF16PtrFromString(field.value)
		if err != nil {
			return err
		}
		*field.dst = p
	}

	// Un hilo aparte: si Windows pide permisos de administrador, la llamada no
	// vuelve hasta que el usuario responde y bloquearía la carga de iconos.
	result := make(chan error)
	go func() {
		defer initCOM()()
		ok, _, err := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
		if ok != 0 {
			err = nil
		}
		result <- err
	}()
	return <-result
}
