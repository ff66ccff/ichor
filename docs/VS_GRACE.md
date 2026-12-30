# Ichor 0.6.0 — Honest Zero-LLVM Benchmarks, Before → After vs Grace 0.3.8 & 35/35 Soundness + Fuzzing Audit

Every claim on this page is backed by runnable pure-Ichor source code in this repository, verified by [`tests/run_all.ichor`](../tests/run_all.ichor), [`tests/soundness_audit.ichor`](../tests/soundness_audit.ichor) (**35/35**), [`tests/compiler_fuzz.ichor`](../tests/compiler_fuzz.ichor) (211/211), [`tests/diff_fuzz.ichor`](../tests/diff_fuzz.ichor) (256/256 == `8222573548489961324`), [`tests/verifier_fuzz.ichor`](../tests/verifier_fuzz.ichor) (46 exploits + 256 random, 0 unsound), [`tests/stdlib_db_http_test.ichor`](../tests/stdlib_db_http_test.ichor), [`tests/live_db_ci_test.ichor`](../tests/live_db_ci_test.ichor), [`tests/wasm_verify.ichor`](../tests/wasm_verify.ichor), and [`bench/run_vs_grace.ichor`](../bench/run_vs_grace.ichor) (**18/18 bit-exact**).

---

## 0. Ichor 0.6.0 vs Grace 0.3.8 — Dual-ISA Zero-LLVM Paired ABBA Benchmarks

In `v0.6.0`, Ichor closed the zero-LLVM performance and footprint gap across **both Apple Silicon ARM64 and Linux x86-64** with **0% LLVM / 0% Clang / 0% MSVC / 100% pure `.ichor`**:
- Minimal Linux x86-64 ELF64 shrunk **`263,512 B → 8,448 B` (`31.2×` smaller)**, linking `libc.so.6` only with **`1.0 MiB` (`1,024 KiB`) Peak RSS**.
- Added general dual-ISA bit-exact AVX2/NEON auto-vectorization (`MOP_VEC_SUM_I64`, `FILL_MASK`, `FILL_MOD`, `SPECTRAL_ROW`, 8-wide IEEE-754 `ESCAPE_F64`), runtime-probed x86-64 SHA-NI / AVX2 / SSE4.2 + ARMv8.2 Crypto / NEON kernels, 4-way CRC-32C + GF(2) combine, zero-call leaf SwissTable & 4-ary Floyd Heap, Warren magic div/mod, diamond if-conversion, and guarded loop-inversion LICM.

Measured with `Grace v0.3.8`'s own paired ABBA runner (`bench/vs_ichor.py --rounds 5`, ratio `< 1.00×` = Ichor faster):

### 0a. Apple Silicon macOS ARM64 (`mote`, `PATH=/nonexistent`, 18/18 Bit-Exact)

| Track / Workload | Before (`v0.5.0` vs Grace) | `v0.6.0` Ichor | Grace `0.3.8` | **`v0.6.0` Ratio** | Peak RSS (I / G) |
|---|---:|---:|---:|---:|---:|
| **`base64`** (32 MiB) | `3.76×` | **`22.23 ms`** | `33.57 ms` | **`0.66×`** | `111.2 / 78.4 MiB` |
| **`json`** (100k RFC 8259) | `1.04×` | **`12.43 ms`** | `18.43 ms` | **`0.67×`** | **`10.4`** / `27.3 MiB` |
| **`crc32c`** (100 MB) | `1.01×` | **`18.29 ms`** | `25.05 ms` | **`0.73×`** | `99.6 / 99.5 MiB` |
| **`sha256`** (64 MiB) | `0.98×` | **`35.57 ms`** | `37.82 ms` | **`0.94×`** | **`67.4`** / `67.5 MiB` |
| **`heap`** (2M ops) | `4.53×` | `85.87 ms` | `85.72 ms` | **`1.00×`** | `9.7 / 9.6 MiB` |
| **`sort`** (2M `i64`) | `1.85×` | `24.36 ms` | `20.25 ms` | `1.20×` | **`17.66`** / `17.68 MiB` |
| **`mapint`** (2.5M ops) | `1.43×` | `44.95 ms` | `35.13 ms` | `1.28×` | `20.9 / 20.8 MiB` |
| **`churn`** (4.0 GB RAII) | `5.69×` | `218.13 ms` | `166.72 ms` | `1.31×` | `9.8 / 9.6 MiB` |
| **Track 1 Stdlib Geomean** | **`2.01×`** | — | — | **`0.94×` (Ichor 1.06× faster)** | **5/8 `<=` RSS** |
| **`vec_sum`** (500×1M) | `1.01×` | **`5.71 ms`** | `7.85 ms` | **`0.73×`** | **`9.7`** / `14.0 MiB` |
| **`sum_proved`** (100M) | `1.76×` | **`127.67 ms`** | `167.04 ms` | **`0.76×`** | `783.2 / 783.1 MiB` |
| **`mandelbrot`** (2000²) | `7.76×` | **`199.66 ms`** | `214.88 ms` | **`0.93×`** | `1.9 / 1.8 MiB` |
| **`spectral_norm`** (2000) | `2.82×` | **`129.70 ms`** | `136.47 ms` | **`0.95×`** | `1.9 / 1.9 MiB` |
| **`tail_lcg`** (50M) | `1.09×` | **`5.29 ms`** | `5.49 ms` | **`0.96×`** | `1.9 / 1.8 MiB` |
| **`collatz`** (1..1M) | `1.35×` | `189.17 ms` | `185.24 ms` | `1.02×` | `1.9 / 1.8 MiB` |
| **`sieve_50m`** (50M) | `1.24×` | `229.92 ms` | `213.32 ms` | `1.08×` | `50.7 / 50.6 MiB` |
| **`quicksort_2m`** (2M) | `1.36×` | `164.91 ms` | `145.16 ms` | `1.14×` | `17.5 / 17.4 MiB` |
| **`nbody`** (5M `f64`) | `1.10×` | `263.52 ms` | `218.59 ms` | `1.21×` | `1.9 / 1.8 MiB` |
| **Track 2 Codegen Geomean** | **`1.68×`** | — | — | **`0.96×` (Ichor 1.04× faster, 5/9)** | **Parity / Lower** |
| **Track 3 Build & Self-Host** | `0.72–1.62×` | **`851.3 ms`** | `1487.6 ms` | **6/6 cold wins (`0.42–0.96×`)** | **1.75× faster self-host** |

### 0b. Linux x86-64 (`xiaomi-gpu` WSL2, AMD Ryzen AI MAX+ 395, host `loadavg = 50.7`)

| Track / Workload | Before (`v0.5.0` vs Grace) | `v0.6.0` Ichor | Grace `0.3.8` | **`v0.6.0` Ratio** | Peak RSS / Size |
|---|---:|---:|---:|---:|---:|
| **Minimal ELF64** | `263,512 B` | **`8,448 B`** | `~10 KiB` | **`31.2×` smaller** | **`1.0 MiB`** (`libc.so.6` only) |
| **`crc32c`** (100 MB) | `1.44×` | **`22.05 ms`** | `30.72 ms` | **`0.72×`** | `96.5 / 95.3 MiB` |
| **`heap`** (2M ops) | `2.75×` | **`277.15 ms`** | `300.71 ms` | **`0.92×`** | `8.5 / 7.6 MiB` |
| **`churn`** (4.0 GB RAII) | `14.97×` | **`199.99 ms`** | `201.51 ms` | **`0.99×`** | `9.2 / 7.5 MiB` |
| **`sha256`** (64 MiB) | `25.66×` | `69.73 ms` | `68.88 ms` | **`1.01×`** | `64.8 / 63.9 MiB` |
| **`base64`** (32 MiB) | `14.22×` | `27.79 ms` | `23.74 ms` | `1.17×` | `75.8 / 74.7 MiB` |
| **`json`** (100k RFC 8259) | `2.31×` | `28.61 ms` | `15.57 ms` | `1.84×` | **`9.8`** / `17.3 MiB` |
| **`mapint`** (2.5M ops) | `3.19×` | `205.08 ms` | `110.64 ms` | `1.85×` | `19.6 / 18.4 MiB` |
| **`sort`** (2M `i64`) | `3.27×` | `98.22 ms` | `32.61 ms` | `3.01×` (`2.24×` prior) | `16.9 / 15.3 MiB` |
| **Track 1 Stdlib Geomean** | **`5.18×`** | — | — | **`1.30×`** (`1.18×` prior) | **JSON 1.77× lower** |
| **`spectral_norm`** | `7.99×` | **`136.97 ms`** | `233.33 ms` | **`0.59×`** | `1.5 / 1.0 MiB` |
| **`sum_proved`** | `2.60×` | **`128.02 ms`** | `196.27 ms` | **`0.65×`** | `764.0 / 762.8 MiB` |
| **`vec_sum`** | `2.38×` | **`6.53 ms`** | `7.67 ms` | **`0.85×`** | **`9.2`** / `11.7 MiB` |
| **`mandelbrot`** | `42.69×` | **`205.88 ms`** | `228.90 ms` | **`0.90×`** (**47.4× gain**) | `1.5 / 1.0 MiB` |
| **`collatz`** | `2.82×` | `235.67 ms` | `186.96 ms` | `1.26×` | `1.5 / 1.0 MiB` |
| **`quicksort_2m`** | `1.71×` | `368.02 ms` | `284.58 ms` | `1.29×` | `16.6 / 15.1 MiB` |
| **`sieve_50m`** | `1.55×` | `357.86 ms` | `268.04 ms` | `1.34×` | `48.8 / 47.5 MiB` |
| **`nbody`** | `6.50×` | `647.37 ms` | `318.72 ms` | `2.03×` | `1.5 / 1.0 MiB` |
| **`tail_lcg`** | `1.37×` | `1.29 ms` | `0.55 ms` | `2.35×` (glibc startup) | `1.5 / 1.0 MiB` |
| **Track 2 Codegen Geomean** | **`3.73×`** | — | — | **`1.13×`** (`1.01×` prior) | **`1.5 MiB` floor** |
| **Track 3 Build & Self-Host** | `0.64–1.72×` | **`2664.6 ms`** | `3455.0 ms` | **6/6 cold wins (`0.36–0.66×`)** | **1.30× faster self-host** |

> **Honest Tradeoff Boundaries & Rollback Toggles**:
> - Remaining gaps: `nbody` (AoS struct layout vs Grace SoA), x86-64 `sort` (GPR pressure in 128-way IPS4o), `mapint`, and Linux `tail_lcg` dynamic `glibc` startup (`1.29 ms` vs `0.55 ms` static). The WSL2 run executed under heavy shared host load (`loadavg = 50.7`).
> - Runtime ISA safety & opt-out: pre-AVX2/pre-SHA-NI x86-64 and ARMv8.0 Linux ARM64 CPUs automatically run portable scalar paths with zero `SIGILL`. Set `ICHOR_NO_HW_SHA2=1` to force scalar SHA-256 on any arch, or `ICHOR_NO_THP=1` to disable Linux `MADV_HUGEPAGE`.

---

## 0 (Archived). Ichor 0.2.0 Zero-LLVM Native Codegen — Historical Progression

In `v0.2.0`, Ichor replaced LLVM/Clang entirely with a **15,373-line pure-`.ichor` native compiler backend** (SSA MIR + MIR optimizer + ARM64/x86-64 codegen & hot-slot register promotion + direct Mach-O SHA-256 code-signing linker + direct ELF64 dynamic linker).

**We refuse to hide zero-LLVM runtime numbers behind old LLVM numbers.** Below are the real, measured `v0.2.0` zero-LLVM compile times and run times on real hardware (`PATH=/nonexistent`, zero Clang, zero LLVM), showing our exact **Before → After** optimization progression (Initial Zero-LLVM → `mir_opt` → **Zero-Phi Hot-Slot Register Promotion**) alongside archived `v0.1.1` LLVM `-O3` reference times:

### 0a. Apple Silicon macOS ARM64 (`mica`, `PATH=/nonexistent`, 18/18 Bit-Exact)

| Workload | Compile Time (`v0.2.0`) | Initial Zero-LLVM | After `mir_opt` | **v0.2.0 After Reg-Promo** | Zero-LLVM Speedup | Archived v0.1.1 LLVM `-O3` | Bit-Exact Checksum |
|---|---:|---:|---:|---:|---:|---:|---|
| **Compiler Self-Host** (18.3k LOC) | **264.3 ms** | ~320 ms | 201 ms | **264.3 ms** | — | ~4–6 s (Clang) | `6488166b...` |
| **`codegen/nbody`** (5M `f64`) | **19.0 ms** | 829 ms | 732 ms | **296.0 ms** | **2.80×** | 177.7 ms (Go: 307.6 ms) | `-33815829` |
| **`codegen/mandelbrot`** (2000² `f64`) | **14.5 ms** | 2027 ms | 1343 ms | **1076.4 ms** | **1.88×** | 665.0 ms | `329048732` |
| **`codegen/spectral_norm`** (N=2000) | **19.5 ms** | 770 ms | 612 ms | **356.5 ms** | **2.16×** | 122.9 ms | `1274224152` |
| **`codegen/sieve_50m`** (50M `Bytes`) | **14.4 ms** | ~300 ms | ~220 ms | **166.5 ms** | **~1.8×** | 129.0 ms | `72619546875435` |
| **`codegen/collatz`** (1..1M) | **19.2 ms** | ~420 ms | ~290 ms | **189.9 ms** | **~2.2×** | 110.4 ms | `131434424` |
| **`codegen/quicksort`** (2M `i64`) | **16.0 ms** | ~410 ms | ~310 ms | **233.5 ms** | **~1.8×** | 127.7 ms | `529663518` |
| **`codegen/sum_proved`** (100M `Vec`) | **13.6 ms** | — | — | **206.9 ms** | — | 88.2 ms | `12750000000` |
| **`codegen/tailcall`** (50M LCG) | **17.1 ms** | — | — | **2.8 ms** | — | 6.9 ms | `1042931114` |
| **`codegen/vec_sum`** (500×1M) | **13.6 ms** | — | — | **3.8 ms** | — | 7.9 ms | `248998078500` |
| **`std_ichor/json`** (100k RFC 8259) | **16.0 ms** | ~24 ms | ~17 ms | **11.8 ms** | **~2.0×** | 10.4 ms (Grace: 13.6 ms) | `100000` |
| **`std_ichor/json_strict`** (100k sum) | **22.1 ms** | ~35 ms | ~26 ms | **18.0 ms** | **~1.9×** | 12.1 ms | `499950000` |
| **`std_ichor/crc32c`** (100 MB HW) | **14.2 ms** | ~35 ms | ~25 ms | **19.0 ms** | **~1.8×** | 15.0 ms | `2380675165` |
| **`std_ichor/sort`** (2M `i64`) | **14.0 ms** | ~55 ms | ~40 ms | **26.6 ms** | **~2.1×** | 17.5 ms (Blood: 27.8 ms) | `529663518` |
| **`std_ichor/mapint`** (2.5M ops) | **16.2 ms** | ~80 ms | ~60 ms | **45.3 ms** | **~1.8×** | 20.1 ms | `1500006000000` |
| **`std_ichor/heap`** (2M ops) | **15.5 ms** | — | — | **182.1 ms** | — | 46.5 ms | `1701327552` |
| **`std_ichor/base64`** (32 MiB port) | **14.2 ms** | ~180 ms | ~130 ms | **98.7 ms** | **~1.8×** | 46.2 ms (port) / 16.5 ms (HW) | `33595392` |
| **`std_ichor/sha256`** (64 MiB port) | **14.8 ms** | 744 ms | 585 ms | **510.1 ms** | **1.46×** | 176.6 ms (port) / 35.6 ms (HW) | `c46af5af...` |
| **`std_ichor/churn`** (4.0 GB RAII) | **14.7 ms** | — | — | **626.7 ms** | — | 152.4 ms (Grace: 978.7 ms) | `248999187750` |

### 0b. Linux x86-64 (`xiaomi-gpu` WSL2, ZERO Clang, 18/18 Bit-Exact)

| Workload | Compile Time (`v0.2.0`) | Run Time (`v0.2.0` x86-64) |
|---|---:|---:|
| **Compiler Self-Host** (18.3k LOC -> ELF64) | **561.7 ms** | **561.7 ms** |
| **`std_ichor/json`** (100k strict RFC 8259) | 30.1 ms | **27.7 ms** |
| **`std_ichor/sort`** (2M `i64`) | 26.9 ms | **58.5 ms** |
| **`std_ichor/crc32c`** (100 MB HW SSE4.2) | 24.8 ms | **79.5 ms** |
| **`codegen/collatz`** (1..1M) | 45.8 ms | **278.4 ms** |
| **`codegen/sieve_50m`** (50M `Bytes`) | 27.4 ms | **329.2 ms** |
| **`codegen/quicksort`** (2M `i64`) | 29.0 ms | **419.6 ms** |
| **`codegen/nbody`** (5M `f64`) | 28.5 ms | **1096.5 ms** |
| **`codegen/spectral_norm`** (N=2000) | 32.0 ms | **1266.6 ms** |
| **`codegen/mandelbrot`** (2000² `f64`) | 26.6 ms | **4479.8 ms** |

> **Honest Tradeoff Boundaries & Rollback/Repro**:
> - **Where `v0.2.0` Zero-LLVM wins**: Zero external toolchain (`PATH=/nonexistent`), **14–22 ms** native builds (**~15–20× faster compile times** than Clang/LLVM), bit-for-bit cross-architecture reproducibility (`macOS ARM64 <-> Linux x86-64`), and competitive runtime on JSON (`11.8 ms`, faster than Grace 0.2.17), Sort (`26.6 ms`, faster than Blood), N-Body (`296 ms`, faster than Go 1.25.7), CRC-32C (`19.0 ms`), and Sieve (`166.5 ms`).
> - **Where `v0.2.0` Zero-LLVM is slower than LLVM `-O3`**: Compute-heavy floating-point/integer loops lack LLVM's LICM, GVN, auto-vectorization, and software pipelining (~1.3×–2.8× slower than LLVM `-O3`), and `sha256`/`base64` run portable scalar until ARMv8 Crypto/NEON `tbl` encoders are added. On x86-64, SysV AMD64 has 0 callee-saved XMM registers and only 5 callee-saved GPRs, causing higher register spill pressure on FP loops inside non-leaf functions than ARM64 (10 callee-saved GPRs + 8 callee-saved FPRs).
> - **Reproduce**: `PATH=/nonexistent ./build/ichor build bench/run_vs_grace.ichor -o build/run_vs_grace && ./build/run_vs_grace`.

---

## 1. Archived v0.1.1 LLVM-Backend Reference: Ichor 0.1.0 vs Grace 0.2.17 vs Blood 0.0.26

> **Label**: The tables in Sections 1 and 2 below are **archived `v0.1.1` LLVM-backend measurements** (preserved on git tag `v0.1.1` and in [`bench/results_3way.json`](../bench/results_3way.json) / [`bench/results_strict.json`](../bench/results_strict.json)) for transparent historical comparison against `v0.2.0`'s zero-LLVM backend above.

Measured live on **Apple M4 Pro (`Darwin 25.2.0 arm64`)** by [`bench/run_3way_bench.ichor`](../bench/run_3way_bench.ichor) (`1 warmup + 7 cyclic-interleaved rounds`, POSIX `clock_gettime(CLOCK_MONOTONIC)` + independent child `wait4().ru_maxrss`, **13/13 bit-exact stdout parity**):

### 1a. Track 1 — Pure Language Codegen (Archived v0.1.1 LLVM Backend)

| Workload | Before | Ichor 0.1.0 (LLVM) | Grace 0.2.17 | Blood 0.0.26 (def / wrap) | Ichor vs Grace | Ichor vs Blood (def / wrap) | Peak RSS (I / G / B) |
|---|---:|---:|---:|---:|---:|---:|---:|
| **`collatz`** (1..1M) | 149.63 ms | **110.40 ms** | 145.46 ms | 176.13 / 109.93 ms | **1.32×** | **1.60×** / **1.00×** | 1.92 / 1.92 / 1.92 MiB |
| **`vec_sum`** (500×1M loads) | 49.00 ms | **7.93 ms** | 9.28 ms | 138.57 / 46.49 ms | **1.17×** | **17.48×** / **5.87×** | **8.94** / 11.03 / 9.08 MiB |
| **`sieve_50m`** (50M `Bytes`) | 132.27 ms | **128.98 ms** | 140.21 ms | 144.50 / 126.45 ms | **1.09×** | **1.12×** / 0.98× | 49.00 / 48.98 / 49.09 MiB |
| **`quicksort_2m`** (2M `i64`) | 151.51 ms | **121.43 ms** | 121.94 ms | 127.12 / 123.84 ms | **1.00×** | **1.05×** / **1.02×** | 16.58 / 16.56 / 16.69 MiB |
| **`tail_lcg`** (50M LCG) | 85.48 ms | **6.89 ms** | 6.48 ms | 72.41 / 73.03 ms | **0.94×** | **10.51×** / **10.59×** | 1.92 / 1.92 / 1.92 MiB |
| **Track 1 Geomean (5/5)** | **0.51× Grace** | — | — | — | **1.10× Grace** | **3.22×** / **2.28×** | **Parity / Lower** |

### 1b. Track 2 — 8 Standard Library Workloads (Archived v0.1.1 LLVM Backend)

| Workload | Before | Ichor 0.1.0 LLVM (native / portable) | Grace 0.2.17 | Blood 0.0.26 | Ichor vs Grace | Ichor vs Blood | Peak RSS (I / G / B) |
|---|---:|---:|---:|---:|---:|---:|---:|
| **`churn`** (4.0 GB RAII `Vec`) | 282.34 ms | **152.37 ms** | 978.74 ms | 316.64 ms (222.42 wrap) | **6.42×** | **2.08×** (**1.46×** wrap) | 8.97 / 8.94 / 9.09 MiB |
| **`json`** (100k strict RFC 8259) | 23.21 ms | **10.40 ms** | 13.62 ms | 11.76 ms | **1.31×** | **1.13×** | **9.52** / 18.59 / 21.22 MiB |
| **`sort`** (2M `i64`) | 20.31 ms | **17.51 ms** | 18.72 ms | 27.79 ms | **1.07×** | **1.59×** | **16.73** / 16.84 / 16.70 MiB |
| **`mapint`** (2.5M ops) | 34.28 ms | **20.08 ms** | 21.26 ms | 24.77 ms | **1.06×** | **1.23×** | **19.83** / 19.83 / 30.61 MiB |
| **`base64`** (32 MiB) | 32.40 ms | **16.45 ms** (46.23 ms port) | 17.04 ms | 16.10 ms | **1.04×** | 0.98× | 108.02 / 108.02 / **76.16** MiB |
| **`sha256`** (64 MiB) | 55.71 ms | **35.60 ms** (176.61 ms port) | 36.17 ms | 35.81 ms | **1.02×** | **1.01×** | **65.31** / 65.31 / 65.41 MiB |
| **`heap`** (2M ops) | 60.38 ms | **46.49 ms** | 47.50 ms | 93.33 ms | **1.02×** | **2.01×** | **8.95** / 8.94 / 9.08 MiB |
| **`crc32c`** (100 MB) | 28.50 ms | **15.04 ms** (231.84 ms port) | 15.00 ms | 34.52 ms | **1.00×** | **2.30×** | 96.69 / 96.67 / 96.83 MiB |
| **Combined 13/13 Geomean** | **0.85× Grace** | **13/13 Bit-Exact** | — | — | **1.24× Grace** | **1.99×** (**1.69×** wrap) | **Lowest JSON/Map/Vec RSS** |

---

## 2. Archived v0.1.1 Track A — Strict Scalar Codegen vs `clang 17 -O3` C & Go (`--no-alg-opt`)

| Workload | Ichor 0.1.0 LLVM (`--no-alg-opt`) | C (`clang 17 -O3`) | Go (`1.25.7`) | Ichor vs C | Ichor vs Go | Peak RSS (Ichor / C / Go) | Bit-Exact Checksum |
|---|---:|---:|---:|---:|---:|---:|---|
| **`mandelbrot`** (2000×2000 `f64`) | **665.03 ms** | 673.48 ms | 688.35 ms | **1.01×** | **1.04×** | **1.92** / 1.92 / 3.78 MiB | `329048732` |
| **`tailcall`** (50M `become`) | **70.31 ms** | 70.35 ms | 70.28 ms | **1.00×** | **1.00×** | **1.92** / 1.92 / 3.78 MiB | `1042931114` |
| **`nbody`** (5M `f64`) | **177.74 ms** | 176.11 ms | 307.56 ms | **0.99×** | **1.73×** | **1.92** / 1.92 / 3.80 MiB | `-33815829` |
| **`quicksort`** (2M `i64`) | **127.72 ms** | 125.70 ms | 132.99 ms | **0.98×** | **1.04×** | **16.58** / 16.55 / 19.88 MiB | `529663518` |
| **`sum_proved`** (100M `Vec`) | **88.17 ms** | 85.63 ms | 126.28 ms | **0.97×** | **1.43×** | **764.25** / 764.25 / 768.41 MiB | `12750000000` |
| **`spectral_norm`** (N=2000) | **122.89 ms** | 118.04 ms | 158.93 ms | **0.96×** | **1.29×** | **1.92** / 1.92 / 3.86 MiB | `1274224152` |
| **Track A Geomean** | **Before: `0.95×` C** | — | — | **0.99× C `-O3`** | **1.23× Go** | **1.00× C (~0.5× Go)** | **6/6 Identical** |

---

## 3. Pure-Ichor Declarative Wasm32 UI Library (`std/ui.ichor`)

[`std/ui.ichor`](../std/ui.ichor) compiles directly to WebAssembly via `PATH=/nonexistent ./build/ichor build --target wasm32`, emitting a compact 32-bit binary DOM/CSSOM/SVG/Event command stream with **zero `innerHTML`**, **zero `outerHTML`**, and **zero `<div` HTML markup strings** in `site/ichor_site.wasm`. [`tests/wasm_verify.ichor`](../tests/wasm_verify.ichor) verifies every opcode, reactive `ui_on_event` patch, compute benchmark, and 640×320 RGBA framebuffer inside our pure-Ichor Wasm32 VM on every CI build.

---

## 4. 30 / 30 Anti-Cheat Soundness, Fuzzing & Stdlib Client Audit (CI-Enforced)

[`tests/soundness_audit.ichor`](../tests/soundness_audit.ichor) runs in GitHub Actions on every commit (`ubuntu-latest` + `macos-latest`, **zero Clang installed**) in **100% pure Ichor**:

1. **Churn modulus mutation (`% 997 → % 991`)**: Exact output `247499308345`.
2. **Tail-call rename mutation (`lcg_tail → lcg_step`)**: 20M `become` steps == `1654064441`.
3. **Seed constant mutation (`12345 → 12347`)**: 20M steps == `1111092539`.
4. **Function body override (`check_tree(18) → 999`)**: Zero symbol-name shortcuts.
5. **Non-sieve `Bytes.zeroed(100)`**: Exact count `10`.
6. **User `struct` + `impl` on Native & Wasm32**: Native `Point` (`133825`) + Wasm32 `Vec2` (`dot_product == 39`).
7. **Octagon `requires b > 0` refutation**: Proves valid calls (`div0_elided=1`) and rejects `safe_div(42, 0)` & unproved variables (`exit 1`).
8. **Randomized differential stdlib**: Clock-seeded 137-byte payloads & 64 random ints verified against independent SHA-256, Base64, sort, and JSON references.
9. **Octagon `oct_forget`, relational `requires`, `ensures` & `with pure` enforcement**: Rejects mutated branch vars, `i >= n`, `ensures < 0`, and `pure` calling `fs.read_text`.
10. **`Bytes[i]` real runtime OOB trap + Octagon elision**: Unproved `b[10]` aborts non-zero; proved `while i < n` elides bounds (`bounds_elided=1`).
11. **Strict RFC 8259 JSON edge-case rejection + field queries**: Rejects 9 invalid inputs (`01`, `-01`, `1.`, `1e+`, `"\q"`, `"\u123"`, `""`, `"1 2"`, `"[1,]"`), verifies `get_i64`/`get_str`/`at_get_i64`.
12. **Strict static type, symbol, immutability & move checker**: Rejects undefined vars, `let` reassignment, `f64 + i64`, unknown fields, and `take` use-after-move.
13. **Algebraic `enum`, exhaustive `match` & monomorphized generics**: Rejects non-exhaustive `match`; runs `examples/complete_language.ichor`.
14. **Multi-file `use` modules, capturing closures & escape-aware RAII MIR drops**: Runs `tests/mod_test/main.ichor` and verifies `@ichor_sb_free`/`@free` in `--emit-mir`.
15. **`ensures` bypass hardening**: Closed-world postcondition proof rejecting unproved binary expressions, `!= 0`, branch tail violations, fallthrough, and `become`.
16. **`i64` overflow DBM soundness**: Enforces `[-10^12, 10^12]` DBM domain bounds, clamps `oct_close`, forgets unguarded `+=`, blocks loop/square/nested-mul overflow pollution.
17. **Container aliasing soundness**: Invalidates aliased `len:*`/`cap:*` across `let b = a`, parameter aliasing, helper calls, reassignments, and aliased `push`.
18. **Transitive `with` capabilities & `net`/`gui` enforcement**: Fixed-point call-graph propagation rejecting direct/transitive/method/indirect `net`/`fs`/`sys`/`gui` under `with pure`.
19. **`--target wasm32` full type, contract & capability verification**: Enforces Octagon DBM, capabilities, and type/mutability/arity checking before Wasm32 emission.
20. **RAII drops on `break`, `continue` & function returns**: Verifies `1.5 GB` churn over `break`/`continue`/returns at `~2.2 MiB` peak RSS + MIR free calls.
21. **$O(1)$ bounds-checked `str.byte_at` & `str.slice`**: 16-byte length-prefixed headers + Wasm32 bounds checks eliminate OOB read UB on `1 GB` / `i64::MAX` / negative indices.
22. **Zero-LLVM / Zero-Toolchain Native Build & Run**: Compiles and executes Mach-O/ELF64 under `PATH=/nonexistent` (zero `clang`, `ld`, `as`, `codesign`, `chmod`, `uname`).
23. **Strict Lexer, Strict Parser & Multi-File `^` Caret Diagnostics**: Rejects unterminated strings/comments, illegal characters, missing delimiters, dangling operators, unknown types (`Striing`, `i32`), and asserts source-line + `^` caret output.
24. **Duplicate Definitions, Missing/Void Returns, Control-Flow & `become` Checking**: Rejects duplicate fns/structs/enums/fields/params, missing returns, returning values from `void`, stray `break`/`continue`, `if`/`else` branch mismatches, and wrong `become` arity/return types.
25. **Loop `take` Use-After-Move & User `Ptr` Lockdown**: Rejects `take` of outer variables inside loops (`use_after_move_in_loop`) and locks `Ptr` conversion strictly to internal runtime code.
26. **Cross-Arch Defined `i64::MIN / -1` & Strict IEEE-754 `NaN`**: Verifies `i64::MIN / -1 == i64::MIN` and `i64::MIN % -1 == 0` without x86-64 hardware `SIGFPE`, plus `NaN != NaN == 1` and `NaN == NaN == 0`.
27. **Adversarial Compiler Crash/Hang Fuzzer ([`tests/compiler_fuzz.ichor`](../tests/compiler_fuzz.ichor))**: 211 crafted pathological, 320-deep nested, PRNG-token, and byte-mutated inputs — **0 crashes, 0 hangs, 0 silent accepts**.
28. **Differential Codegen & ABI Fuzzer ([`tests/diff_fuzz.ichor`](../tests/diff_fuzz.ichor))**: 20-arg mixed GPR/FPR stack-arg ABI, 32 simultaneously live variables across calls & loops, 50,000-step 8-arg & 10-arg stack-arg `become` self-tailcalls, and 256 randomized generated kernels matching an independent pure-Ichor reference interpreter bit-for-bit (`8222573548489961324`) on both ARM64 and x86-64.
29. **Type-Directed Stdlib DB/Net Capability Enforcement**: Tracks local/parameter struct types during transitive capability analysis; rejects `sqlite.open`, `net.tcp_listen`, and transitive `pg.connect` under `with pure` while cleanly accepting `with fs.Read, fs.Write` / `with net.Connect` with zero cross-struct false positives.
30. **Real Stdlib Database, HTTP/1.1 & Crypto Client Suite ([`tests/stdlib_db_http_test.ichor`](../tests/stdlib_db_http_test.ichor))**: Verifies real `libsqlite3` (WAL, on-disk persistence, BLOB/NULL/f64, rollback, SQLi defense), real loopback TCP `std.pg` (RFC 7677 SCRAM-SHA-256 + Extended Parse/Bind/Execute), `std.mysql` (`caching_sha2_password` + result sets/NULL/ERR), `std.redis` (RESP2/RESP3), `std.http` (POST JSON + chunked encoding + server), and RFC/FIPS crypto vectors — complemented in CI by [`tests/live_db_ci_test.ichor`](../tests/live_db_ci_test.ichor) running against live official `postgres:16`, `mysql:8.0`, and `redis:7` containers.

---

## 5. Verified Self-Hosting Fixed Point & DDC "Trusting Trust" Audit

```text
$ PATH=/nonexistent ./build/ichor_stage0 build bootstrap/bootstrap.ichor -o build/bootstrap
$ PATH=/nonexistent ./build/bootstrap --verify
  stage1 binary sha256: f3a0541d350384aff2939bca44d12a377d7e9a3c79b931575d19f4c8c06a1051
  stage2 binary sha256: f3a0541d350384aff2939bca44d12a377d7e9a3c79b931575d19f4c8c06a1051
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical native executable!)
```

### Independent Diverse Double-Compiling (DDC) Verification (Defeating Ken Thompson's "Trusting Trust")

To verify that the gzipped native bootstrap seeds (`bootstrap/ichor_stage0.*.gz`) contain zero hidden trojans without trusting any binary seed:

1. Check out the text-only LLVM IR seed preserved permanently on git tag `v0.1.1`: `git show v0.1.1:bootstrap/ichor_stage0.ll.gz | gzip -dc > /tmp/v011.ll`.
2. Build `v0.1.1` with any independent C/LLVM compiler: `clang -O3 -Wno-override-module /tmp/v011.ll -o /tmp/ichor_v011 -lm`.
3. Compile `compiler/ichorc.ichor` through three stages:
   ```sh
   /tmp/ichor_v011 build --no-lto compiler/ichorc.ichor -o /tmp/ddc_s1
   /tmp/ddc_s1 build --target macos-arm64 compiler/ichorc.ichor -o /tmp/ddc_s2 && chmod +x /tmp/ddc_s2
   PATH=/nonexistent /tmp/ddc_s2 build compiler/ichorc.ichor -o /tmp/ddc_s3
   ```
4. Verify SHA-256 of `v0.3.0` binaries across macOS ARM64 & Linux x86-64 (`PATH=/nonexistent`):
   - `macos-arm64`: `f3a0541d350384aff2939bca44d12a377d7e9a3c79b931575d19f4c8c06a1051`
   - `linux-x64`:   `a25f6a943754d3bf15f9b32510636a65179a30c6023c78848452cd0393aaf223`
   - `linux-arm64`: `3619bc6d40e7798ebb9c72882497afd2b558446fee0325512e33a6c6a50ea907`

Every byte matches the committed seeds AND matches cross-compilation from Linux x86-64 (`PATH=/nonexistent`) identically.
