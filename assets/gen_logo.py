#!/usr/bin/env python3
"""Generate the EXQUISITE ULTRA-MINIMAL NOCTURNAL ICHOR (ἰχώρ) Logo Suite.

Strictly aligned with the @BreezeChai midnight neo-noir 35mm cinema aesthetic:
  - Void Midnight Obsidian: #05070E
  - Moonlit Silver-White:   #E4ECFF
  - Electric Midnight Blue: #4A6FFF
  - Solitary Amber Ichor:   #F2A83B

Design thesis — ONLY 3 RAZOR-TAPERED PRIMITIVES (ZERO gradients, ZERO clutter):
  Two interlocking, razor-tapered asymmetric arcs (moonlit silver rising on the
  left, electric midnight cobalt descending on the right) carve an unmistakable
  negative-space vertical 'I' and droplet chamber — cradling one solitary,
  suspended spark of molten amber-gold Ichor at the exact golden-ratio focus.
"""

from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / "assets"
SITE = ROOT / "site"
ASSETS.mkdir(exist_ok=True)
SITE.mkdir(exist_ok=True)

OBSIDIAN = "#05070E"
SILVER   = "#E4ECFF"
COBALT   = "#4A6FFF"
AMBER    = "#F2A83B"
HAIRLINE = "#182138"
MUTED    = "#7B8AA8"


def build_mark_svg(include_bg=True):
    bg = f'  <rect width="512" height="512" fill="{OBSIDIAN}"/>\n' if include_bg else ""
    # 3 razor-tapered geometric paths ONLY:
    # 1. Left moonlit tapered blade-arc: razor point at (256, 62), swells cleanly on the left flank,
    #    tapers sharply to a crisp cut at (204, 386) — forms the left silhouette of a drop & 'I'.
    # 2. Right electric-cobalt tapered blade-arc: 180-degree rotational mirror!
    #    Razor point at (256, 450), swells cleanly on the right flank, crisp cut at (308, 126).
    #    The interlocking negative space between them forms a luminous calligraphic 'I' aperture!
    # 3. Single razor-faceted molten amber-gold Ichor core suspended at exact optical center (256, 256).
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512">
{bg}  <!-- 1. Ascending Moonlit Silver Blade (razor-tapered apex -> crescent flank) -->
  <path d="M 256 64 C 154 148 122 254 168 358 C 180 384 198 404 222 418 C 194 374 186 318 196 254 C 206 188 228 124 256 64 Z" fill="{SILVER}"/>

  <!-- 2. Descending Electric-Cobalt Counter-Blade (180-deg rotational symmetry) -->
  <path d="M 256 448 C 358 364 390 258 344 154 C 332 128 314 108 290 94 C 318 138 326 194 316 258 C 306 324 284 388 256 448 Z" fill="{COBALT}"/>

  <!-- 3. Solitary Suspended Molten-Amber ICHOR Drop (golden focal flame in midnight blue) -->
  <path d="M 256 198 C 256 198 282 242 282 268 A 26 26 0 1 1 230 268 C 230 242 256 198 256 198 Z" fill="{AMBER}"/>
</svg>
"""


def build_logo_lockup_svg():
    mark_inner = build_mark_svg(include_bg=False)
    body = "\n".join(mark_inner.splitlines()[1:-1])
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1440 380" width="1440" height="380">
  <rect width="1440" height="380" fill="{OBSIDIAN}"/>
  <rect x="16" y="16" width="1408" height="348" fill="none" stroke="{HAIRLINE}" stroke-width="1.5"/>

  <!-- Exquisite 3-Path Nocturnal Ichor Mark -->
  <svg x="96" y="64" width="252" height="252" viewBox="0 0 512 512">
{body}
  </svg>

  <!-- Razor-thin midnight divider -->
  <line x1="398" y1="88" x2="398" y2="292" stroke="{HAIRLINE}" stroke-width="1.5"/>

  <!-- Editorial Cinema Wordmark -->
  <text x="456" y="208" font-family="'Cormorant Garamond', 'Didot', 'Bodoni MT', Georgia, serif"
        font-size="136" font-weight="500" letter-spacing="38" fill="{SILVER}">
    ICHOR
  </text>

  <!-- Solitary Amber Accent + Quiet Technical Telemetry -->
  <rect x="460" y="250" width="36" height="2.5" fill="{AMBER}"/>
  <text x="514" y="257" font-family="'IBM Plex Mono', 'SF Mono', ui-monospace, monospace"
        font-size="16" font-weight="500" letter-spacing="4.2" fill="{MUTED}">
    100% PURE ICHOR  ·  0% GO · 0% C  ·  ICHORLANG.ORG
  </text>
</svg>
"""


def main():
    mark_bg = build_mark_svg(include_bg=True)
    mark_tr = build_mark_svg(include_bg=False)
    lockup  = build_logo_lockup_svg()

    (ASSETS / "ichor-mark.svg").write_text(mark_bg)
    (ASSETS / "ichor-mark-transparent.svg").write_text(mark_tr)
    (ASSETS / "ichor-logo.svg").write_text(lockup)
    (SITE / "ichor-mark.svg").write_text(mark_bg)
    (SITE / "ichor-mark-transparent.svg").write_text(mark_tr)
    (SITE / "favicon.svg").write_text(mark_bg)
    print("Generated EXQUISITE RAZOR-TAPERED NOCTURNAL Ichor logo suite.")


if __name__ == "__main__":
    main()
