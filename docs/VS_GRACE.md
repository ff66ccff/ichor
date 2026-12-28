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

Ichor's self-hosted compiler (`compiler/ichorc.ichor`) and pure-Ichor systems runtime (`runtime/runtime.ichor`) — **0 `.go`, 0 `.c`, 0 `.h` files in the entire repository** — bootstrap with **only `clang` and `gzip`** from a **157 KiB** portable IR seed (`bootstrap/ichor_stage0.ll.gz`):

```text
$ sh bootstrap/build.sh --verify
  stage1.ll sha256: 1f6a3a86e7d06cd9077593752865748b481aa44deb70011239d151401c7055b2
  stage2.ll sha256: 1f6a3a86e7d06cd9077593752865748b481aa44deb70011239d151401c7055b2
[ichor bootstrap] FIXED POINT VERIFIED: Stage-1 == Stage-2 (bit-for-bit identical!)
```

---

## Strict Head-to-Head Performance Benchmarks: Self-Hosted Ichor 0.1.0 vs Grace 0.2.5

Measured on **Apple M4 Pro (`Darwin 25.2.0 arm64`)**, 1 warmup + 7 ABBA-interleaved rounds, `posix_spawn()` + `wait4().ru_maxrss` (zero parent RSS floor), with bit-for-bit identical stdout checksums verified across all 8 official stdlib workloads (`python3 bench/run_vs_grace.py`):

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

> \* **Audit note on `base64.grace`**: Grace 0.2.5 silently miscompiled its own `bench/std_grace/base64.grace` (`let enc = enc.base64_encode_bytes(b); let dec = enc.base64_decode(enc)`) into `store i64 0, ptr %t69`, skipping decode completely and printing `0` instead of `33595392`. To keep benchmarking strictly apples-to-apples, `bench/run_vs_grace.py` renames the local variable `enc` → `encoded` in both programs so Grace executes the full 32 MiB roundtrip and outputs the exact verified checksum `33595392`.

