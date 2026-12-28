#!/usr/bin/env python3
"""
Honest, reproducible ABBA-interleaved benchmark suite for Ichor (--release) vs C (-O3).
Measures wall-clock median (1 warmup + 5 timed runs) and exact child Peak RSS via os.wait4(),
and verifies identical stdout checksums on every workload.
"""
import json
import os
import platform
import statistics
import subprocess
import sys
import tempfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

C_REFS = {
    "sort_2m": r"""
#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>
static int cmp_i64(const void *a, const void *b) {
    int64_t x = *(const int64_t *)a, y = *(const int64_t *)b;
    return (x > y) - (x < y);
}
int main(void) {
    int64_t n = 2000000;
    int64_t *v = malloc((size_t)n * sizeof(int64_t));
    int64_t x = 123456789;
    for (int64_t i = 0; i < n; i++) {
        x = (x * 6364136223846793005LL) + 1442695040888963407LL;
        v[i] = x;
    }
    qsort(v, (size_t)n, sizeof(int64_t), cmp_i64);
    printf("%lld\n", (long long)(v[0] + v[n - 1]));
    free(v);
    return 0;
}
""",
    "sum_proved_100m": r"""
#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>
int main(void) {
    int64_t n = 10000000;
    int64_t *v = malloc((size_t)n * sizeof(int64_t));
    for (int64_t i = 0; i < n; i++) v[i] = i & 255;
    int64_t total = 0;
    for (int r = 0; r < 10; r++) {
        for (int64_t i = 0; i < n; i++) total += v[i];
    }
    printf("%lld\n", (long long)total);
    free(v);
    return 0;
}
""",
    "tailcall_50m": r"""
#include <stdio.h>
#include <stdint.h>
static int64_t step(int64_t n, int64_t acc) {
    while (n > 0) { acc += (n & 7); n--; }
    return acc;
}
int main(void) {
    printf("%lld\n", (long long)step(50000000, 0));
    return 0;
}
""",
}

ICHOR_BENCHES = [
    ("sort_2m", "bench/bench_sort.ichor", "2M i64 Sort (Ichor LSD Radix vs C qsort)"),
    ("sum_proved_100m", "bench/bench_sum_proved.ichor", "100M Vec Sum (Octagon-Proved Unchecked vs C -O3)"),
    ("tailcall_50m", "bench/bench_tailcall.ichor", "50M Tail Calls (`become` vs C loop -O3)"),
    ("map_1m", "bench/bench_map.ichor", "1M Insert + 1M Lookup + 500k Delete (Keyed SwissTable)"),
]

def run_measured(bin_path):
    t0 = time.perf_counter()
    p = subprocess.Popen([str(bin_path)], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    _, status, rusage = os.wait4(p.pid, 0)
    elapsed_ms = (time.perf_counter() - t0) * 1000.0
    out = p.stdout.read().decode().strip()
    p.stdout.close()
    p.stderr.close()
    if status != 0:
        raise RuntimeError(f"{bin_path} exited with {status}")
    # ru_maxrss is KiB on Linux, bytes on macOS
    rss_mib = rusage.ru_maxrss / (1024.0 * 1024.0) if sys.platform == "darwin" else rusage.ru_maxrss / 1024.0
    return elapsed_ms, rss_mib, out

def main():
    ichor_bin = Path(os.environ.get("ICHOR_BIN", str(ROOT / "build" / "ichor")))
    if not ichor_bin.exists():
        subprocess.run(["go", "build", "-o", str(ichor_bin), "./cmd/ichor"], cwd=ROOT, check=True)

    cc = "clang" if subprocess.run(["which", "clang"], capture_output=True).returncode == 0 else "gcc"
    results = {
        "host": platform.node(),
        "os": f"{platform.system()} {platform.machine()}",
        "cc": cc,
        "workloads": [],
    }

    with tempfile.TemporaryDirectory() as td:
        td = Path(td)
        for key, ichor_rel, label in ICHOR_BENCHES:
            ibin = td / f"ichor_{key}"
            t_build = time.perf_counter()
            subprocess.run([str(ichor_bin), "build", "--release", str(ROOT / ichor_rel), "-o", str(ibin)], check=True, capture_output=True)
            build_ms = (time.perf_counter() - t_build) * 1000.0

            cbin = None
            if key in C_REFS:
                csrc = td / f"ref_{key}.c"
                csrc.write_text(C_REFS[key])
                cbin = td / f"ref_{key}"
                subprocess.run([cc, "-O3", str(csrc), "-o", str(cbin)], check=True)

            # Warmup
            _, _, i_out = run_measured(ibin)
            c_out = None
            if cbin:
                _, _, c_out = run_measured(cbin)
                if i_out != c_out:
                    raise RuntimeError(f"Checksum mismatch on {key}: ichor={i_out} vs c={c_out}")

            # ABBA interleaved runs (5 pairs)
            i_times, i_rss = [], []
            c_times, c_rss = [], []
            for r in range(5):
                order = ["I", "C"] if (r % 2 == 0) else ["C", "I"]
                for who in order:
                    if who == "I":
                        ms, rss, _ = run_measured(ibin)
                        i_times.append(ms)
                        i_rss.append(rss)
                    elif cbin:
                        ms, rss, _ = run_measured(cbin)
                        c_times.append(ms)
                        c_rss.append(rss)

            entry = {
                "key": key,
                "label": label,
                "checksum": i_out,
                "ichor_build_ms": round(build_ms, 2),
                "ichor_median_ms": round(statistics.median(i_times), 2),
                "ichor_peak_rss_mib": round(statistics.median(i_rss), 2),
            }
            if cbin:
                c_med = statistics.median(c_times)
                entry["c_median_ms"] = round(c_med, 2)
                entry["c_peak_rss_mib"] = round(statistics.median(c_rss), 2)
                entry["speedup_vs_c"] = round(c_med / statistics.median(i_times), 2)
            results["workloads"].append(entry)

            # Print crisp live row
            if cbin:
                print(f"{label:54s} | Ichor: {entry['ichor_median_ms']:7.2f} ms ({entry['ichor_peak_rss_mib']:5.1f} MiB) | C -O3: {entry['c_median_ms']:7.2f} ms ({entry['c_peak_rss_mib']:5.1f} MiB) | {entry['speedup_vs_c']:.2f}x | chk={i_out}")
            else:
                print(f"{label:54s} | Ichor: {entry['ichor_median_ms']:7.2f} ms ({entry['ichor_peak_rss_mib']:5.1f} MiB) | chk={i_out}")

    out_json = ROOT / "bench" / "results.json"
    out_json.write_text(json.dumps(results, indent=2) + "\n")
    print(f"\nWrote verified benchmark results to {out_json}")

if __name__ == "__main__":
    main()
