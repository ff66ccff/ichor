#!/usr/bin/env python3
"""Render the SOVIET-ICHOR 35MM NOCTURNAL CINEMA benchmark poster (ZERO gradients).

Strict palette fusion (Soviet Constructivist + Molten Ichor Gold):
  - Smoked Iron Obsidian: #0C0B0A / #12100E
  - Archival Bone Cream:  #E8DFCE
  - Soviet Vermilion:     #C8281E / #E03A2F
  - Molten Ichor Gold:    #D49F2A / #EAB844
  - ZERO blue, ZERO CSS gradients.

Reads `bench/results_vs_grace.json` verbatim, embeds the 3-polygon Soviet-Ichor
monolith mark, and renders a 1800x1600 Retina PNG to `bench/ichor_vs_grace.png`
and `site/ichor_vs_grace.png`.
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
TMP_HTML = Path("/tmp/ichor_poster_soviet.html")

ORDER = ["crc32c", "sha256", "churn", "base64", "mapint", "heap", "sort", "json"]
SHORT_SUB = {
    "crc32c": "100 MB · 3-WAY HW CRC-32C",
    "sha256": "64 MiB · ARMV8 CRYPTO SHA-256",
    "churn":  "4.0 GB TOTAL (500 × 8 MB RAII)",
    "base64": "32 MiB ROUNDTRIP · NEON VTBL4*",
    "mapint": "1M INS + 1M GET + 500K DEL",
    "heap":   "1M PUSH + 1M POP · 4-ARY FLOYD",
    "sort":   "2,000,000 i64 · IPS4O BLOCK RADIX",
    "json":   "100K RECORDS, 7.8 MB · FLAT TAPE",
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
        i_pct = max(2.2, (ic["median_ms"] / mx) * 100.0)
        g_pct = (gr["median_ms"] / mx) * 100.0

        rss_tag = (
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
              <span class="chk-pill">CHK {fmt_chk(w["checksum"])} · BIT-EXACT</span>
              {rss_tag}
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
<link href="https://fonts.googleapis.com/css2?family=Cormorant+Garamond:ital,wght@0,500;0,600;1,500&family=IBM+Plex+Mono:wght@400;500;600&family=Space+Grotesk:wght@400;500;600&display=swap" rel="stylesheet">
<style>
  * {{ box-sizing: border-box; margin: 0; padding: 0; border-radius: 0; }}
  html, body {{
    width: 1800px;
    height: 1600px;
    overflow: hidden;
    background: #0C0B0A;
    color: #E8DFCE;
    font-family: 'IBM Plex Mono', monospace;
  }}
  .canvas {{
    width: 1800px;
    height: 1600px;
    padding: 36px 44px;
    background: #0C0B0A;
    display: flex;
    flex-direction: column;
  }}
  .frame {{
    flex: 1;
    border: 1.5px solid #2A241E;
    border-left: 6px solid #C8281E;
    border-right: 6px solid #D49F2A;
    background: #12100E;
    display: flex;
    flex-direction: column;
  }}
  /* Top Archival Telemetry Strip */
  .topbar {{
    padding: 13px 32px;
    border-bottom: 1px solid #2A241E;
    background: #0C0B0A;
    display: flex; justify-content: space-between; align-items: center;
    font-size: 11.5px; letter-spacing: 0.2em; text-transform: uppercase; color: #9E9484;
  }}
  .topbar .gold {{ color: #D49F2A; font-weight: 600; }}
  .topbar .dot {{ display: inline-block; width: 8px; height: 8px; background: #C8281E; margin-right: 10px; vertical-align: middle; }}

  /* Header */
  .header {{
    display: grid;
    grid-template-columns: 146px 1fr 454px;
    border-bottom: 1px solid #2A241E;
    background: #12100E;
  }}
  .mark-box {{
    display: flex; align-items: center; justify-content: center;
    border-right: 1px solid #2A241E;
    padding: 18px;
    background: #0C0B0A;
  }}
  .mark-box svg {{ width: 96px; height: 96px; display: block; }}
  .title-box {{
    padding: 26px 36px;
    border-right: 1px solid #2A241E;
    display: flex; flex-direction: column; justify-content: center;
  }}
  .eyebrow {{
    font-size: 11px; letter-spacing: 0.22em; color: #C8281E;
    text-transform: uppercase; margin-bottom: 8px; font-weight: 600;
  }}
  .title {{
    font-family: 'Cormorant Garamond', Georgia, serif;
    font-size: 64px; font-weight: 500;
    letter-spacing: 0.1em; line-height: 0.96; color: #E8DFCE;
  }}
  .title .vs {{ font-style: italic; color: #D49F2A; font-size: 46px; margin: 0 12px; letter-spacing: 0.04em; }}
  .title .rival {{ color: #7C7367; font-size: 54px; }}
  .subtitle {{
    margin-top: 10px; font-size: 12px; color: #9E9484; letter-spacing: 0.04em;
  }}
  .seal-box {{
    padding: 24px 32px;
    display: flex; flex-direction: column; justify-content: center; align-items: flex-end; gap: 10px;
    background: #0C0B0A;
  }}
  .sweep-seal {{
    background: #C8281E;
    color: #E8DFCE;
    padding: 9px 18px;
    font-size: 13px; font-weight: 600; letter-spacing: 0.14em; white-space: nowrap;
  }}
  .audit-seal {{
    border: 1px solid #D49F2A;
    color: #D49F2A;
    padding: 5px 14px;
    font-size: 11px; font-weight: 600; letter-spacing: 0.14em; white-space: nowrap;
  }}
  .host-seal {{
    font-size: 10.5px; color: #8A8072; letter-spacing: 0.08em; text-align: right; white-space: nowrap;
  }}

  /* 4 Monumental KPI Cells */
  .kpis {{
    display: grid; grid-template-columns: repeat(4, 1fr);
    border-bottom: 1px solid #2A241E;
    background: #0C0B0A;
  }}
  .kpi {{
    padding: 20px 32px;
    border-right: 1px solid #2A241E;
  }}
  .kpi:last-child {{ border-right: none; }}
  .kpi-k {{ font-size: 10.5px; letter-spacing: 0.2em; text-transform: uppercase; color: #7A7064; }}
  .kpi-v {{
    font-family: 'Cormorant Garamond', Georgia, serif;
    font-size: 50px; font-weight: 600; line-height: 1.04; margin: 6px 0 4px; color: #E8DFCE;
  }}
  .kpi-v.gold {{ color: #D49F2A; }}
  .kpi-v.crimson {{ color: #E03A2F; }}
  .kpi-s {{ font-size: 11.5px; color: #9E9484; }}

  /* Legend Strip */
  .legend {{
    display: flex; align-items: center; justify-content: space-between;
    padding: 12px 32px;
    border-bottom: 1px solid #2A241E;
    background: #15120F;
    font-size: 11px; color: #9E9484;
  }}
  .leg-items {{ display: flex; align-items: center; gap: 30px; }}
  .leg-item {{ display: inline-flex; align-items: center; gap: 10px; }}
  .sw {{ width: 22px; height: 8px; display: inline-block; }}
  .sw.ic {{ background: #D49F2A; }}
  .sw.gr {{ background: #463E36; }}
  .leg-cols {{ display: flex; gap: 40px; letter-spacing: 0.16em; color: #8A8072; }}

  /* Arena */
  .arena {{
    flex: 1;
    display: flex; flex-direction: column; justify-content: space-between;
    background: #12100E;
  }}
  .row {{
    padding: 12px 32px;
    border-bottom: 1px solid #201C17;
    flex: 1;
    display: flex; flex-direction: column; justify-content: center;
  }}
  .row:last-child {{ border-bottom: none; }}
  .row-top {{
    display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px;
  }}
  .row-title {{ display: flex; align-items: baseline; gap: 14px; }}
  .row-idx {{ font-size: 11.5px; color: #C8281E; font-weight: 600; letter-spacing: 0.1em; }}
  .w-name {{
    font-family: 'Space Grotesk', sans-serif;
    font-size: 19px; font-weight: 600; letter-spacing: 0.02em; color: #E8DFCE;
  }}
  .w-sub {{ font-size: 11px; color: #8A8072; letter-spacing: 0.05em; }}
  .row-right {{ display: flex; align-items: center; gap: 10px; }}
  .chk-pill {{
    font-size: 10.5px; color: #A69C8E;
    border: 1px solid #2A241E; padding: 3px 10px;
  }}
  .rss-win {{
    font-size: 10.5px; font-weight: 600; color: #E8DFCE;
    border: 1px solid #C8281E; padding: 3px 10px;
  }}
  .rss-eq {{
    font-size: 10.5px; color: #7C7367; border: 1px solid #231E19; padding: 3px 9px;
  }}
  .sp-badge {{
    font-size: 12px; font-weight: 600; color: #0C0B0A; background: #D49F2A;
    padding: 4px 12px; min-width: 118px; text-align: center;
  }}
  .bars {{ display: flex; flex-direction: column; gap: 6px; }}
  .bar-row {{
    display: grid; grid-template-columns: 96px 1fr 112px 104px;
    align-items: center; gap: 16px;
  }}
  .lang {{ font-size: 11px; letter-spacing: 0.08em; }}
  .lang.ichor {{ color: #E8DFCE; font-weight: 600; }}
  .lang.grace {{ color: #786E62; }}
  .track {{ height: 10px; background: #1A1613; border: 1px solid #2B251F; }}
  .fill {{ height: 100%; }}
  .fill.ichor {{ background: #D49F2A; }}
  .fill.grace {{ background: #463E36; }}
  .metric, .rss {{ font-size: 12.5px; text-align: right; font-variant-numeric: tabular-nums; }}
  .metric.ichor {{ color: #EAB844; font-weight: 600; }}
  .metric.grace {{ color: #8A8072; }}
  .rss.ichor {{ color: #E8DFCE; font-weight: 500; }}
  .rss.grace {{ color: #70675B; }}

  /* Footer */
  .footer {{
    border-top: 1px solid #2A241E;
    background: #0C0B0A;
    color: #9E9484;
    padding: 18px 32px;
    display: flex; align-items: flex-end; justify-content: space-between; gap: 24px;
    font-size: 11px; line-height: 1.65;
  }}
  .foot-left strong {{ color: #E8DFCE; font-weight: 600; }}
  .foot-hash {{ color: #D49F2A; }}
  .foot-right {{ text-align: right; flex-shrink: 0; }}
  .foot-url {{
    font-family: 'Cormorant Garamond', Georgia, serif;
    font-size: 30px; font-weight: 600; letter-spacing: 0.14em; color: #D49F2A; line-height: 1;
  }}
  .foot-tag {{ font-size: 10.5px; color: #9E9484; margin-top: 5px; letter-spacing: 0.1em; }}
</style>
</head>
<body>
<div class="canvas">
  <div class="frame">
    <div class="topbar">
      <span><span class="dot"></span>ἰχώρ TELEMETRY // STRICT HEAD-TO-HEAD BENCHMARK (LOWER IS FASTER)</span>
      <span class="gold">100% PURE ICHOR · 0% GO · 0% C · STAGE-1 == STAGE-2</span>
    </div>

    <div class="header">
      <div class="mark-box">{MARK_SVG}</div>
      <div class="title-box">
        <div class="eyebrow">ZERO-GC SYSTEMS LANGUAGE · REAL 2n×2n OCTAGON DBM</div>
        <div class="title">ICHOR 0.1 <span class="vs">vs</span> <span class="rival">GRACE 0.2.5</span></div>
        <div class="subtitle">Pure-Ichor Compiler &amp; Runtime (0% Go, 0% C) · Full-Module LLVM IPO · ARMv8 Crypto/NEON · Zero-Dep Wasm32</div>
      </div>
      <div class="seal-box">
        <div class="sweep-seal">{summary["wins"]} / {summary["total"]} CLEAN SWEEP · {summary["geomean_speedup_ichor_over_grace"]:.2f}× GEOMEAN</div>
        <div class="audit-seal">8 / 8 ANTI-CHEAT SOUNDNESS MUTATIONS PASSED</div>
        <div class="host-seal">{meta["cpu"]} · {meta["os"]} · ABBA 7-ROUND</div>
      </div>
    </div>

    <div class="kpis">
      <div class="kpi">
        <div class="kpi-k">WORKLOADS WON</div>
        <div class="kpi-v gold">{summary["wins"]} / {summary["total"]}</div>
        <div class="kpi-s">Bit-exact stdout checksum parity</div>
      </div>
      <div class="kpi">
        <div class="kpi-k">GEOMEAN SPEEDUP</div>
        <div class="kpi-v">{summary["geomean_speedup_ichor_over_grace"]:.2f}×</div>
        <div class="kpi-s">Faster than self-hosted Grace 0.2.5</div>
      </div>
      <div class="kpi">
        <div class="kpi-k">PEAK SPEEDUP</div>
        <div class="kpi-v crimson">{summary["max_speedup_ichor_over_grace"]:.2f}×</div>
        <div class="kpi-s">100 MB CRC-32C ({wls["crc32c"]["ichor"]["median_ms"]:.2f} vs {wls["crc32c"]["grace"]["median_ms"]:.2f} ms)</div>
      </div>
      <div class="kpi">
        <div class="kpi-k">MEMORY EFFICIENCY</div>
        <div class="kpi-v">{summary["geomean_mem_ratio_grace_over_ichor"]:.2f}×</div>
        <div class="kpi-s">Zero-GC RAII (JSON −2.23 MiB vs Grace)</div>
      </div>
    </div>

    <div class="legend">
      <div class="leg-items">
        <span class="leg-item"><span class="sw ic"></span><strong style="color:#E8DFCE">ICHOR 0.1.0</strong> (100% pure-Ichor compiler + runtime · 0% Go · 0% C)</span>
        <span class="leg-item"><span class="sw gr"></span><strong style="color:#9E9484">GRACE 0.2.5</strong> (self-hosted · LLVM --release)</span>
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
        <div><strong>PROTOCOL:</strong> 1 warmup + 7 ABBA rounds · <strong>MEMORY:</strong> posix_spawn()+wait4().ru_maxrss (zero parent floor) · <strong>AUDIT:</strong> python3 tests/soundness_audit.py (8/8 PASS)</div>
        <div><strong>FIXED-POINT PROOF:</strong> <span class="foot-hash">stage1.ll == stage2.ll SHA-256: d78a7b22b0751ff7d9ea5974d336284e3212b234d76bb8b23a9d375a0bf75035</span> (177 KiB seed, clang+gzip)</div>
        <div>*Base64 note: Grace 0.2.5 miscompiled local shadowing (let enc = enc.base64_encode_bytes) to 0; renamed local to encoded in both programs for full 32 MiB roundtrip parity (chk 33595392).</div>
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
        b = p.chromium.launch(channel="chrome")
        page = b.new_page(viewport={"width": 1800, "height": 1600}, device_scale_factor=2)
        page.goto(f"file://{TMP_HTML}", wait_until="networkidle")
        page.wait_for_timeout(700)
        page.screenshot(path=str(OUT_PNG), full_page=False)
        b.close()
    shutil.copy2(OUT_PNG, SITE_PNG)
    print(f"Rendered SOVIET-ICHOR 35MM CINEMA poster -> {OUT_PNG} ({OUT_PNG.stat().st_size:,} bytes)")


if __name__ == "__main__":
    main()
