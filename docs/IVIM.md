# `ivim` — 100% Pure-Ichor Modal Editor (Neovim v0.13.0 API Level 15 + LuaJIT/FFI)

**`ivim`** is a complete, standalone modal text editor written in **100% pure `.ichor`** (`20,214` LOC across 17 modules in `ivim/`, plus `std/os.ichor` POSIX terminal/filesystem/process/socket bindings). It implements **Neovim v0.13.0 (API Level 15)** compatibility alongside a **100% pure-Ichor LuaJIT/FFI runtime (`require("ffi")`)** so real-world plugin managers like **`lazy.nvim`** — including its live `:Lazy` floating dashboard and FFI `clock_gettime` profiling — run directly with zero C, zero C++, zero LuaJIT binary, zero libuv, zero msgpack-c, zero Clang, and zero LLVM.

Builds directly under `PATH=/nonexistent` into a standalone native executable:
- **macOS ARM64**: `1.23 MiB` (`1,289,655 B`)
- **Linux x86-64**: `1.57 MiB` (`1,643,136 B`)
- **Linux ARM64**: `1.25 MiB` (`1,315,440 B`)

---

## Purpose & Design Goals

1. **Full-stack proof of Ichor's systems capability**: Demonstrate that a 100% pure-`.ichor`, zero-LLVM, zero-C codebase can build and sustain a large (~20k LOC), latency-sensitive interactive editor with an embedded Lua 5.1/LuaJIT + FFI VM, Vimscript engine, regex/glob matchers, TrueColor terminal compositor, and two-way Msgpack-RPC server/client.
2. **Practical, zero-dependency Neovim compatibility**: Provide a tiny (~1.2–1.6 MB), sub-second-compile drop-in modal editor that speaks **Neovim v0.13.0 API Level 15**, passes **62/62 differential checks** against official upstream Neovim, and runs real-world Lua configs and **`lazy.nvim`** (including `:Lazy` Home & Profile UI) without shipping C, libuv, msgpack-c, or LuaJIT.

---

## Build & Run

```sh
# Build standalone native ivim executable (0% Clang, 0% LLVM, PATH=/nonexistent)
PATH=/nonexistent ./build/ichor build ivim/main.ichor -o build/ivim

# Interactive 24-bit TrueColor TUI editor (loads ~/.config/nvim/init.lua & lazy.nvim automatically)
./build/ivim path/to/file.ichor

# CLI parity with Neovim v0.13.0
./build/ivim --version
./build/ivim --api-info
./build/ivim -l script.lua arg1 arg2
./build/ivim -es file.txt < commands.vim
./build/ivim --headless --clean -c 'lua local ffi = require("ffi"); print(ffi.os, ffi.arch, vim.version().minor)' -c 'qa!'
./build/ivim --embed --clean
./build/ivim --headless --clean --listen /tmp/ivim.sock
./build/ivim --server /tmp/ivim.sock --remote-expr 'has("nvim-0.13")'
```

---

## Architecture (`ivim/` — 20,214 LOC Pure Ichor)

| Module | LOC | Responsibility |
|---|---:|---|
| [`ivim/val.ichor`](../ivim/val.ichor) | 905 | Universal dynamic value pool (`nil`, `vim.NIL`, `bool`, `int`, `float`, `str`, `blob`, `table`, `func`, `ext`, `thread`), O(1) hash Lua tables with metatables & ordered iteration, `deepcopy`, `deep_equal`, `inspect`, RFC 8259 JSON codec |
| [`ivim/utf8.ichor`](../ivim/utf8.ichor) | 501 | UTF-8 codec, East Asian / CJK / Emoji display width (`strwidth`, `strchars`, `str_utfindex`, `str_byteindex`), full `replace_termcodes` / `keytrans`, VT100/xterm/CSI/SS3/Kitty-CSI-u terminal input decoder |
| [`ivim/mpack.ichor`](../ivim/mpack.ichor) | 453 | Full MessagePack binary encoder & incremental streaming decoder (`fixint..int64`, `float32/64`, `str`, `bin`, `array`, `map`, Neovim Ext `0=Buffer, 1=Window, 2=Tabpage`, v0.13.0 `"<Lua N>"` hint strings, Msgpack-RPC framing) |
| [`ivim/regex.ichor`](../ivim/regex.ichor) | 939 | Vim Regex engine (`\m \M \v \V \c \C`, `\zs`/`\ze`, groups, backrefs, `\U\u\L\l\E` substitution), Lua 5.1 Pattern engine (`%a..%z`, `%bxy`, `%f[set]`, captures), Glob matcher (`* ? ** {a,b}`) |
| [`ivim/options.ichor`](../ivim/options.ichor) | 667 | All **379 official Neovim v0.13.0 options** (exact names, shortnames, types, scopes including v0.13.0 tab-local `cmdheight`, `global_local`, defaults, v0.13.0 `~`/`$ENV` expansion & `set`/`append`/`prepend`/`remove` operations) |
| [`ivim/state.ichor`](../ivim/state.ichor) | 3,012 | Buffers (1-based), branching Undo Tree with Insert-session undo coalescing, Windows (1000-based) + splits + floats + v0.13.0 `nvim_win_resize`, Tabpages, v0.13.0 Multiple Cursors, Registers, Marks, Jumps, Namespaces, Extmarks, Highlights + NvimDark palette + v0.13.0 `Dimmed`/`StatusLineRemote`, Keymaps, Autocmds/Augroups, User Commands, Quickfix, Folds, Myers/LCS Diff, Channels/Jobs + v0.13.0 `trust`/`detach`, `stdpath()` + `VIMRUNTIME`, interactive `ui_list()`, Popupmenu |
| [`ivim/lua_parse.ichor`](../ivim/lua_parse.ichor) | 838 | Complete Lua 5.1 / LuaJIT lexer & recursive-descent + Pratt AST parser (long strings `[[...]]`/`[=[...]=]`, hex/sci numbers, `goto`/`::label::`, varargs, closures, multi-assign, method sugar) |
| [`ivim/lua_vm.ichor`](../ivim/lua_vm.ichor) | 2,437 | Full Lua 5.1 / LuaJIT interpreter: lexical closures & mutable upvalues, nil-preserving varargs, multi-return values, full metatables (`__index`, `__newindex`, `__call`, `__tostring`, `__tonumber`, `__len`, `__concat`, arithmetic & comparison), `pcall`/`xpcall`/`error` with source-tracked stack frames, `debug.getinfo(level_or_fn, what)` (`@filepath`), real `package.loaders` / `package.searchers` dispatch in `require()`, `coroutine.running()`, `jit.*` (`version`, `os`, `arch`, `status`, `on`, `off`), `_G`, `string`, `table`, `math`, LuaJIT `bit`, `os`, `io` |
| [`ivim/ffi.ichor`](../ivim/ffi.ichor) | 1,025 | **100% Pure-Ichor LuaJIT FFI compatibility layer (`require("ffi")`)**: C declaration parser (`ffi.cdef`: typedefs, structs, unions, enums, function pointers, pointers, fixed & VLA arrays `T[N]`/`T[?]` with exact LP64 ABI sizes & field offsets), mutable byte-arena `cdata` handles (`type(x) == "cdata"`, 0-based indexing, pointer/array auto-deref, `ffi.new`, `ffi.typeof`, `ffi.cast`, `ffi.sizeof`, `ffi.alignof`, `ffi.offsetof`, `ffi.istype`, `ffi.metatype`, `ffi.string`, `ffi.copy`, `ffi.fill`, `ffi.gc`, `ffi.errno`, `ffi.abi`, `ffi.load`), and live native POSIX/libc `ffi.C.*` dispatch (`clock_gettime`, `gettimeofday`, `getpid`, `isatty`, `getenv`, `access`, `unlink`, `strlen`, `strcmp`, `strncmp`, `memcpy`, `memmove`, `memset`, `memcmp`, `malloc`, `calloc`, `free`, `strerror`) |
| [`ivim/api_core.ichor`](../ivim/api_core.ichor) | 1,886 | Exact Neovim v0.13.0 `nvim_get_api_info()` (API level 15, 169 API functions, 69 UI events), real `nvim_get_runtime_file()`, core `nvim_*` API dispatch, 160+ built-in Vimscript `vim.fn.*` functions (incl. semver `has("nvim-X.Y.Z")`, `globpath`, `winsaveview`/`winrestview`, `bufadd`), `%=` right-aligned statusline evaluator |
| [`ivim/normal.ichor`](../ivim/normal.ichor) | 1,513 | Complete modal editing engine: Normal, Insert, Replace, Visual, Visual-Line, Visual-Block (`I`/`A`/`d`/`y`), motions, text objects (`iw`/`aw`/`i"`/`a"`/`i(`/ `a(`/ `i[`/`i{`/`ip`...), operators (`d`/`c`/`y`/`>`/`<`/`gu`/`gU`/`g~`/`gc`/`gcc`), macros (`q`/`@`/`@@`), `<C-a>`/`<C-x>`, `<C-w>`, multi-key keymaps (`<leader>` + Lua callbacks + `expr`), v0.13.0 Multiple Cursors (`Q`/`v_Q`/`gQ`/`q=`/`zq`/`<C-l>`) |
| [`ivim/vimscript.ichor`](../ivim/vimscript.ichor) | 1,789 | Full Vimscript expression evaluator (`->` pipe, lists/dicts/slices, `&opt`, `$ENV`, `@reg`, scopes), inline `|` command splitting, control flow (`:if`/`:while`/`:for`/`:try`/`:catch`/`:finally`/`:function!`/`:lua << EOF`), and 130+ Ex commands (`:s`, `:g`, `:v`, `:sort`, `:set`, `:map`, scoped `:autocmd!`, `:com`, `:hi`, `:e`, `:w`, `:q`, `:sp`, `:vsp`, `:wincmd`, `:nohl`, `:reg`, `:marks`, `:help`, `:checkhealth`, `:runtime`, `:tabnew`, `:bcd`) |
| [`ivim/engine.ichor`](../ivim/engine.ichor) | 2,117 | Unified API Level 15 dispatcher, isolated autocmd & multi-wave `vim.schedule` runner, complete `vim.*` Lua stdlib (`vim.api`, `vim.fn`, `vim.o`/`go`/`bo`/`wo`/`opt` with comma-list `:get()`, `vim.g`/`b`/`w`/`t`/`v`/`env`, `vim.cmd`, `vim.keymap`, `vim.fs`, `vim.json`, `vim.mpack`, `vim.base64`, `vim.diff`, `vim.regex`, `vim.glob`, `vim.text`, `vim.iter`, `vim.ringbuf`, `vim.tbl_*`, `vim.list_*`, `vim.version`, `vim.system`, `vim.validate` with shorthand types, `vim.filetype`, `vim.health`, `vim.secure`, `vim.F`, real `vim.loader.find()`, `vim.uv`/`vim.loop`/`require("luv")` with `fs_scandir`/`fs_open`/`fs_read`/`fs_write`/`fs_close`/`fs_fstat`/`new_timer`/`new_check`/`new_pipe`/`spawn`, `vim.diagnostic`, `vim.lsp`, `vim.treesitter` + preloaded `vim.*` modules, `vim.snippet`, `vim.hl`, `vim.ui`, `vim.pack`, `vim.async`) |
| [`ivim/ui.ichor`](../ivim/ui.ichor) | 915 | 2D screen grid compositor with double-buffered diffing, split/float rendering with borders/titles, line numbers, signcolumn, extmarks/virt_text, built-in multi-language syntax highlighter, visual/hlsearch/multicursor highlights, tabline/statusline/popupmenu/cmdline, 24-bit TrueColor synchronized ANSI TUI renderer (`ESC[?1049h`, `ESC[?2026h`, DECSCUSR, SGR mouse, bracketed paste), and UI RPC `redraw` event emitter |
| [`ivim/rpc.ichor`](../ivim/rpc.ichor) | 325 | Streaming Msgpack-RPC server & client over stdin/stdout (`--embed`), Unix domain sockets & TCP (`--listen`, `--server`, `--remote*`), Neovim Ext handle wire encoding, v0.13.0 `nvim_chan_set({trust=false})` enforcement, UI `redraw` notifications |
| [`ivim/main.ichor`](../ivim/main.ichor) | 480 | Complete Neovim v0.13.0 CLI parser, startup lifecycle (`--cmd`, `init.lua`/`init.vim`, files/`-`/`-o`/`-O`/`-p`/`-d`, `VimEnter` + `v:vim_did_enter`, `-c`/`+`, `UIEnter`, `-s`, `--startuptime`), `-l` (including `-l -`), `-es`, `--headless`, `--embed`, `--listen`, `--server`, interactive raw-mode TUI loop with SGR mouse & scheduled tick flushing |
| [`ivim/test_suite.ichor`](../ivim/test_suite.ichor) | 412 | Pure-Ichor 7-layer CI conformance suite including LuaJIT/FFI + `lazy.nvim` runtime parity (wired into `tests/run_all.ichor`) |

---

## Verified Parity & Real-World `lazy.nvim` Testing

- **62/62 Differential Oracle Parity Against Official Neovim v0.13.0**:
  - **35/35** core differential suites (`--api-info` decoded by upstream Neovim's `vim.mpack.decode`, **379/379** options exact schema match, **169** API functions / **69/69** UI events, 3-direction live Msgpack-RPC cross-interop, interactive PTY TUI).
  - **26/26** deep stress suites (Lua VM, Vimscript, regex, modal motions, macros, text objects, diff, extmarks, LSP, diagnostics).
  - **1/1** LuaJIT FFI differential oracle (`ffi.cdef`, `struct timespec` / `nanotime[?]`, `ffi.sizeof`, `ffi.offsetof`, `ffi.istype`, `ffi.C.clock_gettime`, `ffi.C.getpid`, `ffi.copy`/`ffi.string`, `debug.getinfo`, `require("luv") == vim.uv` — **bit-for-bit identical output** to official Neovim v0.13.0's LuaJIT).
- **Live Upstream `lazy.nvim` Verification (Unmodified `~/.local/share/nvim/lazy/lazy.nvim`)**:
  - Standalone `lazy.setup({ { "folke/lazy.nvim" } })` reaches `LazyDone` in **34 ms** with `real_cputime = true` via `ffi.C.clock_gettime`, registers `:Lazy`, and renders the interactive `:Lazy` floating dashboard in a real 100×30 PTY.
  - Real multi-plugin `~/.config/nvim/init.lua` discovers **104–116 plugins**, loads **60 real upstream plugins** across `start` / `VimEnter` / `VeryLazy` (including `lazy.nvim`, `nvim-lspconfig`, `LuaSnip`, `mason.nvim`, `nvim-treesitter`, `codecompanion.nvim`, `avante.nvim`, `ChatGPT.nvim`, `which-key.nvim`, `nvim-cmp`, `nvim-tree.lua`, `diffview.nvim`, `plenary.nvim`, `dashboard-nvim`, `dressing.nvim`, `edgy.nvim`), opens `:Lazy` Home interactively in a real PTY, switches to `:Lazy` Profile (`P`) showing real FFI `clock_gettime` timings (`LazyStart`, `LazyDone`, `UIEnter`), and closes cleanly on `q` / `:qa!`.
- **CI Integration**: Wired directly into [`tests/run_all.ichor`](../tests/run_all.ichor) (Step 9: `tests/os_runtime_test.ichor`, `ivim/test_suite.ichor`, and `build/ivim` CLI + `require("ffi")` verification) on both `ubuntu-latest` and `macos-latest` with zero external toolchain.

### Honest Scope Boundaries

- **Pure-Ichor LuaJIT FFI vs Arbitrary Native `.dylib`/`.so` C Libraries**: `ivim/ffi.ichor` implements the LuaJIT FFI type system, LP64 struct/union/array/VLA memory layout, `cdata` semantics, and a curated live POSIX/libc `ffi.C` surface (`clock_gettime`, `gettimeofday`, `getpid`, `isatty`, `getenv`, `access`, `unlink`, `str*`, `mem*`, `malloc`/`calloc`/`free`, `strerror`) — which covers `lazy.nvim` and standard POSIX FFI usage with zero C dependencies. Third-party plugins that `ffi.load` arbitrary external C shared libraries (such as `libsqlite3` via `sqlite.lua` C callbacks or compiled `.so` Tree-sitter C grammar parsers) or expect native C coroutine yields across arbitrary C frames remain outside the pure-Ichor zero-C boundary.
- **Single-Threaded Event Loop**: Uses non-blocking `poll(2)` multiplexing across TTY stdin, Msgpack-RPC sockets, and child subprocess pipes (`vim.system` / LSP stdio transport).
