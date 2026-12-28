# Ichor Language Specification (v0.1.0)

**Tagline:** *Ethereal speed. Proved by construction. Unified algebraic effects.*

## 1. Philosophy & Five Invariants

1. **Local Signatures Tell the Whole Truth.** Every function signature declares its exact types, parameter ownership modes (`read`/`mut`/`take`), modular split-borrow projections (`self.{mut field}`), return provenance (`ref T of(a, b)`), algebraic effect row (`with E1 + E2`), thrown errors (`throws E1 | E2`), and static relational contracts (`requires` / `ensures`). Editing a function body never breaks callers or invalidates downstream module interface hashes (`ComputeInterfaceHash`).
2. **Real Static Proofs Without SMT Timeouts.** Ichor embeds Antoine Miné's exact Integer Octagon Abstract Domain (`±x ± y <= c`, `2n × 2n` tight closure + widening) directly in the compiler. Bounds, division-by-zero, integer overflow, `requires`, `ensures`, and refined types are discharged deterministically in microseconds — or rejected with concrete counterexamples.
3. **One Orthogonal Effect System.** Errors (`abort`), capabilities & state (`sync`), and generators/async concurrency (`ctl` one-shot delimited continuations with `resume`) all share one unified `effect` / `handle` / `with` calculus.
4. **Affine Ownership + Linear `must` Obligations Without API Duplication.** Plain data is `copy`; heap containers are affine RAII (`Drop`); fallible/protocol resources (`File`, `Tx`, `Task[T]`) are `must`. Generic containers (`Vec[T]`, `Option[T]`, `Result[T, E]`) inherit `must` automatically iff `T` is `must`.
5. **Single Semantics Across VM, Native (LLVM/C11), and Wasm32.** Unit tests, property tests, REPL, native `-O3` binaries, and zero-dependency WebAssembly 32-bit modules all execute the same verified language.

## 2. Core Syntax Quick Reference

| Construct | Syntax |
|---|---|
| Immutable / Mutable binding | `let x = 1` / `var x = 1` |
| Checked resource binding | `use mut f = File.create(p)?` |
| Reference binding | `let &r = place` / `var &r = mut place` |
| Function & generics | `pub fn map[T, U, effect e](xs: [T], f: fn(T) -> U with e) -> Vec[U] with e` |
| Modular provenance | `fn pick(a: str, b: str, first: bool) -> ref str of(a, b)` |
| Modular split-borrow | `pub fn advance(self.{mut score, level})` |
| Copy / Affine / Linear structs | `copy struct Pt` / `struct User` / `must struct Tx` |
| Field visibility | `pub id: i64`, `pub(read) len: usize`, `raw: i64` |
| Refined type | `type Percent = i64 where self >= 0 && self <= 100` |
| Static contracts | `requires at >= 0 && at + 4 <= buf.len()` / `ensures r => r > 0` |
| Guard narrowing | `check x >= 0 && x <= 100 else return Percent(0)` |
| Algebraic effects | `effect Yield { ctl fn yield(v: i64) }` |
| Effect handler & resume | `handle { gen() } with { Yield.yield(v) => { out.push(v); resume() } }` |
| Deterministic concurrency | `with task.deterministic(seed: 42) { task.race({ task.sleep(10.ms); 1 }, { task.sleep(2.ms); 2 }) }` |
| Guaranteed tail call | `become eval_step(pc - 1, acc + 1)` (`musttail call fastcc` on LLVM) |
| Traits & Blanket Impls | `impl[T: Summary] Badge for T { ... }` |
| Dynamic dispatch | `fn measure(s: dyn Shape) -> i64` |
| Comptime reflection | `comptime for i, f in Type.fields(User) { ... u.(f) ... }` |
| Compile-time tagged literals | `re"^[a-z]+$"`, `sql"SELECT * FROM t WHERE id = $id"`, `json"{\"ok\":true}"`, `route"/users/:id/*rest"` |
| Unified View DSL | `html { section#hero.band { h1 { {title} } } }` & `ui { VStack(gap: 8) { Text { "hi" } } }` |
| Built-in testing & fuzzing | `test "name" { ... }` & `property "commutes" (a: i64, b: i64) { assert a + b == b + a }` |

## 3. CLI Commands

```sh
ichor new myapp                            # Scaffold ichor.toml + src/main.ichor
ichor check --proofs src/main.ichor        # Type, effect, borrow/must, & Octagon DBM proofs
ichor run src/main.ichor                   # Instant verified VM execution
ichor run --native src/main.ichor          # Native LLVM/C11 -O3 execution
ichor build --release src/main.ichor       # Native binary (LLVM -O3 with musttail & GEP inbounds)
ichor build --target wasm32 island.ichor   # Standalone .wasm binary (zero clang/wasm-ld deps!)
ichor build --emit-ir src/main.ichor       # Inspect SSA Ichor IR with @proved(...) annotations
ichor build --emit-llvm src/main.ichor     # Inspect generated LLVM IR
ichor test --replay 42 tests.ichor         # Unit tests + property fuzzing + shrinking
ichor fmt src/main.ichor                   # AST-based canonical formatter
ichor lint src/main.ichor                  # Multi-rule semantic linter
ichor audit src/main.ichor                 # Transitive call-graph capability & FFI audit
ichor repl                                 # Instant VM REPL (:type, :proofs, :ir, :llvm)
ichor lsp                                  # JSON-RPC 2.0 Language Server
```
