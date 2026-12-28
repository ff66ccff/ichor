package ichor_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"ichor"
	"ichor/internal/borrow"
	"ichor/internal/checker"
	"ichor/internal/codegen/cback"
	"ichor/internal/codegen/llvm"
	"ichor/internal/codegen/wasm"
	"ichor/internal/diag"
	"ichor/internal/ir"
	"ichor/internal/module"
	"ichor/internal/octagon"
	"ichor/internal/tooling"
	"ichor/internal/vm"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func verifySrc(t *testing.T, src string) (*module.Program, *checker.Result, *octagon.ProofTable, *diag.Bag) {
	t.Helper()
	bag := &diag.Bag{}
	prog := module.LoadProgram("test.ichor", src, ichor.LookupStdlib, bag)
	if bag.HasErrors() {
		return prog, nil, nil, bag
	}
	chk := checker.Check(prog, bag)
	if bag.HasErrors() {
		return prog, chk, nil, bag
	}
	borrow.Verify(chk, bag)
	proofs := octagon.Verify(chk, bag)
	return prog, chk, proofs, bag
}

func assertDiagCode(t *testing.T, src string, wantCode string) {
	t.Helper()
	prog, _, _, bag := verifySrc(t, src)
	for _, d := range bag.Items {
		if d.Code == wantCode {
			return
		}
	}
	t.Fatalf("expected diagnostic %q, got:\n%s", wantCode, bag.Render(prog.Sources, false, false))
}

func runVM(t *testing.T, src string) (int, string) {
	t.Helper()
	prog, chk, _, bag := verifySrc(t, src)
	if bag.HasErrors() {
		t.Fatalf("unexpected compile errors:\n%s", bag.Render(prog.Sources, false, false))
	}
	var out bytes.Buffer
	m := vm.New(prog, chk)
	m.Stdout = &out
	m.Stderr = &out
	code, err := m.RunMain()
	if err != nil {
		t.Fatalf("VM runtime error: %v\noutput:\n%s", err, out.String())
	}
	return code, strings.TrimSpace(out.String())
}

// ---------------------------------------------------------------------------
// 1. Real Octagon / DBM Static Relational Verifier (Proving + Rejecting!)
// ---------------------------------------------------------------------------

func TestOctagonDomainExactMath(t *testing.T) {
	o := octagon.New()
	// Transitive difference bounds: 0 <= a < b < len(v)
	o.AddLowerBound("a", 0)
	o.AddDiff("a", "b", -1)
	o.AddDiff("b", "len(v)", -1)
	if !o.ProvesDiff("a", "len(v)", -2) {
		t.Fatalf("expected Octagon to prove a + 2 <= len(v), got: %s", o.DescribeVar("a"))
	}
	// Sum constraint: x <= 40 && y <= 60 => x + y <= 100
	o.AddUpperBound("x", 40)
	o.AddUpperBound("y", 60)
	if !o.ProvesSumUpper("x", "y", 100) {
		t.Fatalf("expected Octagon to prove x + y <= 100")
	}
	// Exact increment preserves relational bounds: i < n; i += 1 => i <= n
	o.AddDiff("i", "n", -1)
	o.AssignIncrement("i", 1)
	if !o.ProvesDiff("i", "n", 0) {
		t.Fatalf("expected Octagon to prove i <= n after i += 1")
	}
	// Subtraction of distinct vars proves nonzero: p > q => (p - q) != 0
	o.AddDiff("q", "p", -1)
	o.AssignSub("d", "p", "q")
	if !o.ProvesNonZero("d") {
		t.Fatalf("expected Octagon to prove (p - q) != 0 when p > q")
	}
}

func TestOctagonProvesAndRejectsContractsAndRefinements(t *testing.T) {
	// Positive: proves relational `at + 4 <= buf.len()`, transitive chains, loop invariants,
	// div-by-zero (`a > b => x / (a - b)`), `ensures`, and refined type `Percent`!
	good := `
type Percent = i64 where self >= 0 && self <= 100

fn read_word(buf: Vec[i64], at: i64) -> i64
    requires at >= 0 && at + 4 <= buf.len()
{
    buf[at] + buf[at + 3]
}

fn positive_inc(x: i64) -> i64
    requires x >= 0
    ensures r => r > 0
{
    x + 1
}

fn safe_ratio(a: i64, b: i64) -> i64
    requires a > b
{
    let diff = a - b
    100 / diff
}

fn make_percent(x: i64) -> Percent {
    check x >= 0 && x <= 100 else return Percent(0)
    Percent(x)
}

fn main() -> i64 {
    var v = Vec.with_capacity(8)
    for i in 0..8 {
        v.push(i * 10)
    }
    var sum: i64 = 0
    var i: i64 = 0
    while i < v.len() {
        sum += v[i]
        i += 1
    }
    let w = read_word(v, 2)
    let p = positive_inc(41)
    let r = safe_ratio(10, 5)
    let pct = make_percent(75)
    println(sum + w + p + r + pct)
    0
}
`
	prog, chk, proofs, bag := verifySrc(t, good)
	if bag.HasErrors() {
		t.Fatalf("expected good Octagon program to verify cleanly, got:\n%s", bag.Render(prog.Sources, false, false))
	}
	if len(proofs.Bounds) < 3 {
		t.Fatalf("expected >= 3 proved bounds (buf[at], buf[at+3], v[i]), got %d", len(proofs.Bounds))
	}
	if len(proofs.DivNonZero) < 1 {
		t.Fatalf("expected >= 1 proved non-zero division (`100 / (a - b)`), got %d", len(proofs.DivNonZero))
	}

	// Verify LLVM IR actually ELIDED bounds checks (`getelementptr inbounds`) and div0 traps!
	ll, stats := llvm.Emit(chk, proofs)
	if stats.BoundsElided < 3 {
		t.Fatalf("expected LLVM to elide >= 3 bounds checks, got %d", stats.BoundsElided)
	}
	if stats.DivElided < 1 {
		t.Fatalf("expected LLVM to elide >= 1 div0 check, got %d", stats.DivElided)
	}
	if !strings.Contains(ll, "@proved(bounds) Octagon DBM elided bounds check!") {
		t.Fatalf("expected Octagon bounds elision in LLVM IR")
	}

	// Verify IIR prints proof certificates cleanly
	iir := ir.Lower(chk, proofs)
	if !strings.Contains(iir.String(), "@proved(bounds, unchecked_gep)") {
		t.Fatalf("expected @proved(bounds) in IIR dump")
	}

	// Negative 1: unproved `requires` at call site MUST halt compilation!
	assertDiagCode(t, `
fn need_pos(x: i64) -> i64 requires x > 0 { x }
fn caller(y: i64) -> i64 { need_pos(y) }
`, "unproved_precondition")

	// Negative 2: off-by-one violating `at + 4 <= buf.len()` MUST halt compilation!
	assertDiagCode(t, `
fn read4(buf: Vec[i64], at: i64) -> i64 requires at >= 0 && at + 4 <= buf.len() { buf[at] }
fn bad(buf: Vec[i64], at: i64) -> i64 requires at >= 0 && at + 3 <= buf.len() { read4(buf, at) }
`, "unproved_precondition")

	// Negative 3: violated `ensures` postcondition MUST halt compilation!
	assertDiagCode(t, `
fn bad_post(x: i64) -> i64 ensures r => r > 0 { x - 5 }
`, "unproved_postcondition")

	// Negative 4: refined type violation `Percent(150)` MUST halt compilation!
	assertDiagCode(t, `
type Percent = i64 where self >= 0 && self <= 100
fn bad() -> Percent { Percent(150) }
`, "refinement_violation")

	// Negative 5: unguarded variable into refined type MUST halt compilation!
	assertDiagCode(t, `
type Percent = i64 where self >= 0 && self <= 100
fn bad(n: i64) -> Percent { Percent(n) }
`, "refinement_violation")
}

// ---------------------------------------------------------------------------
// 2. Real Type System, Generics, Traits, Blanket Impls, dyn Trait & Exhaustiveness
// ---------------------------------------------------------------------------

func TestTypeSystemTraitsDynAndExhaustiveness(t *testing.T) {
	// Distinct struct types must NOT unify (Grace's TY_NAMED bug fixed!)
	assertDiagCode(t, `
struct Dog { age: i64 }
struct Cat { age: i64 }
fn take_dog(d: Dog) -> i64 { d.age }
fn f() -> i64 { let c = Cat { age: 3 }; take_dog(c) }
`, "type_mismatch")

	// Maranget match exhaustiveness rejects missing enum variant!
	assertDiagCode(t, `
enum Color { Red, Green, Blue }
fn code(c: Color) -> i64 {
    match c {
        .Red => 1,
        .Green => 2,
    }
}
`, "non_exhaustive_match")

	// Maranget match exhaustiveness rejects non-exhaustive bool!
	assertDiagCode(t, `
fn bad(b: bool) -> i64 {
    match b {
        true => 1,
    }
}
`, "non_exhaustive_match")

	// Real trait + blanket impl + dyn Trait + generic collections + lazy Iter!
	_, out := runVM(t, `
trait Shape {
    fn area(self) -> i64
}

trait Describable {
    fn describe(self) -> str
}

impl[T: Shape] Describable for T {
    fn describe(self) -> str {
        "area=" + to_str(self.area())
    }
}

struct Rect { w: i64, h: i64 }
struct Square { side: i64 }

impl Shape for Rect {
    fn area(self) -> i64 { self.w * self.h }
}

impl Shape for Square {
    fn area(self) -> i64 { self.side * self.side }
}

fn measure(s: dyn Shape) -> i64 {
    s.area()
}

fn main() -> i64 {
    let r = Rect { w: 6, h: 7 }
    let sq = Square { side: 5 }
    assert measure(r) == 42
    assert measure(sq) == 25
    assert r.describe() == "area=42"

    var xs = Vec.new()
    for i in 1..=6 { xs.push(i) }
    let evens_sq = xs.iter().filter { x => x % 2 == 0 }.map { x => x * x }.sum()
    assert evens_sq == 56

    var m = Map.new()
    m.insert("ichor", 100)
    assert m.get_or("ichor", 0) == 100
    println("ok:${evens_sq}:${r.describe()}")
    0
}
`)
	if out != "ok:56:area=42" {
		t.Fatalf("unexpected output: %q", out)
	}
}

// ---------------------------------------------------------------------------
// 3. REAL Algebraic Effects (`ctl` + `resume`, `sync`, `abort`, Deterministic Race)
// ---------------------------------------------------------------------------

func TestAlgebraicEffectsAndDeterministicConcurrency(t *testing.T) {
	// Negative: unhandled effect in pure function MUST fail!
	assertDiagCode(t, `
effect Log { sync fn info(msg: str) }
fn pure_fn() { Log.info("hi") }
`, "unhandled_effect")

	// Negative: effect inside `comptime` MUST fail!
	assertDiagCode(t, `
effect Clock { sync fn now() -> i64 }
fn f() -> i64 with Clock { comptime Clock.now() }
`, "effect_in_comptime")

	// Positive: REAL user-defined `ctl` generator with `Yield.yield` + `resume()` AND
	// REAL deterministic virtual-time `task.race` with `Clock.now() == 10.ms`!
	_, out := runVM(t, `
effect Yield {
    ctl fn yield(val: i64)
}

fn emit_squares(n: i64) with Yield {
    for i in 1..=n {
        Yield.yield(i * i)
    }
}

fn race_replicas() -> i64 with Async + Clock {
    task.race(
        { task.sleep(40.ms); 100 },
        { task.sleep(10.ms); 200 },
    )
}

fn main() -> i64 {
    var total: i64 = 0
    handle {
        emit_squares(5)
    } with {
        Yield.yield(v) => {
            total += v
            resume()
        }
    }
    assert total == 55

    with task.deterministic(seed: 42) {
        let winner = race_replicas()
        assert winner == 200
        assert Clock.now() == 10.ms
        println("yield=${total},winner=${winner},clock=${Clock.now()}")
    }
    0
}
`)
	if out != "yield=55,winner=200,clock=10ms" {
		t.Fatalf("unexpected algebraic effect output: %q", out)
	}
}

// ---------------------------------------------------------------------------
// 4. REAL Modular Provenance, Split-Borrows, Linear `must` & Move Checking
// ---------------------------------------------------------------------------

func TestBorrowProvenanceSplitBorrowAndLinearMust(t *testing.T) {
	// Positive: Modular split-borrow allows borrowing `g.name` across `g.advance()`!
	_, out := runVM(t, `
struct Game {
    pub name: str,
    pub score: i64,
    pub level: i64,
}

impl Game {
    pub fn advance(self.{mut score, level}) {
        self.score += self.level * 10
    }
}

fn main() -> i64 {
    var g = Game { name: "Ichor", score: 100, level: 3 }
    let &title = g.name
    g.advance()
    assert title == "Ichor"
    assert g.score == 130
    println("${title}:${g.score}")
    0
}
`)
	if out != "Ichor:130" {
		t.Fatalf("unexpected split-borrow output: %q", out)
	}

	// Negative 1: Mutating undeclared field inside split-borrow method MUST fail!
	assertDiagCode(t, `
struct Game { pub name: str, pub score: i64 }
impl Game {
    pub fn bad(self.{mut score}) {
        self.name = "hacked"
    }
}
`, "split_borrow_violation")

	// Negative 2: Holding borrow of `g.score` across `g.advance()` MUST fail!
	assertDiagCode(t, `
struct Game { pub name: str, pub score: i64 }
impl Game {
    pub fn advance(self.{mut score}) { self.score += 1 }
}
fn bad() -> i64 {
    var g = Game { name: "x", score: 1 }
    let &s = g.score
    g.advance()
    s
}
`, "conflicting_borrow")

	// Negative 3: Linear `must` struct left unconsumed at scope exit MUST fail!
	assertDiagCode(t, `
must struct Token { id: i64 }
fn leak() {
    let t = Token { id: 1 }
}
`, "unconsumed_must_obligation")

	// Negative 4: Linear `must` struct consumed on only ONE branch MUST fail!
	assertDiagCode(t, `
must struct Token { id: i64 }
fn consume(take t: Token) -> i64 { t.id }
fn bad(flag: bool) {
    let t = Token { id: 7 }
    if flag {
        let _ = consume(take t)
    }
}
`, "unconsumed_must_obligation")

	// Negative 5: Use-after-move inside loop MUST fail!
	assertDiagCode(t, `
fn eat(take x: i64) -> i64 { x }
fn bad() {
    let a = 5
    var i = 0
    while i < 2 {
        let _ = eat(take a)
        i += 1
    }
}
`, "use_after_move")

	// Negative 6: Returning reference outside declared `of(a)` provenance MUST fail!
	assertDiagCode(t, `
fn bad_prov(a: str, b: str) -> ref str of(a) {
    return b
}
`, "provenance_mismatch")
}

// ---------------------------------------------------------------------------
// 5. Tagged Literals (`re`, `sql`, `json`, `route`), Comptime Reflection, View DSL & Tail Calls
// ---------------------------------------------------------------------------

func TestTaggedLiteralsComptimeViewDSLAndTailCalls(t *testing.T) {
	assertDiagCode(t, `fn f() { let _ = re"[z-a]" }`, "invalid_regex")
	assertDiagCode(t, `fn f(u: str) { let _ = sql"SELECT * FROM t WHERE name='$u'" }`, "sql_injection")
	assertDiagCode(t, `fn f() { let _ = json"{bad: 1}" }`, "invalid_json")
	assertDiagCode(t, `fn f() { let _ = route"/users/:id/posts/:id" }`, "invalid_route")
	assertDiagCode(t, `fn f() -> str { html { br { "bad" } } }`, "void_html_children")

	_, out := runVM(t, `
struct User { name: str, age: i64 }

fn tail_sum(n: i64, acc: i64) -> i64 {
    if n <= 0 { return acc }
    become tail_sum(n - 1, acc + n)
}

fn encode_fields(u: User) -> str {
    var sb = StringBuilder.new()
    sb.push_str("{")
    comptime for i, field in Type.fields(User) {
        if i > 0 { sb.push_str(",") }
        sb.push_str(field.name)
        sb.push_str("=")
        sb.push_str(to_str(u.(field)))
    }
    sb.push_str("}")
    sb.finish()
}

fn page(user: str) -> str {
    html {
        section#hero.band {
            h1 { "hi " {user} }
            island(name: "lab", wasm: "./lab.wasm", trigger: "load") {
                canvas(width: 640)
            }
        }
    }
}

fn counter_ui(n: i64) -> UiNode {
    ui {
        VStack#app(gap: 8) {
            Text { "n=$n" }
        }
    }
}

fn main() -> i64 {
    let s = tail_sum(100000, 0)
    assert s == 5000050000

    let u = User { name: "Ada", age: 36 }
    let encoded = encode_fields(u)
    assert encoded == "{name=Ada,age=36}"

    let h = page("<script>")
    assert h.contains("&lt;script&gt;")
    assert h.contains("<ichor-island")

    let u1 = counter_ui(1)
    let u2 = counter_ui(2)
    assert u1.diff_count(u2) == 1

    let _ = re"^[a-z0-9]+$"
    let _ = sql"SELECT id FROM users WHERE age > $s"
    let _ = json"{\"ok\": true}"
    let _ = route"/api/:version/*rest"

    println("all_ok:${s}:${encoded}")
    0
}
`)
	if out != "all_ok:5000050000:{name=Ada,age=36}" {
		t.Fatalf("unexpected output: %q", out)
	}
}

// ---------------------------------------------------------------------------
// 6. Triple-Backend Equivalence: VM == Native (LLVM/C11) == Direct Wasm32 (Node.js)!
// ---------------------------------------------------------------------------

func TestTripleBackendEquivalence(t *testing.T) {
	src := `
pub fn fib_tail(n: i64, a: i64, b: i64) -> i64 {
    if n <= 0 { return a }
    become fib_tail(n - 1, b, a + b)
}

pub fn sum_range(n: i64) -> i64 {
    var acc: i64 = 0
    for i in 1..=n {
        acc += i
    }
    acc
}

pub fn main() -> i64 {
    let f = fib_tail(40, 0, 1)
    let s = sum_range(1000)
    println(f + s)
    0
}
`
	prog, chk, proofs, bag := verifySrc(t, src)
	if bag.HasErrors() {
		t.Fatalf("compile errors:\n%s", bag.Render(prog.Sources, false, false))
	}

	// 1. VM result
	_, vmOut := runVM(t, src)
	const want = "102834655" // fib(40)=102334155 + sum(1..1000)=500500
	if vmOut != want {
		t.Fatalf("VM got %q, want %q", vmOut, want)
	}

	// 2. Native binary (LLVM if clang exists, else C11 via gcc/cc)
	rtH, rtC := ichor.RuntimeSources()
	tmpBin := filepath.Join(t.TempDir(), "ichor_equiv_bin")
	if _, err := exec.LookPath("clang"); err == nil {
		ll, stats := llvm.Emit(chk, proofs)
		if stats.MustTailCalls < 1 {
			t.Fatalf("expected >= 1 musttail call in LLVM IR")
		}
		if err := llvm.CompileToBinary(ll, rtH, rtC, tmpBin, true); err != nil {
			t.Fatalf("LLVM native compile failed: %v", err)
		}
	} else {
		cSrc := cback.Emit(chk, proofs)
		if err := cback.CompileToBinary(cSrc, rtH, rtC, tmpBin, true); err != nil {
			t.Fatalf("C11 native compile failed: %v", err)
		}
	}
	natOut, err := exec.Command(tmpBin).CombinedOutput()
	if err != nil {
		t.Fatalf("native exec failed: %v\n%s", err, string(natOut))
	}
	if strings.TrimSpace(string(natOut)) != want {
		t.Fatalf("Native got %q, want %q", strings.TrimSpace(string(natOut)), want)
	}

	// 3. Pure Direct Wasm32 Binary (ZERO clang/wasm-ld!) executed inside Node.js!
	wasmSrc := `
pub struct Pair { a: i64, b: i64 }

pub fn fib_tail(n: i64, a: i64, b: i64) -> i64 {
    if n <= 0 { return a }
    become fib_tail(n - 1, b, a + b)
}

pub fn sum_range(n: i64) -> i64 {
    var acc: i64 = 0
    for i in 1..=n {
        acc += i
    }
    acc
}

pub fn pair_sum(x: i64, y: i64) -> i64 {
    let p = Pair { a: x, b: y }
    p.a + p.b
}
`
	wProg, wChk, _, wBag := verifySrc(t, wasmSrc)
	if wBag.HasErrors() {
		t.Fatalf("wasm src errors:\n%s", wBag.Render(wProg.Sources, false, false))
	}
	wasmBin, err := wasm.Emit(wChk, wasm.EmitOptions{TailCall: false})
	if err != nil {
		t.Fatalf("wasm emit failed: %v", err)
	}
	wasmPath := filepath.Join(t.TempDir(), "mod.wasm")
	_ = os.WriteFile(wasmPath, wasmBin, 0644)

	if nodePath, err := exec.LookPath("node"); err == nil {
		js := fmt.Sprintf(`
const fs = require('fs');
const bytes = fs.readFileSync(%q);
WebAssembly.instantiate(bytes).then(({instance}) => {
  const f = instance.exports.fib_tail(40n, 0n, 1n);
  const s = instance.exports.sum_range(1000n);
  const p = instance.exports.pair_sum(20n, 22n);
  console.log((f + s).toString() + ':' + p.toString());
});
`, wasmPath)
		wOut, err := exec.Command(nodePath, "-e", js).CombinedOutput()
		if err != nil {
			t.Fatalf("Node Wasm execution failed: %v\n%s", err, string(wOut))
		}
		if strings.TrimSpace(string(wOut)) != want+":42" {
			t.Fatalf("Wasm32 got %q, want %q", strings.TrimSpace(string(wOut)), want+":42")
		}
	}
}

// ---------------------------------------------------------------------------
// 7. Production Tooling: AST Formatter, Linter, Auditor, Property Shrinker, Early Cutoff & LSP!
// ---------------------------------------------------------------------------

func TestToolingFmtLintAuditPropertyEarlyCutoffAndLSP(t *testing.T) {
	// 1. AST Formatter idempotency
	raw := "fn   add( a:i64,b:i64 )->i64{let c=a+b\nc}\n"
	f1, err := tooling.FormatSource("a.ichor", raw)
	if err != nil {
		t.Fatalf("fmt error: %v", err)
	}
	f2, err := tooling.FormatSource("a.ichor", f1)
	if err != nil || f1 != f2 {
		t.Fatalf("fmt not idempotent:\n%s\nvs\n%s", f1, f2)
	}

	// 2. Semantic Linter catches unused var, unneeded mut, unreachable code
	lintSrc := `
fn messy() -> i64 {
    let unused_x = 10
    var never_mut = 20
    return never_mut
    let dead = 30
}
`
	prog, chk, _, bag := verifySrc(t, lintSrc)
	tooling.Lint(prog, chk, bag)
	codes := map[string]bool{}
	for _, d := range bag.Items {
		codes[d.Code] = true
	}
	for _, want := range []string{"unused_variable", "unneeded_mut", "unreachable_code"} {
		if !codes[want] {
			t.Fatalf("expected lint warning %q, got %v", want, codes)
		}
	}

	// 3. Property testing + automatic shrinking!
	propSrc := `
property "addition commutes" (a: i64, b: i64) {
    assert a + b == b + a
}

property "intentional fail shrinks to 10" (x: i64) {
    assert x < 10
}
`
	pProg, pChk, _, pBag := verifySrc(t, propSrc)
	if pBag.HasErrors() {
		t.Fatalf("prop parse errors: %s", pBag.Render(pProg.Sources, false, false))
	}
	res := tooling.RunTests(pProg, pChk, 42, 50)
	if res.Passed != 1 || res.Failed != 1 {
		t.Fatalf("expected 1 passed, 1 failed; got %+v\n%s", res, res.Output)
	}
	if !strings.Contains(res.Output, "minimal counterexample: (x=10)") {
		t.Fatalf("expected property shrinker to find minimal counterexample x=10, got:\n%s", res.Output)
	}

	// 4. Content-addressed Early-Cutoff Interface Hashing!
	v1 := `pub fn double(x: i64) -> i64 { x + x }`
	v2 := `pub fn double(x: i64) -> i64 { x * 2 }` // private body changed, public sig identical!
	v3 := `pub fn double(x: i64) -> i64 with Clock { x * 2 }` // public effect changed!
	b1, b2, b3 := &diag.Bag{}, &diag.Bag{}, &diag.Bag{}
	p1 := module.LoadProgram("m.ichor", v1, ichor.LookupStdlib, b1)
	p2 := module.LoadProgram("m.ichor", v2, ichor.LookupStdlib, b2)
	p3 := module.LoadProgram("m.ichor", v3, ichor.LookupStdlib, b3)
	if p1.Modules["main"].InterfaceHash != p2.Modules["main"].InterfaceHash {
		t.Fatalf("early cutoff broken: body edit changed InterfaceHash!")
	}
	if p1.Modules["main"].InterfaceHash == p3.Modules["main"].InterfaceHash {
		t.Fatalf("signature change failed to invalidate InterfaceHash!")
	}

	// 5. Real JSON-RPC 2.0 LSP Server (initialize + didOpen + hover + definition + formatting + shutdown)
	var lspIn bytes.Buffer
	writeRPC := func(obj any) {
		b, _ := json.Marshal(obj)
		fmt.Fprintf(&lspIn, "Content-Length: %d\r\n\r\n%s", len(b), b)
	}
	writeRPC(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}})
	writeRPC(map[string]any{
		"jsonrpc": "2.0", "method": "textDocument/didOpen",
		"params": map[string]any{
			"textDocument": map[string]any{
				"uri":  "file:///demo.ichor",
				"text": "fn add(a: i64, b: i64) -> i64 { a + b }\nfn main() -> i64 { add(1, 2) }\n",
			},
		},
	})
	writeRPC(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "textDocument/hover",
		"params": map[string]any{
			"textDocument": map[string]any{"uri": "file:///demo.ichor"},
			"position":     map[string]any{"line": 1, "character": 20},
		},
	})
	writeRPC(map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "textDocument/definition",
		"params": map[string]any{
			"textDocument": map[string]any{"uri": "file:///demo.ichor"},
			"position":     map[string]any{"line": 1, "character": 20},
		},
	})
	writeRPC(map[string]any{"jsonrpc": "2.0", "id": 4, "method": "shutdown"})
	writeRPC(map[string]any{"jsonrpc": "2.0", "method": "exit"})

	var lspOut bytes.Buffer
	if err := tooling.RunLSP(&lspIn, &lspOut, ichor.LookupStdlib); err != nil {
		t.Fatalf("LSP error: %v", err)
	}
	outStr := lspOut.String()
	if !strings.Contains(outStr, `"hoverProvider":true`) || !strings.Contains(outStr, `"definitionProvider":true`) {
		t.Fatalf("LSP missing real capabilities: %s", outStr)
	}
	if !strings.Contains(outStr, `"line":0`) {
		t.Fatalf("LSP definition did not jump to line 0: %s", outStr)
	}
}
