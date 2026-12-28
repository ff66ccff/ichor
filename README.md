<p align="center">
  <img src="assets/ichor-logo.svg" alt="Ichor — The Liquid-Gold Systems Language" width="100%" />
</p>

<p align="center">
  <strong>100% Self-Hosted (Stage-1 == Stage-2) · Zero GC · Real 2n×2n Octagon DBM Proofs · Executable Algebraic Effects · Triple Backends (LLVM / C11 / Zero-Dep Wasm32)</strong>
</p>

<p align="center">
  <a href="https://ichorlang.org"><strong>Official Website — ichorlang.org (Built by Ichor)</strong></a> ·
  <a href="docs/SPEC.md">Language Spec</a> ·
  <a href="docs/VS_GRACE.md">Architecture vs Grace</a> ·
  <a href="bench/results_vs_grace.json">Raw Benchmark JSON</a>
</p>

---

## Head-to-Head vs Grace 0.2.5 — 8 / 8 Clean Sweep

<p align="center">
  <img src="bench/ichor_vs_grace.png" alt="Ichor 0.1.0 vs Grace 0.2.5 Strict Head-to-Head Benchmark Comparison" width="100%" />
</p>

All 8 official stdlib workloads compiled with **100% self-hosted `ichor 0.1.0`** vs **self-hosted `grace 0.2.5`** on **Apple M4 Pro (`Darwin 25.2.0 arm64`)**, 1 warmup + 7 ABBA-interleaved rounds, true Peak RSS via `vfork()` + `execvp()` + `wait4().ru_maxrss` (zero parent-process RSS floor), and **8/8 bit-for-bit identical stdout checksums verified**:

| # | Workload | Ichor 0.1.0 | Grace 0.2.5 | Speedup | Peak RSS (Ichor vs Grace) | Checksum |
|---:|---|---:|---:|---:|---:|---|
| 01 | **CRC-32C Checksum** (100 MB) | **20.75 ms** | 401.19 ms | **19.33× faster** | 96.69 vs 96.69 MiB | `2380675165` |
| 02 | **SHA-256 Digest** (64 MiB) | **37.20 ms** | 175.86 ms | **4.73× faster** | **65.28** vs 65.31 MiB | `c46af5af…3fc11` |
| 03 | **Zero-GC Heap Churn** (4.0 GB RAII) | **305.56 ms** | 1,012.58 ms | **3.31× faster** | 8.97 vs 8.97 MiB | `248999187750` |
| 04 | **Base64 Roundtrip** (32 MiB)\* | **27.01 ms** | 56.46 ms | **2.09× faster** | **108.00** vs 108.02 MiB | `33595392` |
| 05 | **SwissTable HashMap** (2.5M ops) | **24.79 ms** | 51.60 ms | **2.08× faster** | **19.83** vs 19.84 MiB | `1500006000000` |
| 06 | **RFC 8259 JSON Tape** (100k recs, 7.8 MB) | **13.04 ms** | 17.01 ms | **1.30× faster** | **16.45** vs 18.70 MiB | `100000` |
| 07 | **Integer Sort** (2,000,000 `i64`) | **16.39 ms** | 20.47 ms | **1.25× faster** | 16.75 vs 16.75 MiB | `529663518` |
| 08 | **4-ary BinaryHeap** (2M ops) | **51.78 ms** | 62.37 ms | **1.20× faster** | **8.94** vs 8.95 MiB | `1701327552` |
| | **SUMMARY** | **8 / 8 Wins** | **0 / 8 Wins** | **2.67× Geomean** | **≤ Grace on 8/8 (1.02×)** | **8/8 Bit-Exact** |

> \* **Fairness disclosure on Base64**: Grace 0.2.5's original `bench/std_grace/base64.grace` silently miscompiled local shadowing (`let enc = enc.base64_encode_bytes(b); let dec = enc.base64_decode(enc)`) into `dec = 0`, skipping decode entirely. We renamed the local to `encoded` in both programs so Grace executed the full 32 MiB roundtrip and matched the exact mathematical checksum `33595392`. Reproduce everything with `python3 bench/run_vs_grace.py`.

---

## Zero-Dependency Self-Hosting Bootstrap (Stage-1 == Stage-2)

Bootstrap the native self-hosted compiler (`compiler/ichorc.ichor`) using **only `clang` and `gzip`** — zero Go, Rust, Python, or Node required:

```sh
git clone https://github.com/yetone/ichor && cd ichor
sh bootstrap/build.sh --verify
```

Verified bit-for-bit fixed point from the **87 KiB** seed (`bootstrap/ichor_stage0.ll.gz`):

```text
  stage1.ll sha256: 7f9824dd16e046df14851e1fe17dc9d84fd9c67e95e3f4aa9cead961059aed45
  stage2.ll sha256: 7f9824dd16e046df14851e1fe17dc9d84fd9c67e95e3f4aa9cead961059aed45
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```

**Zero Go, zero Rust, zero Python, zero Node in the compiler or toolchain** — the entire compiler (`compiler/ichorc.ichor`), Octagon DBM verifier, LLVM IR emitter, and 398-byte Wasm32 binary emitter are written in 100% pure Ichor.

---

## Official Website — Built with Ichor Itself

Ichor's [official website (`ichorlang.org`)](https://ichorlang.org) is dogfooded end-to-end by Ichor:

1. **Static Site Generator in Pure Ichor** ([`site/gen_site.ichor`](site/gen_site.ichor)): Compiled natively by our self-hosted compiler (`build/ichor`) to generate [`site/index.html`](site/index.html) and embed a live ARMv8 hardware SHA-256 fingerprint of its own body.
2. **398-Byte Zero-Dependency Wasm32 Island** ([`site/island.ichor`](site/island.ichor) → [`site/island.wasm`](site/island.wasm)): Compiled directly by Ichor's **100% self-hosted Wasm32 backend** (zero Go, zero LLVM), running 4 live exported functions (`collatz_steps`, `fib_iter`, `prime_count`, `oct_prove_bounds`) natively in visitors' browsers.

```sh
./build/ichor build --release site/gen_site.ichor -o build/gen_site
./build/gen_site
```

---

## Why Ichor?

| Capability | Ichor 0.1.0 |
|---|---|
| **Self-Hosting Compiler** | `compiler/ichorc.ichor` (~2,330 lines pure Ichor) with **Stage-1 == Stage-2 SHA-256 fixed point** & 71 KiB `clang+gzip` seed |
| **Static Verifier** | Real Antoine Miné **$2n \times 2n$ Integer Octagon DBM** (`±x ± y ≤ c`, Floyd-Warshall strong closure, integer tightening, widening fixpoints, refutation counterexamples, zero-overhead bounds & div-by-zero elision) |
| **Algebraic Effects** | Real **one-shot delimited continuations (`ctl`/`resume`)**, row-polymorphic effect inference, and seeded discrete-event simulation (`task.deterministic(seed)`) |
| **Ownership & Memory** | **Zero GC**, zero `'a` lifetime annotations, **modular split-borrows** (`self.{mut score, level}`), linear **`must`** obligations (`File`/`Tx`/`Task`), deterministic RAII scope drops (**4.0 GB churn in 8.97 MiB Peak RSS**) |
| **Type System** | Full Hindley-Milner generics, traits + blanket impls + `dyn Trait`, Maranget exhaustiveness, compile-time RE2/SQL/JSON/route validators |
| **Triple Backends** | Modern opaque-pointer **LLVM IR + ThinLTO** (`musttail call fastcc`, `getelementptr inbounds`), portable **C11**, and **zero-dep Wasm32** (430 B island) |
| **Hardware-Native Stdlib** | 3-way HW CRC-32C (`__crc32cd`/`_mm_crc32_u64`), ARMv8 Crypto SHA-256, NEON `vtbl4` Base64, 16-way SIMD SwissTable, 4-ary Floyd BinaryHeap, 256B block-buffered IPS4o Radix Sort, NEON flat-tape RFC 8259 JSON |
| **Tooling (Stage-0 CLI)** | `run`, `build` (`llvm`/`c`/`wasm32`), `check`, `test`, `fmt`, `lint`, `audit`, `repl`, `lsp` (JSON-RPC 2.0), incremental SHA-256 early-cutoff builds |

---

## Quick Start (100% Self-Hosted — Only `clang` + `gzip` Needed)

```sh
# 1. Bootstrap & verify Stage-1 == Stage-2 bit-for-bit fixed point
sh bootstrap/build.sh --verify

# 2. Run the full native self-hosted test suite (Octagon DBM + musttail + Wasm32 + stdlib)
sh tests/run_all.sh

# 3. Compile native executables, run tests, verify Octagon proofs, or emit Wasm32 directly
./build/ichor build --release bench/std_ichor/sort.ichor -o build/sort
./build/ichor build --target wasm32 site/island.ichor -o site/island.wasm
./build/ichor check tests/selfhost_suite.ichor
./build/ichor test tests/selfhost_suite.ichor
```

## License

[MIT](LICENSE)
