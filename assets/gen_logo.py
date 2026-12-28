#!/usr/bin/env python3
"""Generate mathematically exact, high-craft SVG + Retina PNG logo assets for Ichor.

Design language:
  - Deep obsidian monolith & precision astronomical octagon (the 8 half-space normals of
    Antoine Mine's 2n x 2n Integer Octagon DBM: +-x +-y <= c).
  - Suspended molten liquid-gold Ichor droplet/prism with twin interlocking Stage-1/Stage-2
    fixed-point golden arcs and sharp crystal specular facets.
"""

import math
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / "assets"
SITE = ROOT / "site"
ASSETS.mkdir(exist_ok=True)
SITE.mkdir(exist_ok=True)


def oct_points(cx, cy, r, rot_deg=22.5):
    pts = []
    for k in range(8):
        a = math.radians(rot_deg + k * 45.0)
        pts.append((cx + r * math.cos(a), cy + r * math.sin(a)))
    return pts


def pts_str(pts):
    return " ".join(f"{x:.2f},{y:.2f}" for x, y in pts)


def build_mark_svg(include_bg=True):
    cx, cy = 256.0, 256.0
    # Concentric precision octagons (flat-top orientation, rot=22.5deg)
    oct_outer = oct_points(cx, cy, 212.0, 22.5)
    oct_bevel = oct_points(cx, cy, 198.0, 22.5)
    oct_inner = oct_points(cx, cy, 174.0, 22.5)
    oct_lattice = oct_points(cx, cy, 146.0, 22.5)

    # 8 subtle bevel facets between oct_outer and oct_bevel
    bevel_facets = []
    facet_shades = [
        "#2A2319", "#1B1713", "#110F12", "#0B0A0E",
        "#0E0D12", "#181512", "#241E16", "#352A1B",
    ]
    for k in range(8):
        k2 = (k + 1) % 8
        p = [oct_outer[k], oct_outer[k2], oct_bevel[k2], oct_bevel[k]]
        bevel_facets.append(
            f'    <polygon points="{pts_str(p)}" fill="{facet_shades[k]}" opacity="0.92"/>'
        )

    # 8 Octagon DBM constraint normal ticks (0, 45, 90, ... 315 deg — the exact 8 half-space normals!)
    ticks = []
    for k in range(8):
        a = math.radians(k * 45.0)
        r0, r1 = 152.0, 168.0
        x0, y0 = cx + r0 * math.cos(a), cy + r0 * math.sin(a)
        x1, y1 = cx + r1 * math.cos(a), cy + r1 * math.sin(a)
        stroke = "#F5C451" if k % 2 == 0 else "#8C692A"
        w = "1.6" if k % 2 == 0 else "1.0"
        ticks.append(
            f'    <line x1="{x0:.2f}" y1="{y0:.2f}" x2="{x1:.2f}" y2="{y1:.2f}" '
            f'stroke="{stroke}" stroke-width="{w}" stroke-linecap="round" opacity="0.82"/>'
        )
        # Micro vertex star dots on outer lattice
        vx, vy = oct_inner[k]
        ticks.append(
            f'    <circle cx="{vx:.2f}" cy="{vy:.2f}" r="2.2" fill="#F8D476" opacity="0.72"/>'
        )

    # 32 fine horological degree ticks around the inner orbital ring (r=134..139)
    fine_ticks = []
    for k in range(32):
        if k % 4 == 0:
            continue
        a = math.radians(k * 11.25)
        x0, y0 = cx + 134.0 * math.cos(a), cy + 134.0 * math.sin(a)
        x1, y1 = cx + 139.0 * math.cos(a), cy + 139.0 * math.sin(a)
        fine_ticks.append(
            f'    <line x1="{x0:.2f}" y1="{y0:.2f}" x2="{x1:.2f}" y2="{y1:.2f}" '
            f'stroke="#9B7532" stroke-width="0.8" opacity="0.38"/>'
        )

    # Hairline Octagon DBM constraint plane diagonals inside the chamber
    dbm_lines = []
    for k in range(4):
        x0, y0 = oct_lattice[k]
        x1, y1 = oct_lattice[k + 4]
        dbm_lines.append(
            f'    <line x1="{x0:.2f}" y1="{y0:.2f}" x2="{x1:.2f}" y2="{y1:.2f}" '
            f'stroke="#E5B142" stroke-width="0.65" opacity="0.14"/>'
        )

    bg_rect = (
        '  <rect width="512" height="512" rx="112" fill="url(#voidBg)"/>\n'
        '  <rect x="2" y="2" width="508" height="508" rx="110" fill="none" stroke="url(#frameRim)" stroke-width="1.5" opacity="0.65"/>\n'
        if include_bg
        else ""
    )

    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512">
  <defs>
    <radialGradient id="voidBg" cx="50%" cy="38%" r="68%">
      <stop offset="0%" stop-color="#14111A"/>
      <stop offset="52%" stop-color="#09080E"/>
      <stop offset="100%" stop-color="#040406"/>
    </radialGradient>
    <linearGradient id="frameRim" x1="0%" y1="0%" x2="100%" y2="100%">
      <stop offset="0%" stop-color="#F6CE6B" stop-opacity="0.7"/>
      <stop offset="38%" stop-color="#5A4320" stop-opacity="0.25"/>
      <stop offset="72%" stop-color="#1F1B26" stop-opacity="0.3"/>
      <stop offset="100%" stop-color="#D99B29" stop-opacity="0.55"/>
    </linearGradient>
    <radialGradient id="chamberBg" cx="50%" cy="46%" r="55%">
      <stop offset="0%" stop-color="#22190D"/>
      <stop offset="48%" stop-color="#0C0A11"/>
      <stop offset="100%" stop-color="#050508"/>
    </radialGradient>
    <radialGradient id="ichorAura" cx="50%" cy="54%" r="44%">
      <stop offset="0%" stop-color="#FFCA57" stop-opacity="0.42"/>
      <stop offset="42%" stop-color="#D48817" stop-opacity="0.16"/>
      <stop offset="78%" stop-color="#703C05" stop-opacity="0.04"/>
      <stop offset="100%" stop-color="#000000" stop-opacity="0"/>
    </radialGradient>
    <linearGradient id="goldEdge" x1="15%" y1="5%" x2="85%" y2="95%">
      <stop offset="0%" stop-color="#FFF2C2"/>
      <stop offset="28%" stop-color="#F5C047"/>
      <stop offset="65%" stop-color="#B87614"/>
      <stop offset="100%" stop-color="#F2BD49"/>
    </linearGradient>
    <linearGradient id="dropLeft" x1="20%" y1="5%" x2="85%" y2="95%">
      <stop offset="0%" stop-color="#FFF8DF"/>
      <stop offset="22%" stop-color="#FFE084"/>
      <stop offset="56%" stop-color="#ECA828"/>
      <stop offset="100%" stop-color="#9A5908"/>
    </linearGradient>
    <linearGradient id="dropRight" x1="10%" y1="10%" x2="90%" y2="90%">
      <stop offset="0%" stop-color="#F3B83C"/>
      <stop offset="48%" stop-color="#B97310"/>
      <stop offset="85%" stop-color="#6B3A05"/>
      <stop offset="100%" stop-color="#A66510"/>
    </linearGradient>
    <linearGradient id="corePrism" x1="50%" y1="0%" x2="50%" y2="100%">
      <stop offset="0%" stop-color="#FFFDF2"/>
      <stop offset="30%" stop-color="#FFE185"/>
      <stop offset="72%" stop-color="#E79C1E"/>
      <stop offset="100%" stop-color="#7A4406"/>
    </linearGradient>
    <linearGradient id="orbitGold" x1="0%" y1="0%" x2="100%" y2="100%">
      <stop offset="0%" stop-color="#FFE699"/>
      <stop offset="50%" stop-color="#D8921F"/>
      <stop offset="100%" stop-color="#FFE38E"/>
    </linearGradient>
    <filter id="softGlow" x="-30%" y="-30%" width="160%" height="160%">
      <feGaussianBlur stdDeviation="8" result="blur"/>
      <feMerge>
        <feMergeNode in="blur"/>
        <feMergeNode in="SourceGraphic"/>
      </feMerge>
    </filter>
    <filter id="dropShadow" x="-25%" y="-25%" width="150%" height="150%">
      <feDropShadow dx="0" dy="8" stdDeviation="12" flood-color="#000000" flood-opacity="0.78"/>
    </filter>
  </defs>

{bg_rect}  <!-- Deep ambient golden-void halo -->
  <circle cx="256" cy="256" r="218" fill="url(#ichorAura)"/>

  <!-- Outer Obsidian Monolith Octagon + Beveled Chamfer Facets -->
  <g filter="url(#dropShadow)">
    <polygon points="{pts_str(oct_outer)}" fill="#08070C" stroke="url(#goldEdge)" stroke-width="2.2"/>
{chr(10).join(bevel_facets)}
    <polygon points="{pts_str(oct_bevel)}" fill="url(#chamberBg)" stroke="#705121" stroke-width="1.1"/>
  </g>

  <!-- Inner Precision Octagon DBM Lattice -->
  <g>
    <polygon points="{pts_str(oct_inner)}" fill="none" stroke="url(#goldEdge)" stroke-width="1.2" opacity="0.55"/>
    <polygon points="{pts_str(oct_lattice)}" fill="none" stroke="#B68329" stroke-width="0.75" opacity="0.30"/>
{chr(10).join(dbm_lines)}
    <!-- Concentric horological rings -->
    <circle cx="256" cy="256" r="136.5" fill="none" stroke="#8C6829" stroke-width="0.7" opacity="0.34"/>
    <circle cx="256" cy="256" r="118.0" fill="none" stroke="#F4C24E" stroke-width="0.8" stroke-dasharray="3 5" opacity="0.26"/>
{chr(10).join(fine_ticks)}
{chr(10).join(ticks)}
  </g>

  <!-- Twin Interlocking Fixed-Point Orbital Arcs (Stage-1 == Stage-2 Self-Hosting) -->
  <g fill="none" stroke-linecap="round">
    <path d="M 136 226 A 124 124 0 0 1 292 137" stroke="url(#orbitGold)" stroke-width="2.4" opacity="0.90"/>
    <path d="M 376 286 A 124 124 0 0 1 220 375" stroke="url(#orbitGold)" stroke-width="2.4" opacity="0.90"/>
    <circle cx="292" cy="137" r="3.8" fill="#FFF4CC"/>
    <circle cx="220" cy="375" r="3.8" fill="#FFF4CC"/>
  </g>

  <!-- Central Sacred Molten-Gold Ichor Droplet & Faceted Crystal Prism -->
  <g transform="translate(0, -6)">
  <g filter="url(#softGlow)">
    <!-- Outer golden aura drop -->
    <path d="M 256 120
             C 278 164, 332 224, 332 284
             C 332 330, 298 364, 256 364
             C 214 364, 180 330, 180 284
             C 180 224, 234 164, 256 120 Z"
          fill="#EBA324" opacity="0.18"/>
  </g>

  <g>
    <!-- Left luminous facet of the Ichor droplet -->
    <path d="M 256 124
             C 234 168, 184 226, 184 284
             C 184 328, 216 360, 256 360
             L 256 124 Z"
          fill="url(#dropLeft)"/>

    <!-- Right deep molten-bronze facet of the Ichor droplet -->
    <path d="M 256 124
             C 278 168, 328 226, 328 284
             C 328 328, 296 360, 256 360
             L 256 124 Z"
          fill="url(#dropRight)"/>

    <!-- Inner dark obsidian negative-space slit + suspended diamond core (the "I" of Ichor) -->
    <path d="M 256 170
             L 292 268
             L 256 336
             L 220 268 Z"
          fill="#07060B" stroke="#F8D26E" stroke-width="1.35"/>

    <!-- Suspended inner pure liquid-gold core diamond -->
    <polygon points="256,196 277,266 256,314 235,266" fill="url(#corePrism)"/>
    <!-- Razor right-half shadow facet on inner diamond for 3D gem depth -->
    <polygon points="256,196 277,266 256,314" fill="#9E5B08" opacity="0.48"/>
    <!-- Specular liquid-gold highlight crest on top-left -->
    <polygon points="256,196 235,266 247,262 256,216" fill="#FFFDF4" opacity="0.90"/>

    <!-- Crown micro-star at apex of the drop -->
    <polygon points="256,112 260,124 256,136 252,124" fill="#FFF6D6"/>

    <!-- Outer razor rim on the golden droplet -->
    <path d="M 256 124
             C 278 168, 328 226, 328 284
             C 328 328, 296 360, 256 360
             C 216 360, 184 328, 184 284
             C 184 226, 234 168, 256 124 Z"
          fill="none" stroke="url(#goldEdge)" stroke-width="1.8"/>
  </g>
  </g>
</svg>
"""


def build_logo_lockup_svg():
    # Embed the transparent mark inside a 1440x420 ultra-sleek obsidian banner lockup
    mark_inner = build_mark_svg(include_bg=False)
    # Strip outer <svg ...> and </svg> to nest cleanly via <g transform>
    start = mark_inner.index("<defs>")
    end = mark_inner.rindex("</svg>")
    body = mark_inner[start:end]

    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1440 420" width="1440" height="420">
  <defs>
    <radialGradient id="bannerVoid" cx="28%" cy="45%" r="78%">
      <stop offset="0%" stop-color="#18131E"/>
      <stop offset="48%" stop-color="#09080E"/>
      <stop offset="100%" stop-color="#040406"/>
    </radialGradient>
    <linearGradient id="wordGold" x1="0%" y1="0%" x2="100%" y2="100%">
      <stop offset="0%" stop-color="#FFF6D8"/>
      <stop offset="35%" stop-color="#F6C85A"/>
      <stop offset="72%" stop-color="#D48E1F"/>
      <stop offset="100%" stop-color="#FCE08E"/>
    </linearGradient>
    <linearGradient id="ruleGrad" x1="0%" y1="0%" x2="100%" y2="0%">
      <stop offset="0%" stop-color="#F5C451" stop-opacity="0.9"/>
      <stop offset="55%" stop-color="#9A6B1C" stop-opacity="0.45"/>
      <stop offset="100%" stop-color="#9A6B1C" stop-opacity="0"/>
    </linearGradient>
  </defs>

  <rect width="1440" height="420" rx="28" fill="url(#bannerVoid)"/>
  <rect x="1.5" y="1.5" width="1437" height="417" rx="26.5" fill="none" stroke="#F2BD49" stroke-opacity="0.22" stroke-width="1.5"/>

  <!-- Subtle architectural grid lines -->
  <g stroke="#EAB443" stroke-opacity="0.045" stroke-width="1">
    <line x1="0" y1="84" x2="1440" y2="84"/>
    <line x1="0" y1="336" x2="1440" y2="336"/>
    <line x1="420" y1="0" x2="420" y2="420"/>
    <line x1="1368" y1="0" x2="1368" y2="420"/>
  </g>

  <!-- Nested Geometric Octagon + Molten-Gold Drop Mark -->
  <svg x="54" y="28" width="364" height="364" viewBox="0 0 512 512">
    {body}
  </svg>

  <!-- Typography Lockup -->
  <g transform="translate(468, 0)">
    <text x="0" y="136" font-family="'SF Mono', 'JetBrains Mono', ui-monospace, monospace"
          font-size="16" font-weight="600" letter-spacing="6.5" fill="#C99A3B" opacity="0.92">
      SYSTEMS LANGUAGE · v0.1.0 · STAGE-1 == STAGE-2
    </text>

    <text x="-4" y="246" font-family="'Cinzel', 'Didot', 'Bodoni 72', 'Optima', Georgia, serif"
          font-size="122" font-weight="700" letter-spacing="26" fill="url(#wordGold)">
      ICHOR
    </text>

    <rect x="0" y="274" width="904" height="1.5" fill="url(#ruleGrad)"/>

    <text x="0" y="314" font-family="'SF Mono', 'JetBrains Mono', ui-monospace, monospace"
          font-size="18" font-weight="500" letter-spacing="3.2" fill="#B7B0C4">
      ZERO-GC · OCTAGON DBM PROOFS · ALGEBRAIC EFFECTS · LLVM &amp; WASM32
    </text>
  </g>
</svg>
"""


def main():
    mark_bg = build_mark_svg(include_bg=True)
    mark_transparent = build_mark_svg(include_bg=False)
    lockup = build_logo_lockup_svg()

    (ASSETS / "ichor-mark.svg").write_text(mark_bg)
    (ASSETS / "ichor-mark-transparent.svg").write_text(mark_transparent)
    (ASSETS / "ichor-logo.svg").write_text(lockup)
    (SITE / "ichor-mark.svg").write_text(mark_bg)
    (SITE / "favicon.svg").write_text(mark_bg)
    print("Generated SVG logo assets in assets/ and site/")


if __name__ == "__main__":
    main()
