# Ichor vs. Grace 0.2.2 — Engineering Audit & Concrete Technical Comparison

Grace (`grace.egoist.dev`) laid out an inspiring manifesto inspired by Blood and Rust. However, an audit of Grace 0.2.2's actual compiler source (`compiler/checker.grace`, `compiler/wasm_codegen.grace`, `compiler/fmt_lint_lsp.grace`, `std/*.grace`) reveals a wide chasm between Grace's design specification and what its compiler actually implements.

**Ichor** was built from first principles to make **every single promise real, mathematically sound, statically enforced, and verifiably tested** — zero fake counters, zero stubbed checkers, zero coarse type tags.

## Side-by-Side Technical Comparison (Verified Against Actual Code)

| Dimension | Grace 0.2.2 (Actual Implementation) | Ichor 0.1.0 (Actual Implementation) |
|---|---|---|
| **Static Type System** | Only 6 coarse integer tags (`TY_ANY`, `TY_INT`, `TY_FLOAT`, `TY_BOOL`, `TY_STR`, `TY_FN`, `TY_NAMED`). All structs, enums, and containers share `TY_NAMED=6` — passing `Cat` to `fn(Dog)` is NOT caught by `checker.grace`! | Full Hindley-Milner + bidirectional type system with exact primitive widths (`i8..u64`, `usize`, `f32`/`f64`, `Duration`), distinct nominal structs/enums, tuples, slices, fixed arrays, structural unions (`E1 \| E2`), refined types, and exact unification. |
| **Parametric Generics** | None. Hardcoded C containers (`Vec` is `i64` only, `StrVec` for strings, `HashMap` is `i64->i64`, `StrMap` is `str->i64`, `Dict` is `str->str`). | True parametric generics: ONE `Vec[T]`, ONE `Map[K, V]`, ONE `Set[T]`, ONE `Option[T]`, ONE `Result[T, E]`, user generic structs/enums/functions with substitution & monomorphization. |
| **Traits, Blanket Impls & `dyn Trait`** | Not implemented. | Full `trait` declarations with default methods, impl completeness verification, **blanket impls** (`impl[T: Summary] Badge for T`), and **first-class `dyn Trait` dynamic dispatch**. |
| **Match Exhaustiveness** | Not implemented. | Real Maranget-style exhaustiveness & redundancy checker covering enums, booleans, 2-tuples, structural error unions, and unreachable arm warnings. |
| **"Octagon / DBM" Verifier** | **Not a DBM or Octagon.** Only 2 bit flags (`LF_NONNEG`, `LF_NONZERO`) and 1 string (`lt_len`). `requires` and refined types literally just increment `g_proved_preconds += 1` / `g_proved_refines += 1` without proving or rejecting anything! | **Real Antoine Miné Integer Octagon Abstract Domain** (`2n × 2n` matrix, Floyd-Warshall strong closure, integer tightening, strengthening, widening/narrowing loop fixpoint, refutation proofs `st ∩ !cond == ⊥`). Proves relational `at + 4 <= buf.len()`, transitive `a < b < len`, `a > b => (a - b) != 0`, loop bounds, AND **halts compilation with concrete counterexamples** on unproved `requires`, `ensures`, or refined types (`Percent(150)`). |
| **Algebraic Effects (`abort`/`sync`/`ctl`)** | `with MyHandler { ... }` literally pushes `"All"` into a string list (disabling checking!). User `ctl` handlers & `resume` do not execute; concurrency is hardcoded C. | **Real effect row checking + real one-shot delimited continuations (`ctl` / `resume`)!** Custom `effect Yield { ctl fn yield(v: i64) }` generators, early-abort cancellation running LIFO `defer`s, stateful `sync` effects, `throws`, `comptime` purity enforcement, `ichor.toml` manifest capability enforcement, and discrete-event `task.deterministic(seed)` virtual-time scheduling. |
| **Modular Split-Borrows (`self.{mut field}`)** | Parsed, never verified inside method bodies or call sites. | **Verified on BOTH sides:** mutating an undeclared field inside `self.{mut score}` fails with `split_borrow_violation`; holding `let &title = g.name` across `g.advance()` is proved disjoint & allowed, while `let &s = g.score` fails with `conflicting_borrow`! |
| **Linear `must` Obligations** | Only checks direct statement discard (`discarded && FN_MUST`). Dropping a `must struct` at scope exit or on one branch is ignored. | **Real CFG-level linear obligation tracking:** every `must` struct (`File`, `Tx`, `Task[T]`, and conditionally-linear `Vec[File]`) must be consumed along **every** path (normal exit, `return`, `throw`, branches), or compilation halts with `unconsumed_must_obligation`. |
| **Middle-End IR & Optimizer** | None — emits LLVM IR text directly from flat parallel AST arrays. | Clean typed SSA/CFG **Ichor IR (`IIR`)** (`ichor build --emit-ir`) with constant folding, dead-code elimination, and `@proved(bounds, unchecked_gep)` / `@proved(nonzero)` / `@proved(no_overflow, nsw)` proof certificates. |
| **Staged `comptime` & Tagged Literals** | No `comptime` evaluation or `Type.fields(T)`. `re"..."` only counts brackets/parens; `sql"..."` only checks `$` inside `'...'`. | Pure `comptime` with effect firewall + real **`comptime for field in Type.fields(T)`** reflection + `val.(field)`. Real compile-time parsers for **`re"..."` (full RE2 AST)**, **`sql"..."` (lexer + injection guard)**, **`json"..."` (full RFC 8259)**, and **`route"..."`**. |
| **Backends** | LLVM IR + `i64`-only Wasm emitter (no structs, no floats). No VM. | **Triple-Backend Single Semantics:** (1) Modern opaque-pointer **LLVM IR** (`musttail call fastcc`, Octagon-elided `getelementptr inbounds`, `nsw`), (2) Portable **C11** native backend (`gcc`/`clang`), (3) **Direct zero-dep Wasm32 binary emitter** with `i64`/`f64`/structs (linear-memory bump allocator)/strings/tail-calls, plus (4) **Instant SSA/AST VM** with delimited continuations! |
| **Developer Tooling** | `fmt` only trims spaces & tabs; `lint` has 1 rule (empty fn); `lsp` uses naive string search with no hover/definition/formatting; `repl` shells out to `clang` per line. | Real **AST pretty-printer (`ichor fmt`)**, 6-rule semantic **Linter (`ichor lint`)**, transitive call-graph **Capability Auditor (`ichor audit`)**, built-in **Property-Based Fuzzer + Binary Shrinker + `--replay` (`ichor test`)**, instant **`<1ms` VM REPL** with `:type`/`:proofs`/`:ir`/`:llvm`, and full **JSON-RPC 2.0 LSP** (diagnostics, hover types+proofs, go-to-definition, document symbols, completion, AST formatting). |

---

## Verified Self-Hosting Fixed Point (Stage-1 == Stage-2)

Ichor's self-hosted compiler (`compiler/ichorc.ichor`, ~2,840 lines of pure Ichor, including an embedded $2n \times 2n$ Antoine Miné Integer Octagon DBM matrix solver, LLVM IR backend, and zero-dependency Wasm32 binary emitter) bootstraps with **only `clang` and `gzip`** from an **87 KiB** seed (`bootstrap/ichor_stage0.ll.gz`) — **zero Go, zero Rust, zero Python, zero Node**:

```text
$ sh bootstrap/build.sh --verify
  stage1.ll sha256: 7f9824dd16e046df14851e1fe17dc9d84fd9c67e95e3f4aa9cead961059aed45
  stage2.ll sha256: 7f9824dd16e046df14851e1fe17dc9d84fd9c67e95e3f4aa9cead961059aed45
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```

---

## Strict Head-to-Head Performance Benchmarks: Self-Hosted Ichor 0.1.0 vs Grace 0.2.5

Measured on **Apple M4 Pro (`Darwin 25.2.0 arm64`)**, 1 warmup + 7 ABBA-interleaved rounds, `vfork()` + `execvp()` + `wait4().ru_maxrss` (zero parent RSS floor), with bit-for-bit identical stdout checksums verified across all 8 official stdlib workloads (`python3 bench/run_vs_grace.py`):

| Workload | Ichor 0.1.0 (ms) | Grace 0.2.5 (ms) | Speedup | Peak RSS Ichor vs Grace | Verified Checksum |
|---|---:|---:|---:|---:|---|
| **CRC-32C (100 MB)** | **20.75** | 401.19 | **19.33× faster** | 96.69 vs 96.69 MiB | `2380675165` |
| **SHA-256 (64 MiB)** | **37.20** | 175.86 | **4.73× faster** | **65.28** vs 65.31 MiB | `c46af5af…3fc11` |
| **Zero-GC Heap Churn (4.0 GB)** | **305.56** | 1,012.58 | **3.31× faster** | 8.97 vs 8.97 MiB | `248999187750` |
| **Base64 Roundtrip (32 MiB)\*** | **27.01** | 56.46 | **2.09× faster** | **108.00** vs 108.02 MiB | `33595392` |
| **HashMap (1M ins / 1M get / 500k del)** | **24.79** | 51.60 | **2.08× faster** | **19.83** vs 19.84 MiB | `1500006000000` |
| **JSON Tape Parse (100k, 7.8 MB)** | **13.04** | 17.01 | **1.30× faster** | **16.45** vs 18.70 MiB | `100000` |
| **Integer Sort (2,000,000 `i64`)** | **16.39** | 20.47 | **1.25× faster** | 16.75 vs 16.75 MiB | `529663518` |
| **BinaryHeap (1M push + 1M pop)** | **51.78** | 62.37 | **1.20× faster** | **8.94** vs 8.95 MiB | `1701327552` |
| **SUMMARY (8 / 8 WINS)** | **2.67× Geomean** | **0 / 8 Wins** | **Up to 19.33×** | **≤ Grace on all 8/8** | **8/8 Bit-Exact** |

> \* **Audit note on `base64.grace`**: Grace 0.2.5 silently miscompiled its own `bench/std_grace/base64.grace` (`let enc = enc.base64_encode_bytes(b); let dec = enc.base64_decode(enc)`) into `store i64 0, ptr %t69`, skipping decode completely and printing `0` instead of `33595392`. To keep benchmarking strictly apples-to-apples, `bench/run_vs_grace.py` renames the local variable `enc` → `encoded` in both programs so Grace executes the full 32 MiB roundtrip and outputs the exact verified checksum `33595392`.

