#!/bin/sh
# 100% Self-Hosted Ichor Verification, Examples & 8/8 Anti-Cheat Soundness Suite
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

echo "=== 1. Zero-Dependency Self-Hosting Bootstrap (Stage-1 == Stage-2) ==="
sh bootstrap/build.sh --verify

echo "=== 2. Self-Hosted Octagon DBM Static Verifier & Honest Capability Audit ==="
./build/ichor check tests/selfhost_suite.ichor
./build/ichor verify examples/octagon_contracts.ichor
./build/ichor verify bench/std_ichor/sort.ichor
./build/ichor audit bench/std_ichor/json.ichor

echo "=== 3. Self-Hosted Native Test Runner (ichor test) ==="
./build/ichor test tests/selfhost_suite.ichor
./build/ichor test examples/structs_and_impl.ichor

echo "=== 4. Compile & Execute Every Example in examples/ ==="
./build/ichor run examples/structs_and_impl.ichor >/dev/null
echo "  PASS  examples/structs_and_impl.ichor"
./build/ichor run examples/octagon_contracts.ichor >/dev/null
echo "  PASS  examples/octagon_contracts.ichor"
./build/ichor run examples/tailcall_vm.ichor >/dev/null
echo "  PASS  examples/tailcall_vm.ichor"

echo "=== 5. Self-Hosted Zero-Dep Wasm32 Binary Emitter & Pure-Ichor Game (NOCTURNE) ==="
./build/ichor build --target wasm32 examples/wasm_island.ichor -o build/test_examples_island.wasm
./build/ichor build --target wasm32 site/island.ichor -o build/test_island.wasm
./build/ichor build --target wasm32 game/nocturne.ichor -o build/test_nocturne.wasm
test -s build/test_examples_island.wasm
test -s build/test_island.wasm
test -s build/test_nocturne.wasm
if command -v node >/dev/null 2>&1; then
    node -e '
const fs = require("fs");
const b0 = fs.readFileSync("build/test_examples_island.wasm");
const b1 = fs.readFileSync("build/test_island.wasm");
const b2 = fs.readFileSync("build/test_nocturne.wasm");
Promise.all([WebAssembly.instantiate(b0), WebAssembly.instantiate(b1), WebAssembly.instantiate(b2)]).then(([r0, r1, r2]) => {
  const e0 = r0.instance.exports;
  if (e0.dot_product(3n, 4n, 5n, 6n) !== 39n) process.exit(1);
  if (e0.collatz_steps(27n) !== 111n) process.exit(1);
  if (e0.fib_iter(50n) !== 12586269025n) process.exit(1);
  console.log("  PASS  examples/wasm_island.ichor (" + b0.length + " bytes, Vec2 struct + dot_product verified)");
  const e = r1.instance.exports;
  if (e.collatz_steps(27n) !== 111n) process.exit(1);
  if (e.fib_iter(50n) !== 12586269025n) process.exit(1);
  if (e.prime_count(10000n) !== 1229n) process.exit(1);
  if (e.oct_prove_bounds(5n, 10n) !== 1n) process.exit(1);
  if (e.oct_prove_bounds(10n, 10n) !== 0n) process.exit(1);
  console.log("  PASS  site/island.ichor (" + b1.length + " bytes, 4 exports verified in Node.js)");
  const g = r2.instance.exports;
  g.game_init(42n, 1n);
  for (let i = 0; i < 600; i++) g.game_tick(0n, 0n);
  const mem = new BigInt64Array(g.memory.buffer);
  if (mem[7] <= 0n || mem[11] <= 0n) process.exit(1);
  console.log("  PASS  game/nocturne.ichor (" + b2.length + " bytes, 600 ticks verified, score=" + mem[7] + ")");
});
'
fi

echo "=== 6. 8/8 Anti-Cheat Soundness Mutation & Differential Verification Suite ==="
if command -v python3 >/dev/null 2>&1; then
    python3 tests/soundness_audit.py
fi

echo "=== 7. Dogfood Self-Hosted Website Generator (site/gen_site.ichor) ==="
./build/ichor build --no-lto site/gen_site.ichor -o build/gen_site
./build/gen_site
test -s site/index.html

echo "=== ALL SELF-HOSTED ICHOR CHECKS PASSED ==="
