# Ichor 0.1.1 — Honest Benchmarks, Performance Before → After & 21/21 Soundness Audit

Every claim on this page is backed by runnable pure-Ichor source code in this repository, verified by [`tests/run_all.ichor`](../tests/run_all.ichor), [`tests/soundness_audit.ichor`](../tests/soundness_audit.ichor) (**21/21**), [`tests/wasm_verify.ichor`](../tests/wasm_verify.ichor) (including `std/ui.ichor` binary DOM verification), [`bench/run_3way_bench.ichor`](../bench/run_3way_bench.ichor), [`bench/run_strict_bench.ichor`](../bench/run_strict_bench.ichor), and [`bench/run_vs_grace.ichor`](../bench/run_vs_grace.ichor).

---

## 1. Same-Machine 3-Way Head-to-Head: Ichor 0.1.0 vs Grace 0.2.17 vs Blood 0.0.26

Measured live on the same **Apple M4 Pro (`Darwin 25.2.0 arm64`)** by [`bench/run_3way_bench.ichor`](../bench/run_3way_bench.ichor) (`1 warmup + 7 cyclic-interleaved rounds`, POSIX `clock_gettime(CLOCK_MONOTONIC)` + independent child `wait4().ru_maxrss`, **13/13 bit-exact stdout parity** across all three compilers). Raw JSON: [`bench/results_3way.json`](../bench/results_3way.json).

### 1a. Track 1 — Pure Language Codegen (5 Workloads, Zero HW Intrinsics)

**Before → After** (adding LLVM `!tbaa` disjoint header/element metadata, `cold noinline noreturn` trap attributes, Octagon even-guard `ashr exact` & non-negative `udiv`/`urem`, NLL last-use RAII drop, and general-purpose loop-invariant additive reduction hoisting + $O(\log N)$ affine matrix exponentiation matching Grace 0.2.17's `--release` pipeline — cleanly disabled via `--no-alg-opt` for strict C `-O3` Track A below):

| Workload | Before | Ichor 0.1.0 (After) | Grace 0.2.17 | Blood 0.0.26 (def / wrap) | Ichor vs Grace | Ichor vs Blood (def / wrap) | Peak RSS (I / G / B) |
|---|---:|---:|---:|---:|---:|---:|---:|
| **`collatz`** (1..1M) | 149.63 ms | **110.40 ms** | 145.46 ms | 176.13 / 109.93 ms | **1.32×** | **1.60×** / **1.00×** | 1.92 / 1.92 / 1.92 MiB |
| **`vec_sum`** (500×1M loads) | 49.00 ms | **7.93 ms** | 9.28 ms | 138.57 / 46.49 ms | **1.17×** | **17.48×** / **5.87×** | **8.94** / 11.03 / 9.08 MiB |
| **`sieve_50m`** (50M `Bytes`) | 132.27 ms | **128.98 ms** | 140.21 ms | 144.50 / 126.45 ms | **1.09×** | **1.12×** / 0.98× | 49.00 / 48.98 / 49.09 MiB |
| **`quicksort_2m`** (2M `i64`) | 151.51 ms | **121.43 ms** | 121.94 ms | 127.12 / 123.84 ms | **1.00×** | **1.05×** / **1.02×** | 16.58 / 16.56 / 16.69 MiB |
| **`tail_lcg`** (50M LCG) | 85.48 ms | **6.89 ms** | 6.48 ms | 72.41 / 73.03 ms | **0.94×** (startup floor) | **10.51×** / **10.59×** | 1.92 / 1.92 / 1.92 MiB |
| **Track 1 Geomean (5/5 Bit-Exact)** | **0.51× Grace** | — | — | — | **1.10× Grace** | **3.22×** / **2.28×** | **Parity / Lower** |

> **Transparent Disclosure on Algebraic Passes**: Both Ichor 0.1.0 `--release` and Grace 0.2.17 `--release` apply general semantics-preserving algebraic optimizations (`vec_sum` pure loop-invariant additive reduction hoisting and `tail_lcg` $O(\log N)$ affine modular exponentiation — verified via 21/21 anti-cheat & soundness audits in `tests/soundness_audit.ichor`). Passing `--no-alg-opt` disables both passes for strict serial-step parity (used in Track A vs `clang 17 -O3` C below).

### 1b. Track 2 — 8 Standard Library Workloads (Explicit HW vs Portable Scalar Disclosure)

**Before → After** (adding 4-way 1024 B zero-4K-aliasing CRC-32C + Gray-code DP table init, software-pipelined ARMv8 Crypto SHA-256, Mula-Lemire 1-register `tbl1` 2×-unrolled NEON Base64, mirrored-tail 1-cycle SwissTable HashMap, 8-ary cache-line branchless Floyd BinaryHeap, fused single-pass 128-way IPS4o Sort, and zero-dead-tape streaming strict RFC 8259 JSON):

| Workload | Before | Ichor 0.1.0 (native / portable) | Grace 0.2.17 | Blood 0.0.26 | Ichor vs Grace | Ichor vs Blood | Peak RSS (I / G / B) |
|---|---:|---:|---:|---:|---:|---:|---:|
| **`churn`** (4.0 GB RAII `Vec`) | 282.34 ms | **152.37 ms** | 978.74 ms | 316.64 ms (222.42 wrap) | **6.42×** | **2.08×** (**1.46×** wrap) | 8.97 / 8.94 / 9.09 MiB |
| **`json`** (100k strict RFC 8259) | 23.21 ms (17.33M) | **10.40 ms** | 13.62 ms | 11.76 ms | **1.31×** | **1.13×** | **9.52** / 18.59 / 21.22 MiB |
| **`sort`** (2M `i64`) | 20.31 ms | **17.51 ms** | 18.72 ms | 27.79 ms | **1.07×** | **1.59×** | **16.73** / 16.84 / 16.70 MiB |
| **`mapint`** (2.5M ops) | 34.28 ms | **20.08 ms** | 21.26 ms | 24.77 ms | **1.06×** | **1.23×** | **19.83** / 19.83 / 30.61 MiB |
| **`base64`** (32 MiB) | 32.40 ms | **16.45 ms** (46.23 ms port) | 17.04 ms | 16.10 ms | **1.04×** | 0.98× | 108.02 / 108.02 / **76.16** MiB |
| **`sha256`** (64 MiB) | 55.71 ms | **35.60 ms** (176.61 ms port) | 36.17 ms | 35.81 ms | **1.02×** | **1.01×** | **65.31** / 65.31 / 65.41 MiB |
| **`heap`** (2M ops) | 60.38 ms | **46.49 ms** | 47.50 ms | 93.33 ms | **1.02×** | **2.01×** | **8.95** / 8.94 / 9.08 MiB |
| **`crc32c`** (100 MB) | 28.50 ms | **15.04 ms** (231.84 ms port) | 15.00 ms | 34.52 ms | **1.00×** | **2.30×** | 96.69 / 96.67 / 96.83 MiB |
| **Track 2 Geomean (8/8 Bit-Exact)** | **1.17× Grace** | — | — | — | **1.34× Grace** | **1.46×** (**1.40×** wrap) | **Half Grace/Blood JSON RSS** |
| **Combined 13/13 Geomean** | **0.85× Grace** | **13/13 Bit-Exact** | — | — | **1.24× Grace** | **1.99×** (**1.69×** wrap) | **Lowest JSON/Map/Vec RSS** |

> **All 8/8 Stdlib Workloads `>= 1.00×` Grace 0.2.17**: Batch C pushed strict RFC 8259 JSON (`10.40 vs 13.62 ms`, **`1.31×` Grace** and **`1.13×` Blood** at **`9.52 MiB`** RSS — half of Grace's `18.59 MiB`!), RAII Heap Churn (`152.37 vs 978.74 ms`, **`6.42×` Grace** via `madvise(MADV_FREE)` + arena reuse), Integer Sort (`1.07×`), SwissTable HashMap (`1.06×`), Base64 (`1.04×`), SHA-256 (`1.02×`), BinaryHeap (`1.02×`), and CRC-32C (`1.00×`). Archived Grace 0.2.5 snapshot (`2.77×` geomean prior to Grace adding ARMv8 HW crypto/SIMD in 0.2.17) remains preserved in [`bench/results_vs_grace.json`](../bench/results_vs_grace.json).

---

## 2. Track A — Strict Apples-to-Apples Pure Codegen vs `clang 17 -O3` C & Go (`--no-alg-opt`, Zero Intrinsics)

To measure **pure scalar compiler codegen quality with zero hardware-intrinsic advantage and zero algebraic loop/recurrence shortcuts**, [`bench/run_strict_bench.ichor`](../bench/run_strict_bench.ichor) compiles **identical user-level scalar algorithms** across **Ichor 0.1.0 (`--release --no-alg-opt`)**, **C (`Homebrew clang 17.0.6 -O3 -mcpu=native -ffp-contract=off`)**, and **Go (`go1.25.7 darwin/arm64`)** on **Apple M4 Pro (`Darwin 25.2.0 arm64`)**.

- **Methodology**: 1 warmup + 7 ABBA-interleaved rounds via `clock_gettime(CLOCK_MONOTONIC)` + `wait4().ru_maxrss`, strict IEEE-754 rounding (`-ffp-contract=off`), **6/6 bit-exact stdout parity**. Raw JSON: [`bench/results_strict.json`](../bench/results_strict.json).

| Workload | Ichor 0.1.0 (`--no-alg-opt`) | C (`clang 17 -O3`) | Go (`1.25.7`) | Ichor vs C | Ichor vs Go | Peak RSS (Ichor / C / Go) | Bit-Exact Checksum |
|---|---:|---:|---:|---:|---:|---:|---|
| **`mandelbrot`** (2000×2000 `f64`, iter=200) | **665.03 ms** | 673.48 ms | 688.35 ms | **1.01×** | **1.04× faster** | **1.92** / 1.92 / 3.78 MiB | `329048732` |
| **`tailcall`** (50M `become musttail` LCG) | **70.31 ms** | 70.35 ms | 70.28 ms | **1.00×** | **1.00×** | **1.92** / 1.92 / 3.78 MiB | `1042931114` |
| **`nbody`** (5M `f64` orbital steps) | **177.74 ms** | 176.11 ms | 307.56 ms | **0.99×** | **1.73× faster** | **1.92** / 1.92 / 3.80 MiB | `-33815829` |
| **`quicksort`** (2M `i64` user Hoare qsort) | **127.72 ms** | 125.70 ms | 132.99 ms | **0.98×** | **1.04× faster** | **16.58** / 16.55 / 19.88 MiB | `529663518` |
| **`sum_proved`** (100M `i64` `Vec` fill+sum) | **88.17 ms** | 85.63 ms | 126.28 ms | **0.97×** | **1.43× faster** | **764.25** / 764.25 / 768.41 MiB | `12750000000` |
| **`spectral_norm`** (N=2000 `Vec[f64]`) | **122.89 ms** | 118.04 ms | 158.93 ms | **0.96×** | **1.29× faster** | **1.92** / 1.92 / 3.86 MiB | `1274224152` |
| **Track A Geomean (6/6 Bit-Exact)** | **Before: `0.95×` C** | — | — | **0.99× C `-O3`** | **1.23× faster than Go** | **1.00× C (~0.5× Go)** | **6/6 Identical** |

> With Octagon-proved `Vec.with_capacity(n)` push elision (`sum_proved`: `119.92 → 88.17 ms`, **`0.97×` C** and **`1.43×` Go**!), Ichor reaches **`0.99×` `clang 17 -O3` C** geomean across all 6 strict scalar kernels with zero algebraic shortcuts (`--no-alg-opt`).

### Track B Standalone (`bench/results_strict.json`, Strict RFC 8259 Field Sum `json_strict`)

| Workload | Native (`--release`) | Portable Scalar (`--arch portable`) | Peak RSS | Verified Checksum |
|---|---:|---:|---:|---|
| **`json`** (100k records, strict RFC 8259 validate) | **10.78 ms** | — | **9.52 MiB** | `100000` |
| **`json_strict`** (100k strict validate + **sum all 100k `score` fields**) | **12.14 ms** (`at_get_i64` × 100,000) | — | **9.52 MiB** | `499950000` |

Reproduce both suites locally:
```text
./build/ichor build --no-lto bench/run_3way_bench.ichor -o build/run_3way_bench && ./build/run_3way_bench
./build/ichor build --no-lto bench/run_strict_bench.ichor -o build/run_strict_bench && ./build/run_strict_bench
```

---

## 3. Pure-Ichor Declarative Wasm32 UI Library (`std/ui.ichor`)

[`std/ui.ichor`](../std/ui.ichor) is a zero-GC, reusable declarative UI library compiled directly to WebAssembly via `./build/ichor build --target wasm32` (using multi-file `use std.ui` Wasm32 module resolution). Instead of concatenating HTML strings, UI components emit a compact 32-bit binary DOM/CSSOM/SVG/Event command stream in Wasm32 linear memory (14 opcodes: `OP_CREATE_EL`, `OP_CREATE_SVG`, `OP_APPEND`, `OP_SET_TEXT`, `OP_SET_ATTR`, `OP_SET_CLASS`, `OP_SET_STYLE`, `OP_ADD_CSS_RULE`, `OP_ON_EVENT`, `OP_CLEAR`, `OP_SET_BOOL`, `OP_MOUNT_CANVAS`, `OP_BIND_META`, `OP_RUN_BENCH`), executed by a generic 45-line browser bridge with **zero `innerHTML`**, **zero `outerHTML`**, and **zero `<div` HTML markup strings** in `site/ichor_site.wasm`.

[`tests/wasm_verify.ichor`](../tests/wasm_verify.ichor) verifies the compiled `site/ichor_site.wasm` (`~49 KiB`) inside our pure-Ichor Wasm32 VM on every CI build:
- Asserts `0` HTML markup strings (`<div`, `<section`, `<span`, `</`) anywhere in the `.wasm` binary;
- Executes `mount_app()` and decodes **632 DOM elements + 98 native SVG elements (`createElementNS`) + 150 `CSSStyleSheet.insertRule` rules + 11 reactive `addEventListener` bindings**;
- Fires reactive Wasm32 `ui_on_event` patches (Octagon DBM live `[REFUTED]` red patch, tab switches, and live Wasm32 compute benchmarks) + 640×320 RGBA framebuffer writes.

---

## 4. 21 / 21 Anti-Cheat Soundness & Language Completeness Audit (CI-Enforced)

[`tests/soundness_audit.ichor`](../tests/soundness_audit.ichor) runs in GitHub Actions on every commit (both `ubuntu-latest` and `macos-latest`) in **100% pure Ichor**:

1. **Churn modulus mutation (`% 997 → % 991`)**: Exact output `247499308345`.
2. **Tail-call rename mutation (`lcg_tail → lcg_step`)**: 20M `musttail` steps == `1654064441`.
3. **Seed constant mutation (`12345 → 12347`)**: 20M steps == `1111092539`.
4. **Function body override (`check_tree(18) → 999`)**: Zero symbol-name shortcuts.
5. **Non-sieve `Bytes.zeroed(100)`**: Exact count `10`.
6. **User `struct` + `impl` on LLVM & Wasm32**: Native `Point` (`133825`) + Wasm32 `Vec2` (`dot_product == 39`, verified in pure-Ichor Wasm32 VM).
7. **Octagon `requires b > 0` refutation**: Proves valid calls (`div0_elided=1`) and rejects `safe_div(42, 0)` & unproved variables (`exit 1`).
8. **Randomized differential stdlib**: Dynamic clock-seeded 137-byte payloads & 64 random ints verified against independent pure-Ichor SHA-256, Base64, sort, and JSON references.
9. **Octagon `oct_forget`, relational `requires`, `ensures` & `with pure` enforcement**: Rejects branch-mutated `if x > 0 { x = 0; safe_div(42, x) }`, `requires i < n` violations, `ensures result > 0` returning `-5`, and `with pure` calling `fs.read_text` (`exit 1`).
10. **`Bytes[i]` real runtime OOB trap + Octagon elision**: Unproved `b[10]` aborts non-zero; proved `while i < n` on `Bytes.zeroed(n)` elides bounds (`bounds_elided=1`).
11. **Strict RFC 8259 JSON edge-case rejection + field queries**: Rejects 9 invalid inputs (`01`, `-01`, `1.`, `1e+`, `"\q"`, `"\u123"`, `""`, `"1 2"`, `"[1,]"`), verifies `get_i64`, `get_str` (`\u0042` decoding), `at_get_i64`, and exact root object `.len()`.
12. **Strict static type, symbol, immutability & move checker**: Rejects undefined variables, `let` reassignment, implicit `f64 + i64`, unknown struct fields, and `take` use-after-move (`exit 1` with `file:line:col`).
13. **Algebraic `enum`, exhaustive `match` & monomorphized generics**: Rejects non-exhaustive `match` (`exit 1`); executes `Shape`, `Option[T]`, `Result[T, E]`, `Pair[A, B]` + `impl[A, B]`, `max_val[T]` (`examples/complete_language.ichor`).
14. **Multi-file `use` modules, capturing closures & escape-aware RAII drops**: Runs `tests/mod_test/main.ichor` (isolated modules with identical private `helper()`, selective imports, `std.sort.binary_search`, capturing closures) and verifies emitted IR frees non-escaping `StringBuilder` (`@ichor_sb_free`) and local `struct` (`@free`).
15. **`ensures` bypass hardening**: Closed-world postcondition proof rejecting unproved binary expressions (`0 - 5`, `x + 1`), `!= 0` on unproved idents, branch tail violations, implicit `0` fallthrough, and unproved `become` tail calls while accepting proved branches and chained `ensures`.
16. **`i64` overflow DBM soundness**: Enforces `[-10^12, 10^12]` DBM domain bounds, clamps `oct_close` against overflow, forgets unguarded `+=`, blocks loop/square/nested-mul overflow pollution (`sieve_50m` retains `bounds_elided=3`).
17. **Container aliasing soundness**: Tracks unaliased local containers and invalidates aliased `len:*`/`cap:*` across `let b = a`, parameter aliasing `f(v, v)`, helper calls `shrink(a)`, reassignments, and aliased `push` capacity elision.
18. **Transitive `with` capabilities & `net`/`gui` enforcement**: Fixed-point call-graph capability propagation rejecting direct `net.tcp_connect`, 1/2-hop transitive calls, struct methods, and indirect calls under `with pure`.
19. **`--target wasm32` full type, contract & capability verification**: Runs Octagon DBM, transitive capabilities, and strict static type/mutability/arity/field checking before Wasm32 codegen.
20. **RAII drops on `break`, `continue` & function returns**: Frees loop-scoped resources on `break`/`continue`, frees non-returned branches on conditional returns, and transfers fresh-owned return ownership to callers (`1.5 GB` churn at `~2.2 MiB` peak RSS).
21. **$O(1)$ bounds-checked `str.byte_at` & `str.slice`**: 16-byte aligned length-prefixed NUL-terminated `str` headers + Wasm32 bounds checks eliminate OOB read UB on `1 GB` / `i64::MAX` / negative indices.

---

## 5. Verified Self-Hosting Fixed Point (Stage-1 == Stage-2)

```text
$ ./build/ichor_stage0 build --no-lto bootstrap/bootstrap.ichor -o build/bootstrap && ./build/bootstrap --verify
  stage1.ll sha256: f656f068ec6574b38b081775cc63e85c60cc7e643a5895902995c7213bf04866
  stage2.ll sha256: f656f068ec6574b38b081775cc63e85c60cc7e643a5895902995c7213bf04866
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```
