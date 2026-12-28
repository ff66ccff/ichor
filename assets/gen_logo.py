#!/usr/bin/env python3
"""Generate ZERO-GRADIENT, pure flat-vector Ichor (ἰχώρ) logos & brand marks.

Strict design discipline:
  - ZERO linear-gradients, ZERO radial-gradients, ZERO Gaussian glow filters.
  - Pure matte obsidian (#08080A), solid Ichor gold (#E5B64B), crisp bone alabaster (#F4F2EC).
  - Concept: Ichor (ἰχώρ) — ethereal golden lifeblood flowing through divine vessels:
    two calligraphic arterial vessel-ribbons cradling a rising weightless drop cleft
    by an obsidian negative-space fissure ('I'), crowned by a detached rising micro-drop.
"""

from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / "assets"
SITE = ROOT / "site"
ASSETS.mkdir(exist_ok=True)
SITE.mkdir(exist_ok=True)

GOLD = "#E5B64B"
GOLD_DIM = "#8C6E2B"
BONE = "#F4F2EC"
VOID = "#08080A"
HAIRLINE = "#24242A"


def build_mark_svg(include_bg=True):
    bg = (
        f'  <rect width="512" height="512" rx="96" fill="{VOID}"/>\n'
        f'  <rect x="1" y="1" width="510" height="510" rx="95" fill="none" stroke="{HAIRLINE}" stroke-width="2"/>\n'
        if include_bg
        else ""
    )

    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512">
{bg}  <!-- Detached rising antigravity micro-drop of pure Ichor -->
  <path d="M 256 54
           C 262 67, 268 78, 268 87
           C 268 94.5, 262.6 100, 256 100
           C 249.4 100, 244 94.5, 244 87
           C 244 78, 250 67, 256 54 Z"
        fill="{BONE}"/>

  <!-- Left Divine Arterial Current: sweeps from apex down around the left cradling the drop -->
  <path d="M 234 114
           C 192 162, 128 224, 128 304
           C 128 378, 182 430, 256 432
           C 292 433, 326 420, 352 398
           C 320 412, 288 416, 256 414
           C 196 410, 152 364, 152 302
           C 152 232, 206 168, 234 114 Z"
        fill="{GOLD}"/>

  <!-- Right Divine Arterial Current: counter-sweeps gracefully from upper-right to lower-right -->
  <path d="M 278 114
           C 306 168, 360 232, 360 302
           C 360 338, 346 368, 322 388
           C 358 368, 384 334, 384 294
           C 384 222, 320 162, 278 114 Z"
        fill="{GOLD_DIM}"/>

  <!-- Central Sculpted Ichor Droplet (pure flat matte gold) -->
  <path d="M 256 128
           C 282 182, 326 234, 326 294
           C 326 344, 294 378, 256 378
           C 218 378, 186 344, 186 294
           C 186 234, 230 182, 256 128 Z"
        fill="{GOLD}"/>

  <!-- Razor-sharp obsidian negative-space arterial fissure (stylized 'I' of Ichor) -->
  <path d="M 256 178
           C 268 218, 284 256, 282 292
           C 280 322, 268 344, 256 356
           C 244 344, 232 322, 230 292
           C 228 256, 244 218, 256 178 Z"
        fill="{VOID}"/>

  <!-- Suspended Bone-White Divine Core Needle inside the obsidian fissure -->
  <path d="M 256 220
           C 262 246, 267 270, 266 292
           C 265 308, 261 320, 256 328
           C 251 320, 247 308, 246 292
           C 245 270, 250 246, 256 220 Z"
        fill="{BONE}"/>
</svg>
"""


def build_logo_lockup_svg():
    mark_inner = build_mark_svg(include_bg=False)
    lines = mark_inner.splitlines()[1:-1]
    body = "\n".join(lines)

    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1440 400" width="1440" height="400">
  <rect width="1440" height="400" fill="{VOID}"/>
  <rect x="1" y="1" width="1438" height="398" fill="none" stroke="{HAIRLINE}" stroke-width="2"/>

  <!-- Pure Swiss vertical architectural divider -->
  <line x1="400" y1="0" x2="400" y2="400" stroke="{HAIRLINE}" stroke-width="1"/>
  <line x1="400" y1="274" x2="1440" y2="274" stroke="{HAIRLINE}" stroke-width="1"/>

  <!-- Pure Flat Ichor Mark -->
  <svg x="46" y="24" width="308" height="352" viewBox="0 0 512 512">
{body}
  </svg>

  <!-- Pure Flat Typographic Lockup -->
  <g transform="translate(456, 0)">
    <text x="0" y="114" font-family="'JetBrains Mono', 'SF Mono', ui-monospace, monospace"
          font-size="15" font-weight="600" letter-spacing="5.2" fill="{GOLD}">
      ἰχώρ  /  ZERO-GC SYSTEMS LANGUAGE  /  v0.1.0
    </text>

    <text x="-4" y="232" font-family="'Cinzel', 'Didot', 'Bodoni 72', Georgia, serif"
          font-size="122" font-weight="700" letter-spacing="26" fill="{BONE}">
      ICHOR
    </text>

    <text x="0" y="328" font-family="'JetBrains Mono', 'SF Mono', ui-monospace, monospace"
          font-size="16" font-weight="500" letter-spacing="2.8" fill="#8C8A94">
      100% SELF-HOSTED (STAGE-1 == STAGE-2)  ·  OCTAGON DBM  ·  ALGEBRAIC EFFECTS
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
    (SITE / "ichor-mark-transparent.svg").write_text(mark_transparent)
    (SITE / "favicon.svg").write_text(mark_bg)
    print("Generated ZERO-GRADIENT flat-vector Ichor logo assets.")


if __name__ == "__main__":
    main()
