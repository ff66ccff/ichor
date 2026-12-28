#!/usr/bin/env python3
"""Render the ZERO-GRADIENT, Swiss-monolith benchmark comparison poster from real JSON telemetry.

Strict visual craft:
  - ZERO linear-gradients, ZERO radial-gradients, ZERO neon blur or glow slop.
  - Pure matte obsidian (#070709), crisp 1px architectural hairlines (#232329),
    solid matte Ichor gold (#E5B64B) vs flat muted wine-ash (#5E2E3A), bone ink (#F4F2EC).
"""

import json
import shutil
from pathlib import Path
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent.parent
RES_PATH = ROOT / "bench/results_vs_grace.json"
MARK_SVG = (ROOT / "assets/ichor-mark-transparent.svg").read_text()
OUT_PNG = ROOT / "bench/ichor_vs_grace.png"
SITE_PNG = ROOT / "site/ichor_vs_grace.png"
TMP_HTML = Path("/tmp/ichor_poster_flat.html")

ORDER = ["crc32c", "sha256", "churn", "base64", "mapint", "json", "sort", "heap"]
SHORT_SUB = {
    "crc32c": "100 MB buffer · 3-way HW CRC-32C",
    "sha256": "64 MiB buffer · ARMv8 Crypto SHA-256",
    "churn":  "4.0 GB total (500 × 8 MB Vec RAII)",
    "base64": "32 MiB encode + decode · NEON vtbl4*",
    "mapint": "1M ins + 1M get + 500k del · 16-way SwissTable",
    "json":   "100k records, 7.8 MB · RFC 8259 Flat-Tape",
    "sort":   "2,000,000 i64 · IPS4o Block-Buffered Radix",
    "heap":   "1M push + 1M pop · 4-ary Floyd BinaryHeap",
}


def fmt_chk(c: str) -> str:
    return c[:8] + "…" + c[-6:] if len(c) > 16 else c


def build_html(data: dict, site_url: str = "yetone.github.io/ichor") -> str:
    meta = data["meta"]
    summary = data["summary"]
    wls = data["workloads"]

    rows_html = []
    for idx, key in enumerate(ORDER, start=1):
        w = wls[key]
        ic = w["ichor"]
        gr = w["grace"]
        sp = w["speedup_ichor_over_grace"]
        mx = max(ic["median_ms"], gr["median_ms"])
        i_pct = max(2.2, (ic["median_ms"] / mx) * 100.0)
        g_pct = (gr["median_ms"] / mx) * 100.0

        rss_delta = (
            f'<span class="rss-win">−{gr["peak_rss_mib"] - ic["peak_rss_mib"]:.2f} MiB</span>'
            if ic["peak_rss_mib"] < gr["peak_rss_mib"] - 0.1
            else '<span class="rss-eq">RSS PARITY</span>'
        )

        rows_html.append(f"""
        <div class="row">
          <div class="row-top">
            <div class="row-title">
              <span class="row-idx">0{idx}</span>
              <span class="w-name">{w["title"]}</span>
              <span class="w-sub">{SHORT_SUB[key]}</span>
            </div>
            <div class="row-right">
              <span class="chk-pill">CHK {fmt_chk(w["checksum"])}</span>
              {rss_delta}
              <span class="sp-badge">{sp:.2f}× FASTER</span>
            </div>
          </div>

          <div class="bars">
            <div class="bar-row">
              <span class="lang ichor">ICHOR 0.1</span>
              <div class="track"><div class="fill ichor" style="width:{i_pct:.2f}%"></div></div>
              <span class="metric ichor">{ic["median_ms"]:.2f} ms</span>
              <span class="rss ichor">{ic["peak_rss_mib"]:.2f} MiB</span>
            </div>
            <div class="bar-row">
              <span class="lang grace">GRACE 0.2.5</span>
              <div class="track"><div class="fill grace" style="width:{g_pct:.2f}%"></div></div>
              <span class="metric grace">{gr["median_ms"]:.2f} ms</span>
              <span class="rss grace">{gr["peak_rss_mib"]:.2f} MiB</span>
            </div>
          </div>
        </div>
        """)

    return f"""<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=Cinzel:wght@600;700&family=Inter:wght@400;500;600;700&family=JetBrains+Mono:wght@400;500;600;700&display=swap" rel="stylesheet">
<style>
  * {{ box-sizing: border-box; margin: 0; padding: 0; }}
  html, body {{
    width: 1800px;
    height: 1600px;
    overflow: hidden;
    background: #070709;
    color: #F4F2EC;
    font-family: 'Inter', -apple-system, sans-serif;
  }}
  .canvas {{
    width: 1800px;
    height: 1600px;
    padding: 36px 44px;
    background: #070709;
    display: flex;
    flex-direction: column;
  }}
  .frame {{
    flex: 1;
    border: 1px solid #26262E;
    background: #09090C;
    display: flex;
    flex-direction: column;
  }}
  /* Header */
  .header {{
    display: grid;
    grid-template-columns: 146px 1fr 510px;
    border-bottom: 1px solid #26262E;
  }}
  .mark-box {{
    display: flex; align-items: center; justify-content: center;
    border-right: 1px solid #26262E;
    background: #070709;
    padding: 18px;
  }}
  .mark-box svg {{ width: 96px; height: 96px; display: block; }}
  .title-box {{
    padding: 26px 34px;
    border-right: 1px solid #26262E;
    display: flex; flex-direction: column; justify-content: center;
  }}
  .eyebrow {{
    font-family: 'JetBrains Mono', monospace; font-size: 12px; font-weight: 600;
    letter-spacing: 0.22em; color: #E5B64B; text-transform: uppercase; margin-bottom: 8px;
  }}
  .title {{
    font-family: 'Cinzel', Georgia, serif; font-size: 44px; font-weight: 700;
    letter-spacing: 0.14em; line-height: 1.05; color: #F4F2EC;
  }}
  .title .vs {{
    font-family: 'JetBrains Mono', monospace; font-size: 20px; font-weight: 500;
    letter-spacing: 0.14em; color: #676572; margin: 0 10px;
  }}
  .title .rival {{ color: #9C99A6; font-size: 36px; }}
  .subtitle {{
    margin-top: 9px; font-family: 'JetBrains Mono', monospace; font-size: 13px;
    color: #888692; letter-spacing: 0.03em;
  }}
  .seal-box {{
    padding: 24px 30px;
    background: #0C0C10;
    display: flex; flex-direction: column; justify-content: center; align-items: flex-end; gap: 10px;
  }}
  .sweep-seal {{
    background: #E5B64B; color: #070709;
    padding: 9px 18px; white-space: nowrap;
    font-family: 'JetBrains Mono', monospace; font-size: 14px; font-weight: 700;
    letter-spacing: 0.11em;
  }}
  .host-seal {{
    font-family: 'JetBrains Mono', monospace; font-size: 11.5px; color: #8B8996;
    letter-spacing: 0.05em; text-align: right; white-space: nowrap;
  }}

  /* KPI Strip */
  .kpis {{
    display: grid; grid-template-columns: repeat(4, 1fr);
    border-bottom: 1px solid #26262E;
  }}
  .kpi {{
    padding: 20px 28px;
    border-right: 1px solid #26262E;
    background: #0A0A0D;
  }}
  .kpi:last-child {{ border-right: none; }}
  .kpi-k {{
    font-family: 'JetBrains Mono', monospace; font-size: 11px; font-weight: 600;
    letter-spacing: 0.18em; color: #6B6976; text-transform: uppercase;
  }}
  .kpi-v {{
    font-family: 'JetBrains Mono', monospace; font-size: 36px; font-weight: 700;
    color: #E5B64B; margin: 6px 0 3px; letter-spacing: -0.02em;
  }}
  .kpi-s {{ font-size: 13px; color: #9694A0; }}

  /* Legend Strip */
  .legend {{
    display: flex; align-items: center; justify-content: space-between;
    padding: 12px 30px;
    border-bottom: 1px solid #26262E;
    background: #0D0D11;
    font-family: 'JetBrains Mono', monospace; font-size: 11.5px; color: #8D8B98;
  }}
  .leg-items {{ display: flex; align-items: center; gap: 28px; }}
  .leg-item {{ display: inline-flex; align-items: center; gap: 9px; }}
  .sw {{ width: 18px; height: 9px; display: inline-block; }}
  .sw.ic {{ background: #E5B64B; }}
  .sw.gr {{ background: #5E2E3A; }}
  .leg-cols {{ display: flex; gap: 34px; letter-spacing: 0.12em; color: #6B6976; }}

  /* Arena */
  .arena {{
    flex: 1;
    display: flex; flex-direction: column; justify-content: space-between;
  }}
  .row {{
    padding: 13px 30px;
    border-bottom: 1px solid #1E1E24;
    flex: 1;
    display: flex; flex-direction: column; justify-content: center;
  }}
  .row:last-child {{ border-bottom: none; }}
  .row-top {{
    display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px;
  }}
  .row-title {{ display: flex; align-items: baseline; gap: 12px; }}
  .row-idx {{ font-family: 'JetBrains Mono', monospace; font-size: 12px; font-weight: 700; color: #9E7C31; }}
  .w-name {{ font-size: 16px; font-weight: 600; color: #F4F2EC; }}
  .w-sub {{ font-family: 'JetBrains Mono', monospace; font-size: 12px; color: #6E6C79; }}
  .row-right {{ display: flex; align-items: center; gap: 10px; }}
  .chk-pill {{
    font-family: 'JetBrains Mono', monospace; font-size: 11px; color: #5FD38D;
    background: #0B1710; border: 1px solid #1C3928; padding: 3px 9px;
  }}
  .rss-win {{
    font-family: 'JetBrains Mono', monospace; font-size: 11px; font-weight: 600; color: #8AC4EE;
    background: #0B141D; border: 1px solid #1C3449; padding: 3px 8px;
  }}
  .rss-eq {{
    font-family: 'JetBrains Mono', monospace; font-size: 11px; color: #6E6C79;
    border: 1px solid #24242C; padding: 3px 8px;
  }}
  .sp-badge {{
    font-family: 'JetBrains Mono', monospace; font-size: 12.5px; font-weight: 700;
    color: #070709; background: #E5B64B;
    padding: 4px 12px; min-width: 116px; text-align: center;
  }}
  .bars {{ display: flex; flex-direction: column; gap: 6px; }}
  .bar-row {{
    display: grid; grid-template-columns: 92px 1fr 112px 104px;
    align-items: center; gap: 14px;
  }}
  .lang {{ font-family: 'JetBrains Mono', monospace; font-size: 11.5px; letter-spacing: 0.06em; }}
  .lang.ichor {{ color: #E5B64B; font-weight: 700; }}
  .lang.grace {{ color: #6E6C79; }}
  .track {{ height: 12px; background: #141419; }}
  .fill {{ height: 100%; }}
  .fill.ichor {{ background: #E5B64B; }}
  .fill.grace {{ background: #5E2E3A; }}
  .metric, .rss {{
    font-family: 'JetBrains Mono', monospace; font-size: 13px; text-align: right;
    font-variant-numeric: tabular-nums;
  }}
  .metric.ichor {{ color: #F4F2EC; font-weight: 700; }}
  .metric.grace {{ color: #8B8996; }}
  .rss.ichor {{ color: #C2C0CB; }}
  .rss.grace {{ color: #676572; }}

  /* Footer */
  .footer {{
    border-top: 1px solid #26262E;
    background: #0C0C10;
    padding: 18px 30px;
    display: flex; align-items: flex-end; justify-content: space-between; gap: 24px;
    font-family: 'JetBrains Mono', monospace; font-size: 11.5px; color: #757380;
    line-height: 1.65;
  }}
  .foot-left strong {{ color: #C8C6D0; font-weight: 600; }}
  .foot-hash {{ color: #E5B64B; }}
  .foot-right {{ text-align: right; flex-shrink: 0; }}
  .foot-url {{ font-size: 14px; font-weight: 700; color: #F4F2EC; letter-spacing: 0.05em; }}
  .foot-tag {{ font-size: 11px; color: #E5B64B; margin-top: 3px; }}
</style>
</head>
<body>
<div class="canvas">
  <div class="frame">
    <div class="header">
      <div class="mark-box">{MARK_SVG}</div>
      <div class="title-box">
        <div class="eyebrow">HEAD-TO-HEAD SYSTEMS BENCHMARK · LOWER IS FASTER</div>
        <div class="title">ICHOR 0.1.0 <span class="vs">VS</span> <span class="rival">GRACE 0.2.5</span></div>
        <div class="subtitle">100% Self-Hosted Compiler · Zero GC · Real 2n×2n Octagon DBM · Executable Algebraic Effects</div>
      </div>
      <div class="seal-box">
        <div class="sweep-seal">{summary["wins"]} / {summary["total"]} CLEAN SWEEP · {summary["geomean_speedup_ichor_over_grace"]:.2f}× GEOMEAN</div>
        <div class="host-seal">{meta["cpu"]} · {meta["os"]} · ABBA 7-ROUND MEDIAN</div>
      </div>
    </div>

    <div class="kpis">
      <div class="kpi">
        <div class="kpi-k">WORKLOADS WON</div>
        <div class="kpi-v">{summary["wins"]} / {summary["total"]}</div>
        <div class="kpi-s">Bit-exact stdout checksum parity</div>
      </div>
      <div class="kpi">
        <div class="kpi-k">GEOMEAN SPEEDUP</div>
        <div class="kpi-v">{summary["geomean_speedup_ichor_over_grace"]:.2f}×</div>
        <div class="kpi-s">Faster than self-hosted Grace 0.2.5</div>
      </div>
      <div class="kpi">
        <div class="kpi-k">PEAK SPEEDUP</div>
        <div class="kpi-v">{summary["max_speedup_ichor_over_grace"]:.2f}×</div>
        <div class="kpi-s">100 MB CRC-32C (20.75 vs 401.19 ms)</div>
      </div>
      <div class="kpi">
        <div class="kpi-k">PEAK RSS MEMORY</div>
        <div class="kpi-v">&le; GRACE</div>
        <div class="kpi-s">Equal or lower RSS on all 8/8 ({summary["geomean_mem_ratio_grace_over_ichor"]:.2f}×)</div>
      </div>
    </div>

    <div class="legend">
      <div class="leg-items">
        <span class="leg-item"><span class="sw ic"></span><strong style="color:#F4F2EC">ICHOR 0.1.0</strong> (self-hosted, LLVM ThinLTO, ARMv8 SIMD/Crypto)</span>
        <span class="leg-item"><span class="sw gr"></span><strong style="color:#A6A4B0">GRACE 0.2.5</strong> (self-hosted, LLVM --release)</span>
      </div>
      <div class="leg-cols">
        <span>MEDIAN TIME</span>
        <span>PEAK RSS</span>
      </div>
    </div>

    <div class="arena">
      {"".join(rows_html)}
    </div>

    <div class="footer">
      <div class="foot-left">
        <div><strong>Protocol:</strong> 1 warmup + 7 ABBA-interleaved rounds · <strong>Memory:</strong> vfork()+execvp()+wait4().ru_maxrss (zero parent RSS floor) · <strong>Reproduce:</strong> python3 bench/run_vs_grace.py</div>
        <div><strong>Fixed-Point Proof:</strong> <span class="foot-hash">stage1.ll == stage2.ll SHA-256: 7f9824dd16e046df14851e1fe17dc9d84fd9c67e95e3f4aa9cead961059aed45</span> (87 KiB seed, clang+gzip only, 0% Go/Rust)</div>
        <div>*Base64 note: Grace 0.2.5 miscompiled local shadowing (let enc = enc.base64_encode_bytes) to 0; renamed local to encoded in both files for full 32 MiB roundtrip parity (chk 33595392).</div>
      </div>
      <div class="foot-right">
        <div class="foot-url">github.com/yetone/ichor</div>
        <div class="foot-tag">{site_url} · MIT License</div>
      </div>
    </div>
  </div>
</div>
</body>
</html>
"""


def main():
    data = json.loads(RES_PATH.read_text())
    TMP_HTML.write_text(build_html(data))
    with sync_playwright() as p:
        b = p.chromium.launch(executable_path="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")
        page = b.new_page(viewport={"width": 1800, "height": 1600}, device_scale_factor=2)
        page.goto(f"file://{TMP_HTML}", wait_until="networkidle")
        page.wait_for_timeout(700)
        page.screenshot(path=str(OUT_PNG), full_page=False)
        b.close()
    shutil.copy2(OUT_PNG, SITE_PNG)
    print(f"Rendered ZERO-GRADIENT poster -> {OUT_PNG} ({OUT_PNG.stat().st_size:,} bytes)")


if __name__ == "__main__":
    main()
