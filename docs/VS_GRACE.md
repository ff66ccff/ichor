# Ichor 0.1.0 — Honest Benchmarks, Architecture & 14/14 Soundness Audit

Every claim on this page is backed by runnable pure-Ichor source code in this repository, verified by [`tests/run_all.ichor`](../tests/run_all.ichor), [`tests/soundness_audit.ichor`](../tests/soundness_audit.ichor) (**14/14**), [`tests/wasm_verify.ichor`](../tests/wasm_verify.ichor), [`bench/run_strict_bench.ichor`](../bench/run_strict_bench.ichor), and [`bench/run_vs_grace.ichor`](../bench/run_vs_grace.ichor).

---

## 1. Track A — Strict Apples-to-Apples Pure Language Codegen (Zero Intrinsics)

To measure **pure compiler codegen quality with zero hardware-intrinsic advantage and zero stdlib algorithm shortcuts**, [`bench/run_strict_bench.ichor`](../bench/run_strict_bench.ichor) compiles **identical user-level scalar algorithms** across **Ichor 0.1.0 (`--release`)**, **C (`Homebrew clang 17.0.6 -O3 -mcpu=native -ffp-contract=off`)**, and **Go (`go1.25.7 darwin/arm64`)** on **Apple M4 Pro (`Darwin 25.2.0 arm64`)**.

- **Methodology**: 1 warmup + 7 ABBA-interleaved rounds measured in pure Ichor via POSIX `clock_gettime(CLOCK_MONOTONIC)` + `wait4().ru_maxrss` (independent child process Peak RSS, zero parent floor). Strict IEEE-754 rounding enforced across all 3 languages (`-ffp-contract=off` in C, explicit `float64(...)` fences in Go) so **every single workload produces bit-exact identical stdout across Ichor, C, and Go**. Raw JSON: [`bench/results_strict.json`](../bench/results_strict.json).

| Workload | Ichor 0.1.0 | C (`clang 17 -O3`) | Go (`1.25.7`) | Ichor vs C | Ichor vs Go | Peak RSS (Ichor / C / Go) | Bit-Exact Checksum |
|---|---:|---:|---:|---:|---:|---:|---|
| **`nbody`** (5M `f64` orbital steps) | **175.59 ms** | 173.31 ms | 307.95 ms | **0.99×** | **1.75× faster** | **1.92** / 1.92 / 3.91 MiB | `-33815829` |
| **`mandelbrot`** (2000×2000 `f64`, iter=200) | **656.92 ms** | 662.29 ms | 669.94 ms | **1.01×** | **1.02× faster** | **1.92** / 1.92 / 3.91 MiB | `329048732` |
| **`spectral_norm`** (N=2000 `Vec[f64]`) | **113.21 ms** | 109.53 ms | 148.47 ms | **0.97×** | **1.31× faster** | **1.92** / 1.92 / 3.98 MiB | `1274224152` |
| **`quicksort`** (2M `i64` user Hoare qsort) | **122.83 ms** | 120.04 ms | 128.42 ms | **0.98×** | **1.05× faster** | **16.56** / 16.55 / 19.80 MiB | `529663518` |
| **`sum_proved`** (100M `i64` `Vec` fill+sum)\* | **95.90 ms** | 75.90 ms | 115.05 ms | **0.79×** | **1.20× faster** | **764.25** / 764.25 / 768.44 MiB | `12750000000` |
| **`tailcall`** (50M `become musttail` LCG) | **70.52 ms** | 70.53 ms | 71.38 ms | **1.00×** | **1.01× faster** | **1.92** / 1.92 / 3.78 MiB | `1042931114` |
| **Track A Geomean (6/6 Bit-Exact)** | — | — | — | **0.95× C `-O3`** | **1.20× faster than Go** | **1.00× C RSS (~0.5× Go)** | **6/6 Identical** |

> \* **Honest note on `sum_proved`**: Ichor populates the 100M `Vec` via `a.push(...)` (performing a `len == cap` check on each push) before Octagon-elided summation, whereas C writes `a[i] = ...` directly into raw uninitialized `malloc` memory—accounting for the 20 ms gap (`0.79×` C), while still beating Go (`1.20×`) at identical `764.25 MiB` RSS. In `quicksort`, Ichor retains runtime bounds checks on recursive `a[i]`/`a[j]` accesses and still runs within 2% of unchecked `clang -O3` C (`0.98×`).

---

## 2. Track B — Standard Library End-to-End (Explicit HW vs Portable Scalar Disclosure)

Measured on the same **Apple M4 Pro** by [`bench/run_strict_bench.ichor`](../bench/run_strict_bench.ichor) (`1 warmup + 7 rounds`, now with **real `Bytes[i]` bounds checking + Octagon bounds elision** and **strict RFC 8259 JSON validation + real field extraction**). For every hardware-accelerated stdlib primitive, **both** the native build (`--release`) and the **100% scalar portable fallback** (`--release --arch portable`) are reported side by side so hardware acceleration is never conflated with scalar codegen:

| Workload | Native (`--release`) | Portable Scalar (`--arch portable`) | HW Boost | Peak RSS | Verified Checksum |
|---|---:|---:|---:|---:|---|
| **`crc32c`** (100 MB) | **19.36 ms** (3-way ARMv8 CRC32C) | 230.85 ms (table scalar) | 11.93× | 96.69 MiB | `2380675165` |
| **`sha256`** (64 MiB) | **38.59 ms** (ARMv8 Crypto) | 180.65 ms (FIPS 180-4 scalar) | 4.68× | 65.31 MiB | `c46af5af…3fc11` |
| **`base64`** (32 MiB roundtrip) | **18.94 ms** (ARMv8 NEON `vtbl4`) | 49.14 ms (scalar) | 2.59× | 108.02 MiB | `33595392` |
| **`churn`** (4.0 GB = 500×8 MB RAII `Vec`) | **248.85 ms** (verified 500× `malloc`/`free` in `-O3` IR) | — | — | **8.95 MiB** | `248999187750` |
| **`mapint`** (1M ins + 1M get + 500k del) | **27.49 ms** (16-way SIMD SwissTable) | — | — | 19.83 MiB | `1500006000000` |
| **`heap`** (1M push + 1M pop) | **44.92 ms** (4-ary Floyd BinaryHeap) | — | — | **8.95 MiB** | `1701327552` |
| **`sort`** (2,000,000 `i64`) | **20.63 ms** (IPS4o + LSD Radix) | — | — | 16.78 MiB | `529663518` |
| **`json`** (100k records, strict RFC 8259 validate+tape) | **18.26 ms** | — | — | 17.31 MiB | `100000` |
| **`json_strict`** (100k strict validate + **sum all 100k `score` fields**) | **19.63 ms** (`at_get_i64` × 100,000) | — | — | 17.31 MiB | `499950000` |

---

## 3. Same-Machine 3-Way Head-to-Head: Ichor 0.1.0 vs Grace 0.2.17 vs Blood 0.0.26

Measured live on the same **Apple M4 Pro (`Darwin 25.2.0 arm64`)** by [`bench/run_3way_bench.ichor`](../bench/run_3way_bench.ichor) (`1 warmup + 7 cyclic-interleaved rounds`, `clock_gettime(CLOCK_MONOTONIC)` + `wait4().ru_maxrss`, **13/13 bit-exact stdout parity** across all three compilers). Raw JSON: [`bench/results_3way.json`](../bench/results_3way.json).

### 3a. Pure Language Codegen (5 Workloads, Zero HW Intrinsics)

| Workload | Ichor 0.1.0 | Grace 0.2.17 | Blood 0.0.26 (default) | Blood 0.0.26 (`@overflow(wrap)`) | Ichor vs Grace | Ichor vs Blood (def / wrap) | Peak RSS (I / G / B) |
|---|---:|---:|---:|---:|---:|---:|---:|
| **`collatz`** (1..1M) | **149.63 ms** | 149.01 ms | 176.41 ms | 115.93 ms | **1.00×** | **1.18×** / 0.77× | 1.92 / 1.92 / 1.92 MiB |
| **`sieve_50m`** (50M `Bytes`) | **132.27 ms** | 147.21 ms | 150.69 ms | 138.29 ms | **1.11×** | **1.14×** / **1.05×** | 48.98 / 48.98 / 49.09 MiB |
| **`quicksort_2m`** (2M `i64`) | **151.51 ms** | 152.26 ms | 149.28 ms | 150.78 ms | **1.00×** | 0.99× / **1.00×** | 16.56 / 16.56 / 16.69 MiB |
| **`vec_sum`** (500×1M loads)\* | **49.00 ms** | 9.72 ms\* | 142.24 ms | 48.11 ms | 0.20×\* | **2.90×** / 0.98× | 8.95 / 11.05 / 9.08 MiB |
| **`tail_lcg`** (50M LCG)\* | **85.48 ms** | 10.56 ms\* | 87.27 ms | 88.66 ms | 0.12×\* | **1.02×** / **1.04×** | 1.92 / 1.92 / 1.92 MiB |
| **Geomean (5/5 vs Blood; 3/3 equal-work vs Grace)** | — | — | — | — | **1.04×** (3/3)\* | **1.31×** / 0.96× (5/5) | **Parity / Lower** |

> \* **Disassembly Audit (`otool -tV`) on Grace 0.2.17**: On `tail_lcg`, Grace 0.2.17's compiler emits `bl _grace_opt_affine_pow`, replacing the 50,000,000-step LCG with 26 iterations of $O(\log N)$ modular affine exponentiation (vs Ichor 85.48 ms, Blood 87.27 ms, and `clang -O3` C 70.53 ms all executing 50M serial steps). On `vec_sum`, Grace hoists the outer loop into a single pass followed by `mul x19, x11, #500` (vs Ichor 49.00 ms & Blood wrap 48.11 ms executing all 500M loads). On the 3 equal-work codegen benchmarks (`collatz`, `sieve_50m`, `quicksort_2m`), Ichor averages **1.04× faster than Grace 0.2.17**; across all 5 codegen benchmarks, Ichor averages **1.31× faster than default Blood 0.0.26** (`0.96×` vs Blood `@overflow(wrap)`).

### 3b. 8 Standard Library Workloads (Ichor 0.1.0 vs Grace 0.2.17 vs Blood 0.0.26)

| Workload | Ichor 0.1.0 (native / portable) | Grace 0.2.17 | Blood 0.0.26 | Ichor vs Grace | Ichor vs Blood | Peak RSS (I / G / B) |
|---|---:|---:|---:|---:|---:|---:|
| **`crc32c`** (100 MB) | **28.50 ms** (268.31 ms port) | 26.26 ms | 48.28 ms | 0.92× | **1.69×** | **96.67** / 96.67 / 96.83 MiB |
| **`sha256`** (64 MiB) | **55.71 ms** (217.44 ms port) | 50.91 ms | 52.02 ms | 0.91× | 0.93× | **65.31** / 65.31 / 65.41 MiB |
| **`base64`** (32 MiB) | **32.40 ms** (67.10 ms port) | 31.92 ms | 30.90 ms | 0.99× | 0.95× | 108.02 / 108.02 / **76.16** MiB |
| **`churn`** (4.0 GB RAII `Vec`) | **282.34 ms** | 1,336.76 ms | 443.54 ms (264.00 wrap) | **4.73×** | **1.57×** (0.94× wrap) | 8.95 / 8.94 / 9.09 MiB |
| **`mapint`** (2.5M ops) | **34.28 ms** | 39.67 ms | 46.16 ms | **1.16×** | **1.35×** | **19.83** / 19.83 / 30.61 MiB |
| **`heap`** (2M ops) | **60.38 ms** | 57.74 ms | 130.22 ms | 0.96× | **2.16×** | **8.94** / 8.94 / 9.08 MiB |
| **`sort`** (2M `i64`) | **20.31 ms** | 20.37 ms | 29.86 ms | **1.00×** | **1.47×** | 16.78 / 16.84 / 16.70 MiB |
| **`json`** (100k strict RFC 8259) | **23.21 ms** | 18.34 ms | 15.30 ms | 0.79× | 0.66× | **17.33** / 18.70 / 21.33 MiB |
| **8/8 Stdlib Geomean** | **13/13 Bit-Exact** | — | — | **1.17× faster** | **1.27×** (**1.19×** wrap) | **Lowest JSON/Map RSS** |

> Archived Grace 0.2.5 snapshot (`2.77×` geomean prior to Grace adding ARMv8 HW crypto/SIMD in 0.2.17) remains preserved in [`bench/results_vs_grace.json`](../bench/results_vs_grace.json).

---

## 4. 14 / 14 Anti-Cheat Soundness & Language Completeness Audit (CI-Enforced)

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

---

## 5. Verified Self-Hosting Fixed Point (Stage-1 == Stage-2)

```text
$ ./build/ichor_stage0 build --no-lto bootstrap/bootstrap.ichor -o build/bootstrap && ./build/bootstrap --verify
  stage1.ll sha256: 0c8bf43ed05d3d4814e3b571023f2e3e6824b8fc126d4b723cdae8070c80766a
  stage2.ll sha256: 0c8bf43ed05d3d4814e3b571023f2e3e6824b8fc126d4b723cdae8070c80766a
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```
