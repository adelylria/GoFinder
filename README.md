# GoFinder

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

**GoFinder** — a fast, lightweight application launcher written in Go using the **Fyne** GUI toolkit. It focuses on quick keyboard-driven discovery and launch of installed applications, system tray presence, and a global hotkey to toggle visibility.

---

# Status & Supported Platforms

* ## **Supported platforms:**

    - Windows is **partially** supported (program discovery, icons, global hotkey, tray integration). 

    - Linux implements discovery via `.desktop` files and returns `Application` objects but lacks some integrations (tray behavior and advanced icon extraction).

---

# Repository layout (high level)

```
cmd/                # main entry & build resources
core/               # cross-cutting core modules (hotkey, resource, ui, logger)
logic/              # platform-specific discovery, execution and icon logic
models/             # data models (Application, AppState, ...)
```

---

# What GoFinder does

* Discover installed applications per-platform. On Windows it combines the system's own application list (the one behind the Start menu, including Microsoft Store apps), Start menu and desktop shortcuts, Steam libraries and installed programs without a shortcut. On Linux it reads `.desktop` files.
* Rank results by relevance and match accents, initials (`vsc`), word order and small typos. Uninstallers, documentation and web links are left out.
* Put the programs you open most often first among equally good matches.
* Pick up newly installed and removed programs without a restart (Windows).
* Present a small keyboard-focused UI to search and launch apps.
* Show application icons when available (no reserved space if icon is missing).
* Register a global hotkey to toggle the launcher (native implementation for Windows via `cgo` bridge).
* Keep a system tray icon while the launcher runs in the background.

---

# Key design & architecture

* **Pluggable AppFinders**: `logic.AppFinder` is an interface implemented per OS (`windowsAppFinder`, `linuxAppFinder`). `FindApplications()` picks the correct implementation at runtime.
* **Separation of concerns**: `core` holds UI and platform-agnostic code, `logic` contains OS-specific implementations (discovery, icon extraction, runner).
* **Discovery (Windows)**: `logic/windows` reads each source and merges duplicates in `catalog.go`. `watch.go` waits for changes in those sources and triggers a new scan. Names found in several sources (localized, English, executable) become search aliases.
* **Search**: `core/search` keeps a normalized index and scores each match; typos are only considered when nothing else matches.
* **Icon pipeline (Windows)**: icons come from the shell (`IShellItemImageFactory`), so they match what Windows shows, and load in the background.
* **Caching**: icons are cached in-memory (`map[string]fyne.Resource`) protected by `sync.RWMutex` to avoid repeated extraction.
* **Hotkey**: a native (C) bridge registers only the toggle and quit hotkeys system-wide on Windows; the Go side receives the events. Every other shortcut works just inside the window.
* **UI**: `core/ui` exposes a `Launcher` and a `ThemeConfig` to centralize visual metrics and behavior (search entry, styled list, selection handling).

---

# Building

Requirements:

* Go 1.27.4 or newer
* A C toolchain for building code that uses `cgo` (Windows native hotkey registration) when compiling on or for Windows.

Build is handled via a **Makefile**. Common commands:

```bash
make run             # Run GoFinder locally
make build           # Build for the current platform (binary in ./build)
make build-windows   # Build for Windows
make build-linux     # Build for Linux
make clean           # Clean build artifacts
```

---

# Dependencies

Add or verify the following in `go.mod`:

* `fyne.io/fyne/v2` — GUI toolkit.
* `github.com/lxn/win` — Win32 wrappers used for icons and GDI.
* `golang.org/x/sys/windows` — low-level Windows syscalls.
* `golang.org/x/text` — ignore accents when searching.

---

# Usage

1. Build with `make build` (or the appropriate target).
2. Run the executable from `./build` (e.g., `./build/goFinder.exe` on Windows).
3. The app will place an icon in the system tray and remain running.
4. Use the configured global hotkey to toggle the launcher UI. Type to filter results, navigate with the arrow keys, and press Enter to launch. The window hides after launching a program or pressing Escape.

---

# Troubleshooting & notes

* Shortcuts whose target no longer exists are skipped.
* Newly installed or removed programs show up within a few seconds on Windows. On Linux, restart GoFinder to find them.
* The most used programs are kept in `usage.json`, next to `config.json` in the user's configuration folder. Delete it to start over.
* If the hotkey registration fails, verify that another application does not already hold the same combination and that the process has permission to register global hotkeys on the platform.

---

# Development notes (quick)

* Entry point: `cmd/main.go` → `ui.RunLauncher()`, which opens the window and calls `logic.FindApplications()` in the background.
* Platform-specific files use build tags (e.g. `//go:build windows`) — they will be excluded on unsupported platforms.
* To inspect discovery and icons on Windows, review `logic/windows/windows.go` and `logic/windows/shell.go`.

--- 

# Roadmap

* \[\~] Linux — `.desktop` discovery implemented; add tray and enhanced icon resolution.
* \[\~] Tests
* \[\~] Logging
* \[\~] Themes 
* \[\~] Configuration for keybinding/themes ...

---

## 📄 License

GoFinder is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
