<p align="center">
  <a href="https://ichorlang.org">
    <img src="assets/ichor-logo.png" alt="▲ ICHOR 『0.1』 ▼ — 100% Pure-Ichor Self-Hosted Zero-GC Systems Language" width="100%" />
  </a>
</p>

<p align="center">
  <strong>100% Pure-Ichor Repository (0% Go · 0% C · 0% Rust · 0% Python · 0% Shell · 0% JavaScript) · Stage-1 == Stage-2 · Zero GC · Sound 2n×2n Octagon DBM · Enums + Generics + Modules + Closures · 14/14 Soundness Suite · LLVM + Zero-Dep Wasm32</strong>
</p>

<p align="center">
  <a href="https://ichorlang.org"><strong>Official Website — ichorlang.org (Built by Ichor)</strong></a> ·
  <a href="docs/SPEC.md">Language Spec</a> ·
  <a href="docs/VS_GRACE.md">Strict Benchmarks &amp; 14/14 Soundness Audit</a> ·
  <a href="examples/complete_language.ichor">Language Showcase</a> ·
  <a href="bench/results_strict.json">Raw Strict Benchmark JSON</a>
</p>

---

## Track A — Strict Pure Codegen Benchmarks vs `clang -O3` C & Go (Zero Intrinsics)

Identical user-level scalar algorithms compiled with **100% pure-Ichor self-hosted `ichor 0.1.0 --release`**, **C (`Homebrew clang 17.0.6 -O3 -mcpu=native -ffp-contract=off`)**, and **Go (`go1.25.7 darwin/arm64`)** on **Apple M4 Pro (`Darwin 25.2.0 arm64`)**. Measured directly in pure Ichor ([`bench/run_strict_bench.ichor`](bench/run_strict_bench.ichor)) with **1 warmup + 7 ABBA-interleaved rounds**, `clock_gettime(CLOCK_MONOTONIC)`, independent child `wait4().ru_maxrss`, strict IEEE-754 rounding, and **6/6 bit-exact stdout parity across all 3 languages**:

| # | Workload (Identical Scalar Code) | Ichor 0.1.0 | C (`clang -O3`) | Go (`1.25.7`) | vs C | vs Go | Peak RSS (Ichor / C / Go) | Checksum |
|---:|---|---:|---:|---:|---:|---:|---:|---|
| 01 | **`nbody`** (5M `f64` orbital steps) | **175.59 ms** | 173.31 ms | 307.95 ms | **0.99×** | **1.75×** | **1.92** / 1.92 / 3.91 MiB | `-33815829` |
| 02 | **`mandelbrot`** (2000×2000 `f64`) | **656.92 ms** | 662.29 ms | 669.94 ms | **1.01×** | **1.02×** | **1.92** / 1.92 / 3.91 MiB | `329048732` |
| 03 | **`spectral_norm`** (N=2000 `Vec[f64]`) | **113.21 ms** | 109.53 ms | 148.47 ms | **0.97×** | **1.31×** | **1.92** / 1.92 / 3.98 MiB | `1274224152` |
| 04 | **`quicksort`** (2M `i64` user Hoare) | **122.83 ms** | 120.04 ms | 128.42 ms | **0.98×** | **1.05×** | **16.56** / 16.55 / 19.80 MiB | `529663518` |
| 05 | **`sum_proved`** (100M `i64` `Vec`)\* | **95.90 ms** | 75.90 ms | 115.05 ms | **0.79×** | **1.20×** | **764.25** / 764.25 / 768.44 MiB | `12750000000` |
| 06 | **`tailcall`** (50M `become musttail`) | **70.52 ms** | 70.53 ms | 71.38 ms | **1.00×** | **1.01×** | **1.92** / 1.92 / 3.78 MiB | `1042931114` |
| | **TRACK A GEOMEAN** | **6 / 6 Parity** | **Baseline** | — | **0.95× C** | **1.20× Go** | **1.00× C (~0.5× Go)** | **Bit-Exact** |

> \* `sum_proved` populates 100M elements via `Vec.push` (100M capacity checks) before Octagon-elided summation vs C's raw `malloc` writes; `quicksort` keeps runtime bounds checks on `a[i]`/`a[j]` and still runs within 2% of unchecked `clang -O3` C. Reproduce on your machine with `./build/ichor build --no-lto bench/run_strict_bench.ichor -o build/run_strict_bench && ./build/run_strict_bench`.

---

## Track B — Standard Library End-to-End (Explicit HW Intrinsic vs Portable Scalar)

Every hardware-accelerated primitive is benchmarked in **both** native mode (`--release`) and **100% pure scalar portable mode** (`--release --arch portable`), with **real `Bytes[i]` bounds checking** and **strict RFC 8259 JSON validation + 100,000-record field extraction (`json_strict`)**:

| # | Stdlib Workload | Native (`--release`) | Portable Scalar (`--arch portable`) | Peak RSS | Checksum |
|---:|---|---:|---:|---:|---|
| 01 | **CRC-32C** (100 MB) | **19.36 ms** (3-way ARMv8 CRC32C) | 230.85 ms (11.93× HW boost) | 96.69 MiB | `2380675165` |
| 02 | **SHA-256** (64 MiB) | **38.59 ms** (ARMv8 Crypto) | 180.65 ms (4.68× HW boost) | 65.31 MiB | `c46af5af…3fc11` |
| 03 | **Base64 Roundtrip** (32 MiB) | **18.94 ms** (ARMv8 NEON `vtbl4`) | 49.14 ms (2.59× HW boost) | 108.02 MiB | `33595392` |
| 04 | **Zero-GC Heap Churn** (4.0 GB RAII `Vec`) | **248.85 ms** (500× `malloc`/`free`) | — | **8.95 MiB** | `248999187750` |
| 05 | **SwissTable HashMap** (2.5M ops) | **27.49 ms** (16-way SIMD) | — | 19.83 MiB | `1500006000000` |
| 06 | **4-ary BinaryHeap** (2M ops) | **44.92 ms** (Floyd bottom-up) | — | **8.95 MiB** | `1701327552` |
| 07 | **Integer Sort** (2,000,000 `i64`) | **20.63 ms** (IPS4o + LSD Radix) | — | 16.78 MiB | `529663518` |
| 08 | **Strict RFC 8259 JSON** (100k validate) | **18.26 ms** | — | 17.31 MiB | `100000` |
| 09 | **Strict JSON + 100k Field Sum** (`at_get_i64`) | **19.63 ms** | — | 17.31 MiB | `499950000` |

> Same-machine 3-way head-to-head vs **Grace 0.2.17** & **Blood 0.0.26** (`13/13` bit-exact, Apple M4 Pro, [`bench/run_3way_bench.ichor`](bench/run_3way_bench.ichor) / [`bench/results_3way.json`](bench/results_3way.json)):
> - **8/8 Stdlib Geomean**: Ichor 0.1.0 is **1.17× faster than Grace 0.2.17** (`churn` **4.73×**, `mapint` **1.16×**, `sort` **1.00×**) and **1.27× faster than Blood 0.0.26** (**1.19×** vs Blood `@overflow(wrap)`; `heap` **2.16×**, `crc32c` **1.69×**, `churn` **1.57×**, `sort` **1.47×**, `mapint` **1.35×** with 35% less RSS), while Grace/Blood edge ahead on `json`/`sha256`/`base64`.
> - **5/5 Pure Codegen**: Ichor 0.1.0 is **1.31× faster than default Blood 0.0.26** (`0.96×` vs Blood `@overflow(wrap)`), and **1.04× faster than Grace 0.2.17** on the 3 equal-work scalar kernels (`collatz`, `sieve_50m` **1.11×**, `quicksort_2m`; full disassembly notes on Grace's `_grace_opt_affine_pow` $O(\log N)$ LCG rewrite & `vec_sum` loop hoist in [`docs/VS_GRACE.md`](docs/VS_GRACE.md)).
> - Verify all 18/18 checksums in pure Ichor with [`bench/run_vs_grace.ichor`](bench/run_vs_grace.ichor).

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

Verified bit-for-bit fixed point from the **293 KiB** portable IR seed (`bootstrap/ichor_stage0.ll.gz`):

```text
  stage1.ll sha256: f98e847ca39e6dbb93db0f9e04725b287cf8976e5c87eb0464713a458537b093
  stage2.ll sha256: f98e847ca39e6dbb93db0f9e04725b287cf8976e5c87eb0464713a458537b093
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```

---

## Official Website & 4K Promo Film — Compiled Directly to Wasm32

<p align="center">
  <a href="https://ichorlang.org">
    <img src="site/poster.jpg" alt="▲ ICHOR 『REEL 01』 ▼ — 4K Constructivist Clockwork Noir Theatrical Cel-Animated Promo Film & Pure-Ichor Wasm32 Homepage" width="100%" />
  </a>
  <br />
  <sub><a href="https://ichorlang.org"><strong>▲ WATCH REEL 01 (3840×2160 · 24 FPS · 00:20 · ORIGINAL SCORE) ON ICHORLANG.ORG ▼</strong></a> · <a href="https://ichorlang.org/ichor_promo.mp4">Direct 4K MP4</a></sub>
</p>

Ichor's [official website (`ichorlang.org`)](https://ichorlang.org) is **compiled directly from pure Ichor into WebAssembly (`ichor_site.wasm`)** with **zero `.js`, `.html`, or `.css` files in the repository**:

1. **Pure-Ichor Wasm32 Web Application** ([`site/app.ichor`](site/app.ichor) → `site/ichor_site.wasm`): Compiled directly by our zero-dependency Wasm32 backend (`./build/ichor build --target wasm32 site/app.ichor -o site/ichor_site.wasm`). Executes live inside the visitor's browser WebAssembly engine to mount the entire Constructivist Clockwork Noir homepage from Wasm linear memory, render a **real-time 60 FPS 640×320 RGBA clockwork pixel framebuffer** via `i64.store32`, run **live in-browser Wasm32 compute benchmarks** (`collatz`, `sieve`, `tail_lcg`, `mandelbrot`), and run a **live interactive `2N×2N` Octagon DBM contract prover**.
2. **4K Theatrical Cel-Animated Promo Film** ([`site/ichor_promo.mp4`](site/ichor_promo.mp4)): `3840×2160 @ 24fps` Constructivist clockwork noir cel-animated short film with original score.
3. **100% Self-Hosted Zero-Dep Wasm32 Emitter & Pure-Ichor Wasm32 VM**: Compiles [`examples/wasm_island.ichor`](examples/wasm_island.ichor) (`368 B`), [`site/island.ichor`](site/island.ichor) (`400 B`), [`game/nocturne.ichor`](game/nocturne.ichor) (`4,298 B`), and [`site/app.ichor`](site/app.ichor) (`~51 KiB` full website app + Section 11 data segment) directly to WebAssembly and verifies their execution in [`tests/wasm_verify.ichor`](tests/wasm_verify.ichor).

---

## Verified Capabilities & Honest Scope (v0.1.0)

| Dimension | Ichor 0.1.0 (100% Pure `.ichor` Repository) |
|---|---|
| **Language Purity** | Compiler, runtime, bootstrapper, test runner, Wasm32 VM, 14/14 soundness audit, dual-track benchmark suite, and site generator — **0 `.go`, 0 `.c`, 0 `.h`, 0 `.rs`, 0 `.py`, 0 `.sh`, 0 `.js`, 0 `.html`** |
| **Type System & Diagnostics** | Strict static type, symbol, `let` immutability, and `take` use-after-move checker with `file:line:col` diagnostics; `i64`, IEEE-754 `f64`, `bool`, `str`, explicit `as` casts (`f64`/`i64`/`i32`/`u8`/`bool`), typed `Vec[T]` |
| **ADTs, Generics & Closures** | Algebraic `enum` with payloads + compile-time exhaustive `match`; zero-cost monomorphized generics (`fn[T]`, `struct[A, B]` + `impl[A, B]`, `Option[T]`, `Result[T, E]`); first-class `fn(T)->R` & capturing closures |
| **Multi-File Modules** | Cycle-safe `use a.b`, `use a.b as alias`, `use a.b.{sym}` with isolated module function namespaces |
| **Sound Static Verifier** | $2n \times 2n$ Antoine Miné Integer Octagon DBM with `oct_forget`, loop-mutation invalidation, multi-clause & relational `requires`, `ensures`, `with` capability enforcement, and bounds-checked `Vec[T]` + `Bytes` |
| **Zero-GC Memory & Tail Calls** | Escape-aware deterministic RAII drops (`Vec[T]`, `Bytes`, `Map`, `BinaryHeap`, `JsonDoc`, `Arena`, non-escaping `StringBuilder`/`StrVec`/`StrMap`/`struct`/`enum`) + `become` → LLVM `musttail call fastcc` |
| **Honest Current Non-Goals** | Single-threaded (no threads/async/networking/LSP/DWARF yet); lexical escape-aware RAII + `take` move checking rather than a full Rust lifetime borrow checker; relies on system `clang` for LLVM IR lowering. |

## License

[MIT](LICENSE)
