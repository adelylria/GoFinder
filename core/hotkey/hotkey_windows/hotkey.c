#ifdef _WIN32
#include <Windows.h>
#include "hotkey.h"

// Declaración de la función Go (se define en Go via //export)
extern void handleHotkey(int id);

// IDs: 1 toggle, 2 configurable quit. Only these two are global: a global hotkey is
// taken away from every other program, so Ctrl+Q, Ctrl+, and F1 are handled by the
// window itself.
#define HOTKEY_ID_TOGGLE 1
#define HOTKEY_ID_QUIT 2

void setupHotkeys(unsigned int toggleModifier, unsigned int toggleKey, unsigned int exitModifier, unsigned int exitKey) {
    RegisterHotKey(NULL, HOTKEY_ID_TOGGLE, toggleModifier, toggleKey);
    RegisterHotKey(NULL, HOTKEY_ID_QUIT, exitModifier, exitKey);

    MSG msg = {0};
    while (GetMessage(&msg, NULL, 0, 0) != 0) {
        if (msg.message == WM_HOTKEY) {
            handleHotkey((int)msg.wParam);
            if (msg.wParam == HOTKEY_ID_QUIT) {
                break;
            }
        }
    }

    UnregisterHotKey(NULL, HOTKEY_ID_TOGGLE);
    UnregisterHotKey(NULL, HOTKEY_ID_QUIT);
}

#endif
