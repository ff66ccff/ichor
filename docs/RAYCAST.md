# Ichor Raycast — 100% Pure-Ichor Production Floating HUD Launcher & Extension Platform

**A production cross-platform Raycast floating HUD launcher, productivity suite, and 3-tier extension runtime written 100% in pure `.ichor` on top of [`std.nui`](NUI.md) — compiling unchanged with zero Electron, zero Chromium, zero Node.js, zero LLVM, zero Clang, and zero MSVC to native macOS AppKit, Linux GTK3, Windows 11 Win32, AND WebAssembly (Native Browser DOM).**

Live WebAssembly app: **[ichorlang.org/raycast.html](https://ichorlang.org/raycast.html)**

---

## 1:1 Raycast Architecture & Capabilities (`v0.15.0`)

| Layer | Files | Production Capabilities |
|---|---|---|
| **750 × 475 Borderless Frosted-Glass Floating HUD** | [`ui/backend_macos.ichor`](../ui/backend_macos.ichor), [`ui/backend_linux.ichor`](../ui/backend_linux.ichor), [`ui/backend_windows.ichor`](../ui/backend_windows.ichor), [`ui/web_pack.ichor`](../ui/web_pack.ichor) | Exact 3-zone Raycast Navigation Stack (56px borderless transparent search header with `🔍` ↔ `←` morph + animated loading shimmer → dynamic List / 42:58 Split Detail / 8-Column Grid / Form body → 40px action footer with coral emblem, animated Toast HUD, `1px` vertical divider, `↵` primary action & `⌘K` Actions button). Native `NSVisualEffectView` obsidian glass + exact Core Text inline width measurement + real **42-ribbon CoreAnimation `CALayer` Confetti** on macOS, Windows 11 DWM Rounded Corners + Acrylic on Win32, undecorated keep-above HUD on GTK3, and `backdrop-filter: blur(36px)` + spring Navigation Stack animations + live desktop workspace window tiling + `<canvas>` confetti on Web Wasm32. |
| **Global Hotkey, Aliases, `⌘1..9`, Tray & Popover** | [`std/nui.ichor`](../std/nui.ichor), [`std/nui.wasm32.ichor`](../std/nui.wasm32.ichor) | Global `⌥Space` / `Alt+Space` toggle via macOS Carbon `RegisterEventHotKey` (no Accessibility required), Win32 `RegisterHotKey`, and browser global listener; **`⌘1..9` Quick-Select**; **Command Aliases** (`cb`, `em`, `wm`, `ai`, `cal`, `fs`, `st`, `sn`, `ql`, `nt`, `sc`, `dv`, `fc`); `Tab` → Quick AI; macOS `NSStatusBar` menu bar item with live Pomodoro countdown; configurable Hide-on-Blur; compact (390px) vs standard (475px) HUD height; floating `320px` bottom-right **`⌘K` Action Panel Popover** with live action search. |
| **Real Persistence (SQLite WAL / File KV / `localStorage`)** | [`raycast/store.ichor`](../raycast/store.ichor), [`std/nui.ichor`](../std/nui.ichor), [`std/nui.wasm32.ichor`](../std/nui.wasm32.ichor) | Atomic SQLite3 WAL persistence (`~/.ichor-raycast/raycast.db`) on macOS & Linux, persistent UTF-8 KV file (`%USERPROFILE%\.ichor-raycast\kv.dat`) on Windows, and bidirectional `window.localStorage` (`ichor_rc:*`) on Web Wasm32 — persisting Clipboard History, Snippets, Quicklinks, Multi-Note Floating Notes, Calculator History, My Schedule, AI Chat history & endpoint config, Aliases, Frecency counts, Preferences, Installed Extensions, and per-extension `LocalStorage`. |
| **Apps, Window Management, File Search, Schedule & Quick AI** | [`raycast/app.ichor`](../raycast/app.ichor), [`std/nui.ichor`](../std/nui.ichor) | Up to 512 real OS apps with **real `.app` icons** via `NSWorkspace iconForFile:` on macOS, `.desktop` on Linux, Start Menu `.lnk`/`.exe` on Windows; **16 Raycast Window Management layouts** (`AXUIElement` / `SetWindowPos` / EWMH / Web live workspace window); **Quick AI Chat (`Tab`)** wired to real local Ollama or OpenAI-compatible HTTP endpoints (honest setup state when offline); **My Schedule** calendar with 1-click Join Meeting & Create Event form; Spotlight `mdfind`/FS **File Search**; **System Commands** & live **Kill Process**. |
| **Smart Calculator, Currency, World Clock, Date Math & Converters** | [`raycast/calc.ichor`](../raycast/calc.ichor) | Inline 2-column Hero Calculator Card right inside Root Search: math (`+ - * / % ^`, trig/log/exp/sqrt), natural percentages (`20% of 450`, `150 + 15%`), 15-currency converter (`100 usd to cny`, `EUR`, `GBP`, `JPY`, `BTC`, `ETH`), World Clock (`time in tokyo`), **Natural Date Math** (`days until 2027-01-01`, `7 days from now`, `3 hours ago`, `tomorrow`, `yesterday`), Unit Converter, Base Converter, Hex Color Inspector (`#ff6363`), Unix ↔ ISO-8601 Timestamps, and persisted Calculator History. |
| **Clipboard, Snippets, 8-Col Emoji Grid, Quicklinks, Dev Tools, Notes & Focus** | [`raycast/emoji.ichor`](../raycast/emoji.ichor), [`raycast/tools.ichor`](../raycast/tools.ichor), [`raycast/app.ichor`](../raycast/app.ichor) | Split 42/58 **Clipboard History** with type filters (Pinned/Links/Colors/JSON), live 1s OS watcher & metadata card; **Snippets** with `{date}/{time}/{datetime}/{unix}/{uuid}/{clipboard}/{platform}` + Create Snippet Form; **108-item 8-Column Emoji & Symbols Grid** with category filter & Unicode codepoints; **Quicklinks** + Create Form; **11 Developer Tools** (UUID v4, CSPRNG Password, JSON Pretty/Minify/Validate, Base64, URL Codec, NIST-verified SHA-256 / CRC-32 / FNV-1a, 6-format Case Converter, **JWT Decoder**); auto-saved multi-note **Floating Notes**; **Focus Pomodoro** synced to menu bar. |
| **3-Tier Plugin System: Script Commands + Embedded `@raycast/api` JS & JSX Runtime + Store** | [`raycast/plugins.ichor`](../raycast/plugins.ichor) | **Tier 1**: Official Raycast Script Commands (`@raycast.schemaVersion 1`, `@raycast.title`, `@raycast.mode` = `fullOutput`/`compact`/`silent`, `@raycast.argument1`) loaded from `~/.ichor-raycast/scripts/` + Create Script Command form + 5 built-in scripts. **Tier 2**: Sandboxed pure-Ichor `@raycast/api` JS & **declarative JSX (`<List>/<List.Section>/<List.Item>/<Grid>/<Grid.Item>/<Detail>`)** Extension VM (`Raycast.httpGet`, `Raycast.exec`, `if (...)`, `storageGet`/`storageSet`, `{query}`/`{uuid}`/`{unix}`/`{tz:*}`) + **Create Extension** form writing `~/.ichor-raycast/extensions/<slug>/{package.json,index.js}` + in-app **Raycast Store** shipping **10 live extensions** (**GitHub**, **World Clock**, **Color Palette Grid**, **HTTP Status Codes**, **Hacker News**, **Git Workflows**, **Lorem & Mock Data**, **Localhost & Ports**, **Raycast JSX Runtime**, **Host & Net Diagnostics**). |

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

# 3. Package exact same source to WebAssembly (Native Browser DOM + localStorage + zero JS frameworks):
PATH=/nonexistent ./build/ichor build ui/web_pack.ichor -o build/nui_pack
./build/nui_pack raycast/main.ichor build/raycast.wasm build/raycast.html "Raycast — 100% Pure Ichor Native Launcher"

# 4. Run full cross-platform E2E test suite (Native + Pure-Ichor Wasm32 VM):
./build/ichor build tests/raycast_test.ichor -o build/raycast_test && ./build/raycast_test
./build/ichor build --target wasm32 tests/raycast_test.ichor -o build/test_raycast.wasm
./build/wasm_verify --raycast build/test_raycast.wasm
```

---

## Measured Cross-Platform Footprint & Verification (`v0.15.0`)

| Platform | Binary Size | Verification |
|---|---:|---|
| **macOS ARM64 (`mote`, AppKit)** | **856 KiB** (ad-hoc signed Mach-O) | **PASS** (real native AppKit multi-view visual audit + SQLite WAL persistence double-run + `codesign -dv` + cross-host bit-identical SHA-256) |
| **Linux x86-64 (`xiaomi-gpu` WSL2, GTK3)** | **884 KiB** (ELF64) | **PASS** (real GTK3 under `xvfb-run` + SQLite WAL persistence double-run + `nui_test`) |
| **Linux ARM64 (GTK3)** | **899 KiB** (ELF64) | **PASS** (cross-compiled deterministically from pure `.ichor`) |
| **Windows 11 x86-64 (`xiaomi-gpu`, Win32)** | **1,058 KiB** (PE32+ `.exe`) | **PASS** (real non-headless & headless Win32 DWM HUD + persistent KV double-run) |
| **Web Wasm32 (Chromium Native DOM)** | **141 KiB** (`.wasm`) | **PASS** (Node WebAssembly `94821` + Chromium Playwright 1280×800 live operational E2E, `0` console/page errors, `localStorage` verified) |

## Honest Scope Notes

- **Proprietary SaaS & Node/React Store binaries**: Commercial Raycast's closed-source Cloud Sync / Pro AI subscription servers and arbitrary unbundled npm/React TypeScript extensions from `raycast.com/store` require Raycast's private cloud and Node.js/React runtimes; Ichor Raycast instead runs 100% locally with zero Node.js/Electron via its official `@raycast.schemaVersion 1` Script Commands runner and embedded pure-Ichor `@raycast/api` JS Extension VM.
- **macOS Window Management permission**: Moving other applications' windows via `AXUIElement` requires granting Accessibility permission in *System Settings → Privacy & Security → Accessibility* (the app detects missing permission and reports an actionable toast). Global `⌥Space` hotkey uses Carbon `RegisterEventHotKey` and works without Accessibility.
- **Web sandbox**: In `--target wasm32`, Window Management tiles an interactive workspace window behind the translucent HUD, persistence uses `window.localStorage`, and app/URL actions open via `window.open`.
