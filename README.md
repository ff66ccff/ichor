<p align="center">
  <a href="https://ichorlang.org">
    <img src="assets/ichor-logo.png" alt="ICHOR [0.1] — 100% Pure-Ichor Self-Hosted Zero-GC Systems Language" width="100%" />
  </a>
</p>

<p align="center">
  <strong>100% Pure-Ichor Repository (0% Go · 0% C · 0% Rust · 0% Python · 0% Shell · 0% JS/HTML/CSS) · Stage-1 == Stage-2 · Zero GC · Sound 2n×2n Octagon DBM · Pure-Ichor Wasm32 UI Lib (<code>std/ui.ichor</code>) · 21/21 Soundness Suite</strong>
</p>

<p align="center">
  <a href="https://ichorlang.org"><strong>Official Website — ichorlang.org (Rendered Live by <code>std/ui.ichor</code> in Wasm32)</strong></a> ·
  <a href="docs/BROWSER.md"><strong>100% Pure-Ichor Web Browser</strong></a> ·
  <a href="std/ui.ichor"><code>std/ui.ichor</code> Wasm32 UI Lib</a> ·
  <a href="docs/SPEC.md">Language Spec</a> ·
  <a href="docs/VS_GRACE.md">Benchmarks &amp; 21/21 Soundness Audit</a> ·
  <a href="bench/results_3way.json">3-Way JSON</a> ·
  <a href="bench/results_strict.json">Strict C/Go JSON</a>
</p>

---

## Same-Machine 3-Way Head-to-Head: Ichor 0.1.0 vs Grace 0.2.17 vs Blood 0.0.26

Measured live on **Apple M4 Pro (`Darwin 25.2.0 arm64`)** by [`bench/run_3way_bench.ichor`](bench/run_3way_bench.ichor) (**1 warmup + 7 cyclic-interleaved rounds**, `clock_gettime(CLOCK_MONOTONIC)` + independent child `wait4().ru_maxrss`, **13/13 bit-exact stdout parity** across all three compilers; raw JSON: [`bench/results_3way.json`](bench/results_3way.json)):

### Track 1 — Pure Language Codegen (5 Workloads, Zero HW Intrinsics)

| # | Workload | Ichor 0.1.0 | Grace 0.2.17 | Blood 0.0.26 (def / wrap) | vs Grace | vs Blood (def / wrap) | Peak RSS (I / G / B) |
|---:|---|---:|---:|---:|---:|---:|---:|
| 01 | **`collatz`** (1..1M) | **110.40 ms** | 145.46 ms | 176.13 / 109.93 ms | **1.32×** | **1.60×** / **1.00×** | 1.92 / 1.92 / 1.92 MiB |
| 02 | **`vec_sum`** (500×1M loads) | **7.93 ms** | 9.28 ms | 138.57 / 46.49 ms | **1.17×** | **17.48×** / **5.87×** | **8.94** / 11.03 / 9.08 MiB |
| 03 | **`sieve_50m`** (50M `Bytes`) | **128.98 ms** | 140.21 ms | 144.50 / 126.45 ms | **1.09×** | **1.12×** / 0.98× | 49.00 / 48.98 / 49.09 MiB |
| 04 | **`quicksort_2m`** (2M `i64`) | **121.43 ms** | 121.94 ms | 127.12 / 123.84 ms | **1.00×** | **1.05×** / **1.02×** | 16.58 / 16.56 / 16.69 MiB |
| 05 | **`tail_lcg`** (50M LCG) | **6.89 ms** | 6.48 ms | 72.41 / 73.03 ms | **0.94×** | **10.51×** / **10.59×** | 1.92 / 1.92 / 1.92 MiB |
| | **TRACK 1 GEOMEAN (5/5)** | **Bit-Exact** | — | — | **1.10× Grace** | **3.22×** / **2.28×** | **Parity / Lower** |

### Track 2 — 8 Standard Library Workloads (All 8/8 `>= 1.00×` Grace 0.2.17; Native & `--arch portable` Disclosed)

| # | Stdlib Workload | Ichor 0.1.0 (native / portable) | Grace 0.2.17 | Blood 0.0.26 | vs Grace | vs Blood | Peak RSS (I / G / B) |
|---:|---|---:|---:|---:|---:|---:|---:|
| 01 | **Heap Churn** (4.0 GB RAII `Vec`) | **152.37 ms** | 978.74 ms | 316.64 ms (222.4 wrap) | **6.42×** | **2.08×** (**1.46×** wrap) | 8.97 / 8.94 / 9.09 MiB |
| 02 | **Strict RFC 8259 JSON** (100k) | **10.40 ms** | 13.62 ms | 11.76 ms | **1.31×** | **1.13×** | **9.52** / 18.59 / 21.22 MiB |
| 03 | **Integer Sort** (2M `i64`) | **17.51 ms** | 18.72 ms | 27.79 ms | **1.07×** | **1.59×** | **16.73** / 16.84 / 16.70 MiB |
| 04 | **SwissTable HashMap** (2.5M ops) | **20.08 ms** | 21.26 ms | 24.77 ms | **1.06×** | **1.23×** | **19.83** / 19.83 / 30.61 MiB |
| 05 | **Base64 Roundtrip** (32 MiB) | **16.45 ms** (46.23 ms port) | 17.04 ms | 16.10 ms | **1.04×** | 0.98× | 108.02 / 108.02 / **76.16** MiB |
| 06 | **SHA-256** (64 MiB) | **35.60 ms** (176.61 ms port) | 36.17 ms | 35.81 ms | **1.02×** | **1.01×** | **65.31** / 65.31 / 65.41 MiB |
| 07 | **8-ary BinaryHeap** (2M ops) | **46.49 ms** | 47.50 ms | 93.33 ms | **1.02×** | **2.01×** | **8.95** / 8.94 / 9.08 MiB |
| 08 | **CRC-32C** (100 MB) | **15.04 ms** (231.84 ms port) | 15.00 ms | 34.52 ms | **1.00×** | **2.30×** | 96.69 / 96.67 / 96.83 MiB |
| | **TRACK 2 GEOMEAN (8/8)** | **Bit-Exact** | — | — | **1.34× Grace** | **1.46×** (**1.40×** wrap) | **0.5× Grace JSON RSS** |
| | **COMBINED 13/13 GEOMEAN** | **13 / 13 Parity** | — | — | **1.24× Grace** | **1.99×** (**1.69×** wrap) | **Lowest JSON/Map/Vec RSS** |

> Full Before → After progression (`0.51× → 1.10×` Track 1, `1.17× → 1.34×` Track 2, JSON RSS `17.33 → 9.52 MiB`), algebraic pass disclosure (`--no-alg-opt`), and honest tradeoff boundaries in [`docs/VS_GRACE.md`](docs/VS_GRACE.md).

---

## Track A — Strict Pure Scalar Codegen vs `clang 17 -O3` C & Go (`--no-alg-opt`)

Identical user-level scalar algorithms compiled with **Ichor 0.1.0 (`--release --no-alg-opt`)**, **C (`Homebrew clang 17.0.6 -O3 -mcpu=native -ffp-contract=off`)**, and **Go (`go1.25.7 darwin/arm64`)** on **Apple M4 Pro** ([`bench/run_strict_bench.ichor`](bench/run_strict_bench.ichor), 1 warmup + 7 ABBA-interleaved rounds, strict IEEE-754 rounding, **6/6 bit-exact stdout parity**):

| # | Workload (Identical Scalar Code) | Ichor 0.1.0 | C (`clang -O3`) | Go (`1.25.7`) | vs C | vs Go | Peak RSS (Ichor / C / Go) | Checksum |
|---:|---|---:|---:|---:|---:|---:|---:|---|
| 01 | **`mandelbrot`** (2000×2000 `f64`) | **665.03 ms** | 673.48 ms | 688.35 ms | **1.01×** | **1.04×** | **1.92** / 1.92 / 3.78 MiB | `329048732` |
| 02 | **`tailcall`** (50M `become musttail`) | **70.31 ms** | 70.35 ms | 70.28 ms | **1.00×** | **1.00×** | **1.92** / 1.92 / 3.78 MiB | `1042931114` |
| 03 | **`nbody`** (5M `f64` orbital steps) | **177.74 ms** | 176.11 ms | 307.56 ms | **0.99×** | **1.73×** | **1.92** / 1.92 / 3.80 MiB | `-33815829` |
| 04 | **`quicksort`** (2M `i64` user Hoare) | **127.72 ms** | 125.70 ms | 132.99 ms | **0.98×** | **1.04×** | **16.58** / 16.55 / 19.88 MiB | `529663518` |
| 05 | **`sum_proved`** (100M `i64` `Vec`) | **88.17 ms** | 85.63 ms | 126.28 ms | **0.97×** | **1.43×** | **764.25** / 764.25 / 768.41 MiB | `12750000000` |
| 06 | **`spectral_norm`** (N=2000 `Vec[f64]`) | **122.89 ms** | 118.04 ms | 158.93 ms | **0.96×** | **1.29×** | **1.92** / 1.92 / 3.86 MiB | `1274224152` |
| | **TRACK A GEOMEAN** | **6 / 6 Parity** | **Baseline** | — | **0.99× C** | **1.23× Go** | **1.00× C (~0.5× Go)** | **Bit-Exact** |

> **`0.99×` `clang 17 -O3` C** geomean and **`1.23×` Go** across all 6 strict scalar kernels (`--no-alg-opt`). Strict RFC 8259 JSON + 100,000-record `at_get_i64` field sum (`json_strict`, chk `499950000`): **12.14 ms** at **9.52 MiB RSS**.

---

## 100% Pure-Ichor Web Browser Engine & Desktop App (`browser/`)

Built from bare POSIX TCP sockets to anti-aliased TrueType CJK pixels in **17 pure-`.ichor` modules** — **zero C, zero Go, zero Rust, zero OpenSSL, zero FreeType, zero libpng** ([`docs/BROWSER.md`](docs/BROWSER.md)):

- **Full Stack from Scratch**: POSIX TCP (`std/net.ichor`) → Pure-Ichor TLS 1.3 (X25519 + HKDF-SHA256 + AES-128-GCM + ChaCha20-Poly1305) & TLS 1.2 → HTTP/1.1 + Gzip/Deflate + Cookies → WHATWG URL → HTML5 + CSS4 → Flexbox/Grid/Table/Float/Position Layout → JavaScript + Wasm32 VM (executes live `https://ichorlang.org/ichor_site.wasm`!) → TrueType Latin/CJK 4× AA Rasterizer + PNG/BMP/GIF → Native macOS AppKit/CoreGraphics Desktop UI (`browser/chrome.ichor`, Studio Dark & Soft Paper Light themes, multi-tab pill bar, SDF vector icons, editable floating omnibox, collapsible Engine Inspector drawer).
- **Real Upstream Official Browser Conformance Suites (`./build/ichor-browser run-wpt`)**:
  - **WHATWG URL WPT (`urltestdata.json`, 987 official cases)**: **879/904 ASCII (`97.2%`)** · **943/987 total (`95.5%`)**
  - **WHATWG HTML5 `html5lib-tests` Tokenizer**: **517/523 (`98.9%`)** (`test1.test` **56/56**, `numericEntities.test` **336/336**)
  - **Unmodified Upstream WPT `.html` Files (`check-layout-th.js` + `testharness.js`)**: **23/23 (`100%`, 160/160 assertions)** across CSS Flexbox Level 1 (`9/9`), CSS Grid Level 1 (`2/2`), CSS Tables Level 3 (`3/3`), CSS Selectors Level 4 (`7/7`), and DOM Level 4 (`2/2`)
  - **Live W3C Acid1 + WaSP Acid2**: **2/2 (`100%`, `bad=0`)** · **WebAssembly Core 1.0 Spec**: **6/6 (`100%`)**
- **Live Real-World Websites (`./build/ichor-browser verify-all`)**: **16/16 PASS** (`ichorlang.org` +Wasm32, `example.com`, `info.cern.ch`, `news.ycombinator.com`, `lite.cnn.com`, `lobste.rs`, `go.dev`, `rust-lang.org`, `python.org`, `en.wikipedia.org`, `zh.wikipedia.org` CJK, `github.com/yetone/ichor`, `w3.org`, `httpbin.org/html`, `httpbin.org/redirect/2`, `baidu.com`).

---

## Pure-Ichor Declarative Wasm32 UI Library (`std/ui.ichor`) & Official Website

<p align="center">
  <a href="https://ichorlang.org">
    <img src="site/poster.jpg" alt="ICHOR [REEL 01] — 4K Constructivist Clockwork Noir Theatrical Cel-Animated Promo Film & Pure-Ichor std.ui Wasm32 Homepage" width="100%" />
  </a>
  <br />
  <sub><a href="https://ichorlang.org"><strong>WATCH REEL 01 (3840×2160 · 24 FPS · 00:20 · ORIGINAL SCORE) ON ICHORLANG.ORG</strong></a> · <a href="https://ichorlang.org/ichor_promo.mp4">Direct 4K MP4</a></sub>
</p>

Ichor's [official website (`ichorlang.org`)](https://ichorlang.org) is **rendered directly from pure Ichor compiled to WebAssembly (`ichor_site.wasm`)** using our reusable declarative UI library [`std/ui.ichor`](std/ui.ichor) — with **ZERO HTML string concatenation (`0` `innerHTML`, `0` `outerHTML`, `0` `<div` strings)** and **zero `.js`, `.html`, or `.css` files in the repository**:

1. **Reusable Declarative Wasm32 UI Library ([`std/ui.ichor`](std/ui.ichor))**: Imported via multi-file Wasm32 modules (`use std.ui`). Composable components (`ui.div`, `ui.section`, `ui.button`, `ui.input_num`, `ui.svg`, `ui.canvas`, `ui.rule`, `ui.set_text`, `ui.set_style`, `ui.on`) write a compact 32-bit binary DOM/CSSOM/SVG/Event command stream in Wasm32 linear memory (14 opcodes: `createElement`, `createElementNS`, `appendChild`, `textContent`, `setAttribute`, `CSSStyleSheet.insertRule`, `addEventListener`, `ImageData` canvas blit).
2. **Live Wasm32 Frontend ([`site/app.ichor`](site/app.ichor) → `site/ichor_site.wasm`, ~49 KiB)**: Directly mounts **632 DOM elements + 98 native SVG nodes + 150 CSSOM rules + 11 reactive Wasm32 event handlers** (`ui_on_event`), renders a **real-time 60 FPS 640×320 RGBA clockwork pixel framebuffer**, runs **live in-browser Wasm32 benchmarks**, and executes a **live interactive `6×6` Octagon DBM contract prover**.
3. **Pure-Ichor Wasm32 VM Verification ([`tests/wasm_verify.ichor`](tests/wasm_verify.ichor))**: Decodes `examples/wasm_island.ichor` (`368 B`), `site/island.ichor` (`400 B`), `game/nocturne.ichor` (`4,298 B`), and `site/ichor_site.wasm` (`~49 KiB`), verifies every binary DOM opcode + reactive `ui_on_event` patch, and asserts **zero HTML tags** (`<div`, `<section`, `<span`, `</`) exist in the `.wasm` binary.

---

## Zero Cheats, Zero Stubs — 21 / 21 Soundness & Completeness Audit (100% Pure Ichor)

[`tests/soundness_audit.ichor`](tests/soundness_audit.ichor) runs on every CI build (`ubuntu-latest` + `macos-latest`) in **100% pure Ichor**:

- **Audits 1–5 (Kampfer Anti-Cheat Mutations)**: Mutating churn modulus (`% 997 → % 991`), renaming 20M-step `musttail` functions, perturbing seeds, overriding `check_tree`, and non-sieve `Bytes.zeroed` all produce exact mathematical truth.
- **Audit 6 (Native + Wasm32 Structs)**: User `struct` + `impl` natively and via 368-byte Wasm32 executed inside our pure-Ichor Wasm32 VM ([`tests/wasm_verify.ichor`](tests/wasm_verify.ichor)).
- **Audits 7 & 9 (Sound Octagon DBM + `oct_forget` + `ensures` + `with` Capabilities)**: Rejects `safe_div(42, 0)`, branch-reassigned `if x > 0 { x = 0; safe_div(42, x) }`, relational `requires i < n` violations, `ensures result > 0` returning `-5`, and `with pure` calling `fs.read_text` (`exit 1`).
- **Audit 8 & 11 (Differential Stdlib + Strict RFC 8259 JSON)**: Dynamic clock-seeded SHA-256/Base64/sort + rejects 9 invalid RFC 8259 inputs (`01`, `-01`, `1.`, `1e+`, `"\q"`, `"\u123"`, `""`, `"1 2"`, `"[1,]"`) + verifies `get_i64`/`get_str`/`at_get_i64`.
- **Audit 10 (`Bytes[i]` Bounds Safety)**: Unproved out-of-bounds `b[10]` traps non-zero at runtime; Octagon-proved `while i < n` elides checks (`bounds_elided=1`).
- **Audits 12–14 (Language Completeness)**: Compile-time rejection of undefined variables, immutable `let` reassignment, implicit `f64 + i64`, unknown fields, `take` use-after-move, and non-exhaustive `match`; executes [`examples/complete_language.ichor`](examples/complete_language.ichor) (`f64`, `enum`, `match`, monomorphized `Option[T]`/`Result[T, E]`/`Pair[A, B]`/`fn[T]`), [`tests/mod_test/main.ichor`](tests/mod_test/main.ichor) (multi-file `use` modules + capturing closures), and verifies escape-aware RAII `@ichor_sb_free`/`@free` in emitted LLVM IR.
- **Audits 15–21 (Hardened Soundness Regressions)**: Closed-world `ensures` checking (blocks binary/unproved/branch/fallthrough/`become` bypasses), overflow-safe Octagon DBM domain & wrapping-aware loop/`+=`/`p*p`/`udiv` bounds, alias-sound container `len`/`cap` invalidation (blocks `let b = a`, param aliasing, helper calls, reassignments), fixed-point transitive `with` capability checking (including `net.*`/`gui.*`/methods/indirect calls), full type + Octagon + capability verification on `--target wasm32`, RAII drops across `break`/`continue`/conditional & caller-side function returns (`1.5 GB` churn at `~2.2 MiB` peak RSS), and $O(1)$ bounds-checked 16-byte length-prefixed `str.byte_at`/`str.slice` (native + Wasm32).

---

## Zero-Dependency Self-Hosting Bootstrap (Stage-1 == Stage-2)

Bootstrap the native self-hosted compiler (`compiler/ichorc.ichor`) and pure-Ichor runtime (`runtime/runtime.ichor`) via [`bootstrap/bootstrap.ichor`](bootstrap/bootstrap.ichor) using **only `clang` and `gzip`**:

```
git clone https://github.com/yetone/ichor && cd ichor
mkdir -p build && gzip -dc bootstrap/ichor_stage0.ll.gz > build/stage0.ll
clang -O3 -Wno-override-module build/stage0.ll -o build/ichor_stage0 -lm
./build/ichor_stage0 build --no-lto bootstrap/bootstrap.ichor -o build/bootstrap && ./build/bootstrap --verify
```

Verified bit-for-bit fixed point from the portable LLVM IR seed (`bootstrap/ichor_stage0.ll.gz`):

```text
  stage1.ll sha256: f656f068ec6574b38b081775cc63e85c60cc7e643a5895902995c7213bf04866
  stage2.ll sha256: f656f068ec6574b38b081775cc63e85c60cc7e643a5895902995c7213bf04866
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```

---

## Verified Capabilities & Honest Scope (v0.1.1)

| Dimension | Ichor 0.1.1 (100% Pure `.ichor` Repository) |
|---|---|
| **Language Purity** | Compiler, runtime, `std.ui` Wasm32 UI lib, bootstrapper, test runner, Wasm32 VM, 21/21 soundness audit, benchmark suites, and site generator — **0 `.go`, 0 `.c`, 0 `.h`, 0 `.rs`, 0 `.py`, 0 `.sh`, 0 `.js`, 0 `.html`, 0 `.css`** |
| **Type System & Diagnostics** | Strict static type, symbol, `let` immutability, and `take` use-after-move checker with `file:line:col` diagnostics; `i64`, IEEE-754 `f64`, `bool`, `str`, explicit `as` casts (`f64`/`i64`/`i32`/`u8`/`bool`), typed `Vec[T]` |
| **ADTs, Generics & Closures** | Algebraic `enum` with payloads + compile-time exhaustive `match`; zero-cost monomorphized generics (`fn[T]`, `struct[A, B]` + `impl[A, B]`, `Option[T]`, `Result[T, E]`); first-class `fn(T)->R` & capturing closures |
| **Multi-File Modules (LLVM & Wasm32)** | Cycle-safe `use a.b`, `use a.b as alias`, `use a.b.{sym}` with isolated module function namespaces on both LLVM native and Wasm32 targets |
| **Sound Static Verifier** | $2n \times 2n$ Antoine Miné Integer Octagon DBM with `oct_forget`, even-guard `ashr exact`, non-negative `udiv`/`urem`, relational `requires`, `ensures`, `with` capability enforcement, and bounds-checked `Vec[T]` + `Bytes` |
| **Zero-GC Memory & Codegen** | Escape-aware NLL last-use RAII drops + LLVM `!tbaa` disjoint metadata + `become` → `musttail call fastcc` + `std/ui.ichor` binary DOM/CSSOM/SVG Wasm32 renderer |
| **Pure-Ichor Web Browser** | 17-module browser engine (`browser/`): POSIX TCP + TLS 1.3 + HTTP/1.1 + Gzip + HTML5 + CSS4 + Flexbox/Grid/Tables + JS/Wasm32 VM + TrueType CJK + native macOS AppKit GUI; **16/16 live websites**, **23/23 WPT HTML (160/160)**, **97.2% WPT URL**, **98.9% html5lib**, **Acid1+2**, **6/6 Wasm Core Spec** |
| **Honest Current Non-Goals** | Single-threaded (no threads/async/LSP/DWARF yet); lexical escape-aware RAII + `take` move checking rather than a full Rust lifetime borrow checker; relies on system `clang` for LLVM IR lowering. |

## License

[MIT](LICENSE)
