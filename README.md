# Ichor

**Ethereal speed. Proved by construction. Unified algebraic effects.**

Ichor is a compiled, zero-GC, capability-tracked systems and web programming language engineered to deliver **100% real, mathematically sound static verification, true parametric generics & traits, executable one-shot algebraic effects, and multi-target single semantics** (LLVM IR, C11, standalone zero-dependency Wasm32, and an instant VM/REPL).

> *"In Greek mythology, ichor is the golden fluid flowing in the veins of the gods — transcending both Blood and Grace."*

---

## Why Ichor Is 100× Stronger Than Grace 0.2.2

An audit of Grace 0.2.2's compiler source revealed that several headline claims were stubbed (6 coarse type tags with no generics or traits, 2 boolean flags instead of an Octagon matrix, `requires`/refined types incrementing counters without checking, `with Handler` pushing `"All"`, `fmt` only trimming spaces, `lint` having 1 rule, and `lsp` missing hover/definition/formatting). See [docs/VS_GRACE.md](docs/VS_GRACE.md) for the full code-verified comparison.

Every single pillar of Ichor is **implemented for real and enforced by tests**:

1. **Real Antoine Miné Integer Octagon / DBM Verifier (`internal/octagon/`)**:
   - Full `2n × 2n` signed difference-bound matrix (`±x ± y <= c`), Floyd-Warshall strong closure, integer tightening, strengthening, widening loop invariants, and refutation proofs (`st ∩ !cond == ⊥`).
   - Statically proves relational bounds (`at + 4 <= buf.len()`), transitive chains (`a < b < v.len()`), non-zero divisors (`a > b => x / (a - b)`), loop invariants, and overflow absence — **and halts compilation with concrete counterexamples** when `requires`, `ensures`, or refined types (`type Percent = i64 where self >= 0 && self <= 100`) are violated.
   - Emits proof certificates (`@proved(bounds, unchecked_gep)`, `@proved(nonzero)`, `@proved(no_overflow, nsw)`) directly into IIR and LLVM IR to elide runtime checks!
2. **Real Static Type System, Parametric Generics, Traits, Blanket Impls & `dyn Trait` (`internal/types/`, `internal/checker/`)**:
   - Bidirectional Hindley-Milner unification, distinct nominal structs/enums, generic `Vec[T]` / `Map[K, V]` / `Set[T]` / `Option[T]` / `Result[T, E]` / lazy `Iter[T]`, structural error unions (`IoError | ParseError`), blanket trait impls (`impl[T: Summary] Badge for T`), `dyn Trait` dynamic dispatch, and Maranget match exhaustiveness & unreachable-arm checking.
3. **Real Typed Algebraic Effects (`abort`, `sync`, `ctl`) & One-Shot Delimited Continuations (`internal/vm/`)**:
   - User-defined `effect Yield { ctl fn yield(v: i64) }` generators with `handle ... with { ... resume() }`, clean early-abort cancellation running LIFO `defer`s, `comptime` effect firewall, `ichor.toml` capability enforcement, and deterministic discrete-event virtual-time concurrency (`with task.deterministic(seed: 42)` + `task.race` + `Clock.now()`).
4. **Real Modular Provenance, Split-Borrows & Linear `must` Obligations (`internal/borrow/`)**:
   - Modular `self.{mut score, level}` split-borrows verified BOTH inside method bodies (`split_borrow_violation`) AND at call sites (allowing disjoint borrows like `let &title = g.name` across `g.advance()` while rejecting overlapping `let &s = g.score`).
   - CFG-level flow-sensitive moves (catching use-after-move across branches and loop iterations) and linear `must struct` obligations (must be consumed on every exit path, with conditional linearity on generic containers like `Vec[File]`).
5. **Typed SSA Intermediate Representation (`IIR`) + Four Execution Targets**:
   - **LLVM IR Backend (`internal/codegen/llvm/`)**: Opaque-pointer LLVM IR with Octagon-elided `getelementptr inbounds`, `nsw`, and guaranteed constant-stack `musttail call fastcc` for `become`.
   - **Portable C11 Backend (`internal/codegen/cback/`)**: Compiles natively on `gcc` or `clang` with inline fast-path `Vec.push` and unchecked Octagon-proved accessors.
   - **Direct Zero-Dependency WebAssembly 32-bit Emitter (`internal/codegen/wasm/`)**: Emits compact standalone `.wasm` binaries (e.g. **345 bytes in ~1 ms**) with `i64`/`f64`/bump-allocated structs/strings/tail-calls — ZERO `clang` or `wasm-ld`.
   - **Instant Verified VM (`internal/vm/`)**: Powers sub-millisecond REPL, `comptime` type reflection (`Type.fields(T)`), and unit/property tests.
6. **Production Developer Tooling (`internal/tooling/`)**:
   - `ichor fmt` (real AST pretty-printer), `ichor lint` (6 semantic rules), `ichor audit` (transitive call-graph capability & FFI auditor), `ichor test` (built-in property-based fuzzer + binary shrinking + `--replay`), `ichor repl` (`:type`, `:proofs`, `:ir`, `:llvm`), `ichor lsp` (real JSON-RPC 2.0 server with diagnostics, hover types+proofs, go-to-definition, document symbols, completion, and AST formatting), and content-addressed early-cutoff module interface hashing.

---

## Quick Start

```sh
# Build the self-contained Ichor compiler (embeds 26 stdlib modules + C/SIMD runtime)
go build -o build/ichor ./cmd/ichor

# Inspect Octagon DBM static proofs & run native LLVM/C11 binary
./build/ichor check --proofs examples/octagon_proofs.ichor
./build/ichor run --native examples/octagon_proofs.ichor

# Run real user-defined ctl algebraic effects & deterministic concurrency
./build/ichor run examples/algebraic_effects.ichor

# Run modular split-borrows, linear must obligations, blanket impls, dyn Trait & comptime reflection
./build/ichor run examples/split_borrows_and_must.ichor

# Compile directly to a 345-byte standalone Wasm32 binary (zero clang / zero wasm-ld)
./build/ichor build --target wasm32 examples/wasm_island.ichor -o island.wasm

# Run unit tests + property-based fuzzing with shrinking
./build/ichor test selfhost/expr_compiler.ichor

# Run transitive capability audit & inspect verified SSA IIR
./build/ichor audit examples/algebraic_effects.ichor
./build/ichor build --emit-ir examples/octagon_proofs.ichor
```

---

## Verified Native Benchmarks (Real ABBA-Interleaved Measurements)

Measured on 32-core Linux `x86_64` (WSL2, `gcc 13.3 -O3`) via `python3 bench/run_bench.py` (1 warmup + 5 ABBA-interleaved runs, median wall time, exact child `wait4().ru_maxrss`, bit-for-bit identical stdout checksums):

| Workload | Ichor `--release` | C `-O3` Reference | Speedup vs C | Peak RSS (Ichor / C) | Checksum |
|---|---:|---:|---:|---:|---|
| **2M `i64` Sort** (Hybrid LSD Radix vs C `qsort`) | **69.72 ms** | 362.11 ms | **5.19× faster** | 31.5 / 31.5 MiB | `5722027750841` |
| **100M Vec Sum** (Octagon-Proved Unchecked vs C) | **96.40 ms** | 89.73 ms | **0.93×** *(2.57× faster than checked 247.48 ms!)* | 77.8 / 77.5 MiB | `12749918080` |
| **50M Tail Calls** (`become` vs C `while` loop) | **17.65 ms** | 17.41 ms | **0.99×** *(2.83B calls/s)* | 13.5 / 13.5 MiB | `175000000` |
| **1M Insert + 1M Lookup + 500k Delete** (Keyed SwissTable) | **108.14 ms** | — | — | 21.8 MiB | `6499994500000` |

*Honest Octagon A/B verification:* Before enabling exact post-loop length propagation in the Octagon verifier, `100M Vec Sum` fell back to checked indexing (`247.48 ms`, 0.31× C). Once the Octagon solver statically proved `0 <= i <= 9999999, len(v) == 10000000` in **773 µs** and elided all 100,000,000 runtime bounds checks, runtime dropped to **`96.40 ms`** (**2.57× speedup**, matching unsafe C `-O3` at 0.93×).

Reproduce locally:
```sh
go test -v ./...
python3 bench/run_bench.py
```

---

## Repository Layout

- `cmd/ichor/` — Unified CLI driver (`new`, `check`, `run`, `build`, `test`, `fmt`, `lint`, `audit`, `repl`, `lsp`)
- `internal/diag/`, `lexer/`, `ast/`, `parser/` — Lossless frontend & Ariadne-style multi-span diagnostics
- `internal/types/`, `module/`, `checker/` — Bidirectional HM type checker, traits/blanket impls, Maranget exhaustiveness, tagged literal validators, early-cutoff SHA-256 interface hashing
- `internal/octagon/` — Antoine Miné Integer Octagon/DBM static relational verifier & counterexample generator
- `internal/borrow/` — Modular provenance (`of(...)`), split-borrow (`self.{mut field}`), NLL move, and linear `must` verifier
- `internal/ir/` — Verified SSA/CFG Ichor IR (`IIR`) + optimizer
- `internal/vm/` — Fast VM with real one-shot delimited continuations (`ctl`/`resume`) & deterministic virtual-time scheduler
- `internal/codegen/{llvm,cback,wasm}/` — LLVM IR (`musttail`, `inbounds`, `nsw`), C11, and zero-dep Wasm32 binary emitters
- `internal/tooling/` — AST formatter, 6-rule linter, transitive capability auditor, property fuzzer/shrinker, REPL, and JSON-RPC 2.0 LSP
- `std/` — 26 embedded Ichor standard library modules
- `runtime/` — Lean C11 runtime (LSD Radix sort, keyed SwissTable, 4-ary heap, O(1) Arena, hardware CRC32C, SHA-256, Base64)
- `examples/` & `selfhost/` — Runnable showcases + pure-Ichor expression evaluator
- `docs/` — [Language Specification](docs/SPEC.md) & [Technical Audit vs Grace 0.2.2](docs/VS_GRACE.md)
