# Ichor Language Specification (v0.10.1 — 0% LLVM, 0% MSVC, 100% Pure-Ichor Self-Hosted)

**Every single feature documented below is implemented, self-hosted (`Stage-1 == Stage-2` native executables on macOS ARM64, Linux x86-64/ARM64, and Windows 11 x86-64), and machine-verified in [`compiler/ichorc.ichor`](../compiler/ichorc.ichor), [`runtime/runtime.ichor`](../runtime/runtime.ichor), [`tests/run_all.ichor`](../tests/run_all.ichor), [`tests/soundness_audit.ichor`](../tests/soundness_audit.ichor) (35/35), [`tests/compiler_fuzz.ichor`](../tests/compiler_fuzz.ichor), [`tests/diff_fuzz.ichor`](../tests/diff_fuzz.ichor), [`tests/verifier_fuzz.ichor`](../tests/verifier_fuzz.ichor), [`tests/stdlib_tls_core_test.ichor`](../tests/stdlib_tls_core_test.ichor), [`tests/thread_sync_test.ichor`](../tests/thread_sync_test.ichor), [`tests/ffi_extern_test.ichor`](../tests/ffi_extern_test.ichor), [`tests/tooling_lsp_fmt_trace_test.ichor`](../tests/tooling_lsp_fmt_trace_test.ichor), [`tests/windows_native_test.ichor`](../tests/windows_native_test.ichor), and [`tests/live_db_ci_test.ichor`](../tests/live_db_ci_test.ichor). Zero unimplemented claims, zero LLVM/Clang/MSVC, zero foreign code files in the repository.**

## 1. Architecture & Six Guarantees

1. **100% Pure-Ichor Zero-LLVM Self-Hosting (`Stage-1 == Stage-2` under `PATH=/nonexistent`).** The compiler (`compiler/*.ichor`, 15,373 LOC) and systems runtime (`runtime/runtime.ichor`, 2,896 LOC) are written in 100% pure Ichor. Bootstrapping requires **only `gzip`** from the verified native seeds (`bootstrap/ichor_stage0.{macos-arm64,linux-x64,linux-arm64}.gz`) — zero `clang`, `ld`, `as`, or `codesign`. All three seeds are bit-for-bit cross-architecture reproducible (`macOS ARM64 <-> Linux x86-64`) and independently reproducible via Diverse Double-Compiling from `v0.1.1`'s text-only LLVM IR seed.
2. **Strict Lexer, Strict Parser & Multi-File `file:line:col` + `^` Caret Diagnostics.** Unterminated strings/chars/comments, illegal characters, missing delimiters, dangling operators, syntax nesting depth > 256, unknown types, duplicate definitions, missing/void returns, stray `break`/`continue`, `if`/`else` branch mismatches, invalid `become` signatures, undefined variables/functions, immutable `let` reassignment, implicit `i64`/`f64` mixing, unknown struct fields/enum variants, non-exhaustive enum `match`, `take` use-after-move (including inside loops), and user-code `Ptr` conversions all halt compilation (`exit 1`) with exact multi-file source-line + `^` caret diagnostics.
3. **Sound $2n \times 2n$ Antoine Miné Integer Octagon DBM Static Verifier.** Encodes $\pm v_i \pm v_j \le c$ with Floyd-Warshall strong closure, integer tightening + **Antoine Miné §4.2 strengthening**, **safe signed `i64` overflow range clamping (`|c| <= 10^12`)**, **sound `oct_forget` on reassignment**, **lexically scoped loop-body mutation scanning + widening fixpoint**, and **alias-aware container `clear`/`pop`/call length invalidation**:
   - Proves `Vec[T]` and `Bytes` loop indices (`for i in 0..v.len()`, `while i < n` on `Bytes.zeroed(n)`, `a[i - 1]` under `i > 0`) and elides runtime bounds checks; unproved `Vec[T]` and `Bytes` accesses trap safely at runtime (`ichor_bounds_trap`), and `str.byte_at`/`str.slice` perform $O(1)$ bounds checks against the 16-byte length-prefixed string header on both native targets and Wasm32.
   - Proves divisors non-zero and elides division-by-zero traps (`div0_elided`). Signed `i64::MIN / -1` wraps cleanly to `i64::MIN` and `i64::MIN % -1` evaluates to `0` identically on ARM64 and x86-64 (zero x86-64 `SIGFPE`).
   - Enforces **multi-clause & relational `requires` contracts** (`requires b > 0`, `requires i < n`), **closed-world multi-clause `ensures` postconditions** across branches, `become` tail calls, and fallthrough returns, and **whole-program post-monomorphization static `with` capability annotations** (`with pure`, `with fs.Read`, `with fs.Write`, `with sys.Exec`, `with sys.Args`, `with net.Connect`, `with gui.Window`, `with sys.Thread`, `with sys.Ffi` — gating `__raw.*`/`__libc.*` and `extern` FFI) on both native targets and `--target wasm32` (`exit 1`).
4. **Zero-GC Escape-Aware Conservative RAII Drops & Flow-Sensitive Move Checking.** Closed-world interprocedural parameter escape analysis + flow-sensitive `take` move tracking (3-state `LIVE`/`MAYBE_MOVED`/`DEF_MOVED` lattice with drop flags across `if`/`match`/`&&`/`||`/loops) frees provably non-escaping owned local allocations (`Vec[T]`, `Bytes`, `Map`, `BinaryHeap`, `JsonDoc`, `Arena`, `StringBuilder`, `StrVec`, `StrMap`, `struct`, `enum`) in LIFO order on scope exit, loop `break`/`continue`, `become` tail calls, and early `return`, while failing closed (conservatively retaining memory rather than risking UAF or double-free) whenever aliasing or escape cannot be disproved.
5. **Guaranteed Constant-Stack Tail Calls (`become`).** `become fn(args...)` lowers directly to native tail-branch (`B` / `JMP`) with $O(1)$ stack space — including self-tailcalls with >8 stack arguments via in-place frame-arg staging on both ARM64 and x86-64.
6. **Zero-LLVM Native Backends + Zero-Dep Wasm32.** Emits Typed SSA MIR → MIR Optimizer → ARM64 & x86-64 native machine code (with zero-phi loop hot-slot register promotion) → direct macOS ARM64 Mach-O (`LC_CODE_SIGNATURE` SHA-256 ad-hoc signed) & Linux ELF64 (`x86-64` & `ARM64`) dynamic executables, plus standalone `--target wasm32` binaries directly from `compiler/ichorc.ichor`.

## 2. Implemented Language Surface

| Feature | Syntax |
|---|---|
| Immutable / mutable bindings | `let x = 1` (immutable; reassign is compile error) / `var x: i64 = 0` |
| Constants & module globals | `const PI: f64 = 3.141592653589793` / `static mut g_state: i64 = 0` |
| Primitive & numeric types | `i64`, `f64` (strict IEEE-754 double, `NaN != NaN == 1`), `bool`, `str`; explicit `as f64`, `as i64`, `as i32`, `as u8`, `as bool` |
| Typed containers & Arena | `Vec[T]` (`Vec[i64]`, `Vec[f64]`, `Vec[str]`, `Vec[Struct]`, `Vec[Enum]`), `Bytes`, `StrVec`, `StrMap`, `StringBuilder`, `Map`/`HashMap`, `BinaryHeap`, `JsonDoc`, `Arena` |
| User `struct` & `impl` | `struct Body { x: f64, y: f64 }` · `impl Body { pub fn dist(self) -> f64 { ... } }` (native & Wasm32) |
| Algebraic `enum` & exhaustive `match` | `enum Shape { Point, Circle(f64), Rect(f64, f64) }` · `match s { Circle(r) => ..., Rect(w, h) => ..., Point => ... }` (compile-time exhaustiveness check) |
| Monomorphized Generics (zero-cost) | `fn max_val[T](a: T, b: T) -> T` (explicit `max_val[f64](...)` or auto-inferred `max_val(1.5, 2.5)`), `struct Pair[A, B]`, `impl[A, B] Pair[A, B]`, `enum Option[T]`, `enum Result[T, E]` |
| Multi-file module system | `use geo.shapes as gs`, `use pkg.ops.{apply_twice}`, `use std.sort` (cycle-safe loader, isolated module namespaces, multi-file diagnostics) |
| First-class functions & capturing closures | `fn apply(f: fn(i64) -> i64, x: i64) -> i64`, capturing `let k = 7; |x: i64| -> i64 { x + k }`, named function values |
| Contracts & capability effects | `requires a >= 0, b > 0`, `requires i < n`, `ensures result > 0`, `with pure` / `with fs.Read, fs.Write, sys.Exec, sys.Args, net.Connect, gui.Window, sys.Thread, sys.Ffi` |
| Declarative native FFI | `extern "libm" { fn hypot(a: f64, b: f64) -> f64 }` · `extern "libsqlite3" { fn sqlite3_libversion() -> str }` (`with sys.Ffi`) |
| Native OS threads & HW atomics | `thread.spawn(fn_or_closure)` (`with sys.Thread`), `sync.AtomicI64`, `Mutex`, `RwLock`, `CondVar`, MPMC `Channel` |
| Runtime panics & stack traces | `panic("message")` — prints source-mapped hardware-unwound backtrace `fn (file:line)` on macOS/Linux/Windows |
| Move tracking | `take v` marks `v` moved; subsequent use (and repeated move inside loops) is rejected (`error[use_after_move]` / `error[use_after_move_in_loop]`) and skips duplicate RAII drop |
| Control flow & tail calls | `if ... else ...`, `while`, `loop { break; continue }`, `for i in 0..n` / `0..=n`, `match`, `return`, `become` |
| Inline unit tests | `test "name" { assert ... }` (compiled and run via `ichor test`) |
| Wasm32 linear memory | `mem.load(addr)`, `mem.store(addr, v)`, `mem.load8(addr)`, `mem.store8(addr, b)`, `mem.store32(addr, v)` |

## 3. Built-In Pure-Ichor Standard Runtime (`runtime/runtime.ichor` + `std/*.ichor`)

- **Collections (`std.collections`, `std.bytes`)**: Bounds-checked & Octagon-elided `Vec[T]` and `Bytes`, 16-way SIMD SwissTable `Map`, 8-ary Floyd `BinaryHeap`, `StrVec`, `StrMap`, `StringBuilder`, bump `Arena`.
- **Math (`std.math`)**: `math.{sqrt, sin, cos, abs, floor, ceil, exp, log, pow, min, max}` lowered directly to native ARM64/x86-64 `f64` instructions & `libm`, plus `math.clamp_f64`, `math.hypot`.
- **Sorting (`std.sort`)**: `sort.asc` (128-way IPS4o block-buffered LSD Radix Sort), `sort.is_sorted`, `sort.binary_search`.
- **Hashing, Crypto & Codecs (`std.hash`, `std.crypto`, `std.enc`)**: Native HW CRC-32C (`CRC32CX` on ARM64, `CRC32` SSE4.2 on x86-64), NIST FIPS 180-4 SHA-256 (`sha256_raw/bytes/str`) & SHA-1 (`sha1_raw/hex`), RFC 2104 `hmac_sha256`, RFC 2898 / 7677 `pbkdf2_hmac_sha256`, RFC 1321 `md5_raw/hex`, CSPRNG `random_bytes`, and Base64 codec.
- **Database Clients (`std.sqlite`, `std.pg`, `std.mysql`, `std.redis`)**:
  - **`std.sqlite`**: Zero-header `dlopen("libsqlite3")` parameterized SQLite3 client (`SqliteDb`, `SqliteStmt`, `bind_i64/f64/str/blob/null`, WAL, transactions/rollback, `with fs.Read, fs.Write`).
  - **`std.pg`**: 100% pure-Ichor PostgreSQL Wire Protocol v3.0 client (`PgClient`, `PgResult`, Trust/Cleartext/MD5/full RFC 7677 `SCRAM-SHA-256` w/ `ServerSignature` verification, Simple Query + Extended `Parse/Bind/Describe/Execute/Sync` parameterized queries, NULLs, SQLSTATE, transactions, `with net.Connect`).
  - **`std.mysql`**: 100% pure-Ichor MySQL / MariaDB Protocol v10 client (`MysqlClient`, `MysqlResult`, `HandshakeV10`, `caching_sha2_password` + `mysql_native_password` + `AuthSwitchRequest`, `COM_PING`, `COM_QUERY`, `OK`/`ERR`/`EOF`, NULLs, `with net.Connect`).
  - **`std.redis`**: 100% pure-Ichor Redis / Valkey RESP2 & RESP3 client (`RedisClient`, `RedisVal`, `AUTH`, `PING`, `SET`/`SET EX`/`GET`, `INCR`/`INCRBY`, `DEL`, `HSET`/`HGET`, `LPUSH`/`RPUSH`/`LRANGE`, `SADD`/`SMEMBERS`, `exec`, `with net.Connect`).
- **Networking, HTTP, UI & OS (`std.net`, `std.http`, `std.ui`, `std.str`, `std.fs`, `std.sys`, `std.time`)**: POSIX TCP client & server (`net.tcp_connect/listen/accept/local_port/send/send_str/recv/recv_exact/close`), HTTP/1.1 client & server (`http.get/post/request/read_request/write_response`, `Transfer-Encoding: chunked`), declarative Wasm32 binary DOM UI (`std/ui.ichor`), `str.*`, `fs.*`, `sys.{argc, arg, exec, exec_timed, fork, wait_pid, exit_now, sleep_ms}`, `time.now_ns()`.

## 4. Honest Current Scope & Non-Goals (v0.10.1)

To be completely transparent about what v0.10.1 does **not** yet include:
- **Conservative escape-aware RAII vs. borrow checking / GC / RC**: Drops are shallow and conservative. Whenever escape or aliasing cannot be statically disproved (e.g., methods returning `self`, indirect calls, shared fields, nested owned containers inside structs/`Vec[Struct]`, escaping heap strings, or cyclic graphs), safe Ichor intentionally retains the allocation rather than risking use-after-free or double-free. Simultaneous memory-safety + leak-freedom for arbitrary aliasing requires either lifetime/borrow checking or GC/RC.
- **Static `with` capabilities, not algebraic effect handlers**: `with` clauses enforce compile-time static capability checking (whole-program, post-monomorphization), not resumable algebraic effect handlers.
- Native OS threads + hardware atomics + `Mutex`/`RwLock`/`CondVar`/`Channel` are implemented (`with sys.Thread`), while `async`/`await` coroutines, a static `Send`/`Sync` race-freedom proof, and a package manager/registry are not yet built.
- Zero-DWARF source-mapped stack traces work natively on macOS, Linux, and Windows, while full DWARF/PDB debugger stepping line tables are not yet emitted.
- Supported targets are `macos-arm64`, `linux-x64`, `linux-arm64`, `windows-x64` (PE32+ `.exe`), and `wasm32`.
- Hardware crypto & SIMD acceleration (`ARMv8.2 SHA2` + `NEON` on macOS/Linux ARM64 via `getauxval(AT_HWCAP)`; `SHA-NI` + `AVX2` + `SSE4.2` on x86-64 via cached `CPUID`/`XGETBV`) automatically falls back to portable scalar code on older CPUs with zero `SIGILL` (`ICHOR_NO_HW_SHA2=1` forces scalar SHA-256 on any arch; `ICHOR_NO_THP=1` disables Linux `MADV_HUGEPAGE`).

## 5. Self-Hosted CLI Commands

```sh
ichor build <file.ichor> [--emit-mir|--target native|macos-arm64|linux-x64|linux-arm64|windows-x64|wasm32] [-o out]
ichor run <file.ichor>                    # Compile and execute natively (zero external tools)
ichor test <file.ichor...>                # Compile and execute `test "..." { ... }` blocks with timing
ichor fmt [--check|-w] <file...>          # Format Ichor source deterministically (comment/string-preserving)
ichor lsp                                 # Start built-in LSP 3.17 language server over stdio
ichor check [--target wasm32] <file>      # Parse, type-check & verify Octagon DBM contracts
ichor verify <file.ichor>                 # Print Octagon DBM bounds/div0/musttail proof counts
ichor audit <file.ichor>                  # Report declared `with` effects & AST-detected ambient calls
ichor emit-mir <in> <out.mir>             # Emit typed SSA MIR text
ichor --version                           # Print compiler version
```
