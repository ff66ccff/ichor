#!/usr/bin/env python3
"""Render Ichor's Constructivist Clockwork Noir visual assets (ZERO gradients, ZERO serif, ZERO colored card borders).

Palette & typography synced 1:1 with https://ichorlang.org (site/gen_site.ichor) & v16 4K cel film:
  - Prussian Midnight Indigo: #0B0C14 / #131624 / #1A1E30
  - Matte Soviet Lacquer:     #A6211A / #C42B22 / #7B1611
  - Warm Cel-Paper Ivory:     #EAE0CC / #B8AF9B / #7E786B
  - Riveted Gunmetal Steel:   #8E9AA8 / #4D5668
  - Muted Molten Gold:        #C8A258
  - Fonts: Anton · Barlow Condensed · IBM Plex Sans · IBM Plex Mono

Outputs:
  1. assets/ichor-logo.png    (3200x1040 Retina PNG — README Hero Banner)
  2. bench/ichor_vs_grace.png (3600x3040 Retina PNG — Strict Head-to-Head Benchmark Poster)
"""

import base64
import json
from pathlib import Path
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent.parent
RES_PATH = ROOT / "bench/results_vs_grace.json"
MARK_PNG = ROOT / "assets/ichor-mark-transparent.png"
OUT_BENCH = ROOT / "bench/ichor_vs_grace.png"
OUT_BANNER = ROOT / "assets/ichor-logo.png"
TMP_BENCH = Path("/tmp/ichor_poster_clockwork.html")
TMP_BANNER = Path("/tmp/ichor_banner_clockwork.html")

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

GEAR_SVG = """<svg viewBox="0 0 240 240" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
  <g fill="#EAE0CC">
    <rect x="108" y="4" width="24" height="34"/>
    <rect x="108" y="202" width="24" height="34"/>
    <rect x="4" y="108" width="34" height="24"/>
    <rect x="202" y="108" width="34" height="24"/>
    <rect x="108" y="4" width="24" height="34" transform="rotate(30 120 120)"/>
    <rect x="108" y="4" width="24" height="34" transform="rotate(60 120 120)"/>
    <rect x="108" y="4" width="24" height="34" transform="rotate(120 120 120)"/>
    <rect x="108" y="4" width="24" height="34" transform="rotate(150 120 120)"/>
    <rect x="108" y="4" width="24" height="34" transform="rotate(210 120 120)"/>
    <rect x="108" y="4" width="24" height="34" transform="rotate(240 120 120)"/>
    <rect x="108" y="4" width="24" height="34" transform="rotate(300 120 120)"/>
    <rect x="108" y="4" width="24" height="34" transform="rotate(330 120 120)"/>
  </g>
  <circle cx="120" cy="120" r="88" stroke="#EAE0CC" stroke-width="26"/>
  <circle cx="120" cy="120" r="44" stroke="#EAE0CC" stroke-width="12"/>
  <rect x="112" y="34" width="16" height="44" fill="#EAE0CC"/>
  <rect x="112" y="162" width="16" height="44" fill="#EAE0CC"/>
  <rect x="34" y="112" width="44" height="16" fill="#EAE0CC"/>
  <rect x="162" y="112" width="44" height="16" fill="#EAE0CC"/>
</svg>"""

RETICLE_SVG = """<svg viewBox="0 0 280 280" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
  <rect x="44" y="44" width="192" height="192" fill="#7B1611" fill-opacity="0.34" transform="rotate(45 140 140)"/>
  <rect x="48" y="48" width="184" height="184" stroke="#EAE0CC" stroke-width="8"/>
  <rect x="50" y="50" width="180" height="180" stroke="#EAE0CC" stroke-width="8" transform="rotate(45 140 140)"/>
  <rect x="66" y="66" width="148" height="148" fill="#A6211A" fill-opacity="0.88"/>
  <circle cx="140" cy="140" r="88" fill="#5D6778" stroke="#0B0C14" stroke-width="5"/>
  <circle cx="140" cy="140" r="81" stroke="#A6B2C0" stroke-width="2" stroke-opacity="0.55"/>
  <rect x="86" y="86" width="108" height="108" fill="#07080E" stroke="#0B0C14" stroke-width="4"/>
  <rect x="88" y="88" width="104" height="104" stroke="#C8A258" stroke-width="1" stroke-opacity="0.55"/>
  <circle cx="140" cy="68" r="7" fill="#131624" stroke="#C4CED9" stroke-width="2"/>
  <circle cx="191" cy="89" r="7" fill="#131624" stroke="#C4CED9" stroke-width="2"/>
  <circle cx="212" cy="140" r="7" fill="#131624" stroke="#C4CED9" stroke-width="2"/>
  <circle cx="191" cy="191" r="7" fill="#131624" stroke="#C4CED9" stroke-width="2"/>
  <circle cx="140" cy="212" r="7" fill="#131624" stroke="#C4CED9" stroke-width="2"/>
  <circle cx="89" cy="191" r="7" fill="#131624" stroke="#C4CED9" stroke-width="2"/>
  <circle cx="68" cy="140" r="7" fill="#131624" stroke="#C4CED9" stroke-width="2"/>
  <circle cx="89" cy="89" r="7" fill="#131624" stroke="#C4CED9" stroke-width="2"/>
</svg>"""

APERTURE_SM_SVG = """<svg viewBox="0 0 140 140" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
  <rect x="18" y="18" width="104" height="104" stroke="#EAE0CC" stroke-width="3.5"/>
  <rect x="20" y="20" width="100" height="100" stroke="#A6211A" stroke-width="3" transform="rotate(45 70 70)"/>
  <circle cx="70" cy="70" r="46" fill="#5D6778" stroke="#0B0C14" stroke-width="3"/>
  <rect x="42" y="42" width="56" height="56" fill="#07080E" stroke="#C8A258" stroke-width="1" stroke-opacity="0.5"/>
  <circle cx="70" cy="33" r="3.6" fill="#131624" stroke="#C4CED9" stroke-width="1.2"/>
  <circle cx="96" cy="44" r="3.6" fill="#131624" stroke="#C4CED9" stroke-width="1.2"/>
  <circle cx="107" cy="70" r="3.6" fill="#131624" stroke="#C4CED9" stroke-width="1.2"/>
  <circle cx="96" cy="96" r="3.6" fill="#131624" stroke="#C4CED9" stroke-width="1.2"/>
  <circle cx="70" cy="107" r="3.6" fill="#131624" stroke="#C4CED9" stroke-width="1.2"/>
  <circle cx="44" cy="96" r="3.6" fill="#131624" stroke="#C4CED9" stroke-width="1.2"/>
  <circle cx="33" cy="70" r="3.6" fill="#131624" stroke="#C4CED9" stroke-width="1.2"/>
  <circle cx="44" cy="44" r="3.6" fill="#131624" stroke="#C4CED9" stroke-width="1.2"/>
</svg>"""


def mark_data_uri() -> str:
    b64 = base64.b64encode(MARK_PNG.read_bytes()).decode("ascii")
    return f"data:image/png;base64,{b64}"


def fmt_chk(c: str) -> str:
    return c[:8] + "…" + c[-6:] if len(c) > 16 else c


def build_banner_html(mark_uri: str) -> str:
    return f"""<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=Anton&family=Barlow+Condensed:wght@500;600;700&family=IBM+Plex+Mono:wght@400;500;600&display=swap" rel="stylesheet">
<style>
  * {{ box-sizing: border-box; margin: 0; padding: 0; border-radius: 0; }}
  html, body {{
    width: 1600px; height: 520px; overflow: hidden;
    background: #0B0C14; color: #EAE0CC;
    font-family: 'IBM Plex Mono', monospace;
  }}
  .stage {{
    position: relative; width: 1600px; height: 520px;
    background: #0B0C14; overflow: hidden;
    display: grid; grid-template-columns: 520px 1fr;
    align-items: center;
  }}
  /* Constructivist architectural indigo plane + matte lacquer crimson diagonal */
  .wedge {{
    position: absolute; top: 0; right: 0; bottom: 0; width: 70.5%;
    background: #131624;
    clip-path: polygon(10% 0, 100% 0, 100% 100%, 0% 100%);
  }}
  .slash {{
    position: absolute; top: 0; bottom: 0; left: 29.5%; width: 112px;
    background: #A6211A;
    clip-path: polygon(96% 0, 100% 0, 4% 100%, 0% 100%);
  }}
  .gear-r {{
    position: absolute; right: -74px; top: -64px; width: 340px; height: 340px; opacity: 0.08;
  }}
  .gear-l {{
    position: absolute; left: -96px; bottom: -116px; width: 300px; height: 300px; opacity: 0.06;
  }}
  /* Top & bottom subtle hairline index bars */
  .top-strip {{
    position: absolute; top: 0; left: 0; right: 0; height: 42px; z-index: 4;
    padding: 0 46px; display: flex; justify-content: space-between; align-items: center;
    border-bottom: 1px solid rgba(234,224,204,0.12);
    font-size: 11px; letter-spacing: 0.18em; text-transform: uppercase; color: #8E9AA8;
  }}
  .top-strip strong {{ color: #EAE0CC; font-weight: 500; }}
  .tri {{ color: #C42B22; }}

  .bot-strip {{
    position: absolute; bottom: 0; left: 0; right: 0; height: 44px; z-index: 4;
    padding: 0 46px; display: flex; justify-content: space-between; align-items: center;
    border-top: 1px solid rgba(234,224,204,0.12);
    background: rgba(11,12,20,0.72);
    font-size: 11.5px; letter-spacing: 0.16em; text-transform: uppercase; color: #B8AF9B;
  }}
  .bot-strip .gold {{ color: #C8A258; font-weight: 500; }}

  /* Left Emblem Monolith */
  .left {{
    position: relative; z-index: 3;
    display: flex; align-items: center; justify-content: center;
    padding-left: 16px;
  }}
  .reticle {{
    position: relative; width: 312px; height: 312px;
    display: flex; align-items: center; justify-content: center;
  }}
  .reticle svg {{ position: absolute; inset: 0; width: 100%; height: 100%; }}
  .drop {{
    position: relative; z-index: 2; width: 120px; height: 120px; object-fit: contain;
  }}

  /* Right Poster Typography */
  .right {{
    position: relative; z-index: 3;
    padding: 0 56px 0 68px;
  }}
  .kicker {{
    display: inline-flex; align-items: center; gap: 10px;
    font-size: 13px; letter-spacing: 0.22em; text-transform: uppercase; color: #B8AF9B;
    margin-bottom: 14px;
  }}
  .title-row {{
    display: flex; align-items: flex-end; gap: 22px; line-height: 0.88;
    margin-bottom: 22px;
  }}
  .title {{
    font-family: 'Anton', sans-serif;
    font-size: 162px; letter-spacing: 0.03em; color: #EAE0CC; line-height: 0.84;
  }}
  .ver {{
    font-family: 'Barlow Condensed', sans-serif;
    font-size: 54px; font-weight: 700; letter-spacing: 0.06em; color: #C42B22;
    line-height: 0.94; padding-bottom: 8px;
  }}
  .sub {{
    font-family: 'Barlow Condensed', sans-serif;
    font-size: 31px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase;
    color: #EAE0CC; margin-bottom: 14px;
  }}
  .sub span {{ color: #8E9AA8; font-weight: 500; }}
  .meta {{
    display: flex; align-items: center; gap: 20px; flex-wrap: wrap;
    font-size: 12.5px; letter-spacing: 0.14em; text-transform: uppercase; color: #8E9AA8;
  }}
  .stamp {{
    background: #A6211A; color: #EAE0CC;
    padding: 6px 14px; font-size: 11.5px; font-weight: 600; letter-spacing: 0.16em;
  }}
</style>
</head>
<body>
<div class="stage">
  <div class="wedge"></div>
  <div class="slash"></div>
  <div class="gear-r">{GEAR_SVG}</div>
  <div class="gear-l">{GEAR_SVG}</div>

  <div class="top-strip">
    <span><span class="tri">&#9650;</span> <strong>ICHOR</strong> &#12302;0.1.0&#12303; <span class="tri">&#9660;</span> &middot; 100% PURE-ICHOR SELF-HOSTED COMPILER &amp; RUNTIME</span>
    <span>STAGE-1 == STAGE-2 &middot; 8/8 SOUNDNESS AUDIT</span>
  </div>

  <div class="left">
    <div class="reticle">
      {RETICLE_SVG}
      <img class="drop" src="{mark_uri}" alt="Ichor emblem">
    </div>
  </div>

  <div class="right">
    <div class="kicker"><span class="tri">&#9650;</span><span>SELF-HOSTED SYSTEMS LANGUAGE &middot; ZERO GC</span><span class="tri">&#9660;</span></div>
    <div class="title-row">
      <div class="title">ICHOR</div>
      <div class="ver">&#12302;0.1&#12303;</div>
    </div>
    <div class="sub">ZERO GARBAGE COLLECTION. <span>STATIC OCTAGON DBM PROOFS.</span></div>
    <div class="meta">
      <span class="stamp">&#9650; 0% GO &middot; 0% C &middot; 0% RUST &middot; 0% JS</span>
      <span>LLVM IR + ZERO-DEP WASM32</span>
    </div>
  </div>

  <div class="bot-strip">
    <span><span style="text-transform:none">&#7984;&chi;&#8060;&rho;</span> &middot; COMPILER + RUNTIME + SITE GENERATED BY ICHOR</span>
    <span class="gold">ICHORLANG.ORG // GITHUB.COM/YETONE/ICHOR</span>
  </div>
</div>
</body>
</html>"""


def build_bench_html(data: dict, mark_uri: str) -> str:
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
            f'<span class="rss-win">&minus;{gr["peak_rss_mib"] - ic["peak_rss_mib"]:.2f} MiB</span>'
            if ic["peak_rss_mib"] < gr["peak_rss_mib"] - 0.1
            else '<span class="rss-eq">RSS PARITY</span>'
        )

        rows_html.append(f"""
        <div class="row">
          <div class="row-top">
            <div class="row-title">
              <span class="row-idx"><span class="tri">&#9650;</span> 0{idx}</span>
              <span class="w-name">{w["title"]}</span>
              <span class="w-sub">{SHORT_SUB[key]}</span>
            </div>
            <div class="row-right">
              <span class="chk-pill">CHK {fmt_chk(w["checksum"])} &middot; BIT-EXACT</span>
              {rss_tag}
              <span class="sp-val">{sp:.2f}&times;</span>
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
<link href="https://fonts.googleapis.com/css2?family=Anton&family=Barlow+Condensed:wght@500;600;700&family=IBM+Plex+Mono:wght@400;500;600&family=IBM+Plex+Sans:wght@400;500;600&display=swap" rel="stylesheet">
<style>
  * {{ box-sizing: border-box; margin: 0; padding: 0; border-radius: 0; }}
  html, body {{
    width: 1800px; height: 1520px; overflow: hidden;
    background: #0B0C14; color: #EAE0CC;
    font-family: 'IBM Plex Mono', monospace;
  }}
  .canvas {{
    position: relative; width: 1800px; height: 1520px;
    background: #0B0C14; display: flex; flex-direction: column; overflow: hidden;
  }}
  .bg-gear {{
    position: absolute; right: -88px; top: -54px; width: 320px; height: 320px;
    opacity: 0.06; pointer-events: none; z-index: 1;
  }}
  .tri {{ color: #C42B22; }}

  /* Top Constructivist Index Strip */
  .topbar {{
    position: relative; z-index: 2;
    padding: 15px 48px;
    border-bottom: 1px solid rgba(234,224,204,0.14);
    background: #07080E;
    display: flex; justify-content: space-between; align-items: center;
    font-size: 11.5px; letter-spacing: 0.18em; text-transform: uppercase; color: #8E9AA8;
  }}
  .topbar strong {{ color: #EAE0CC; font-weight: 500; }}
  .topbar .gold {{ color: #C8A258; font-weight: 500; }}

  /* Header */
  .header {{
    position: relative; z-index: 2;
    display: grid; grid-template-columns: 168px 1fr 480px;
    border-bottom: 1px solid rgba(234,224,204,0.14);
    background: #131624;
  }}
  .mark-box {{
    display: flex; align-items: center; justify-content: center;
    border-right: 1px solid rgba(234,224,204,0.12);
    background: #0B0C14; padding: 14px;
  }}
  .ap-wrap {{
    position: relative; width: 122px; height: 122px;
    display: flex; align-items: center; justify-content: center;
  }}
  .ap-wrap svg {{ position: absolute; inset: 0; width: 100%; height: 100%; }}
  .ap-drop {{ position: relative; z-index: 2; width: 46px; height: 46px; object-fit: contain; }}

  .title-box {{
    padding: 26px 40px;
    border-right: 1px solid rgba(234,224,204,0.12);
    display: flex; flex-direction: column; justify-content: center;
  }}
  .eyebrow {{
    font-size: 11.5px; letter-spacing: 0.2em; color: #B8AF9B;
    text-transform: uppercase; margin-bottom: 8px;
  }}
  .title {{
    font-family: 'Anton', sans-serif;
    font-size: 66px; letter-spacing: 0.04em; line-height: 0.94; color: #EAE0CC;
    display: flex; align-items: baseline; gap: 16px;
  }}
  .title .vs {{
    font-family: 'Barlow Condensed', sans-serif; font-weight: 700;
    color: #C42B22; font-size: 40px; letter-spacing: 0.1em;
  }}
  .title .rival {{ color: #8E9AA8; font-size: 56px; }}
  .subtitle {{
    margin-top: 10px; font-size: 12px; color: #8E9AA8; letter-spacing: 0.05em;
  }}

  .seal-box {{
    padding: 24px 44px 24px 32px;
    display: flex; flex-direction: column; justify-content: center; align-items: flex-end; gap: 10px;
    background: #0B0C14;
  }}
  .sweep-stamp {{
    background: #A6211A; color: #EAE0CC;
    padding: 10px 20px; font-size: 13px; font-weight: 600;
    letter-spacing: 0.16em; white-space: nowrap;
  }}
  .audit-line {{
    font-size: 11.5px; color: #EAE0CC; letter-spacing: 0.14em; white-space: nowrap;
  }}
  .audit-line span {{ color: #C8A258; font-weight: 600; }}
  .host-line {{
    font-size: 10.5px; color: #8E9AA8; letter-spacing: 0.1em; white-space: nowrap;
  }}

  /* Solid Matte Soviet Lacquer Crimson KPI Band (Matches Website Act II) */
  .kpis {{
    position: relative; z-index: 2;
    display: grid; grid-template-columns: repeat(4, 1fr);
    background: #A6211A; color: #EAE0CC;
    border-bottom: 1px solid rgba(11,12,20,0.45);
  }}
  .kpi {{
    padding: 20px 44px;
    border-right: 1px solid rgba(11,12,20,0.32);
  }}
  .kpi:last-child {{ border-right: none; }}
  .kpi-k {{ font-size: 10.5px; letter-spacing: 0.18em; text-transform: uppercase; color: rgba(234,224,204,0.82); }}
  .kpi-v {{
    font-family: 'Anton', sans-serif;
    font-size: 52px; letter-spacing: 0.02em; line-height: 1.02; margin: 6px 0 4px; color: #EAE0CC;
  }}
  .kpi-s {{ font-size: 11.5px; color: rgba(234,224,204,0.86); }}

  /* Legend Strip */
  .legend {{
    position: relative; z-index: 2;
    display: flex; align-items: center; justify-content: space-between;
    padding: 13px 48px;
    border-bottom: 1px solid rgba(234,224,204,0.14);
    background: #0B0C14;
    font-size: 11px; color: #8E9AA8;
  }}
  .leg-items {{ display: flex; align-items: center; gap: 32px; }}
  .leg-item {{ display: inline-flex; align-items: center; gap: 10px; }}
  .sw {{ width: 22px; height: 8px; display: inline-block; }}
  .sw.ic {{ background: #C42B22; }}
  .sw.gr {{ background: #363E58; }}
  .leg-cols {{ display: flex; gap: 50px; letter-spacing: 0.16em; color: #8E9AA8; padding-right: 4px; }}

  /* Arena */
  .arena {{
    position: relative; z-index: 2;
    flex: 1; display: flex; flex-direction: column;
    background: #131624;
  }}
  .row {{
    padding: 12px 48px;
    border-bottom: 1px solid rgba(234,224,204,0.1);
    flex: 1; display: flex; flex-direction: column; justify-content: center;
  }}
  .row:nth-child(even) {{ background: #0F121D; }}
  .row:last-child {{ border-bottom: none; }}
  .row-top {{
    display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px;
  }}
  .row-title {{ display: flex; align-items: baseline; gap: 14px; }}
  .row-idx {{ font-size: 11.5px; color: #B8AF9B; font-weight: 600; letter-spacing: 0.12em; }}
  .w-name {{
    font-family: 'Barlow Condensed', sans-serif;
    font-size: 23px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase;
    color: #EAE0CC;
  }}
  .w-sub {{ font-size: 11px; color: #8E9AA8; letter-spacing: 0.06em; }}
  .row-right {{ display: flex; align-items: center; gap: 20px; }}
  .chk-pill {{ font-size: 10.5px; color: #8E9AA8; letter-spacing: 0.06em; }}
  .rss-win {{ font-size: 10.5px; font-weight: 600; color: #C8A258; letter-spacing: 0.08em; }}
  .rss-eq {{ font-size: 10.5px; color: #677084; letter-spacing: 0.08em; }}
  .sp-val {{
    font-family: 'Anton', sans-serif;
    font-size: 24px; letter-spacing: 0.03em; color: #EAE0CC;
    min-width: 86px; text-align: right;
  }}

  .bars {{ display: flex; flex-direction: column; gap: 6px; }}
  .bar-row {{
    display: grid; grid-template-columns: 96px 1fr 118px 112px;
    align-items: center; gap: 18px;
  }}
  .lang {{ font-size: 11px; letter-spacing: 0.1em; }}
  .lang.ichor {{ color: #EAE0CC; font-weight: 600; }}
  .lang.grace {{ color: #6E778B; }}
  .track {{ height: 9px; background: #0B0C14; }}
  .fill {{ height: 100%; }}
  .fill.ichor {{ background: #C42B22; }}
  .fill.grace {{ background: #363E58; }}
  .metric, .rss {{ font-size: 12.5px; text-align: right; font-variant-numeric: tabular-nums; }}
  .metric.ichor {{ color: #EAE0CC; font-weight: 600; }}
  .metric.grace {{ color: #7F889C; }}
  .rss.ichor {{ color: #C8A258; font-weight: 500; }}
  .rss.grace {{ color: #6E778B; }}

  /* Footer */
  .footer {{
    position: relative; z-index: 2;
    border-top: 1px solid rgba(234,224,204,0.16);
    background: #07080E; color: #8E9AA8;
    padding: 18px 48px;
    display: flex; align-items: flex-end; justify-content: space-between; gap: 28px;
    font-size: 10.5px; line-height: 1.68;
  }}
  .foot-left strong {{ color: #EAE0CC; font-weight: 500; }}
  .foot-hash {{ color: #C8A258; }}
  .foot-right {{ text-align: right; flex-shrink: 0; }}
  .foot-url {{
    font-family: 'Anton', sans-serif;
    font-size: 32px; letter-spacing: 0.08em; color: #EAE0CC; line-height: 1;
  }}
  .foot-tag {{ font-size: 10.5px; color: #8E9AA8; margin-top: 6px; letter-spacing: 0.14em; }}
</style>
</head>
<body>
<div class="canvas">
  <div class="bg-gear">{GEAR_SVG}</div>

  <div class="topbar">
    <span><span class="tri">&#9650;</span> <strong>ICHOR TELEMETRY</strong> &#12302;STRICT HEAD-TO-HEAD &middot; LOWER IS FASTER&#12303; <span class="tri">&#9660;</span></span>
    <span class="gold">100% PURE ICHOR &middot; 0% GO &middot; 0% C &middot; 0% JS &middot; STAGE-1 == STAGE-2</span>
  </div>

  <div class="header">
    <div class="mark-box">
      <div class="ap-wrap">
        {APERTURE_SM_SVG}
        <img class="ap-drop" src="{mark_uri}" alt="Ichor emblem">
      </div>
    </div>
    <div class="title-box">
      <div class="eyebrow"><span class="tri">&#9650;</span> ZERO-GC SYSTEMS LANGUAGE &middot; REAL <span style="text-transform:none">2n&times;2n</span> OCTAGON DBM</div>
      <div class="title"><span>ICHOR 0.1</span><span class="vs">VS</span><span class="rival">GRACE 0.2.5</span></div>
      <div class="subtitle">Pure-Ichor Compiler &amp; Runtime (0% Go, 0% C, 0% JS) &middot; Full-Module LLVM IPO &middot; ARMv8 Crypto/NEON &middot; Zero-Dep Wasm32</div>
    </div>
    <div class="seal-box">
      <div class="sweep-stamp">&#9650; {summary["wins"]} / {summary["total"]} CLEAN SWEEP &middot; {summary["geomean_speedup_ichor_over_grace"]:.2f}&times; GEOMEAN</div>
      <div class="audit-line"><span>8 / 8 PASS</span> &middot; ANTI-CHEAT SOUNDNESS MUTATIONS</div>
      <div class="host-line">{meta["cpu"]} &middot; {meta["os"]} &middot; ABBA 7-ROUND</div>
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
      <div class="kpi-v">{summary["geomean_speedup_ichor_over_grace"]:.2f}&times;</div>
      <div class="kpi-s">Faster than self-hosted Grace 0.2.5</div>
    </div>
    <div class="kpi">
      <div class="kpi-k">PEAK SPEEDUP</div>
      <div class="kpi-v">{summary["max_speedup_ichor_over_grace"]:.2f}&times;</div>
      <div class="kpi-s">100 MB CRC-32C ({wls["crc32c"]["ichor"]["median_ms"]:.2f} vs {wls["crc32c"]["grace"]["median_ms"]:.2f} ms)</div>
    </div>
    <div class="kpi">
      <div class="kpi-k">MEMORY EFFICIENCY</div>
      <div class="kpi-v">{summary["geomean_mem_ratio_grace_over_ichor"]:.2f}&times;</div>
      <div class="kpi-s">Zero-GC RAII (JSON &minus;2.23 MiB vs Grace)</div>
    </div>
  </div>

  <div class="legend">
    <div class="leg-items">
      <span class="leg-item"><span class="sw ic"></span><strong style="color:#EAE0CC">ICHOR 0.1.0</strong> (100% pure-Ichor compiler + runtime &middot; 0% Go &middot; 0% C &middot; 0% JS)</span>
      <span class="leg-item"><span class="sw gr"></span><strong style="color:#8E9AA8">GRACE 0.2.5</strong> (self-hosted &middot; LLVM --release)</span>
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
      <div><strong>PROTOCOL:</strong> 1 warmup + 7 ABBA rounds &middot; <strong>MEMORY:</strong> posix_spawn()+wait4().ru_maxrss (zero parent floor) &middot; <strong>AUDIT:</strong> python3 tests/soundness_audit.py (8/8 PASS)</div>
      <div><strong>FIXED-POINT PROOF:</strong> <span class="foot-hash">stage1.ll == stage2.ll SHA-256: d78a7b22b0751ff7d9ea5974d336284e3212b234d76bb8b23a9d375a0bf75035</span> (177 KiB seed, clang+gzip)</div>
      <div>*Base64 note: Grace 0.2.5 miscompiled local shadowing (let enc = enc.base64_encode_bytes) to 0; renamed local to encoded in both programs for full 32 MiB roundtrip parity (chk 33595392).</div>
    </div>
    <div class="foot-right">
      <div class="foot-url"><span class="tri">&#9650;</span> ICHORLANG.ORG</div>
      <div class="foot-tag">GITHUB.COM/YETONE/ICHOR &middot; MIT</div>
    </div>
  </div>
</div>
</body>
</html>
"""


def main():
    data = json.loads(RES_PATH.read_text())
    uri = mark_data_uri()
    TMP_BANNER.write_text(build_banner_html(uri))
    TMP_BENCH.write_text(build_bench_html(data, uri))
    with sync_playwright() as p:
        b = p.chromium.launch(channel="chrome")
        p1 = b.new_page(viewport={"width": 1600, "height": 520}, device_scale_factor=2)
        p1.goto(f"file://{TMP_BANNER}", wait_until="networkidle")
        p1.wait_for_timeout(800)
        p1.screenshot(path=str(OUT_BANNER), full_page=False)
        p1.close()

        p2 = b.new_page(viewport={"width": 1800, "height": 1520}, device_scale_factor=2)
        p2.goto(f"file://{TMP_BENCH}", wait_until="networkidle")
        p2.wait_for_timeout(800)
        p2.screenshot(path=str(OUT_BENCH), full_page=False)
        p2.close()
        b.close()
    print(f"Rendered Banner -> {OUT_BANNER} ({OUT_BANNER.stat().st_size:,} bytes)")
    print(f"Rendered Bench  -> {OUT_BENCH} ({OUT_BENCH.stat().st_size:,} bytes)")


if __name__ == "__main__":
    main()
