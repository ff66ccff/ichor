#!/usr/bin/env python3
"""Generate HIGH-CRAFT SOVIET CONSTRUCTIVIST / SUPREMATIST Ichor (ἰχώρ) logos.

Inspired by El Lissitzky (1919), Alexander Rodchenko, Kazimir Malevich, and
VKhUTEMAS / Soviet Space Program scientific-brutalist graphic monuments:
  - ZERO gradients, ZERO blurs, ZERO rounded corners (0px radius).
  - Palette: Matte Carbon (#121110), Archival Concrete Cream (#E9E2D0),
    Constructivist Vermilion (#C8281E), Matte Ichor Ochre-Gold (#D49F2A).
  - Visual thesis: A monumental Suprematist circle pierced at 45° by a sharp
    Constructivist vermilion wedge, fracturing the center into a luminous
    ochre-gold vertical Ichor vein ('I') suspended in geometric tension.
"""

from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / "assets"
SITE = ROOT / "site"
ASSETS.mkdir(exist_ok=True)
SITE.mkdir(exist_ok=True)

CARBON = "#121110"
CREAM = "#E9E2D0"
RED = "#C8281E"
OCHRE = "#D49F2A"
STEEL = "#2B2926"


def build_mark_svg(include_bg=True):
    bg = (
        f'  <rect width="512" height="512" fill="{CARBON}"/>\n'
        f'  <rect x="14" y="14" width="484" height="484" fill="none" stroke="{CREAM}" stroke-width="4"/>\n'
        f'  <rect x="26" y="26" width="460" height="460" fill="none" stroke="{STEEL}" stroke-width="1.5"/>\n'
        if include_bg
        else ""
    )

    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512">
{bg}  <!-- Architectural Constructivist datum axes (VKhUTEMAS drafting grid) -->
  <line x1="256" y1="36" x2="256" y2="476" stroke="{STEEL}" stroke-width="2"/>
  <line x1="36" y1="256" x2="476" y2="256" stroke="{STEEL}" stroke-width="2"/>

  <!-- Monumental Suprematist Celestial Circle (Formal Proof Sphere) -->
  <circle cx="282" cy="236" r="154" fill="{CREAM}"/>

  <!-- Asymmetric Carbon Counter-Arc carving geometric tension into upper-right sphere -->
  <path d="M 282 79 A 157 157 0 0 1 439 236 L 372 236 A 90 90 0 0 0 282 146 Z" fill="{CARBON}"/>

  <!-- El Lissitzky 45-degree Constructivist Vermilion Wedge piercing the sphere -->
  <polygon points="58,448 274,232 236,194 58,348" fill="{RED}"/>
  <!-- Sharp secondary red counter-blade extending past center (dynamic vector thrust) -->
  <polygon points="274,232 394,112 372,112 260,218" fill="{RED}"/>

  <!-- Heavy Matte-Carbon Structural Bar (Rodchenko counterweight) -->
  <rect x="58" y="218" width="118" height="24" fill="{CARBON}"/>
  <rect x="58" y="218" width="118" height="24" fill="none" stroke="{CREAM}" stroke-width="3"/>
  <rect x="330" y="346" width="118" height="20" fill="{CREAM}"/>
  <rect x="330" y="376" width="76" height="10" fill="{RED}"/>

  <!-- Central Fractured Chamber: Pure Carbon Diamond Housing the Divine Ichor Vein -->
  <polygon points="256,144 334,256 256,368 178,256" fill="{CARBON}"/>

  <!-- Pure Matte Ochre-Gold ICHOR Vertical Vein ('I' / Divine Lifeblood released at the fracture) -->
  <polygon points="256,168 292,256 256,344 220,256" fill="{OCHRE}"/>
  <!-- Razor black center needle splitting the golden Ichor core -->
  <rect x="252" y="198" width="8" height="116" fill="{CARBON}"/>
  <!-- Pure Cream zenith spark above the core -->
  <rect x="248" y="120" width="16" height="16" fill="{OCHRE}"/>

  <!-- Precision Suprematist corner registration marks -->
  <rect x="58" y="58" width="28" height="28" fill="{RED}"/>
  <rect x="94" y="58" width="10" height="28" fill="{CREAM}"/>
</svg>
"""


def build_logo_lockup_svg():
    mark_inner = build_mark_svg(include_bg=False)
    lines = mark_inner.splitlines()[1:-1]
    body = "\n".join(lines)

    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1440 420" width="1440" height="420">
  <!-- Archival Concrete Cream & Carbon Black Constructivist Poster Lockup -->
  <rect width="1440" height="420" fill="{CARBON}"/>
  <rect x="10" y="10" width="1420" height="400" fill="none" stroke="{CREAM}" stroke-width="4"/>

  <!-- Left Monumental Emblem Block -->
  <rect x="10" y="10" width="400" height="400" fill="{CARBON}"/>
  <line x1="410" y1="10" x2="410" y2="410" stroke="{CREAM}" stroke-width="4"/>

  <!-- Top Signal-Red Constructivist Header Stripe -->
  <rect x="410" y="10" width="1020" height="62" fill="{RED}"/>
  <text x="444" y="49" font-family="'IBM Plex Mono', 'JetBrains Mono', 'SF Mono', monospace"
        font-size="18" font-weight="700" letter-spacing="4.5" fill="{CREAM}">
    СИСТЕМА № 01  //  ICHORLANG.ORG  //  0% GO  ·  0% C  ·  0% RUST
  </text>

  <!-- Right-bottom Archival Cream Specification Band -->
  <rect x="410" y="328" width="1020" height="82" fill="{CREAM}"/>
  <line x1="410" y1="328" x2="1430" y2="328" stroke="{CARBON}" stroke-width="4"/>
  <text x="444" y="377" font-family="'IBM Plex Mono', 'JetBrains Mono', 'SF Mono', monospace"
        font-size="16" font-weight="700" letter-spacing="2.4" fill="{CARBON}">
    PURE ICHOR COMPILER + RUNTIME  ·  STAGE-1 == STAGE-2  ·  LLVM + 398B WASM32
  </text>

  <!-- Constructivist Mark -->
  <svg x="32" y="32" width="356" height="356" viewBox="0 0 512 512">
{body}
  </svg>

  <!-- Bold Industrial Constructivist Wordmark -->
  <text x="440" y="256" font-family="'Impact', 'Arial Narrow', 'Oswald', 'Helvetica Neue', sans-serif"
        font-size="168" font-weight="900" letter-spacing="26" fill="{CREAM}">
    ICHOR
  </text>
  <!-- Accent Ochre-Gold Block Stamp -->
  <rect x="1290" y="114" width="96" height="148" fill="{OCHRE}"/>
  <text x="1338" y="176" text-anchor="middle" font-family="'IBM Plex Mono', 'JetBrains Mono', monospace"
        font-size="28" font-weight="700" fill="{CARBON}">
    v0.1
  </text>
  <line x1="1306" y1="196" x2="1370" y2="196" stroke="{CARBON}" stroke-width="3"/>
  <text x="1338" y="232" text-anchor="middle" font-family="'IBM Plex Mono', 'JetBrains Mono', monospace"
        font-size="22" font-weight="700" fill="{CARBON}">
    8/8
  </text>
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
    (SITE / "ichor-mark-transparent.svg").write_text(mark_transparent)
    (SITE / "favicon.svg").write_text(mark_bg)
    print("Generated HIGH-CRAFT SOVIET CONSTRUCTIVIST Ichor logo assets.")


if __name__ == "__main__":
    main()
