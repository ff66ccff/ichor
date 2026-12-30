<p align="center">
  <a href="https://ichorlang.org">
    <img src="assets/ichor-logo.png" alt="Ichor" width="100%" />
  </a>
</p>

<p align="center">
  <strong>A zero-GC, self-hosted systems programming language with an Octagon static verifier and zero external toolchain dependencies.</strong>
</p>

<p align="center">
  <a href="https://ichorlang.org">Website</a> ·
  <a href="docs/SPEC.md">Language Spec</a> ·
  <a href="docs/VS_GRACE.md">Benchmarks &amp; Audit</a> ·
  <a href="docs/IVIM.md">ivim (Neovim + FFI)</a> ·
  <a href="docs/BROWSER.md">Browser Engine</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

---

## Overview & Purpose

**Why Ichor?** Modern systems toolchains typically require multi-gigabyte C/C++/LLVM stacks just to compile a binary, and leave memory-safety/effect boundaries either unchecked or split across separate tools. Ichor's goal is to prove that a **single, small, 100% self-hosted systems language** with **zero external toolchain dependencies** (`PATH=/nonexistent`) and **compile-time static verification** can build real, demanding systems software end to end — from a multi-target native compiler and encrypted TLS/database clients to a full Neovim-compatible editor (`ivim`) and web browser engine.

Ichor compiles directly to native **macOS ARM64 (Mach-O with embedded SHA-256 ad-hoc code signature)**, **Linux x86-64 / ARM64 (ELF64)**, **Windows x86-64 (PE32+ `.exe`)**, and **WebAssembly (`wasm32`)** without LLVM, Clang, GCC, MSVC, MinGW, or system linkers (`PATH=/nonexistent` works end-to-end).

- **Self-hosted & pure `.ichor`**: Compiler, SSA MIR inliner/optimizer, ARM64/x86-64/ARMv8-SHA2 encoders, Mach-O/ELF64/PE32+ linkers, Wasm32 emitter, built-in LSP 3.17 server (`ichor lsp`), formatter (`ichor fmt`), zero-DWARF stack traces, runtime, standard library, and test suites are written entirely in `.ichor` (no `.c`, `.go`, `.rs`, `.py`, `.sh`, or `.js` files in the repository).
- **Compile-time verification**: A $2n \times 2n$ Antoine Miné Integer Octagon abstract interpreter checks `requires`/`ensures` contracts, elides proven bounds and divide-by-zero checks, and enforces transitive `with` capabilities (`pure`, `fs.Read`, `fs.Write`, `net.Connect`, `sys.Exec`, `sys.Thread`, `sys.Ffi`).
- **Batteries-included standard library**: Ships pure-Ichor TLS 1.3 (`std/tls.ichor`), HTTPS/HTTP/1.1 (redirects + gzip), SQLite3, PostgreSQL v3 (`SCRAM-SHA-256` + TLS), MySQL v10 (`caching_sha2_password` + TLS), Redis RESP2/3 (+ TLS), native OS threads + HW atomics (`std/thread.ichor`, `std/sync.ichor`), declarative `extern` FFI, RFC 3986 URLs, LZ77+Huffman Deflate/Zlib/Gzip, ReDoS-proof Thompson NFA regex, JSON (RFC 8259), and hardware crypto (20.5× ARM64 SHA-256).

## Quick Start

Unpack your platform's bootstrap seed (requires only `gzip`) and verify the self-hosting fixed point (`Stage-1 == Stage-2`):

```sh
git clone https://github.com/yetone/ichor && cd ichor
mkdir -p build

# Pick macos-arm64, linux-x64, linux-arm64, or windows-x64:
gzip -dc bootstrap/ichor_stage0.macos-arm64.gz > build/ichor_stage0
chmod +x build/ichor_stage0

# Bootstrap and verify Stage-1 == Stage-2 with zero external tools:
PATH=/nonexistent ./build/ichor_stage0 build bootstrap/bootstrap.ichor -o build/bootstrap
PATH=/nonexistent ./build/bootstrap --verify

# Compile, format, test, or start the built-in LSP server:
./build/ichor run examples/octagon_contracts.ichor
./build/ichor build --target windows-x64 tests/windows_native_test.ichor -o win_test.exe
./build/ichor build --target wasm32 examples/wasm_island.ichor -o island.wasm
./build/ichor fmt --check examples/octagon_contracts.ichor
./build/ichor test tests/selfhost_suite.ichor
./build/ichor lsp
```

## Language Snapshot

```rust
enum Scale { Half, Double }

fn safe_div(a: i64, b: i64) -> i64 requires b > 0 { a / b }

fn rescale(s: Scale, x: i64) -> i64 {
    var d: i64 = 1
    let k = match s {
        Scale::Half   => { d = 2; 1 },
        Scale::Double => 2,
    }
    // Octagon abstract interpreter joins both match arms (d >= 1) and proves d > 0:
    safe_div(x * k, d)
}

pub fn main() -> i64 {
    println(rescale(Scale::Half, 84))
    0
}
```

See [`docs/SPEC.md`](docs/SPEC.md) for the full language specification and [`examples/`](examples/) for runnable examples.

## Standard Library & Projects

| Component | Path | Summary |
|---|---|---|
| **Database Clients** | [`std/sqlite.ichor`](std/sqlite.ichor), [`std/pg.ichor`](std/pg.ichor), [`std/mysql.ichor`](std/mysql.ichor), [`std/redis.ichor`](std/redis.ichor) | Runtime-`dlopen` SQLite3 (`with fs.Read, fs.Write`); pure-Ichor PostgreSQL v3 SCRAM-SHA-256 + Extended Query + TLS, MySQL v10 `caching_sha2_password` + TLS, and Redis RESP2/3 + TLS (`with net.Connect`). Tested in CI against live `postgres:16`, `mysql:8.0`, `redis:7`, and `libsqlite3`. |
| **TLS 1.3, HTTPS, Regex &amp; Core** | [`std/tls.ichor`](std/tls.ichor), [`std/http.ichor`](std/http.ichor), [`std/url.ichor`](std/url.ichor), [`std/compress.ichor`](std/compress.ichor), [`std/regex.ichor`](std/regex.ichor), [`std/crypto.ichor`](std/crypto.ichor), [`std/json.ichor`](std/json.ichor) | Pure-Ichor TLS 1.3/1.2 (`X25519`/`AES-GCM`/`ChaCha20-Poly1305`/X.509 DER/RFC 6125), HTTPS + redirects + gzip, RFC 3986 URLs, LZ77+Huffman Deflate/Zlib/Gzip, ReDoS-proof Thompson NFA regex, 20.5× ARM64 HW SHA-256, strict RFC 8259 JSON. |
| **Threads, Atomics &amp; FFI** | [`std/thread.ichor`](std/thread.ichor), [`std/sync.ichor`](std/sync.ichor), `extern "<lib>"` | Native POSIX `pthreads` &amp; Win32 `CreateThread` (incl. capturing closures, `with sys.Thread`), hardware atomics (`LDAR`/`STLR`/`LDAXR`/`STLXR` &amp; `LOCK XADD`/`CMPXCHG`), OS `Mutex`/`RwLock`/`CondVar`/MPMC `Channel`, and declarative `extern` FFI (`with sys.Ffi`). |
| **Tooling &amp; Stack Traces** | [`compiler/lsp.ichor`](compiler/lsp.ichor), [`compiler/fmt.ichor`](compiler/fmt.ichor) | Built-in JSON-RPC 2.0 `ichor lsp` (diagnostics, hover, definition, documentSymbol, completion), idempotent `ichor fmt`, timed multi-file `ichor test`, and zero-DWARF source-mapped runtime stack traces via `panic(msg)` on macOS/Linux/Windows. |
| **Wasm32 UI & Website** | [`std/ui.ichor`](std/ui.ichor), [`site/app.ichor`](site/app.ichor) | Declarative binary-DOM Wasm32 UI library powering [ichorlang.org](https://ichorlang.org). |
| **POSIX OS &amp; Terminal** | [`std/os.ichor`](std/os.ichor) | Capability-gated POSIX terminal raw mode &amp; `TIOCGWINSZ`, `poll`, filesystem (`stat`/`lstat`/`realpath`/`readlink`/`listdir`), pipes, `spawn_argv`, Unix domain sockets (`macos-arm64`, `linux-x64`, `linux-arm64`). |
| **`ivim` Editor** | [`ivim/`](ivim/), [`docs/IVIM.md`](docs/IVIM.md) | 100% pure-Ichor modal editor (`20,214` LOC) with **Neovim v0.13.0 (API Level 15)** parity + **LuaJIT/FFI compatibility layer (`require("ffi")`)**: pure-Ichor Lua 5.1/LuaJIT VM, `ffi.cdef`/`cdata`/`ffi.C.*`, `vim.*` stdlib, Vimscript, **379/379 options**, **169 API functions**, **69/69 UI events**, modal editing + v0.13.0 Multiple Cursors, 24-bit TrueColor TUI, and two-way Msgpack-RPC (`--embed`, `--listen`, `--server --remote*`). Verified **62/62 differentially against official Neovim v0.13.0** and runs real unmodified **`lazy.nvim`** (including `:Lazy` Home & Profile UI). |
| **Web Browser Engine** | [`browser/`](browser/), [`docs/BROWSER.md`](docs/BROWSER.md) | 100% pure-Ichor browser engine (23 modules: TLS 1.3, HTML5 §13.2.5/§13.2.6, CSS4/Flex/Grid/Tables, Wasm Core VM, ECMAScript engine, TrueType CJK, macOS AppKit GUI) — verified blind across full upstream suites: **`html5lib` tokenizer `99.6%` (`7,022/7,050`)**, **WPT `html5lib` tree `90.3%` (`1,783/1,973`)**, **Wasm Core Spec `99.06%` (`16,332/16,487`, 0 crashes)**, **WHATWG URL `99.6%` ASCII (`900/904`)**, **TC39 `test262` `14,414/26,563` (`54.3%`; core built-ins `85.1%`, Math `99.0%`, Boolean `98.0%`, Number `97.3%`, Array `86.0%`, String `84.8%`)**, **Acid1 `97.25%` exact pixel match vs Chrome**, **16/16 live websites**. |

## `ivim` — Pure-Ichor Modal Editor (Neovim v0.13.0 + LuaJIT/FFI)

[`ivim`](docs/IVIM.md) is a standalone modal text editor written in **100% pure `.ichor`** (`20,214` LOC across 17 modules in [`ivim/`](ivim/), 0% C/C++/LuaJIT/libuv/msgpack-c/LLVM) that compiles under `PATH=/nonexistent` in ~0.5 s into a single **1.2–1.6 MB** native executable.

- **Purpose**:
  1. **Real-world systems showcase for Ichor**: Exercises the entire self-hosted language and compiler stack on an interactive, latency-sensitive application — combining a custom Lua 5.1/LuaJIT VM, pure-Ichor LuaJIT FFI layer (`require("ffi")`), Vimscript & regex engines, 24-bit TrueColor TUI compositor, POSIX terminal/socket/subprocess runtime (`std/os.ichor`), and streaming Msgpack-RPC server/client.
  2. **Zero-dependency Neovim ecosystem compatibility**: Preserves **Neovim v0.13.0 (API Level 15)** wire/API parity (**379/379 options**, **169 API functions**, **69/69 UI events**, **62/62 differential tests** against official `NVIM v0.13.0`) plus a pure-Ichor LuaJIT/FFI runtime so real user configs (`~/.config/nvim/init.lua`) and **`lazy.nvim`** (including its interactive `:Lazy` dashboard and FFI `clock_gettime` profiler) run directly out of the box.
- **Build & Run**:

```sh
# Build standalone native ivim binary (~0.5 s, zero external tools)
PATH=/nonexistent ./build/ichor build ivim/main.ichor -o build/ivim

# Open interactively (loads ~/.config/nvim/init.lua & lazy.nvim automatically; try :Lazy)
./build/ivim README.md

# Or download pre-built macOS ARM64 / Linux x86-64 / Linux ARM64 binaries from GitHub Releases (v0.5.1)
```

See [`docs/IVIM.md`](docs/IVIM.md) for architecture, differential parity details, and honest scope boundaries.

<p align="center">
  <a href="https://ichorlang.org">
    <img src="site/poster.jpg" alt="ICHOR [REEL 01] — 4K Constructivist Clockwork Noir Promo Film & Pure-Ichor std.ui Wasm32 Homepage" width="100%" />
  </a>
  <br />
  <sub><a href="https://ichorlang.org"><strong>ichorlang.org — Rendered Directly by <code>std/ui.ichor</code> in WebAssembly</strong></a> · <a href="https://ichorlang.org/ichor_promo.mp4">Direct 4K MP4</a></sub>
</p>

## Verification & Reproducible Builds (`v0.5.2`)

Every commit runs on `ubuntu-latest`, `ubuntu-24.04-arm`, `macos-latest`, and `windows-latest` with zero Clang, LLVM, or MSVC installed:

- **35/35 Soundness & Fuzzing Suite** ([`tests/soundness_audit.ichor`](tests/soundness_audit.ichor)): Anti-cheat mutation tests, strict parser/type/move/capability checks, Wasm32 `f64`/cast VM execution & validation, **211** crash-fuzz cases ([`tests/compiler_fuzz.ichor`](tests/compiler_fuzz.ichor)), **256** differential codegen kernels ([`tests/diff_fuzz.ichor`](tests/diff_fuzz.ichor)), **machine-checkable randomized verifier soundness oracle** ([`tests/verifier_fuzz.ichor`](tests/verifier_fuzz.ichor): 46 crafted exploits + 256 random programs, `0` unsound accepts), live DB/HTTP/HTTPS TLS 1.3 suites, 8-thread HW atomics/Mutex/RwLock/Channel stress tests, declarative `extern` FFI + capability rejection, `ichor lsp`/`fmt`/`test` + source-mapped `panic()` stack traces, HW+scalar SHA-256 parity (`ICHOR_NO_HW_SHA2=1`), and zero-MSVC Windows PE32+ verification.
- **`ivim` (Neovim v0.13.0 + LuaJIT/FFI) & POSIX OS Suite** ([`ivim/test_suite.ichor`](ivim/test_suite.ichor), [`tests/os_runtime_test.ichor`](tests/os_runtime_test.ichor)): 7-layer pure-Ichor CI suite + **62/62 differential oracle parity** against official upstream `NVIM v0.13.0` (379/379 options, 169 APIs, 69/69 UI events, LuaJIT FFI parity, 3-direction live Msgpack-RPC cross-interop, interactive PTY TUI, and live upstream **`lazy.nvim`** verification).
- **18/18 Bit-Exact Benchmarks & Measured ABBA Optimizations**: Adds MIR inlining, loop-invariant `f64` hoisting, per-slot call-crossing register promotion, signed pow2 division strength reduction, and ARMv8.2 Crypto HW SHA-256 on **both macOS ARM64 and Linux ARM64** (Linux ARM64 probes `getauxval(AT_HWCAP) & HWCAP_SHA2` at runtime with automatic scalar fallback; full ABBA tables & honest tradeoffs in [`CHANGELOG.md`](CHANGELOG.md) and [`docs/VS_GRACE.md`](docs/VS_GRACE.md)).
- **4-Platform Cross-Arch Bit-Identical Seeds**: All four `v0.5.2` compiler binaries match bit-for-bit across native macOS ARM64, Linux x86-64, Linux ARM64 (`ubuntu-24.04-arm`), and Windows 11 self-hosting:

| Target | Binary Size | Bootstrap Seed | Verified `v0.5.2` SHA-256 |
|---|---:|---|---|
| **`macos-arm64`** | 1,223,561 B | [`bootstrap/ichor_stage0.macos-arm64.gz`](bootstrap/ichor_stage0.macos-arm64.gz) | `acfc6ff2d38c0f7f74c7e9056ae013bf9478375b1421d3541b898ec932a930f0` |
| **`linux-x64`** | 1,707,936 B | [`bootstrap/ichor_stage0.linux-x64.gz`](bootstrap/ichor_stage0.linux-x64.gz) | `c094073abe38b9e3cabcca65b1300cf92ebb1400a53750921e4b2d2013ef6ca1` |
| **`linux-arm64`** | 1,249,184 B | [`bootstrap/ichor_stage0.linux-arm64.gz`](bootstrap/ichor_stage0.linux-arm64.gz) | `24daeae75b71ef7d45a7fdf0007ba6564b82aad29df3b2d5efe32d462a27e761` |
| **`windows-x64`** | 1,611,264 B | [`bootstrap/ichor_stage0.windows-x64.gz`](bootstrap/ichor_stage0.windows-x64.gz) | `bab8e47800631095cc94924d9e9fd00c7ef6bdb5692fbe33259b76783a5660d2` |

## Current Scope & Limitations

- Native OS threads + hardware atomics + `Mutex`/`RwLock`/`CondVar`/`Channel` are implemented (`with sys.Thread`), while `async`/`await` coroutines and a package registry/manager are not yet built.
- Lexical escape-aware RAII + `take` move checking rather than a full Rust lifetime borrow checker (and no static `Send`/`Sync` race-freedom proof yet).
- Zero-DWARF source-mapped stack traces (`fn (file:line)`) work natively on macOS, Linux, and Windows, while full DWARF/PDB debugger stepping (`lldb`/`gdb`/`windbg` line tables) is not yet emitted.
- Wasm32 target supports `i64`/`f64`/`str`/structs/linear memory (not `Vec`/`Bytes`/closures/`match`, which are rejected at compile time).
- Hardware ARMv8.2 Crypto SHA-256 is enabled on **both `macos-arm64` and `linux-arm64`** (Linux ARM64 probes `getauxval(AT_HWCAP) & HWCAP_SHA2` at runtime for zero-`SIGILL` fallback on ARMv8.0 CPUs; set `ICHOR_NO_HW_SHA2=1` to force scalar fallback). x86-64 uses portable scalar SHA-256. On Linux hosts with THP `madvise`, `>= 2 MiB` heap buffers hint `MADV_HUGEPAGE` (set `ICHOR_NO_THP=1` to opt out).

## License

[MIT](LICENSE)
