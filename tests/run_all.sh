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

echo "=== 4. Self-Hosted Zero-Dep Wasm32 Binary Emitter (ichor build --target wasm32) ==="
./build/ichor build --target wasm32 site/island.ichor -o build/test_island.wasm
test -s build/test_island.wasm
if command -v node >/dev/null 2>&1; then
    node -e '
const fs = require("fs");
const b = fs.readFileSync("build/test_island.wasm");
WebAssembly.instantiate(b).then(({instance}) => {
  const e = instance.exports;
  if (e.collatz_steps(27n) !== 111n) process.exit(1);
  if (e.fib_iter(50n) !== 12586269025n) process.exit(1);
  if (e.prime_count(10000n) !== 1229n) process.exit(1);
  if (e.oct_prove_bounds(5n, 10n) !== 1n) process.exit(1);
  if (e.oct_prove_bounds(10n, 10n) !== 0n) process.exit(1);
  console.log("  PASS  wasm32_island (" + b.length + " bytes, 4 exports verified in Node.js)");
});
'
fi

echo "=== 5. Dogfood Self-Hosted Website Generator (site/gen_site.ichor) ==="
./build/ichor build --no-lto site/gen_site.ichor -o build/gen_site
./build/gen_site
test -s site/index.html

echo "=== ALL SELF-HOSTED ICHOR CHECKS PASSED ==="
