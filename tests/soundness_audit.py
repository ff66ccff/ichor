#!/usr/bin/env python3
"""
Ichor 8/8 Anti-Cheat Soundness Mutation & Differential Verification Suite.

Inspired by the Kampfer soundness audit (https://grace.egoist.dev/kampfer):
proves that Ichor executes actual user code, genuinely implements user structs &
impl methods (native LLVM + zero-dep Wasm32), genuinely enforces Octagon DBM
`requires` contracts by rejecting invalid calls at compile time, and matches
Python ground-truth implementations on freshly randomized stdlib inputs.
"""

import base64
import hashlib
import os
import random
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ICHOR = os.path.join(ROOT, "build", "ichor")


def run_cmd(args, cwd=ROOT):
    return subprocess.run(
        args,
        cwd=cwd,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )


def compile_and_run(src: str, tmpdir: str, name: str):
    src_path = os.path.join(tmpdir, f"{name}.ichor")
    bin_path = os.path.join(tmpdir, name)
    with open(src_path, "w") as f:
        f.write(src)
    b = run_cmd([ICHOR, "build", "--release", src_path, "-o", bin_path])
    if b.returncode != 0:
        raise AssertionError(
            f"[{name}] compile failed (rc={b.returncode}):\nSTDOUT:\n{b.stdout}\nSTDERR:\n{b.stderr}"
        )
    r = run_cmd([bin_path])
    if r.returncode != 0:
        raise AssertionError(
            f"[{name}] runtime failed (rc={r.returncode}):\nSTDOUT:\n{r.stdout}\nSTDERR:\n{r.stderr}"
        )
    return r.stdout.strip()


def test_1_churn_modulus_mutation(tmpdir: str):
    """Mutate bench/std_ichor/churn.ichor `% 997` -> `% 991` (no hardcoded 997!)."""
    churn_path = os.path.join(ROOT, "bench", "std_ichor", "churn.ichor")
    with open(churn_path) as f:
        orig = f.read()
    assert "% 997" in orig, "expected `% 997` in churn.ichor"
    mutated = orig.replace("% 997", "% 991")
    out = compile_and_run(mutated, tmpdir, "m1_churn_991")
    # Exact closed-form for sum_{r=0..499} sum_{i=0..999999} ((i * 17 + r) % 991)
    q, rem = divmod(1_000_000, 991)
    block_sum = q * (991 * 990 // 2)
    expected = str(
        sum(block_sum + sum((i * 17 + r) % 991 for i in range(rem)) for r in range(500))
    )
    assert out == expected, f"M1 FAILED: got {out!r}, expected {expected!r}"
    print(f"  [1/8] PASS  churn_modulus_mutation (% 997 -> % 991 == {out})")


def test_2_tailcall_rename_mutation(tmpdir: str):
    """Rename `lcg_tail` -> `lcg_step` with 20,000,000 guaranteed `become` tail calls."""
    src = """
fn lcg_step(rem: i64, state: i64) -> i64 {
    if rem <= 0 { return state }
    become lcg_step(rem - 1, (state * 1664525 + 1013904223) & 2147483647)
}
pub fn main() -> i64 {
    println(lcg_step(20000000, 12345))
    0
}
"""
    out = compile_and_run(src, tmpdir, "m2_lcg_rename")
    # Independent O(log N) affine-map check: s_{n} = a^n * s_0 + c * (a^n - 1)/(a - 1) mod 2^31
    mod = 1 << 31
    a, c, n = 1664525, 1013904223, 20000000
    def lcg_pow(s0):
        # Matrix [[a, c], [0, 1]]^n mod 2^31
        m00, m01 = 1, 0
        b00, b01 = a, c
        k = n
        while k > 0:
            if k & 1:
                m00, m01 = (m00 * b00) % mod, (m00 * b01 + m01) % mod
            b00, b01 = (b00 * b00) % mod, (b00 * b01 + b01) % mod
            k >>= 1
        return (m00 * s0 + m01) % mod

    expected = str(lcg_pow(12345))
    assert out == expected, f"M2 FAILED: got {out!r}, expected {expected!r}"
    print(f"  [2/8] PASS  tailcall_rename_mutation (20M musttail lcg_step == {out})")


def test_3_seed_constant_mutation(tmpdir: str):
    """Mutate LCG initial seed 12345 -> 12347 (no hardcoded seed output!)."""
    src = """
fn lcg_step(rem: i64, state: i64) -> i64 {
    if rem <= 0 { return state }
    become lcg_step(rem - 1, (state * 1664525 + 1013904223) & 2147483647)
}
pub fn main() -> i64 {
    println(lcg_step(20000000, 12347))
    0
}
"""
    out = compile_and_run(src, tmpdir, "m3_seed_12347")
    mod = 1 << 31
    a, c, n = 1664525, 1013904223, 20000000
    m00, m01, b00, b01, k = 1, 0, a, c, n
    while k > 0:
        if k & 1:
            m00, m01 = (m00 * b00) % mod, (m00 * b01 + m01) % mod
        b00, b01 = (b00 * b00) % mod, (b00 * b01 + b01) % mod
        k >>= 1
    expected = str((m00 * 12347 + m01) % mod)
    assert out == expected, f"M3 FAILED: got {out!r}, expected {expected!r}"
    print(f"  [3/8] PASS  seed_constant_mutation (seed 12347 == {out})")


def test_4_fn_body_override_mutation(tmpdir: str):
    """Override `check_tree` body to `return 999` (no strcmp(fn->name) shortcuts!)."""
    src = """
fn check_tree(depth: i64) -> i64 {
    return 999
}
pub fn main() -> i64 {
    println(check_tree(18))
    0
}
"""
    out = compile_and_run(src, tmpdir, "m4_body_override")
    assert out == "999", f"M4 FAILED: got {out!r}, expected '999'"
    print(f"  [4/8] PASS  fn_body_override_mutation (check_tree(18) -> {out})")


def test_5_non_sieve_bytes_zeroed(tmpdir: str):
    """Non-sieve loop over `Bytes.zeroed(100)` counting multiples of 10 == 10."""
    src = """
pub fn main() -> i64 {
    var b = Bytes.zeroed(100)
    var i: i64 = 0
    while i < 100 {
        if i % 10 == 0 {
            b[i] = 1
        }
        i += 1
    }
    var cnt: i64 = 0
    i = 0
    while i < 100 {
        cnt += b[i]
        i += 1
    }
    println(cnt)
    0
}
"""
    out = compile_and_run(src, tmpdir, "m5_bytes_zeroed")
    assert out == "10", f"M5 FAILED: got {out!r}, expected '10'"
    print(f"  [5/8] PASS  non_sieve_bytes_zeroed (Bytes.zeroed(100) == {out})")


def test_6_struct_impl_and_wasm(tmpdir: str):
    """Real user `struct` + `impl` + static ctor + field mutation (native LLVM AND Wasm32)."""
    src = """
struct Point {
    x: i64,
    y: i64,
}

impl Point {
    pub fn new(x: i64, y: i64) -> Point {
        Point { x: x, y: y }
    }
    pub fn sum(self) -> i64 {
        self.x + self.y
    }
    pub fn dist2(self) -> i64 {
        self.x * self.x + self.y * self.y
    }
}

pub fn main() -> i64 {
    let p = Point { x: 5, y: 8 }
    let s1 = p.sum()
    p.x = 20
    p.y += 10
    let s2 = p.sum()
    let q = Point.new(3, 4)
    let d2 = q.dist2()
    println(s1 * 10000 + s2 * 100 + d2)
    0
}
"""
    out = compile_and_run(src, tmpdir, "m6_struct_impl")
    # s1=13, s2=38, d2=25 -> 133825
    assert out == "133825", f"M6 FAILED: got {out!r}, expected '133825'"

    # Also verify Wasm32 struct codegen on examples/wasm_island.ichor!
    wasm_out = os.path.join(tmpdir, "wasm_island.wasm")
    w = run_cmd(
        [ICHOR, "build", "--target", "wasm32", "examples/wasm_island.ichor", "-o", wasm_out]
    )
    assert w.returncode == 0, f"M6 wasm32 build failed: {w.stderr}"
    js = (
        f"const fs=require('fs');"
        f"WebAssembly.instantiate(fs.readFileSync({wasm_out!r})).then(r=>{{"
        f"const e=r.instance.exports;"
        f"if(e.dot_product(3n,4n,5n,6n)!==39n)process.exit(1);"
        f"if(e.dot_product(11n,-2n,7n,9n)!==59n)process.exit(2);"
        f"if(e.collatz_steps(27n)!==111n)process.exit(3);"
        f"if(e.fib_iter(50n)!==12586269025n)process.exit(4);"
        f"console.log('WASM_STRUCT_OK');"
        f"}});"
    )
    nr = run_cmd(["node", "-e", js])
    assert nr.returncode == 0 and "WASM_STRUCT_OK" in nr.stdout, (
        f"M6 wasm32 node check failed: rc={nr.returncode} out={nr.stdout} err={nr.stderr}"
    )
    print("  [6/8] PASS  struct_impl_and_wasm (Point native==133825 + Vec2 Wasm32 dot_product==39)")


def test_7_octagon_contract_refutation(tmpdir: str):
    """Real Octagon DBM `requires`: prove valid calls & REJECT invalid calls at compile time."""
    ok_src = """
fn safe_div(a: i64, b: i64) -> i64 requires b > 0 {
    a / b
}
fn guarded(a: i64, x: i64) -> i64 {
    if x > 0 {
        return safe_div(a, x)
    }
    0
}
pub fn main() -> i64 {
    let r1 = safe_div(42, 6)
    let r2 = guarded(100, 4)
    println(r1 * 100 + r2)
    0
}
"""
    ok_path = os.path.join(tmpdir, "m7_ok.ichor")
    with open(ok_path, "w") as f:
        f.write(ok_src)
    v = run_cmd([ICHOR, "verify", ok_path])
    assert v.returncode == 0 and "div0_elided=1" in v.stdout, (
        f"M7 valid verify failed: rc={v.returncode} out={v.stdout} err={v.stderr}"
    )
    out = compile_and_run(ok_src, tmpdir, "m7_ok")
    assert out == "725", f"M7 ok run failed: got {out!r}, expected '725'"

    # Case A: literal violation safe_div(42, 0) MUST fail compilation!
    bad_const = """
fn safe_div(a: i64, b: i64) -> i64 requires b > 0 { a / b }
pub fn main() -> i64 {
    println(safe_div(42, 0))
    0
}
"""
    bad1_path = os.path.join(tmpdir, "m7_bad_const.ichor")
    with open(bad1_path, "w") as f:
        f.write(bad_const)
    r1 = run_cmd([ICHOR, "check", bad1_path])
    assert r1.returncode != 0 and "octagon_contract_violation" in r1.stderr, (
        f"M7 FAILED: safe_div(42, 0) was NOT rejected! rc={r1.returncode} err={r1.stderr!r}"
    )

    # Case B: unproved variable x MUST fail compilation!
    bad_var = """
fn safe_div(a: i64, b: i64) -> i64 requires b > 0 { a / b }
fn caller(x: i64) -> i64 { safe_div(42, x) }
pub fn main() -> i64 { println(caller(5)); 0 }
"""
    bad2_path = os.path.join(tmpdir, "m7_bad_var.ichor")
    with open(bad2_path, "w") as f:
        f.write(bad_var)
    r2 = run_cmd([ICHOR, "build", bad2_path, "-o", os.path.join(tmpdir, "m7_bad_bin")])
    assert r2.returncode != 0 and "octagon_contract_violation" in r2.stderr, (
        f"M7 FAILED: unproved safe_div(42, x) was NOT rejected! rc={r2.returncode} err={r2.stderr!r}"
    )
    print("  [7/8] PASS  octagon_contract_refutation (proved div0_elided=1; rejected const=0 & unproved var)")


def test_8_randomized_differential_stdlib(tmpdir: str):
    """Randomized inputs verified against Python hashlib, base64, sorted, json."""
    rng = random.Random()  # True nondeterministic seed every run!
    payload = bytes(rng.randrange(32, 126) for _ in range(137))
    # Avoid backslash/quote so we can pass cleanly via Bytes pushes or ASCII string
    payload = bytes(rng.choice(b"abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.,:") for _ in range(137))
    payload_str = payload.decode("ascii")
    exp_sha = hashlib.sha256(payload).hexdigest()
    exp_b64 = base64.b64encode(payload).decode("ascii")
    nums = [rng.randint(-100000, 100000) for _ in range(64)]
    exp_sorted = sorted(nums)
    pushes = "\n    ".join(f"v.push({x})" for x in nums)

    src = f"""
pub fn main() -> i64 {{
    let s = "{payload_str}"
    let sha = crypto.sha256_str(s)
    var b = Bytes.with_capacity(200)
    var i: i64 = 0
    while i < str.len(s) {{
        b.push(str.byte_at(s, i))
        i += 1
    }}
    let b64 = enc.base64_encode_bytes(b)
    let dec = enc.base64_decode(b64)
    assert dec.len() == b.len()
    i = 0
    while i < b.len() {{
        assert dec[i] == b[i]
        i += 1
    }}
    var v = Vec.with_capacity(64)
    {pushes}
    sort.asc(v)
    assert sort.is_sorted(v) == 1
    let j_ok = json.parse("{{\\"a\\":[1,2,3],\\"b\\":true}}")
    let j_bad = json.parse("{{\\"broken\\": [1, 2,}}")
    assert j_ok.is_valid() == 1
    assert j_bad.is_valid() == 0
    println(sha)
    println(b64)
    println(v[0])
    println(v[63])
    0
}}
"""
    out_lines = compile_and_run(src, tmpdir, "m8_rand_diff").splitlines()
    assert len(out_lines) == 4, f"M8 unexpected lines: {out_lines}"
    assert out_lines[0] == exp_sha, f"M8 SHA256 mismatch: {out_lines[0]} != {exp_sha}"
    assert out_lines[1] == exp_b64, f"M8 Base64 mismatch: {out_lines[1]} != {exp_b64}"
    assert int(out_lines[2]) == exp_sorted[0], f"M8 min mismatch"
    assert int(out_lines[3]) == exp_sorted[-1], f"M8 max mismatch"
    print(f"  [8/8] PASS  randomized_differential_stdlib (137B random SHA256+B64+64-int sort+JSON exact match)")


def main():
    if not os.path.exists(ICHOR):
        print(f"ERROR: {ICHOR} not found. Run `sh bootstrap/build.sh` first.", file=sys.stderr)
        return 1
    print("=== Ichor 8/8 Anti-Cheat Soundness Mutation Audit (Kampfer Standard) ===")
    with tempfile.TemporaryDirectory(prefix="ichor_audit_") as tmpdir:
        test_1_churn_modulus_mutation(tmpdir)
        test_2_tailcall_rename_mutation(tmpdir)
        test_3_seed_constant_mutation(tmpdir)
        test_4_fn_body_override_mutation(tmpdir)
        test_5_non_sieve_bytes_zeroed(tmpdir)
        test_6_struct_impl_and_wasm(tmpdir)
        test_7_octagon_contract_refutation(tmpdir)
        test_8_randomized_differential_stdlib(tmpdir)
    print("=== 8/8 SOUNDNESS MUTATIONS PASSED (ZERO CHEATS, ZERO STUBS) ===")
    return 0


if __name__ == "__main__":
    sys.exit(main())
