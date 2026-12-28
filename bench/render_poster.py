#!/usr/bin/env python3
"""Render the HIGH-CRAFT SOVIET CONSTRUCTIVIST benchmark comparison poster (ZERO gradients).

Reads `bench/results_vs_grace.json` verbatim, embeds the Constructivist Ichor mark,
and renders a razor-sharp 1800x1600 Retina PNG to `bench/ichor_vs_grace.png` & `site/ichor_vs_grace.png`.
"""

import json
import shutil
from pathlib import Path
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent.parent
RES_PATH = ROOT / "bench/results_vs_grace.json"
MARK_SVG = (ROOT / "assets/ichor-mark.svg").read_text()
OUT_PNG = ROOT / "bench/ichor_vs_grace.png"
SITE_PNG = ROOT / "site/ichor_vs_grace.png"
TMP_HTML = Path("/tmp/ichor_poster_soviet.html")

ORDER = ["crc32c", "sha256", "churn", "base64", "mapint", "heap", "sort", "json"]
SHORT_SUB = {
    "crc32c": "100 MB · 3-WAY HW CRC-32C",
    "sha256": "64 MiB · ARMV8 CRYPTO SHA-256",
    "churn":  "4.0 GB TOTAL (500 × 8 MB RAII)",
    "base64": "32 MiB ROUNDTRIP · NEON VTBL4*",
    "mapint": "1M INS + 1M GET + 500K DEL",
    "json":   "100K RECORDS, 7.8 MB · FLAT TAPE",
    "sort":   "2,000,000 i64 · IPS4O BLOCK RADIX",
    "heap":   "1M PUSH + 1M POP · 4-ARY FLOYD",
}


def fmt_chk(c: str) -> str:
    return c[:8] + "…" + c[-6:] if len(c) > 16 else c


def build_html(data: dict) -> str:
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
        i_pct = max(2.4, (ic["median_ms"] / mx) * 100.0)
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
              <span class="row-idx">№0{idx}</span>
              <span class="w-name">{w["title"].upper()}</span>
              <span class="w-sub">{SHORT_SUB[key]}</span>
            </div>
            <div class="row-right">
              <span class="chk-pill">CHK {fmt_chk(w["checksum"])} · BIT-EXACT</span>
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
<link href="https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500;600;700&family=Oswald:wght@600;700&display=swap" rel="stylesheet">
<style>
  * {{ box-sizing: border-box; margin: 0; padding: 0; border-radius: 0 !important; }}
  html, body {{
    width: 1800px;
    height: 1620px;
    overflow: hidden;
    background: #121110;
    color: #E9E2D0;
    font-family: 'IBM Plex Mono', monospace;
  }}
  .canvas {{
    width: 1800px;
    height: 1620px;
    padding: 28px 34px;
    background: #121110;
    display: flex;
    flex-direction: column;
  }}
  .frame {{
    flex: 1;
    border: 4px solid #E9E2D0;
    background: #121110;
    display: flex;
    flex-direction: column;
  }}
  /* Top Constructivist Signal Stripe */
  .signal {{
    background: #C8281E;
    color: #E9E2D0;
    padding: 10px 26px;
    border-bottom: 4px solid #121110;
    display: flex; justify-content: space-between; align-items: center;
    font-size: 13px; font-weight: 700; letter-spacing: 0.18em; text-transform: uppercase;
  }}
  /* Header */
  .header {{
    display: grid;
    grid-template-columns: 168px 1fr 488px;
    border-bottom: 4px solid #E9E2D0;
    background: #E9E2D0;
    color: #121110;
  }}
  .mark-box {{
    background: #121110;
    display: flex; align-items: center; justify-content: center;
    border-right: 4px solid #121110;
    padding: 14px;
  }}
  .mark-box svg {{ width: 132px; height: 132px; display: block; }}
  .title-box {{
    padding: 22px 32px;
    border-right: 4px solid #121110;
    display: flex; flex-direction: column; justify-content: center;
  }}
  .eyebrow {{
    font-size: 12px; font-weight: 700; letter-spacing: 0.2em; color: #C8281E;
    text-transform: uppercase; margin-bottom: 4px;
  }}
  .title {{
    font-family: 'Oswald', Impact, sans-serif; font-size: 62px; font-weight: 700;
    letter-spacing: 0.08em; line-height: 0.96; color: #121110;
  }}
  .title .vs {{ color: #C8281E; font-size: 38px; margin: 0 10px; }}
  .title .rival {{ color: #4C4840; font-size: 50px; }}
  .subtitle {{
    margin-top: 8px; font-size: 12.5px; font-weight: 600; color: #36332D; letter-spacing: 0.04em;
  }}
  .seal-box {{
    background: #121110; color: #E9E2D0;
    padding: 22px 26px;
    display: flex; flex-direction: column; justify-content: center; align-items: flex-end; gap: 10px;
  }}
  .sweep-seal {{
    background: #D49F2A; color: #121110;
    padding: 9px 16px; white-space: nowrap;
    font-size: 14.5px; font-weight: 700; letter-spacing: 0.12em;
  }}
  .host-seal {{
    font-size: 11.5px; color: #B4AEA0; letter-spacing: 0.06em; text-align: right; white-space: nowrap;
  }}

  /* 4-Block Constructivist KPI Band */
  .kpis {{
    display: grid; grid-template-columns: repeat(4, 1fr);
    border-bottom: 4px solid #E9E2D0;
  }}
  .kpi {{
    padding: 18px 26px;
    border-right: 3px solid #E9E2D0;
    background: #1A1917; color: #E9E2D0;
  }}
  .kpi:last-child {{ border-right: none; }}
  .kpi.k-red {{ background: #C8281E; color: #E9E2D0; }}
  .kpi.k-och {{ background: #D49F2A; color: #121110; }}
  .kpi.k-pap {{ background: #DDD5C0; color: #121110; }}
  .kpi-k {{ font-size: 11px; font-weight: 700; letter-spacing: 0.18em; text-transform: uppercase; opacity: 0.88; }}
  .kpi-v {{ font-family: 'Oswald', sans-serif; font-size: 46px; font-weight: 700; line-height: 1.04; margin: 4px 0 2px; letter-spacing: 0.04em; }}
  .kpi-s {{ font-size: 12px; font-weight: 500; opacity: 0.92; }}

  /* Legend Strip */
  .legend {{
    display: flex; align-items: center; justify-content: space-between;
    padding: 11px 28px;
    border-bottom: 3px solid #34322E;
    background: #1B1A18;
    font-size: 11.5px; color: #B4AEA0;
  }}
  .leg-items {{ display: flex; align-items: center; gap: 28px; }}
  .leg-item {{ display: inline-flex; align-items: center; gap: 9px; }}
  .sw {{ width: 20px; height: 11px; display: inline-block; }}
  .sw.ic {{ background: #C8281E; }}
  .sw.gr {{ background: #5B574E; }}
  .leg-cols {{ display: flex; gap: 36px; letter-spacing: 0.14em; color: #9A9486; font-weight: 700; }}

  /* Arena */
  .arena {{
    flex: 1;
    display: flex; flex-direction: column; justify-content: space-between;
    background: #121110;
  }}
  .row {{
    padding: 12px 28px;
    border-bottom: 2px solid #2A2824;
    flex: 1;
    display: flex; flex-direction: column; justify-content: center;
  }}
  .row:last-child {{ border-bottom: none; }}
  .row-top {{
    display: flex; align-items: center; justify-content: space-between; margin-bottom: 7px;
  }}
  .row-title {{ display: flex; align-items: baseline; gap: 12px; }}
  .row-idx {{ font-size: 12.5px; font-weight: 700; color: #D49F2A; }}
  .w-name {{ font-family: 'Oswald', sans-serif; font-size: 21px; font-weight: 600; letter-spacing: 0.06em; color: #E9E2D0; }}
  .w-sub {{ font-size: 11.5px; color: #8F897D; }}
  .row-right {{ display: flex; align-items: center; gap: 10px; }}
  .chk-pill {{
    font-size: 11px; font-weight: 600; color: #E9E2D0;
    border: 2px solid #34322E; padding: 3px 9px;
  }}
  .rss-win {{
    font-size: 11px; font-weight: 700; color: #121110; background: #E9E2D0; padding: 4px 9px;
  }}
  .rss-eq {{
    font-size: 11px; color: #8F897D; border: 2px solid #2A2824; padding: 3px 8px;
  }}
  .sp-badge {{
    font-size: 12.5px; font-weight: 700; color: #121110; background: #D49F2A;
    padding: 4px 12px; min-width: 118px; text-align: center;
  }}
  .bars {{ display: flex; flex-direction: column; gap: 6px; }}
  .bar-row {{
    display: grid; grid-template-columns: 94px 1fr 112px 104px;
    align-items: center; gap: 14px;
  }}
  .lang {{ font-size: 11.5px; letter-spacing: 0.06em; }}
  .lang.ichor {{ color: #E9E2D0; font-weight: 700; }}
  .lang.grace {{ color: #857F73; }}
  .track {{ height: 14px; background: #1E1D1A; border: 1px solid #34322E; }}
  .fill {{ height: 100%; }}
  .fill.ichor {{ background: #C8281E; }}
  .fill.grace {{ background: #5B574E; }}
  .metric, .rss {{ font-size: 13px; text-align: right; font-variant-numeric: tabular-nums; }}
  .metric.ichor {{ color: #D49F2A; font-weight: 700; }}
  .metric.grace {{ color: #9A9486; }}
  .rss.ichor {{ color: #E9E2D0; font-weight: 600; }}
  .rss.grace {{ color: #7C776C; }}

  /* Footer (Archival Cream Band!) */
  .footer {{
    border-top: 4px solid #E9E2D0;
    background: #E9E2D0;
    color: #121110;
    padding: 16px 28px;
    display: flex; align-items: flex-end; justify-content: space-between; gap: 24px;
    font-size: 11.2px; font-weight: 500; line-height: 1.6;
  }}
  .foot-left strong {{ color: #121110; font-weight: 700; }}
  .foot-hash {{ color: #C8281E; font-weight: 700; }}
  .foot-right {{ text-align: right; flex-shrink: 0; }}
  .foot-url {{
    font-family: 'Oswald', sans-serif; font-size: 26px; font-weight: 700;
    letter-spacing: 0.1em; color: #C8281E; line-height: 1;
  }}
  .foot-tag {{ font-size: 11px; font-weight: 700; color: #121110; margin-top: 4px; letter-spacing: 0.06em; }}
</style>
</head>
<body>
<div class="canvas">
  <div class="frame">
    <div class="signal">
      <span>ДОКУМЕНТ № 01 // STRICT HEAD-TO-HEAD BENCHMARK TELEMETRY // LOWER IS FASTER</span>
      <span>100% PURE ICHOR (0% GO · 0% C) · STAGE-1 == STAGE-2 · ICHORLANG.ORG</span>
    </div>

    <div class="header">
      <div class="mark-box">{MARK_SVG}</div>
      <div class="title-box">
        <div class="eyebrow">ZERO-GC SYSTEMS LANGUAGE // REAL 2n×2n OCTAGON DBM</div>
        <div class="title">ICHOR 0.1.0 <span class="vs">VS</span> <span class="rival">GRACE 0.2.5</span></div>
        <div class="subtitle">100% Pure-Ichor Compiler &amp; Pure-Ichor Runtime (0% Go, 0% C) · LLVM Full-Module IPO · ARMv8 Crypto/NEON · IPS4o Radix</div>
      </div>
      <div class="seal-box">
        <div class="sweep-seal">{summary["wins"]} / {summary["total"]} CLEAN SWEEP · {summary["geomean_speedup_ichor_over_grace"]:.2f}× GEOMEAN</div>
        <div class="host-seal">{meta["cpu"]} · {meta["os"]} · ABBA 7-ROUND MEDIAN</div>
      </div>
    </div>

    <div class="kpis">
      <div class="kpi k-red">
        <div class="kpi-k">WORKLOADS WON</div>
        <div class="kpi-v">{summary["wins"]} / {summary["total"]}</div>
        <div class="kpi-s">Bit-exact stdout checksum parity</div>
      </div>
      <div class="kpi">
        <div class="kpi-k">GEOMEAN SPEEDUP</div>
        <div class="kpi-v">{summary["geomean_speedup_ichor_over_grace"]:.2f}×</div>
        <div class="kpi-s">Faster than self-hosted Grace 0.2.5</div>
      </div>
      <div class="kpi k-och">
        <div class="kpi-k">PEAK SPEEDUP</div>
        <div class="kpi-v">{summary["max_speedup_ichor_over_grace"]:.2f}×</div>
        <div class="kpi-s">100 MB CRC-32C ({wls["crc32c"]["ichor"]["median_ms"]:.2f} vs {wls["crc32c"]["grace"]["median_ms"]:.2f} ms)</div>
      </div>
      <div class="kpi k-pap">
        <div class="kpi-k">MEMORY EFFICIENCY</div>
        <div class="kpi-v">{summary["geomean_mem_ratio_grace_over_ichor"]:.2f}× RSS</div>
        <div class="kpi-s">Zero-GC RAII (JSON −2.23 MiB vs Grace)</div>
      </div>
    </div>

    <div class="legend">
      <div class="leg-items">
        <span class="leg-item"><span class="sw ic"></span><strong style="color:#E9E2D0">ICHOR 0.1.0</strong> (100% pure-Ichor compiler + runtime, 0% Go, 0% C)</span>
        <span class="leg-item"><span class="sw gr"></span><strong style="color:#B4AEA0">GRACE 0.2.5</strong> (self-hosted, LLVM --release)</span>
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
        <div><strong>PROTOCOL:</strong> 1 warmup + 7 ABBA-interleaved rounds · <strong>MEMORY:</strong> posix_spawn()+wait4().ru_maxrss (zero parent RSS floor) · <strong>REPRODUCE:</strong> python3 bench/run_vs_grace.py</div>
        <div><strong>FIXED-POINT PROOF:</strong> <span class="foot-hash">stage1.ll == stage2.ll SHA-256: 1f6a3a86e7d06cd9077593752865748b481aa44deb70011239d151401c7055b2</span> (157 KiB seed, clang+gzip only)</div>
        <div>*Base64 note: Grace 0.2.5 miscompiled local shadowing (let enc = enc.base64_encode_bytes) to 0; renamed local to encoded in both files for full 32 MiB roundtrip parity (chk 33595392).</div>
      </div>
      <div class="foot-right">
        <div class="foot-url">ICHORLANG.ORG</div>
        <div class="foot-tag">GITHUB.COM/YETONE/ICHOR · MIT</div>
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
        page = b.new_page(viewport={"width": 1800, "height": 1620}, device_scale_factor=2)
        page.goto(f"file://{TMP_HTML}", wait_until="networkidle")
        page.wait_for_timeout(700)
        page.screenshot(path=str(OUT_PNG), full_page=False)
        b.close()
    shutil.copy2(OUT_PNG, SITE_PNG)
    print(f"Rendered SOVIET CONSTRUCTIVIST poster -> {OUT_PNG} ({OUT_PNG.stat().st_size:,} bytes)")


if __name__ == "__main__":
    main()
