#!/bin/sh
# 100% Self-Hosted Ichor Verification & Test Suite (Zero Go, Zero Rust, Zero Python required!)
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

echo "=== 1. Zero-Dependency Self-Hosting Bootstrap (Stage-1 == Stage-2) ==="
sh bootstrap/build.sh --verify

echo "=== 2. Self-Hosted Octagon DBM Static Verifier & Capability Audit ==="
./build/ichor check tests/selfhost_suite.ichor
./build/ichor verify bench/std_ichor/sort.ichor
./build/ichor audit bench/std_ichor/json.ichor

echo "=== 3. Self-Hosted Native Test Runner (ichor test) ==="
./build/ichor test tests/selfhost_suite.ichor

echo "=== 4. Self-Hosted Zero-Dep Wasm32 Binary Emitter & Pure-Ichor Game (NOCTURNE) ==="
./build/ichor build --target wasm32 site/island.ichor -o build/test_island.wasm
./build/ichor build --target wasm32 game/nocturne.ichor -o build/test_nocturne.wasm
test -s build/test_island.wasm
test -s build/test_nocturne.wasm
if command -v node >/dev/null 2>&1; then
    node -e '
const fs = require("fs");
const b1 = fs.readFileSync("build/test_island.wasm");
const b2 = fs.readFileSync("build/test_nocturne.wasm");
Promise.all([WebAssembly.instantiate(b1), WebAssembly.instantiate(b2)]).then(([r1, r2]) => {
  const e = r1.instance.exports;
  if (e.collatz_steps(27n) !== 111n) process.exit(1);
  if (e.fib_iter(50n) !== 12586269025n) process.exit(1);
  if (e.prime_count(10000n) !== 1229n) process.exit(1);
  if (e.oct_prove_bounds(5n, 10n) !== 1n) process.exit(1);
  if (e.oct_prove_bounds(10n, 10n) !== 0n) process.exit(1);
  console.log("  PASS  wasm32_island (" + b1.length + " bytes, 4 exports verified in Node.js)");
  const g = r2.instance.exports;
  g.game_init(42n, 1n);
  for (let i = 0; i < 600; i++) g.game_tick(0n, 0n);
  const mem = new BigInt64Array(g.memory.buffer);
  if (mem[7] <= 0n || mem[11] <= 0n) process.exit(1);
  console.log("  PASS  nocturne_game (" + b2.length + " bytes, 600 ticks verified, score=" + mem[7] + ")");
});
'
fi

echo "=== 5. Dogfood Self-Hosted Website Generator (site/gen_site.ichor) ==="
./build/ichor build --no-lto site/gen_site.ichor -o build/gen_site
./build/gen_site
test -s site/index.html

echo "=== ALL SELF-HOSTED ICHOR CHECKS PASSED ==="
