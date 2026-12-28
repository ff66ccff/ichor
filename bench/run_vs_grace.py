#!/usr/bin/env python3
"""Strict Head-to-Head Benchmark Suite: Self-Hosted Ichor 0.1.0 vs Grace 0.2.5.

Measures BOTH:
  - Wall-clock runtime (ABBA interleaved rounds, median/min/max ms)
  - True Peak Memory (os.posix_spawn + os.wait4().ru_maxrss with zero parent RSS floor)
Verifies bit-for-bit identical stdout checksums across every single workload.
"""

import json
import math
import os
import platform
import statistics
import subprocess
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ICHOR = str(ROOT / "build/ichor")
GRACE = os.environ.get("GRACE_BIN", "/tmp/grace-ref/build/grace")
GRACE_ROOT = Path(os.environ.get("GRACE_ROOT", "/tmp/grace-ref"))
OUT_DIR = Path("/tmp/grace_std_bench")
OUT_DIR.mkdir(parents=True, exist_ok=True)
CAPTURE_FILE = OUT_DIR / "child_stdout.txt"
JSON_PAYLOAD = OUT_DIR / "payload.json"


def run_cmd(cmd, cwd=None):
    p = subprocess.run(cmd, cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    if p.returncode != 0:
        raise RuntimeError(
            f"Command failed ({p.returncode}): {' '.join(cmd)}\nSTDOUT:\n{p.stdout}\nSTDERR:\n{p.stderr}"
        )
    return p.stdout.strip()


def run_measured(cmd, cwd=None):
    fd = os.open(str(CAPTURE_FILE), os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o644)
    try:
        t0 = time.perf_counter_ns()
        pid = os.posix_spawn(
            cmd[0],
            cmd,
            os.environ,
            file_actions=[(os.POSIX_SPAWN_DUP2, fd, 1), (os.POSIX_SPAWN_CLOSE, fd)],
        )
        _, status, rusage = os.wait4(pid, 0)
        t1 = time.perf_counter_ns()
    finally:
        os.close(fd)
    ms = (t1 - t0) / 1e6
    # macOS ru_maxrss is in bytes; Linux ru_maxrss is in KiB
    rss_kib = int((rusage.ru_maxrss + 1023) // 1024) if platform.system() == "Darwin" else int(rusage.ru_maxrss)
    rc = os.waitstatus_to_exitcode(status)
    out = CAPTURE_FILE.read_text(errors="replace").strip() if CAPTURE_FILE.exists() else ""
    if rc != 0:
        raise RuntimeError(f"Binary exited {rc}: {' '.join(cmd)}\nSTDOUT:\n{out}")
    return ms, rss_kib, out


def bench_abba(candidates, warmups=1, runs=7):
    expected = {}
    times = {k: [] for k, _, _ in candidates}
    rss = {k: [] for k, _, _ in candidates}

    for _ in range(warmups):
        for k, cmd, cwd in candidates:
            _, _, out = run_measured(cmd, cwd=cwd)
            expected[k] = out

    for r in range(runs):
        order = candidates if (r % 2 == 0) else list(reversed(candidates))
        for k, cmd, cwd in order:
            ms, rss_kib, out = run_measured(cmd, cwd=cwd)
            assert out == expected[k], f"Non-deterministic output on {k}: {out!r} vs {expected[k]!r}"
            times[k].append(ms)
            rss[k].append(rss_kib)

    res = {}
    for k, _, _ in candidates:
        med_rss = int(statistics.median(rss[k]))
        res[k] = {
            "median_ms": round(statistics.median(times[k]), 3),
            "min_ms": round(min(times[k]), 3),
            "max_ms": round(max(times[k]), 3),
            "samples_ms": [round(x, 3) for x in times[k]],
            "peak_rss_kib": med_rss,
            "peak_rss_mib": round(med_rss / 1024.0, 2),
            "output": expected[k],
        }
    return res


def get_cpu_name():
    if platform.system() == "Darwin":
        try:
            return run_cmd(["sysctl", "-n", "machdep.cpu.brand_string"])
        except Exception:
            return platform.machine()
    try:
        for line in Path("/proc/cpuinfo").read_text().splitlines():
            if line.startswith("model name"):
                return line.split(":", 1)[1].strip()
    except Exception:
        pass
    return platform.processor() or platform.machine()


def ensure_json_payload():
    if JSON_PAYLOAD.exists() and JSON_PAYLOAD.stat().st_size > 5_000_000:
        return
    print("Generating 100,000-record (~8.7 MB) RFC 8259 JSON payload...")
    parts = ["["]
    for i in range(100_000):
        comma = "," if i > 0 else ""
        active = "true" if (i & 1) == 0 else "false"
        parts.append(
            f'{comma}{{"id":{i},"name":"user_{i:06d}","score":{(i * 37) % 10000},"active":{active},"tags":["a","b"]}}'
        )
    parts.append("]")
    JSON_PAYLOAD.write_text("".join(parts))
    print(f"Wrote {JSON_PAYLOAD} ({JSON_PAYLOAD.stat().st_size:,} bytes)")


def main():
    ensure_json_payload()

    i_ver = run_cmd([ICHOR, "--version"])
    g_ver = run_cmd([GRACE, "--version"])
    cpu = get_cpu_name()
    os_info = f"{platform.system()} {platform.release()} ({platform.machine()})"
    print(f"Ichor : {i_ver}")
    print(f"Grace : {g_ver}")
    print(f"Host  : {cpu} | {os_info}\n")

    workloads = [
        ("crc32c", "CRC-32C Checksum", "100 MB buffer (3-way HW CRC32)", 1, 7),
        ("sha256", "SHA-256 Digest", "64 MiB buffer (ARMv8 Crypto / FIPS)", 1, 7),
        ("base64", "Base64 Encode+Decode", "32 MiB roundtrip (NEON vtbl4)", 1, 7),
        ("sort", "Integer Sort", "2,000,000 i64s (11-bit Radix vs pdqsort)", 1, 7),
        ("mapint", "HashMap Stress", "1M insert + 1M lookup + 500k delete", 1, 7),
        ("heap", "BinaryHeap Stress", "1M push + 1M pop (4-ary Floyd)", 1, 7),
        ("json", "JSON Tape Parse", "100k records, 8.7 MB RFC 8259", 1, 7),
        ("churn", "Zero-GC Heap Churn", "4.0 GB total (500 x 8 MB Vec RAII)", 1, 7),
    ]

    print("Building all Ichor & Grace release binaries...")
    bins = {}
    for name, _, _, _, _ in workloads:
        i_out = OUT_DIR / f"ichor_{name}"
        run_cmd(
            [ICHOR, "build", str(ROOT / f"bench/std_ichor/{name}.ichor"), "--release", "-o", str(i_out)],
            cwd=ROOT,
        )
        bins[f"ichor_{name}"] = i_out

        g_src = GRACE_ROOT / f"bench/std_grace/{name}.grace"
        if name == "base64":
            # Grace 0.2.5 miscompiles `let enc = enc.base64_encode_bytes(b); let dec = enc.base64_decode(enc)`
            # into `dec = 0` due to local/module shadowing. Rename local `enc` -> `encoded` in a temp copy
            # so Grace actually executes the full 32 MiB encode+decode roundtrip fairly!
            fixed = OUT_DIR / "grace_base64_fixed.grace"
            txt = g_src.read_text().replace("let enc = enc.base64_encode_bytes(b)", "let encoded = enc.base64_encode_bytes(b)").replace("enc.base64_decode(enc)", "enc.base64_decode(encoded)")
            fixed.write_text(txt)
            g_src = fixed
        g_out = OUT_DIR / f"grace_{name}"
        run_cmd(
            [GRACE, "build", str(g_src), "--release", "-o", str(g_out)],
            cwd=GRACE_ROOT,
        )
        bins[f"grace_{name}"] = g_out

    results = {
        "meta": {
            "ichor": i_ver,
            "grace": g_ver,
            "cpu": cpu,
            "os": os_info,
            "json_payload_bytes": JSON_PAYLOAD.stat().st_size,
            "rss_method": "posix_spawn() + wait4().ru_maxrss (zero parent floor)",
            "methodology": "1 warmup + 7 ABBA-interleaved rounds, bit-exact stdout checksums verified",
        },
        "workloads": {},
    }

    speedups = []
    mem_ratios = []
    print("\n=== ICHOR 0.1.0 (Self-Hosted) vs GRACE 0.2.5 (Self-Hosted) — ABBA Interleaved ===")
    for name, title, subtitle, warmups, runs in workloads:
        cands = [
            ("ichor", [str(bins[f"ichor_{name}"])], None),
            ("grace", [str(bins[f"grace_{name}"])], None),
        ]
        res = bench_abba(cands, warmups=warmups, runs=runs)
        ic = res["ichor"]
        gr = res["grace"]
        assert ic["output"] == gr["output"], (
            f"CHECKSUM MISMATCH on {name}: ichor={ic['output']!r} vs grace={gr['output']!r}"
        )

        speedup = gr["median_ms"] / ic["median_ms"]
        mem_ratio = gr["peak_rss_kib"] / ic["peak_rss_kib"]
        speedups.append(speedup)
        mem_ratios.append(mem_ratio)

        results["workloads"][name] = {
            "title": title,
            "subtitle": subtitle,
            "checksum": ic["output"],
            "speedup_ichor_over_grace": round(speedup, 2),
            "mem_ratio_grace_over_ichor": round(mem_ratio, 2),
            **res,
        }
        verdict = f"Ichor {speedup:.2f}x faster" if speedup >= 1.0 else f"Grace {1.0/speedup:.2f}x faster"
        print(f"\n  [{name}] {title} — {subtitle}  ==>  {verdict}")
        print(f"    checksum : {ic['output']}  (BIT-EXACT MATCH)")
        print(f"    Ichor    : {ic['median_ms']:8.2f} ms (min {ic['min_ms']:7.2f}) | Peak RSS: {ic['peak_rss_mib']:6.2f} MiB ({ic['peak_rss_kib']:>7,d} KiB)")
        print(f"    Grace    : {gr['median_ms']:8.2f} ms (min {gr['min_ms']:7.2f}) | Peak RSS: {gr['peak_rss_mib']:6.2f} MiB ({gr['peak_rss_kib']:>7,d} KiB)")

    geomean_speedup = math.exp(sum(math.log(s) for s in speedups) / len(speedups))
    geomean_mem = math.exp(sum(math.log(m) for m in mem_ratios) / len(mem_ratios))
    wins = sum(1 for s in speedups if s > 1.0)
    results["summary"] = {
        "wins": wins,
        "total": len(speedups),
        "geomean_speedup_ichor_over_grace": round(geomean_speedup, 2),
        "max_speedup_ichor_over_grace": round(max(speedups), 2),
        "geomean_mem_ratio_grace_over_ichor": round(geomean_mem, 2),
    }

    out_json = ROOT / "bench/results_vs_grace.json"
    out_json.write_text(json.dumps(results, indent=2) + "\n")
    print(f"\n=== SUMMARY ===")
    print(f"  Wins             : {wins}/{len(speedups)}")
    print(f"  Geomean Speedup  : {geomean_speedup:.2f}x faster than Grace 0.2.5")
    print(f"  Peak Speedup     : {max(speedups):.2f}x")
    print(f"  Geomean Memory   : {geomean_mem:.2f}x (Grace RSS / Ichor RSS)")
    print(f"  Saved to         : {out_json}")


if __name__ == "__main__":
    main()
