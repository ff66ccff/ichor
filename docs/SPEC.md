# Ichor Language Specification (v0.1.1 — 100% Pure-Ichor Self-Hosted)

**Every single feature documented below is implemented, self-hosted (`Stage-1 == Stage-2`), and machine-verified in [`compiler/ichorc.ichor`](../compiler/ichorc.ichor), [`runtime/runtime.ichor`](../runtime/runtime.ichor), [`tests/run_all.ichor`](../tests/run_all.ichor), and [`tests/soundness_audit.ichor`](../tests/soundness_audit.ichor) (21/21). Zero unimplemented claims, zero Go/C/Rust/Python/Shell/JS files in the repository.**

## 1. Architecture & Six Guarantees

1. **100% Pure-Ichor Self-Hosting (`Stage-1 == Stage-2`).** Both the compiler (`compiler/ichorc.ichor`) and the entire systems runtime (`runtime/runtime.ichor`) are written in pure Ichor. Bootstrapping requires only `clang` and `gzip` from the 290 KiB portable LLVM IR seed (`bootstrap/ichor_stage0.ll.gz`).
2. **Strict Static Type, Symbol, Immutability & Move Checking with `file:line:col` Diagnostics.** Undefined variables/functions, immutable `let` reassignment, implicit `i64`/`f64` mixing, unknown struct fields/enum variants, arity mismatches, non-exhaustive enum `match`, and `take` use-after-move all halt compilation (`exit 1`) with exact source locations.
3. **Sound $2n \times 2n$ Antoine Miné Integer Octagon DBM Static Verifier.** Encodes $\pm v_i \pm v_j \le c$ with Floyd-Warshall strong closure, integer tightening, **safe signed `i64` overflow range clamping (`|c| <= 10^12`)**, **sound `oct_forget` on reassignment**, **loop-body mutation invalidation**, and **alias-aware container `clear`/`pop`/call length invalidation**:
   - Proves `Vec[T]` and `Bytes` loop indices (`for i in 0..v.len()`, `while i < n` on `Bytes.zeroed(n)`, `a[i - 1]` under `i > 0`) and elides runtime bounds checks (`getelementptr inbounds`); unproved `Vec[T]` and `Bytes` accesses trap safely at runtime (`ichor_bounds_trap`), and `str.byte_at`/`str.slice` perform $O(1)$ bounds checks against the 16-byte length-prefixed string header on both native LLVM and Wasm32.
   - Proves divisors non-zero and elides division-by-zero traps (`div0_elided`).
   - Enforces **multi-clause & relational `requires` contracts** (`requires b > 0`, `requires i < n`), **closed-world multi-clause `ensures` postconditions** across branches, `become` tail calls, and fallthrough returns, and **whole-program transitive `with` capability annotations** (`with pure`, `with fs.Read`, `with fs.Write`, `with sys.Exec`, `with sys.Args`, `with net.Connect`, `with gui.Window`) on both native LLVM and `--target wasm32` (`exit 1`).
4. **Zero-GC Escape-Aware Deterministic RAII Drops.** Owned heap containers (`Vec[T]`, `Bytes`, `Map`, `BinaryHeap`, `JsonDoc`, `Arena`) plus non-escaping local `StringBuilder`, `StrVec`, `StrMap`, `struct`, and `enum` allocations are automatically freed in LIFO order on scope exit, loop `break`/`continue`, `become` tail calls, discarded/caller-received fresh return values, and early `return` (skipping moved/returned values).
5. **Guaranteed Constant-Stack Tail Calls (`become`).** `become fn(args...)` lowers directly to LLVM `musttail call fastcc` for $O(1)$-stack interpreters and state machines.
6. **Dual Native Backends: Modern Opaque-Pointer LLVM IR + Zero-Dep Wasm32.** Native builds emit opaque-pointer LLVM IR with full-module IPO and explicit `--arch arm64|x86_64|portable` selection. `--target wasm32` emits standalone WebAssembly binaries directly from `compiler/ichorc.ichor` with zero external linker.

## 2. Implemented Language Surface

| Feature | Syntax |
|---|---|
| Immutable / mutable bindings | `let x = 1` (immutable; reassign is compile error) / `var x: i64 = 0` |
| Constants & module globals | `const PI: f64 = 3.141592653589793` / `static mut g_state: i64 = 0` |
| Primitive & numeric types | `i64`, `f64` (IEEE-754 double), `bool`, `str`, `Ptr`; explicit `as f64`, `as i64`, `as i32`, `as u8`, `as bool` |
| Typed containers & Arena | `Vec[T]` (`Vec[i64]`, `Vec[f64]`, `Vec[str]`, `Vec[Struct]`, `Vec[Enum]`), `Bytes`, `StrVec`, `StrMap`, `StringBuilder`, `Map`/`HashMap`, `BinaryHeap`, `JsonDoc`, `Arena` |
| User `struct` & `impl` | `struct Body { x: f64, y: f64 }` · `impl Body { pub fn dist(self) -> f64 { ... } }` (native LLVM & Wasm32) |
| Algebraic `enum` & exhaustive `match` | `enum Shape { Point, Circle(f64), Rect(f64, f64) }` · `match s { Circle(r) => ..., Rect(w, h) => ..., Point => ... }` (compile-time exhaustiveness check) |
| Monomorphized Generics (zero-cost) | `fn max_val[T](a: T, b: T) -> T` (explicit `max_val[f64](...)` or auto-inferred `max_val(1.5, 2.5)`), `struct Pair[A, B]`, `impl[A, B] Pair[A, B]`, `enum Option[T]`, `enum Result[T, E]` |
| Multi-file module system | `use geo.shapes as gs`, `use pkg.ops.{apply_twice}`, `use std.sort` (cycle-safe loader, isolated module function namespaces) |
| First-class functions & capturing closures | `fn apply(f: fn(i64) -> i64, x: i64) -> i64`, capturing `let k = 7; |x: i64| -> i64 { x + k }`, named function values |
| Contracts & capability effects | `requires a >= 0, b > 0`, `requires i < n`, `ensures result > 0`, `with pure` / `with fs.Read, fs.Write, sys.Exec, sys.Args` |
| Move tracking | `take v` marks `v` moved; subsequent use is rejected (`error[use_after_move]`) and skips duplicate RAII drop |
| Control flow & tail calls | `if ... else ...`, `while`, `loop { break; continue }`, `for i in 0..n` / `0..=n`, `match`, `return`, `become` |
| Inline unit tests | `test "name" { assert ... }` (compiled and run via `ichor test`) |
| Wasm32 linear memory | `mem.load(addr)`, `mem.store(addr, v)`, `mem.load8(addr)`, `mem.store8(addr, b)` |

## 3. Built-In Pure-Ichor Standard Runtime (`runtime/runtime.ichor` + `std/*.ichor`)

- **Collections (`std.collections`, `std.bytes`)**: Bounds-checked & Octagon-elided `Vec[T]` and `Bytes`, 16-way SIMD SwissTable `Map`, 4-ary Floyd `BinaryHeap`, `StrVec`, `StrMap`, `StringBuilder`, bump `Arena`.
- **Math (`std.math`)**: `math.{sqrt, sin, cos, abs, floor, ceil, exp, log, pow, min, max}` lowered directly to LLVM `f64` intrinsics, plus `math.clamp_f64`, `math.hypot`.
- **Sorting (`std.sort`)**: `sort.asc` (128-way IPS4o block-buffered LSD Radix Sort), `sort.is_sorted`, `sort.binary_search`.
- **Hashing, Crypto & Codecs (`std.hash`, `std.crypto`, `std.enc`)**: 3-way HW CRC-32C (`--arch arm64|x86_64`) + portable table fallback (`--arch portable`), ARMv8 Crypto SHA-256 + NIST FIPS 180-4 scalar fallback, NEON `vtbl4` Base64 + scalar fallback.
- **Strict RFC 8259 JSON (`std.json`)**: Rejects leading zeros (`01`), trailing dots (`1.`), incomplete exponents (`1e+`), invalid escapes (`\q`, short `\u123`), trailing commas, empty input, and trailing tokens; provides `doc.is_valid()`, `doc.len()`, `doc.get_i64(key, def)`, `doc.get_str(key)`, `doc.at_get_i64(idx, key, def)`, `doc.at_get_str(idx, key)`.
- **Strings, FS, OS & High-Res Timing (`std.str`, `std.fs`, `std.sys`, `std.time`)**: `str.{len, eq, byte_at, slice, concat, from_i64, to_i64, from_f64, to_f64, starts_with, contains}`, `fs.{read_text, write_text, write_bytes}`, `sys.{argc, arg, exec, exec_timed, last_time_ns, last_rss_kib}`, `time.now_ns()`.

## 4. Honest Current Scope & Non-Goals (v0.1.1)

To be completely transparent about what v0.1.1 does **not** yet include:
- Single-threaded execution model (no threads, channels, or `async/await` runtime yet).
- No TCP/UDP/HTTP networking library, package manager, DWARF debug info, or LSP yet.
- Memory safety uses escape-aware lexical RAII + `take` move tracking rather than a full Rust-style lifetime/alias borrow checker; escaping heap strings (`str.concat`) and escaping cyclic graphs are not ref-counted or GC'd.
- Native compilation shells out to system `clang` for LLVM IR → machine code lowering and linking against system `libc`/`libm`.

## 5. Self-Hosted CLI Commands

```sh
ichor build <file.ichor> [--release|--dev|--emit-ir|--target wasm32|--arch arm64|x86_64|portable] [-o out]
ichor run <file.ichor>                    # Compile and execute natively
ichor test <file.ichor>                   # Compile and execute all `test "..." { ... }` blocks
ichor check <file.ichor>                  # Parse, type-check & verify Octagon DBM contracts
ichor verify <file.ichor>                 # Print Octagon DBM bounds/div0/musttail proof counts
ichor audit <file.ichor>                  # Report declared `with` effects & AST-detected `fs`/`sys` calls
ichor emit-llvm <in> <out.ll> [--arch ...] # Emit self-contained LLVM IR
ichor --version                           # Print compiler version
```
