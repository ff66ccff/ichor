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
  <a href="docs/NEOVIM.md">Neovim v0.13.0</a> ·
  <a href="docs/BROWSER.md">Browser Engine</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

---

## Overview

Ichor compiles directly to native **macOS ARM64 (Mach-O with embedded SHA-256 ad-hoc code signature)**, **Linux x86-64 / ARM64 (ELF64)**, and **WebAssembly (`wasm32`)** without LLVM, Clang, GCC, or system linkers (`PATH=/nonexistent` works end-to-end).

- **Self-hosted & pure `.ichor`**: Compiler, SSA MIR optimizer, ARM64/x86-64 encoders, Mach-O/ELF64 linkers, Wasm32 emitter, runtime, standard library, and test suites are written entirely in `.ichor` (no `.c`, `.go`, `.rs`, `.py`, `.sh`, or `.js` files in the repository).
- **Compile-time verification**: A $2n \times 2n$ Antoine Miné Integer Octagon abstract interpreter checks `requires`/`ensures` contracts, elides proven bounds and divide-by-zero checks, and enforces transitive `with` capabilities (`pure`, `fs.Read`, `fs.Write`, `net.Connect`, `sys.Exec`).
- **Batteries-included standard library**: Ships pure-Ichor clients for SQLite3, PostgreSQL v3 (`SCRAM-SHA-256`), MySQL v10 (`caching_sha2_password`), Redis RESP2/3, HTTP/1.1, JSON (RFC 8259), and crypto.

## Quick Start

Unpack your platform's bootstrap seed (requires only `gzip`) and verify the self-hosting fixed point (`Stage-1 == Stage-2`):

```sh
git clone https://github.com/yetone/ichor && cd ichor
mkdir -p build

# Pick macos-arm64, linux-x64, or linux-arm64:
gzip -dc bootstrap/ichor_stage0.macos-arm64.gz > build/ichor_stage0
chmod +x build/ichor_stage0

# Bootstrap and verify Stage-1 == Stage-2 with zero external tools:
PATH=/nonexistent ./build/ichor_stage0 build bootstrap/bootstrap.ichor -o build/bootstrap
PATH=/nonexistent ./build/bootstrap --verify

# Compile and run a program:
./build/ichor run examples/octagon_contracts.ichor
./build/ichor build --target wasm32 examples/wasm_island.ichor -o island.wasm
./build/ichor test tests/selfhost_suite.ichor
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
| **Database Clients** | [`std/sqlite.ichor`](std/sqlite.ichor), [`std/pg.ichor`](std/pg.ichor), [`std/mysql.ichor`](std/mysql.ichor), [`std/redis.ichor`](std/redis.ichor) | Runtime-`dlopen` SQLite3 (`with fs.Read, fs.Write`); pure-Ichor PostgreSQL v3 SCRAM-SHA-256 + Extended Query, MySQL v10 `caching_sha2_password`, and Redis RESP2/3 (`with net.Connect`). Tested in CI against live `postgres:16`, `mysql:8.0`, `redis:7`, and `libsqlite3`. |
| **HTTP, Net & Crypto** | [`std/http.ichor`](std/http.ichor), [`std/net.ichor`](std/net.ichor), [`std/crypto.ichor`](std/crypto.ichor), [`std/json.ichor`](std/json.ichor) | HTTP/1.1 client & server (chunked encoding), POSIX TCP sockets, SHA-256/HMAC/PBKDF2/SHA-1/MD5/CSPRNG, strict RFC 8259 JSON parser. |
| **Wasm32 UI & Website** | [`std/ui.ichor`](std/ui.ichor), [`site/app.ichor`](site/app.ichor) | Declarative binary-DOM Wasm32 UI library powering [ichorlang.org](https://ichorlang.org). |
| **POSIX OS &amp; Terminal** | [`std/os.ichor`](std/os.ichor) | Capability-gated POSIX terminal raw mode &amp; `TIOCGWINSZ`, `poll`, filesystem (`stat`/`lstat`/`realpath`/`readlink`/`listdir`), pipes, `spawn_argv`, Unix domain sockets (`macos-arm64`, `linux-x64`, `linux-arm64`). |
| **Neovim v0.13.0** | [`nvim/`](nvim/), [`docs/NEOVIM.md`](docs/NEOVIM.md) | 100% pure-Ichor Neovim v0.13.0 (API Level 15, `17,783` LOC): pure-Ichor Lua 5.1/LuaJIT VM, `vim.*` stdlib, Vimscript, **379/379 options**, **169 API functions**, **69/69 UI events**, modal editing + v0.13.0 Multiple Cursors, 24-bit TrueColor TUI, and two-way Msgpack-RPC (`--embed`, `--listen`, `--server --remote*`) verified **61/61 differentially against official Neovim v0.13.0**. |
| **Web Browser Engine** | [`browser/`](browser/), [`docs/BROWSER.md`](docs/BROWSER.md) | Pure-Ichor browser engine (TLS 1.3, HTML5, CSS4/Flex/Grid/Tables, JS/Wasm32 VM, TrueType CJK, macOS AppKit GUI). |

<p align="center">
  <a href="https://ichorlang.org">
    <img src="site/poster.jpg" alt="ICHOR [REEL 01] — 4K Constructivist Clockwork Noir Promo Film & Pure-Ichor std.ui Wasm32 Homepage" width="100%" />
  </a>
  <br />
  <sub><a href="https://ichorlang.org"><strong>ichorlang.org — Rendered Directly by <code>std/ui.ichor</code> in WebAssembly</strong></a> · <a href="https://ichorlang.org/ichor_promo.mp4">Direct 4K MP4</a></sub>
</p>

## Verification & Reproducible Builds (`v0.4.0`)

Every commit runs on `ubuntu-latest` and `macos-latest` with zero Clang/LLVM installed:

- **31/31 Soundness & Fuzzing Suite** ([`tests/soundness_audit.ichor`](tests/soundness_audit.ichor)): Anti-cheat mutation tests, strict parser/type/move/capability checks, Wasm32 `f64`/cast VM execution & validation, **211** crash-fuzz cases ([`tests/compiler_fuzz.ichor`](tests/compiler_fuzz.ichor)), **256** differential codegen kernels ([`tests/diff_fuzz.ichor`](tests/diff_fuzz.ichor)), live DB/HTTP suites, and a **machine-checkable randomized verifier soundness oracle** ([`tests/verifier_fuzz.ichor`](tests/verifier_fuzz.ichor): 46 crafted exploits + 256 random programs, `0` unsound accepts).
- **Neovim v0.13.0 Conformance & POSIX OS Suite** ([`nvim/test_suite.ichor`](nvim/test_suite.ichor), [`tests/os_runtime_test.ichor`](tests/os_runtime_test.ichor)): 6-layer pure-Ichor Neovim v0.13.0 CI suite + **61/61 differential oracle parity** against official upstream `NVIM v0.13.0` (379/379 options, 169 APIs, 69/69 UI events, 3-direction live Msgpack-RPC cross-interop, interactive PTY TUI).
- **18/18 Bit-Exact Benchmarks**: Compile-time (`14–22 ms` single builds, `~264 ms` full self-host on Apple Silicon) and honest zero-LLVM runtime timings vs archived LLVM `-O3` baselines are published in [`docs/VS_GRACE.md`](docs/VS_GRACE.md).
- **Cross-Arch Bit-Identical Seeds**: All three `v0.4.0` compiler binaries match bit-for-bit across native macOS ARM64 and Linux x86-64 builds (and can be independently reproduced via Diverse Double-Compiling from `v0.1.1`'s text LLVM IR seed; see [`docs/VS_GRACE.md`](docs/VS_GRACE.md#5-verified-self-hosting-fixed-point--ddc-trusting-trust-audit)):

| Target | Binary Size | Bootstrap Seed | Verified `v0.4.0` SHA-256 |
|---|---:|---|---|
| **`macos-arm64`** | 975,417 B | [`bootstrap/ichor_stage0.macos-arm64.gz`](bootstrap/ichor_stage0.macos-arm64.gz) | `312a0f78b1852b9f454a928d77d744f8bb968d53e726c8e1e13742ccf7c8c5a3` |
| **`linux-x64`** | 1,379,912 B | [`bootstrap/ichor_stage0.linux-x64.gz`](bootstrap/ichor_stage0.linux-x64.gz) | `a5dd40dcb804a892ce2daa5e06fe0a07adf89f03df514df254c9f429d57af5a8` |
| **`linux-arm64`** | 986,696 B | [`bootstrap/ichor_stage0.linux-arm64.gz`](bootstrap/ichor_stage0.linux-arm64.gz) | `fe60db66e062295d8450131901a6aa01d97bef7c14f983dc9456e8d83b5630c2` |

## Current Scope & Limitations

- Single-threaded (no OS threads, async/await, LSP, or DWARF debug info yet).
- Lexical escape-aware RAII + `take` move checking rather than a full Rust lifetime borrow checker.
- No Windows PE/COFF codegen target yet; Wasm32 target supports `i64`/`f64`/`str`/structs/linear memory (not `Vec`/`Bytes`/closures/`match`, which are rejected at compile time).
- Compute-heavy scalar loops run ~1.3×–1.8× slower than LLVM `-O3` in exchange for 14–22 ms zero-dependency native builds (hardware SHA-256 / NEON Base64 encoders are not yet ported to the zero-LLVM backend).
- On Linux hosts with THP `madvise`, `>= 2 MiB` heap buffers automatically hint `MADV_HUGEPAGE` (set `ICHOR_NO_THP=1` to opt out on fragmented hosts).

## License

[MIT](LICENSE)
