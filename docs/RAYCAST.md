# Ichor Raycast — 100% Pure-Ichor Cross-Platform Native Launcher & Productivity Suite

**A full-featured Raycast launcher & developer productivity application written 100% in pure `.ichor` on top of [`std.nui`](NUI.md) — compiling unchanged with zero Electron, zero Chromium, zero Node.js, zero LLVM, zero Clang, and zero MSVC to native macOS AppKit, Linux GTK3, Windows Win32, AND WebAssembly (Native Browser DOM).**

Live WebAssembly demo: **[ichorlang.org/raycast.html](https://ichorlang.org/raycast.html)**

---

## Feature Suite (100% Pure `.ichor`, Zero External Libraries)

| Module | File | Capabilities |
|---|---|---|
| **Root Command Palette & App Launcher** | [`raycast/app.ichor`](../raycast/app.ichor), [`raycast/main.ichor`](../raycast/main.ichor) | Spotlight search bar with live fuzzy ranking (exact / prefix / word-boundary / acronym / streak), full keyboard navigation (`↑` / `↓` / `↵` / `Esc` / `⌘K` or `Ctrl+K`), category filters (`All`, `Apps`, `Commands`, `Snippets`, `Quicklinks`, `System`), split live preview & action panel, native OS menu bar, Dark/Light native appearance toggle, and real OS application discovery (`ui.discover_apps` scanning macOS `/Applications` + `/System/Applications`, Linux `/usr/share/applications/*.desktop`, Windows system apps, and Web apps on Wasm32). |
| **Smart Calculator & Converters** | [`raycast/calc.ichor`](../raycast/calc.ichor) | Recursive-descent math engine (`+ - * / % ^`, parentheses, `sqrt`, `abs`, `sin`, `cos`, `tan`, `ln`, `log`, `exp`, `floor`, `ceil`, `round`, `pi`, `tau`, `e`), natural percentages (`20% of 450`, `150 + 15%`, `200 - 25%`), Unit Converter (Length, Mass, Temperature, Digital Data, Time — e.g. `100 c to f`, `5 km to mi`, `2 kib to b`), Base Converter (`255 to hex`, `42 to bin`, `0xff`, `0b101010`, `64 to oct`), Hex Color Inspector (`#2563eb` → RGB, HSL, luminance, WCAG text contrast hint, complementary color), and Unix Timestamp ↔ UTC ISO-8601 Date Converter (`now`, `1700000000`, `2026-12-31`). |
| **Clipboard History Manager** | [`raycast/app.ichor`](../raycast/app.ichor) | Searchable clipboard history with deduplication, one-line list preview + full multi-line viewer, live word/line/char stats + UTC timestamp, Pin/Unpin (pinned items stay at top and survive Clear Unpinned), Capture live OS clipboard, Copy Back, Delete, and automatic 1-second desktop clipboard watcher (`NSPasteboard` / `GtkClipboard` / Win32 `CF_UNICODETEXT`). |
| **Dynamic Snippets Manager** | [`raycast/tools.ichor`](../raycast/tools.ichor), [`raycast/app.ichor`](../raycast/app.ichor) | Pre-loaded developer snippets (`!date`, `!dt`, `!uuid`, `!pr`, `!sign`, `!clip`, `!sql`) plus inline create/delete with live expansion of Raycast dynamic placeholders: `{date}`, `{time}`, `{datetime}`, `{unix}`, `{uuid}`, `{clipboard}`, and `{platform}`. |
| **Developer Tools Workbench** | [`raycast/tools.ichor`](../raycast/tools.ichor) | 11 built-in tools: RFC 4122 UUID v4 generator, configurable cryptographic Password Generator (length slider 8–48 + `A-Z`/`0-9`/`!@#` toggles), JSON Pretty-Print & Validator (balanced `{}`/`[]` nesting & string checks), JSON Minifier, RFC 4648 Base64 Encode/Decode, RFC 3986 URL Encode/Decode, Hash Suite (pure-Ichor FIPS 180-4 SHA-256 + IEEE CRC-32 + 64-bit FNV-1a), 6-format Case Converter (`camelCase`, `PascalCase`, `snake_case`, `kebab-case`, `UPPER_SNAKE`, `Title Case`), and Smart Inspector. |
| **Quicklinks & Web Search** | [`raycast/tools.ichor`](../raycast/tools.ichor), [`raycast/app.ichor`](../raycast/app.ichor) | 8 pre-loaded quicklinks (Google, GitHub, MDN, Stack Overflow, Wikipedia, YouTube, Hacker News, Ichor Portal), custom quicklink creation, live `{query}` RFC 3986 URL interpolation, dynamic launcher fallback search, and native browser launch (`open` / `xdg-open` / `cmd /c start` / `window.open`). |
| **Focus Timer & Floating Notes** | [`raycast/app.ichor`](../raycast/app.ichor) | Real OS timer-driven Pomodoro countdown (`25m Focus`, `5m Break`, `15m Long`, Start/Pause/Reset, progress bar, completed session counter) alongside a Floating Notes scratchpad with live word/line/char stats, one-click UTC timestamp insertion, and clipboard integration. |

---

## Build & Run Everywhere (Single Unchanged Pure-`.ichor` Source)

```sh
# 1. Native desktop binary on macOS (AppKit) or Linux (GTK3) with zero external tools:
PATH=/nonexistent ./build/ichor build raycast/main.ichor -o build/raycast
./build/raycast

# 2. Cross-compile all 4 desktop binaries from any host (zero LLVM/Clang/MSVC):
PATH=/nonexistent ./build/ichor build --target macos-arm64 raycast/main.ichor -o build/raycast-darwin-arm64
PATH=/nonexistent ./build/ichor build --target linux-x64   raycast/main.ichor -o build/raycast-linux-x64
PATH=/nonexistent ./build/ichor build --target linux-arm64 raycast/main.ichor -o build/raycast-linux-arm64
PATH=/nonexistent ./build/ichor build --target windows-x64 raycast/main.ichor -o build/raycast-windows-x64.exe

# 3. Package exact same source to WebAssembly (Native Browser DOM + zero JS frameworks):
PATH=/nonexistent ./build/ichor build ui/web_pack.ichor -o build/nui_pack
./build/nui_pack raycast/main.ichor build/raycast.wasm build/raycast.html "Raycast — 100% Pure Ichor Native Launcher"

# 4. Run full cross-platform E2E test suite (Native + Pure-Ichor Wasm32 VM):
./build/ichor build tests/raycast_test.ichor -o build/raycast_test && ./build/raycast_test
./build/ichor build --target wasm32 tests/raycast_test.ichor -o build/test_raycast.wasm
./build/wasm_verify --raycast build/test_raycast.wasm
```

---

## Measured Cross-Platform Footprint & Verification

| Platform | Binary Size | Cold Compile (`PATH=/nonexistent`) | Measured E2E Runtime & Memory | Verification |
|---|---:|---:|---|---|
| **macOS ARM64 (`hq`, AppKit)** | **258.6 KiB** (`264,759 B`, ad-hoc signed Mach-O) | **65.4 ms** | `0.78 s`, **40.4 MiB** peak footprint (real Cocoa + `122` `.app` bundles indexed) | **PASS** (real non-headless AppKit + `codesign -dv`) |
| **Linux x86-64 (`xiaomi-gpu` WSL2, GTK3)** | **233.9 KiB** (`239,552 B`, ELF64) | **63.1 ms** | `0.21 s`, **27.7 MiB** RSS (real X11/GTK3 + `207` `.desktop` files indexed) | **PASS** (real GTK3 under `xvfb-run` + full 11/11 `run_all`) |
| **Linux ARM64 (GTK3)** | **257.9 KiB** (`264,104 B`, ELF64) | **72.5 ms** | Native ELF64 ARM64 | **PASS** (CI `ubuntu-24.04-arm` full 11/11 `run_all`) |
| **Windows 11 x86-64 (`xiaomi-gpu`, Win32)** | **214.5 KiB** (`219,648 B`, PE32+ `.exe`) | **62.3 ms** | Native Win32 `HWND` + `WndProc` (0% MSVC) | **PASS** (real non-headless & headless Win32) |
| **Web Wasm32 (Chromium Native DOM)** | **62.7 KiB** (`64,248 B` `.wasm`) | **15.6 ms** | 4 MiB linear memory, 0 JS frameworks | **PASS** (Pure-Ichor Wasm32 VM `94821` + V8 `94821` + Chromium Playwright 11/11 flows, 0 errors) |

## Honest Current Scope & Limitations

- **Global system-wide hotkey (`⌥Space`) & window tiling**: Because `std.nui` focuses on portable cross-platform native windows without requesting macOS Accessibility / Input Monitoring privileges, Raycast runs as a standard native desktop window (with `⌘K` / `Ctrl+K` / `↑` / `↓` / `↵` / `Esc` inside the command bar) rather than registering a global OS hotkey daemon or manipulating other apps' windows.
- **Session persistence**: Clipboard history, newly created snippets, and custom quicklinks live in memory for the current session (built-in defaults reload cleanly on restart).
- **Web sandbox**: In `--target wasm32`, `ui.launch_app` and `ui.open_url` open URLs via `window.open(..., '_blank', 'noopener')` and `ui.discover_apps` indexes built-in web applications rather than local OS binaries.
