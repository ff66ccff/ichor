# Ichor 0.1.0 vs. Grace 0.2.5 — Honest Architecture, Benchmarks & Soundness Audit

Everything on this page is backed by runnable pure-Ichor source code in this repository, verified by [`tests/run_all.ichor`](../tests/run_all.ichor), [`tests/soundness_audit.ichor`](../tests/soundness_audit.ichor), [`tests/wasm_verify.ichor`](../tests/wasm_verify.ichor), and [`bench/run_vs_grace.ichor`](../bench/run_vs_grace.ichor).

## 1. Side-by-Side Verified Comparison

| Dimension | Grace 0.2.5 | Ichor 0.1.0 (100% Pure-Ichor Self-Hosted) |
|---|---|---|
| **Compiler & Runtime Purity** | Self-hosted `.grace` compiler + C runtime (`runtime/grace_rt.c`). | **100% pure Ichor** (`compiler/ichorc.ichor` + `runtime/runtime.ichor` + all tooling). **0 `.go`, 0 `.c`, 0 `.h`, 0 `.py`, 0 `.sh`, 0 `.js` files in the entire repository.** |
| **Bootstrap Fixed Point** | Stage-1 == Stage-2. | **Stage-1 == Stage-2 bit-for-bit identical** from a 177 KiB portable IR seed (`clang` + `gzip` only). |
| **Static Verifier** | Simple flag tracking (`LF_NONNEG`, `LF_NONZERO`); `requires` does not reject invalid calls. | **Real $2n \times 2n$ Antoine Miné Integer Octagon DBM** with Floyd-Warshall strong closure & integer tightening. Elides proved bounds/div0 checks AND **halts compilation (`exit 1`)** on violated `requires` contracts (`safe_div(42, 0)` or unproved variables). |
| **User Structs & `impl` Methods** | Supported on LLVM; no structs on Wasm32. | Supported on **BOTH native LLVM IR and zero-dependency Wasm32** (linear-memory bump allocator, field read/write, static constructors, instance methods). |
| **Guaranteed Tail Calls** | Standard calls. | First-class **`become`** lowering directly to LLVM **`musttail call fastcc`** (20M+ calls in $O(1)$ stack). |
| **Wasm32 Backend** | Minimal `i64`-only emitter. | Self-hosted zero-dep Wasm32 emitter with `struct`/`impl`, `for`/`while`/`loop`, `mem.load`/`mem.store` (powers the live 4 KB 60 FPS `NOCTURNE` game on `ichorlang.org`). |
| **Capability Audit (`audit`)** | Parses `with` clauses. | Reports **both** declared `with` clauses **and** every actual AST-detected `fs.*` / `sys.*` call. |
| **Anti-Cheat Soundness Audit** | Published the Kampfer 6-mutation audit standard. | Passes **8/8 Automated Pure-Ichor Soundness Mutations (`tests/soundness_audit.ichor`)** in CI on every commit. |

---

## 2. Anti-Cheat Soundness Audit (8 / 8 Passed in CI — 100% Pure Ichor)

To guarantee zero benchmark shortcuts, zero hardcoded constants, and zero stubbed language features (the [Kampfer soundness standard](https://grace.egoist.dev/kampfer)), `tests/soundness_audit.ichor` runs automatically inside `tests/run_all.ichor` and GitHub Actions:

1. **Churn modulus mutation (`% 997` → `% 991`)**: Mutates `bench/std_ichor/churn.ichor` and asserts exact output `247499308345`.
2. **Tail-call rename mutation (`lcg_tail` → `lcg_step`)**: Runs 20,000,000 `become` `musttail` steps and checks exact matrix-exponentiated ground truth (`1654064441`).
3. **Seed constant mutation (`12345` → `12347`)**: Verifies 20M steps from mutated seed produce exact `1111092539`.
4. **Function body override (`check_tree` → `return 999`)**: Proves zero `strcmp(fn->name)` shortcuts exist (`999`).
5. **Non-sieve `Bytes.zeroed(100)`**: Counts multiples of 10 in a fresh zeroed byte buffer (`10`).
6. **User `struct Point` + `impl Point` + Wasm32 `struct Vec2`**: Native construction, method calls, field mutation (`p.x = 20; p.y += 10`), static `Point.new`, plus Wasm32 `examples/wasm_island.ichor` (`dot_product(3, 4, 5, 6) == 39`) decoded and executed by our pure-Ichor Wasm32 VM (`tests/wasm_verify.ichor`).
7. **Real Octagon DBM `requires b > 0` refutation**: Proves valid calls (`div0_elided=1`), accepts branch-guarded `if x > 0 { safe_div(a, x) }`, and **rejects both `safe_div(42, 0)` and unproved `safe_div(42, x)` at compile time with exit code `1`**.
8. **Randomized differential stdlib check**: Generates fresh clock-seeded 137-byte payloads & 64 random integers every run and verifies exact match against independent pure-Ichor FIPS 180-4 SHA-256, RFC 4648 Base64, sort, and valid/invalid RFC 8259 JSON references.

---

## 3. Verified Self-Hosting Fixed Point (Stage-1 == Stage-2)

```text
$ ./build/ichor_stage0 build --no-lto bootstrap/bootstrap.ichor -o build/bootstrap && ./build/bootstrap --verify
  stage1.ll sha256: d78a7b22b0751ff7d9ea5974d336284e3212b234d76bb8b23a9d375a0bf75035
  stage2.ll sha256: d78a7b22b0751ff7d9ea5974d336284e3212b234d76bb8b23a9d375a0bf75035
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```

---

## 4. Strict Head-to-Head Benchmarks: Ichor 0.1.0 vs Grace 0.2.5

Measured on **Apple M4 Pro (`Darwin 25.2.0 arm64`)**, 1 warmup + 7 ABBA-interleaved rounds, `posix_spawn()` + `wait4().ru_maxrss` (zero parent RSS floor), with bit-for-bit identical stdout checksums verified across all 8 official stdlib workloads (`bench/run_vs_grace.ichor`):

| Workload | Ichor 0.1.0 (ms) | Grace 0.2.5 (ms) | Speedup | Peak RSS Ichor vs Grace | Verified Checksum |
|---|---:|---:|---:|---:|---|
| **CRC-32C (100 MB)** | **20.48** | 407.36 | **19.89× faster** | **96.67** vs 96.69 MiB | `2380675165` |
| **SHA-256 (64 MiB)** | **37.51** | 163.87 | **4.37× faster** | 65.31 vs 65.31 MiB | `c46af5af…3fc11` |
| **Zero-GC Heap Churn (4.0 GB)** | **237.91** | 1,004.94 | **4.22× faster** | **8.95** vs 8.97 MiB | `248999187750` |
| **Base64 Roundtrip (32 MiB)\*** | **19.83** | 53.64 | **2.71× faster** | **108.00** vs 108.02 MiB | `33595392` |
| **HashMap (1M ins / 1M get / 500k del)** | **22.61** | 48.59 | **2.15× faster** | 19.84 vs 19.84 MiB | `1500006000000` |
| **BinaryHeap (1M push + 1M pop)** | **42.55** | 53.40 | **1.26× faster** | **8.94** vs 8.95 MiB | `1701327552` |
| **Integer Sort (2,000,000 `i64`)** | **16.10** | 18.50 | **1.15× faster** | 16.77 vs 16.75 MiB | `529663518` |
| **JSON Tape Parse (100k, 7.8 MB)** | **14.75** | 16.42 | **1.11× faster** | **16.47** vs 18.70 MiB | `100000` |
| **SUMMARY (8 / 8 WINS)** | **2.77× Geomean** | **0 / 8 Wins** | **Up to 19.89×** | **1.02× Geomean RSS** | **8/8 Bit-Exact** |

> \* **Fairness note on `base64.grace`**: Grace 0.2.5's original `bench/std_grace/base64.grace` shadowed the namespace `enc` (`let enc = enc.base64_encode_bytes(b)`), silently miscompiling `enc.base64_decode(enc)` to `0`. Renaming the local variable `enc` → `encoded` in both programs ensures Grace executes the full 32 MiB roundtrip and outputs the exact verified checksum `33595392`.
