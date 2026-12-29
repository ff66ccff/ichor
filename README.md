<p align="center">
  <a href="https://ichorlang.org">
    <img src="assets/ichor-logo.png" alt="ICHOR [0.1] — 100% Pure-Ichor Self-Hosted Zero-GC Systems Language" width="100%" />
  </a>
</p>

<p align="center">
  <strong>100% Pure-Ichor Repository (0% Go · 0% C · 0% Rust · 0% Python · 0% Shell · 0% JS/HTML/CSS) · Stage-1 == Stage-2 · Zero GC · Sound 2n×2n Octagon DBM · Pure-Ichor Wasm32 UI Lib (<code>std/ui.ichor</code>) · 14/14 Soundness Suite</strong>
</p>

<p align="center">
  <a href="https://ichorlang.org"><strong>Official Website — ichorlang.org (Rendered Live by <code>std/ui.ichor</code> in Wasm32)</strong></a> ·
  <a href="std/ui.ichor"><code>std/ui.ichor</code> Wasm32 UI Lib</a> ·
  <a href="docs/SPEC.md">Language Spec</a> ·
  <a href="docs/VS_GRACE.md">Benchmarks &amp; 14/14 Soundness Audit</a> ·
  <a href="bench/results_3way.json">3-Way JSON</a> ·
  <a href="bench/results_strict.json">Strict C/Go JSON</a>
</p>

---

## Same-Machine 3-Way Head-to-Head: Ichor 0.1.0 vs Grace 0.2.17 vs Blood 0.0.26

Measured live on **Apple M4 Pro (`Darwin 25.2.0 arm64`)** by [`bench/run_3way_bench.ichor`](bench/run_3way_bench.ichor) (**1 warmup + 7 cyclic-interleaved rounds**, `clock_gettime(CLOCK_MONOTONIC)` + independent child `wait4().ru_maxrss`, **13/13 bit-exact stdout parity** across all three compilers; raw JSON: [`bench/results_3way.json`](bench/results_3way.json)):

### Track 1 — Pure Language Codegen (5 Workloads, Zero HW Intrinsics)

| # | Workload | Ichor 0.1.0 | Grace 0.2.17 | Blood 0.0.26 (def / wrap) | vs Grace | vs Blood (def / wrap) | Peak RSS (I / G / B) |
|---:|---|---:|---:|---:|---:|---:|---:|
| 01 | **`collatz`** (1..1M) | **114.96 ms** | 150.44 ms | 181.80 / 115.11 ms | **1.31×** | **1.58×** / **1.00×** | 1.94 / 1.94 / 1.94 MiB |
| 02 | **`vec_sum`** (500×1M loads) | **9.12 ms** | 10.20 ms | 153.05 / 52.16 ms | **1.12×** | **16.79×** / **5.72×** | **8.94** / 11.05 / 9.08 MiB |
| 03 | **`sieve_50m`** (50M `Bytes`) | **155.27 ms** | 164.26 ms | 166.60 / 148.86 ms | **1.06×** | **1.07×** / 0.96× | 48.98 / 48.98 / 49.09 MiB |
| 04 | **`quicksort_2m`** (2M `i64`) | **129.51 ms** | 131.54 ms | 137.98 / 130.98 ms | **1.02×** | **1.07×** / **1.01×** | 16.56 / 16.56 / 16.69 MiB |
| 05 | **`tail_lcg`** (50M LCG) | **7.04 ms** | 7.00 ms | 74.03 / 73.70 ms | **0.99×** | **10.52×** / **10.48×** | 1.94 / 1.94 / 1.94 MiB |
| | **TRACK 1 GEOMEAN (5/5)** | **Bit-Exact** | — | — | **1.09× Grace** | **3.17×** / **2.25×** | **Parity / Lower** |

### Track 2 — 8 Standard Library Workloads (Native HW & `--arch portable` Scalar Disclosed)

| # | Stdlib Workload | Ichor 0.1.0 (native / portable) | Grace 0.2.17 | Blood 0.0.26 | vs Grace | vs Blood | Peak RSS (I / G / B) |
|---:|---|---:|---:|---:|---:|---:|---:|
| 01 | **Heap Churn** (4.0 GB RAII `Vec`) | **276.23 ms** | 1,075.63 ms | 349.75 ms (257.5 wrap) | **3.89×** | **1.27×** (0.93× wrap) | 8.98 / 8.94 / 9.09 MiB |
| 02 | **SwissTable HashMap** (2.5M ops) | **24.59 ms** | 31.31 ms | 30.06 ms | **1.27×** | **1.22×** | **19.84** / 19.83 / 30.61 MiB |
| 03 | **CRC-32C** (100 MB) | **16.69 ms** (249.70 ms port) | 17.86 ms | 37.14 ms | **1.07×** | **2.23×** | 96.72 / 96.67 / 96.83 MiB |
| 04 | **Integer Sort** (2M `i64`) | **19.40 ms** | 19.85 ms | 29.65 ms | **1.02×** | **1.53×** | **16.77** / 16.84 / 16.70 MiB |
| 05 | **Base64 Roundtrip** (32 MiB) | **19.47 ms** (52.45 ms port) | 19.54 ms | 18.41 ms | **1.00×** | 0.95× | 108.00 / 108.02 / **76.16** MiB |
| 06 | **SHA-256** (64 MiB) | **40.10 ms** (192.74 ms port) | 39.45 ms | 40.09 ms | 0.98× | **1.00×** | **65.31** / 65.31 / 65.41 MiB |
| 07 | **8-ary BinaryHeap** (2M ops) | **54.38 ms** | 52.25 ms | 116.29 ms | 0.96× | **2.14×** | **8.94** / 8.94 / 9.08 MiB |
| 08 | **Strict RFC 8259 JSON** (100k) | **16.49 ms** | 15.05 ms | 12.50 ms | 0.91× | 0.76× | **9.63** / 18.70 / 21.33 MiB |
| | **TRACK 2 GEOMEAN (8/8)** | **Bit-Exact** | — | — | **1.21× Grace** | **1.30×** (**1.25×** wrap) | **0.5× Grace JSON RSS** |
| | **COMBINED 13/13 GEOMEAN** | **13 / 13 Parity** | — | — | **1.16× Grace** | **1.85×** (**1.58×** wrap) | **Lowest JSON/Map/Vec RSS** |

> Full Before → After progression (`0.51× → 1.09×` Track 1, `1.17× → 1.21×` Track 2, JSON RSS `17.33 → 9.63 MiB`), algebraic pass disclosure (`--no-alg-opt`), and honest tradeoff boundaries in [`docs/VS_GRACE.md`](docs/VS_GRACE.md).

---

## Track A — Strict Pure Scalar Codegen vs `clang 17 -O3` C & Go (`--no-alg-opt`)

Identical user-level scalar algorithms compiled with **Ichor 0.1.0 (`--release --no-alg-opt`)**, **C (`Homebrew clang 17.0.6 -O3 -mcpu=native -ffp-contract=off`)**, and **Go (`go1.25.7 darwin/arm64`)** on **Apple M4 Pro** ([`bench/run_strict_bench.ichor`](bench/run_strict_bench.ichor), 1 warmup + 7 ABBA-interleaved rounds, strict IEEE-754 rounding, **6/6 bit-exact stdout parity**):

| # | Workload (Identical Scalar Code) | Ichor 0.1.0 | C (`clang -O3`) | Go (`1.25.7`) | vs C | vs Go | Peak RSS (Ichor / C / Go) | Checksum |
|---:|---|---:|---:|---:|---:|---:|---:|---|
| 01 | **`nbody`** (5M `f64` orbital steps) | **184.02 ms** | 192.17 ms | 325.85 ms | **1.04×** | **1.77×** | **1.92** / 1.92 / 3.78 MiB | `-33815829` |
| 02 | **`tailcall`** (50M `become musttail`) | **71.74 ms** | 74.29 ms | 73.14 ms | **1.04×** | **1.02×** | **1.92** / 1.92 / 3.78 MiB | `1042931114` |
| 03 | **`quicksort`** (2M `i64` user Hoare) | **130.70 ms** | 131.49 ms | 135.89 ms | **1.01×** | **1.04×** | **16.58** / 16.55 / 19.81 MiB | `529663518` |
| 04 | **`spectral_norm`** (N=2000 `Vec[f64]`) | **117.46 ms** | 117.28 ms | 157.37 ms | **1.00×** | **1.34×** | **1.92** / 1.92 / 3.86 MiB | `1274224152` |
| 05 | **`mandelbrot`** (2000×2000 `f64`) | **705.08 ms** | 697.45 ms | 721.50 ms | **0.99×** | **1.02×** | **1.92** / 1.92 / 3.78 MiB | `329048732` |
| 06 | **`sum_proved`** (100M `i64` `Vec`)\* | **119.92 ms** | 90.27 ms | 129.50 ms | **0.75×** | **1.08×** | **764.25** / 764.25 / 768.47 MiB | `12750000000` |
| | **TRACK A GEOMEAN** | **6 / 6 Parity** | **Baseline** | — | **0.97× C** | **1.19× Go** | **1.00× C (~0.5× Go)** | **Bit-Exact** |

> Matches or beats `clang 17 -O3` C on **5/6 kernels** (`0.99×`–`1.04×` C) and beats Go on **6/6** (`1.19×` geomean). \* `sum_proved` includes 100M `Vec.push` capacity checks vs C's raw `malloc` writes. Strict RFC 8259 JSON + 100,000-record `at_get_i64` field sum (`json_strict`, chk `499950000`): **17.87 ms** at **9.61 MiB RSS**.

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

## Zero Cheats, Zero Stubs — 14 / 14 Soundness & Completeness Audit (100% Pure Ichor)

[`tests/soundness_audit.ichor`](tests/soundness_audit.ichor) runs on every CI build (`ubuntu-latest` + `macos-latest`) in **100% pure Ichor**:

- **Audits 1–5 (Kampfer Anti-Cheat Mutations)**: Mutating churn modulus (`% 997 → % 991`), renaming 20M-step `musttail` functions, perturbing seeds, overriding `check_tree`, and non-sieve `Bytes.zeroed` all produce exact mathematical truth.
- **Audit 6 (Native + Wasm32 Structs)**: User `struct` + `impl` natively and via 368-byte Wasm32 executed inside our pure-Ichor Wasm32 VM ([`tests/wasm_verify.ichor`](tests/wasm_verify.ichor)).
- **Audits 7 & 9 (Sound Octagon DBM + `oct_forget` + `ensures` + `with` Capabilities)**: Rejects `safe_div(42, 0)`, branch-reassigned `if x > 0 { x = 0; safe_div(42, x) }`, relational `requires i < n` violations, `ensures result > 0` returning `-5`, and `with pure` calling `fs.read_text` (`exit 1`).
- **Audit 8 & 11 (Differential Stdlib + Strict RFC 8259 JSON)**: Dynamic clock-seeded SHA-256/Base64/sort + rejects 9 invalid RFC 8259 inputs (`01`, `-01`, `1.`, `1e+`, `"\q"`, `"\u123"`, `""`, `"1 2"`, `"[1,]"`) + verifies `get_i64`/`get_str`/`at_get_i64`.
- **Audit 10 (`Bytes[i]` Bounds Safety)**: Unproved out-of-bounds `b[10]` traps non-zero at runtime; Octagon-proved `while i < n` elides checks (`bounds_elided=1`).
- **Audits 12–14 (Language Completeness)**: Compile-time rejection of undefined variables, immutable `let` reassignment, implicit `f64 + i64`, unknown fields, `take` use-after-move, and non-exhaustive `match`; executes [`examples/complete_language.ichor`](examples/complete_language.ichor) (`f64`, `enum`, `match`, monomorphized `Option[T]`/`Result[T, E]`/`Pair[A, B]`/`fn[T]`), [`tests/mod_test/main.ichor`](tests/mod_test/main.ichor) (multi-file `use` modules + capturing closures), and verifies escape-aware RAII `@ichor_sb_free`/`@free` in emitted LLVM IR.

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
  stage1.ll sha256: f3397ed7f62755a14bab607b26ba866b3aca832062cf7f683244c61c82414017
  stage2.ll sha256: f3397ed7f62755a14bab607b26ba866b3aca832062cf7f683244c61c82414017
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```

---

## Verified Capabilities & Honest Scope (v0.1.0)

| Dimension | Ichor 0.1.0 (100% Pure `.ichor` Repository) |
|---|---|
| **Language Purity** | Compiler, runtime, `std.ui` Wasm32 UI lib, bootstrapper, test runner, Wasm32 VM, 14/14 soundness audit, benchmark suites, and site generator — **0 `.go`, 0 `.c`, 0 `.h`, 0 `.rs`, 0 `.py`, 0 `.sh`, 0 `.js`, 0 `.html`, 0 `.css`** |
| **Type System & Diagnostics** | Strict static type, symbol, `let` immutability, and `take` use-after-move checker with `file:line:col` diagnostics; `i64`, IEEE-754 `f64`, `bool`, `str`, explicit `as` casts (`f64`/`i64`/`i32`/`u8`/`bool`), typed `Vec[T]` |
| **ADTs, Generics & Closures** | Algebraic `enum` with payloads + compile-time exhaustive `match`; zero-cost monomorphized generics (`fn[T]`, `struct[A, B]` + `impl[A, B]`, `Option[T]`, `Result[T, E]`); first-class `fn(T)->R` & capturing closures |
| **Multi-File Modules (LLVM & Wasm32)** | Cycle-safe `use a.b`, `use a.b as alias`, `use a.b.{sym}` with isolated module function namespaces on both LLVM native and Wasm32 targets |
| **Sound Static Verifier** | $2n \times 2n$ Antoine Miné Integer Octagon DBM with `oct_forget`, even-guard `ashr exact`, non-negative `udiv`/`urem`, relational `requires`, `ensures`, `with` capability enforcement, and bounds-checked `Vec[T]` + `Bytes` |
| **Zero-GC Memory & Codegen** | Escape-aware NLL last-use RAII drops + LLVM `!tbaa` disjoint metadata + `become` → `musttail call fastcc` + `std/ui.ichor` binary DOM/CSSOM/SVG Wasm32 renderer |
| **Honest Current Non-Goals** | Single-threaded (no threads/async/networking/LSP/DWARF yet); lexical escape-aware RAII + `take` move checking rather than a full Rust lifetime borrow checker; relies on system `clang` for LLVM IR lowering. |

## License

[MIT](LICENSE)
