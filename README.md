<p align="center">
  <a href="https://ichorlang.org">
    <img src="assets/ichor-logo.png" alt="▲ ICHOR 『0.1』 ▼ — 100% Pure-Ichor Self-Hosted Zero-GC Systems Language" width="100%" />
  </a>
</p>

<p align="center">
  <strong>100% Pure-Ichor Self-Hosted Compiler, Runtime &amp; Website (0% Go · 0% C · 0% Rust · 0% JavaScript) · Stage-1 == Stage-2 · Zero GC · Real 2n×2n Octagon DBM · 8/8 Anti-Cheat Soundness Mutations · LLVM + Zero-Dep Wasm32</strong>
</p>

<p align="center">
  <a href="https://ichorlang.org"><strong>Official Website — ichorlang.org (Built by Ichor)</strong></a> ·
  <a href="docs/SPEC.md">Language Spec</a> ·
  <a href="docs/VS_GRACE.md">Architecture &amp; Soundness Audit</a> ·
  <a href="tests/soundness_audit.py">8/8 Anti-Cheat Suite</a> ·
  <a href="bench/results_vs_grace.json">Raw Benchmark JSON</a>
</p>

---

## Head-to-Head vs Grace 0.2.5 — 8 / 8 Clean Sweep

<p align="center">
  <img src="bench/ichor_vs_grace.png" alt="Ichor 0.1.0 vs Grace 0.2.5 Strict Head-to-Head Benchmark Comparison" width="100%" />
</p>

All 8 official stdlib workloads compiled with **100% pure-Ichor self-hosted `ichor 0.1.0`** (pure-Ichor compiler + pure-Ichor runtime, **0 Go files, 0 C files**) vs **self-hosted `grace 0.2.5`** on **Apple M4 Pro (`Darwin 25.2.0 arm64`)**, 1 warmup + 7 ABBA-interleaved rounds, true Peak RSS via `posix_spawn()` + `wait4().ru_maxrss` (zero parent-process RSS floor), and **8/8 bit-for-bit identical stdout checksums verified**:

| # | Workload | Ichor 0.1.0 | Grace 0.2.5 | Speedup | Peak RSS (Ichor vs Grace) | Checksum |
|---:|---|---:|---:|---:|---:|---|
| 01 | **CRC-32C Checksum** (100 MB) | **20.48 ms** | 407.36 ms | **19.89× faster** | **96.67** vs 96.69 MiB | `2380675165` |
| 02 | **SHA-256 Digest** (64 MiB) | **37.51 ms** | 163.87 ms | **4.37× faster** | 65.31 vs 65.31 MiB | `c46af5af…3fc11` |
| 03 | **Zero-GC Heap Churn** (4.0 GB RAII) | **237.91 ms** | 1,004.94 ms | **4.22× faster** | **8.95** vs 8.97 MiB | `248999187750` |
| 04 | **Base64 Roundtrip** (32 MiB)\* | **19.83 ms** | 53.64 ms | **2.71× faster** | **108.00** vs 108.02 MiB | `33595392` |
| 05 | **SwissTable HashMap** (2.5M ops) | **22.61 ms** | 48.59 ms | **2.15× faster** | 19.84 vs 19.84 MiB | `1500006000000` |
| 06 | **4-ary BinaryHeap** (2M ops) | **42.55 ms** | 53.40 ms | **1.26× faster** | **8.94** vs 8.95 MiB | `1701327552` |
| 07 | **Integer Sort** (2,000,000 `i64`) | **16.10 ms** | 18.50 ms | **1.15× faster** | 16.77 vs 16.75 MiB | `529663518` |
| 08 | **RFC 8259 JSON Tape** (100k recs, 7.8 MB) | **14.75 ms** | 16.42 ms | **1.11× faster** | **16.47** vs 18.70 MiB | `100000` |
| | **SUMMARY** | **8 / 8 Wins** | **0 / 8 Wins** | **2.77× Geomean** | **1.02× Geomean RSS** | **8/8 Bit-Exact** |

> \* **Fairness disclosure on Base64**: Grace 0.2.5's original `bench/std_grace/base64.grace` silently miscompiled local shadowing (`let enc = enc.base64_encode_bytes(b); let dec = enc.base64_decode(enc)`) into `dec = 0`, skipping decode entirely. We renamed the local to `encoded` in both programs so Grace executed the full 32 MiB roundtrip and matched the exact mathematical checksum `33595392`. Reproduce everything with `python3 bench/run_vs_grace.py`.

---

## Zero Cheats, Zero Stubs — 8 / 8 Anti-Cheat Soundness Audit

Inspired by the [Kampfer soundness audit](https://grace.egoist.dev/kampfer), [`tests/soundness_audit.py`](tests/soundness_audit.py) runs on every CI build to prove Ichor executes genuine compiled code with zero benchmark shortcuts and zero vaporware claims:

- **Mutation 1–5 (Anti-Cheat)**: Mutating churn modulus (`% 997 → % 991`), renaming 20M-step tail-call functions (`lcg_tail → lcg_step`), mutating LCG seeds (`12345 → 12347`), overriding `check_tree` body to `return 999`, and non-sieve `Bytes.zeroed(100)` loops all produce exact mathematical results.
- **Mutation 6 (Real `struct` + `impl` on LLVM & Wasm32)**: User `struct Point` with `impl` methods, static constructors, and field mutation compiles cleanly natively, AND `examples/wasm_island.ichor` (`struct Vec2` + `dot_product`) compiles directly to `.wasm` and passes in Node.js.
- **Mutation 7 (Real Octagon DBM Refutation)**: `requires b > 0` elides division-by-zero checks on proved calls AND **rejects `safe_div(42, 0)` and unproved variables at compile time (`exit 1`, `error[octagon_contract_violation]`)**.
- **Mutation 8 (Randomized Differential Check)**: Fresh random runtime inputs verified against Python's `hashlib.sha256`, `base64.b64encode`, `sorted()`, and valid/invalid RFC 8259 JSON.

---

## Zero-Dependency Self-Hosting Bootstrap (Stage-1 == Stage-2)

Bootstrap the native self-hosted compiler (`compiler/ichorc.ichor`) and pure-Ichor runtime (`runtime/runtime.ichor`) using **only `clang` and `gzip`** — **zero Go, zero C, zero Rust, zero Python, zero Node**:

```sh
git clone https://github.com/yetone/ichor && cd ichor
sh bootstrap/build.sh --verify
```

Verified bit-for-bit fixed point from the **177 KiB** portable IR seed (`bootstrap/ichor_stage0.ll.gz`):

```text
  stage1.ll sha256: d78a7b22b0751ff7d9ea5974d336284e3212b234d76bb8b23a9d375a0bf75035
  stage2.ll sha256: d78a7b22b0751ff7d9ea5974d336284e3212b234d76bb8b23a9d375a0bf75035
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```

---

## Official Website & 4K Promo Film — Built by Ichor (Zero JS)

<p align="center">
  <a href="https://ichorlang.org">
    <img src="site/poster.jpg" alt="▲ ICHOR 『REEL 01』 ▼ — 4K Constructivist Clockwork Noir Theatrical Cel-Animated Promo Film & Zero-JS Homepage" width="100%" />
  </a>
  <br />
  <sub><a href="https://ichorlang.org"><strong>▲ WATCH REEL 01 (3840×2160 · 24 FPS · ORIGINAL SCORE) ON ICHORLANG.ORG ▼</strong></a> · <a href="https://ichorlang.org/ichor_promo.mp4">Direct 4K MP4</a></sub>
</p>

Ichor's [official website (`ichorlang.org`)](https://ichorlang.org) is generated end-to-end by Ichor itself with **zero JavaScript**:

1. **Zero-JS Static Site Generator in Pure Ichor** ([`site/gen_site.ichor`](site/gen_site.ichor) → [`site/index.html`](site/index.html)): Compiled natively by our self-hosted compiler (`build/ichor`) to emit the Constructivist Clockwork Noir homepage (`0` `.js` files, `0` `<script>` tags, `0` CSS gradients) with a live native `std.crypto.sha256_str` body fingerprint.
2. **4K Theatrical Cel-Animated Promo Film** ([`site/ichor_promo.mp4`](site/ichor_promo.mp4)): `3840×2160 @ 24fps` 1990s hand-painted Constructivist clockwork noir short film with original dark chamber score, matching the homepage's exact visual language and sculptural 3D blood-drop emblem ([`assets/ichor-mark-transparent.png`](assets/ichor-mark-transparent.png)).
3. **100% Self-Hosted Zero-Dep Wasm32 Emitter**: Compiles [`examples/wasm_island.ichor`](examples/wasm_island.ichor) (`368 B`), [`site/island.ichor`](site/island.ichor) (`400 B`), and [`game/nocturne.ichor`](game/nocturne.ichor) (`4,298 B`) directly to WebAssembly with zero external toolchains.

```sh
./build/ichor build --target wasm32 game/nocturne.ichor -o site/nocturne.wasm
./build/ichor build --no-lto site/gen_site.ichor -o build/gen_site
./build/gen_site
```

---

## Verified Capabilities (100% Implemented in `compiler/ichorc.ichor` & `runtime/runtime.ichor`)

| Capability | Ichor 0.1.0 |
|---|---|
| **Self-Hosting Compiler & Runtime** | `compiler/ichorc.ichor` + `runtime/runtime.ichor` (**0 `.go`, 0 `.c`, 0 `.h`**) with **Stage-1 == Stage-2 SHA-256 fixed point** & 177 KiB `clang+gzip` portable seed |
| **Static Verifier** | Real Antoine Miné **$2n \times 2n$ Integer Octagon DBM** (`±x ± y ≤ c`, Floyd-Warshall strong closure, integer tightening, compile-time `requires` refutation, bounds & div0 elision) |
| **User Structs & `impl` Methods** | `struct` declarations, `impl` static constructors & instance methods, field read/mutation on **both** native LLVM IR and Wasm32 |
| **Zero-GC Memory & Tail Calls** | Deterministic RAII scope drops (**4.0 GB churn in 8.95 MiB Peak RSS**) + guaranteed `become` tail calls lowering to LLVM **`musttail call fastcc`** |
| **Backends** | Modern opaque-pointer **LLVM IR + Full-Module IPO** (`arm64` / `x86_64` / `portable`) and **100% self-hosted zero-dep Wasm32** (including structs & linear memory) |
| **Hardware-Native Pure-Ichor Runtime** | 3-way HW CRC-32C (`__crc32cd`/`_mm_crc32_u64`), ARMv8 Crypto SHA-256, NEON `vtbl4` Base64, 16-way SwissTable `Map`, 4-ary Floyd `BinaryHeap`, 256B block-buffered LSD Radix Sort, flat-tape RFC 8259 JSON |
| **Self-Hosted CLI** | `build` (native + `--target wasm32` + `--emit-ir`), `run`, `test`, `check`, `verify`, `audit` (declared `with` + AST-detected `fs`/`sys`), `emit-llvm`, `--version` |

---

## Quick Start (Only `clang` + `gzip` Needed)

```sh
# 1. Bootstrap & verify Stage-1 == Stage-2 bit-for-bit fixed point
sh bootstrap/build.sh --verify

# 2. Run the full self-hosted suite: Octagon DBM + all examples + Wasm32 + 8/8 anti-cheat audit
sh tests/run_all.sh

# 3. Compile native executables, run tests, verify Octagon proofs, or emit Wasm32 directly
./build/ichor run examples/structs_and_impl.ichor
./build/ichor verify examples/octagon_contracts.ichor
./build/ichor build --target wasm32 examples/wasm_island.ichor -o build/island.wasm
```

## License

[MIT](LICENSE)
