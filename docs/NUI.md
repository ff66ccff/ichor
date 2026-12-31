# Ichor NUI (`std.nui`) — 100% Pure-Ichor Cross-Platform Pure System-Native & Wasm32 UI Framework

**Write your application once in pure `.ichor` and compile directly (with 0% Electron, 0% Chromium, 0% Node.js, 0% LLVM, 0% Clang, 0% MSVC, and 0% C/Objective-C/C++/JS source files) to real OS-native desktop apps on macOS, Linux, and Windows plus a compact Wasm32 Native-DOM Web app.**

Live Wasm32 demo (generated directly from [`examples/nui_studio.ichor`](../examples/nui_studio.ichor)): **[ichorlang.org/nui.html](https://ichorlang.org/nui.html)**

---

## Architecture

A single `use std.nui as ui` import automatically selects:

- **Native targets (`macos-arm64`, `linux-x64`, `linux-arm64`, `windows-x64`)**: [`std/nui.ichor`](../std/nui.ichor) + [`ui/layout.ichor`](../ui/layout.ichor) (zero-GC O(N) 2-pass Flexbox / Split / Tab / Scroll solver) + dynamic pure-Ichor OS backends with real native C-ABI callbacks (`__raw.fn_ptr`):
- **One layout pass per event**: `ui.relayout(win)` inside an event handler queues the window, and the pass runs once when the handler returns; outside a handler it runs at once. `ui.rect_*` are always current, and `ui.layout_passes()` counts the passes.
  - **macOS ARM64 ([`ui/backend_macos.ichor`](../ui/backend_macos.ichor))**: Dynamically loads `libobjc.A.dylib`, `AppKit.framework`, `Foundation.framework`, and `QuartzCore.framework`; registers real Objective-C subclasses (`IchorNuiFlippedView` & `IchorNuiTarget`) via `objc_allocateClassPair` + `class_addMethod` with native ARM64 Ichor IMPs; instantiates real `NSWindow`, `NSButton`, `NSTextField`, `NSSecureTextField`, `NSTextView`, `NSSwitch`, `NSSlider`, `NSProgressIndicator`, `NSPopUpButton`, `NSTabView`, `NSScrollView`, `NSBox`, `NSMenu`, `NSAlert`, `NSOpenPanel`/`NSSavePanel`, `NSPasteboard`, `NSTimer`, and `NSAppearance` Dark/Light Aqua.
  - **Linux x86-64 & ARM64 ([`ui/backend_linux.ichor`](../ui/backend_linux.ichor))**: Dynamically loads `libgtk-3.so.0`, `libgdk-3.so.0`, `libgobject-2.0.so.0`, and `libglib-2.0.so.0` via `dlopen`/`dlsym`; wires native Ichor C-ABI callbacks through `g_signal_connect_data` and `g_timeout_add`; instantiates real `GtkWindow`, `GtkFixed`, `GtkLabel`, `GtkButton`, `GtkEntry`, `GtkTextView`, `GtkCheckButton`, `GtkSwitch`, `GtkScale`, `GtkProgressBar`, `GtkComboBoxText`, `GtkListBox`, `GtkNotebook`, `GtkScrolledWindow`, `GtkSeparator`, `GtkMenuBar`, `GtkFileChooserDialog`, `GtkClipboard`, and `GtkCssProvider` on both Wayland and X11.
  - **Windows x86-64 ([`ui/backend_windows.ichor`](../ui/backend_windows.ichor))**: Dynamically loads `user32.dll`, `gdi32.dll`, `comctl32.dll`, `dwmapi.dll`, `comdlg32.dll`, and `kernel32.dll` via `LoadLibraryA`/`GetProcAddress`; registers `IchorNuiWindowClass` (`RegisterClassExW`) with a real native Win64 Ichor `WndProc`; converts UTF-8 ↔ UTF-16LE in pure Ichor for full Unicode `CreateWindowExW` controls (`STATIC`, `BUTTON`, `EDIT`, `msctls_trackbar32`, `msctls_progress32`, `COMBOBOX`, `LISTBOX`, `SysTabControl32`), Segoe UI / Consolas fonts, native `CreateMenu`, `MessageBoxW`, `GetOpenFileNameW`/`GetSaveFileNameW`, `OpenClipboard`, and Windows 11 Immersive Dark Mode (`DwmSetWindowAttribute`).
- **Web target (`--target wasm32`)**: Compiler target-overlay resolution automatically resolves `use std.nui` to [`std/nui.wasm32.ichor`](../std/nui.wasm32.ichor), emitting a compact 32-bit binary Native-DOM + CSSOM Flexbox command stream in Wasm32 linear memory and dispatching user events back into Ichor via Wasm `Table` + `call_indirect`. [`ui/web_pack.ichor`](../ui/web_pack.ichor) packages any NUI app into `<app>.wasm` + a zero-framework, zero-`innerHTML` `<app>.html` host loader.

---

## Pure System-Native Widget Matrix

| Widget / API | macOS AppKit | Linux GTK3 | Windows Win32 | Web Wasm32 DOM |
|---|---|---|---|---|
| `ui.window` | `NSWindow` + Dark/Light Aqua | `GtkWindow` + `GtkCssProvider` | `CreateWindowExW` + DWM Dark Mode | Viewport root + CSS custom properties |
| `ui.vstack` / `hstack` / `card` | `IchorNuiFlippedView` + `CALayer` | `GtkFixed` + CSS `.nui-card` | Flexbox solver + `BS_GROUPBOX` | CSS Flexbox (`column`/`row`/`.nui-card`) |
| `ui.tabs` / `tab_page` | `NSTabView` / `NSTabViewItem` | `GtkNotebook` | `SysTabControl32` (`TCM_INSERTITEMW`) | Native tab bar + panel visibility |
| `ui.hsplit` / `vsplit` / `scroll` | Flipped split + `NSScrollView` | Flipped split + `GtkScrolledWindow` | Proportional split layout | CSS Flexbox split + `overflow:auto` |
| `ui.heading` / `label` / `badge` | `NSTextField` (SF Pro / Mono) | `GtkLabel` + Pango/CSS | `STATIC` (Segoe UI / Consolas) | `<h2>` / `<span>` / `.nui-badge` |
| `ui.button` / `primary_button` / `danger_button` | `NSButton` (`bezelColor`) | `GtkButton` (`.suggested`/`.destructive-action`) | `BUTTON` (`BS_PUSHBUTTON`/`BS_DEFPUSHBUTTON`) | `<button type="button">` |
| `ui.input` / `password` / `textarea` | `NSTextField` / `NSSecureTextField` / `NSTextView` | `GtkEntry` / `GtkTextView` | `EDIT` (`ES_PASSWORD`/`ES_MULTILINE`) | `<input type="text|password">` / `<textarea>` |
| `ui.checkbox` / `toggle` | `NSButtonTypeSwitch` / `NSSwitch` | `GtkCheckButton` / `GtkSwitch` | `BUTTON` (`BS_AUTOCHECKBOX`) | `<input type="checkbox">` / `role="switch"` |
| `ui.slider` / `progress` | `NSSlider` / `NSProgressIndicator` | `GtkScale` / `GtkProgressBar` | `msctls_trackbar32` / `msctls_progress32` | `<input type="range">` / `<progress>` |
| `ui.select` / `list` | `NSPopUpButton` / native row list | `GtkComboBoxText` / `GtkListBox` | `COMBOBOX` / `LISTBOX` | `<select>` / `role="listbox"` |
| `ui.menu` / `menu_item` | Native macOS `NSMenu` bar | `GtkMenuBar` + `GtkMenu` | `CreateMenu` + `AppendMenuW` | Native dropdown menu bar |
| `ui.alert` / `open/save_file_dialog` | `NSAlert` / `NSOpenPanel` / `NSSavePanel` | `GtkFileChooserDialog` | `MessageBoxW` / `GetOpenFileNameW` | `window.alert` |
| `ui.clipboard_set` / `get` & `set_timer` | `NSPasteboard` & `NSTimer` | `GtkClipboard` & `g_timeout_add` | `OpenClipboard` (`CF_UNICODETEXT`) & `SetTimer` | `navigator.clipboard` & `setInterval` |
| `ui.state_new` / `bind_i64` / `bind_str` | Reactive state store (auto-patches native controls) | Reactive state store | Reactive state store | Linear-memory reactive store (0 globals) |

---

## Quick Start: Write Once, Run Everywhere

```sh
# 1. Run natively on macOS (AppKit) or Linux (GTK3):
PATH=/nonexistent ./build/ichor build examples/nui_studio.ichor -o build/nui_studio
./build/nui_studio

# 2. Cross-compile standalone native binaries for all desktop platforms (zero LLVM/Clang/MSVC):
PATH=/nonexistent ./build/ichor build --target macos-arm64 examples/nui_studio.ichor -o build/nui_studio.macos-arm64
PATH=/nonexistent ./build/ichor build --target linux-x64   examples/nui_studio.ichor -o build/nui_studio.linux-x64
PATH=/nonexistent ./build/ichor build --target linux-arm64 examples/nui_studio.ichor -o build/nui_studio.linux-arm64
PATH=/nonexistent ./build/ichor build --target windows-x64 examples/nui_studio.ichor -o build/nui_studio.exe

# 3. Package the EXACT SAME source file for WebAssembly (Native Browser DOM):
PATH=/nonexistent ./build/ichor build ui/web_pack.ichor -o build/nui_pack
./build/nui_pack examples/nui_studio.ichor build/nui_studio.wasm build/nui.html "Ichor NUI Studio"

# 4. Run full automated E2E verification & honest benchmark:
ICHOR_NUI_HEADLESS=1 ./build/ichor run tests/nui_test.ichor
./build/ichor run bench/nui_vs_electron.ichor
```

---

## Honest Reproducible Benchmarks (`examples/nui_studio.ichor`)

Measured directly with [`bench/nui_vs_electron.ichor`](../bench/nui_vs_electron.ichor), `/usr/bin/time -l` (macOS), and `/usr/bin/time -v` under `xvfb-run` (Linux):

| Metric | macOS ARM64 (`hq`, Apple Silicon, load 5.8) | Linux x86-64 (`xiaomi-gpu` WSL2, Ubuntu 24.04) | Windows 11 x86-64 (`xiaomi-gpu`, zero MSVC) | Web Wasm32 (Chromium Playwright) | Reference Electron App |
|---|---:|---:|---:|---:|---:|
| **Standalone App Size** | **145 KiB** (`149,021 B`, signed Mach-O) | **93 KiB** (`95,976 B`, ELF64) | **87 KiB** (PE32+ `.exe`) | **11 KiB** `.wasm` + 16 KiB HTML | ~180,000 KiB (**1,200–2,068× larger**) |
| **Cold Compile (`PATH=/nonexistent`)** | **38 ms** | **129 ms** | ~100 ms | **8 ms** (`macOS`) / **11 ms** (`Linux`) | N/A (JS/npm bundle + Electron packager) |
| **1,002-Widget Flexbox Layout Pass** | **32 µs** (31,250 passes/s) | **59 µs** (16,950 passes/s) | Native O(N) SoA | Browser native CSS Flexbox | Browser Blink layout |
| **Peak Footprint / RSS (incl. OS GUI libs)** | **10.45 MiB** footprint (`53.9 MiB` shared AppKit RSS) | **38.3 MiB** RSS (incl. GTK3 shared libs) | Native Win32 | Browser tab | ~180–350 MiB idle RSS |
| **Cold Headless Startup + Full Build** | **110 ms** | **220 ms** (under `xvfb-run`) | Native Win32 | Instant Wasm instantiate | ~800–2,000 ms |
| **Automated Real-Control E2E Verification** | **PASS** (real AppKit `NSWindow`/controls/ObjC IMPs) | **PASS** (real GTK3 under `xvfb-run`) | **PASS** (real Win32 `HWND`s + `WndProc`) | **PASS** (Pure-Ichor Wasm VM + V8 + real Chromium Playwright, 0 errors) | — |

## Honest Current Scope & Limitations

- **Layout parity**: On desktop, `ui/layout.ichor` computes deterministic Flexbox/Split/Tab rects and positions real OS controls (`NSView`, `GtkFixed`, Win32 `MoveWindow`); drag-resizing split dividers interactively and native OS drag-and-drop are not yet wired.
- **Linux toolkit requirement**: The Linux native backend dynamically loads `libgtk-3.so.0` at runtime; if GTK3 or a display server (`DISPLAY`/`WAYLAND_DISPLAY`) is absent, `std.nui` falls back cleanly to headless layout mode without crashing.
- **Wasm32 constraints**: Portable apps that target both native desktop and `--target wasm32` should use `std.nui`'s reactive state store (`ui.state_*`, `ui.str_state_*`, `ui.fmt_*`, `ui.str_*`) and top-level `fn(i64, i64, i64)` event dispatchers (closures and `static mut` remain rejected on `--target wasm32`).
- **Accessibility & IME**: Because every desktop widget is a real OS control (`NSTextField`/`GtkEntry`/`EDIT`, `NSButton`/`GtkButton`/`BUTTON`, etc.) and every Web widget is a semantic HTML element, OS VoiceOver/AT-SPI/UI Automation, HiDPI scaling, and CJK IME come directly from the operating system/browser.
