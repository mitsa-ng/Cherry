#!/usr/bin/env python3
"""Draw Cherry's own Story Gacha pictures: data/storygacha/src/*.svg and the PNGs next to them.

Usage (from the repo root):
  python3 scripts/render-storygacha.py [--rsvg PATH]

Cherry-made art, not the game's (data/storygacha.json says so): flat vector scenes of "The Lantern Moth Tea House"
built from the shapes below, seeded so a re-run writes the same files. Scenes are 640x1380 (the size of the client's
storygacha_story_default.png, the story background); the banner is 640x640 (storygacha_list_thum_sample.png).
The lower third of every scene stays calm: the client lays its text box over it. Needs rsvg-convert (librsvg).
"""

import argparse
import base64
import pathlib
import random
import subprocess

ROOT = pathlib.Path(__file__).resolve().parent.parent
OUT = ROOT / "data" / "storygacha"
SRC = OUT / "src"
W, H = 640, 1380


def svg(w, h, body, defs=""):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}">'
            f"<defs>{defs}</defs>{body}</svg>")


def grad(gid, stops, x2=0, y2=1):
    s = "".join(f'<stop offset="{o}" stop-color="{c}"/>' for o, c in stops)
    return f'<linearGradient id="{gid}" x1="0" y1="0" x2="{x2}" y2="{y2}">{s}</linearGradient>'


GLOW = ('<radialGradient id="glow"><stop offset="0" stop-color="#fff6c2" stop-opacity="0.95"/>'
        '<stop offset="0.45" stop-color="#ffd86b" stop-opacity="0.45"/><stop offset="1" stop-color="#ffd86b" stop-opacity="0"/></radialGradient>'
        '<radialGradient id="bluglow"><stop offset="0" stop-color="#bff7ff" stop-opacity="0.9"/>'
        '<stop offset="0.5" stop-color="#7fe0f0" stop-opacity="0.35"/><stop offset="1" stop-color="#7fe0f0" stop-opacity="0"/></radialGradient>'
        '<radialGradient id="moonglow"><stop offset="0" stop-color="#fffbe6" stop-opacity="0.8"/>'
        '<stop offset="1" stop-color="#fffbe6" stop-opacity="0"/></radialGradient>')


def sky(top, mid, bottom):
    return grad("sky", [(0, top), (0.55, mid), (1, bottom)]), f'<rect width="{W}" height="{H}" fill="url(#sky)"/>'


def stars(seed, n, ymax=620, color="#fff7d6"):
    r = random.Random(seed)
    out = []
    for _ in range(n):
        x, y, s = r.uniform(10, W - 10), r.uniform(10, ymax), r.choice([1.3, 1.8, 2.4, 3.2])
        out.append(f'<circle cx="{x:.0f}" cy="{y:.0f}" r="{s}" fill="{color}" opacity="{r.uniform(.5, 1):.2f}"/>')
    return "".join(out)


def moon(x, y, r):
    return (f'<circle cx="{x}" cy="{y}" r="{r * 2.6}" fill="url(#moonglow)"/>'
            f'<circle cx="{x}" cy="{y}" r="{r}" fill="#fff8dc"/>'
            f'<circle cx="{x - r * .35}" cy="{y - r * .2}" r="{r * .22}" fill="#f1e4b8" opacity=".7"/>'
            f'<circle cx="{x + r * .3}" cy="{y + r * .35}" r="{r * .15}" fill="#f1e4b8" opacity=".7"/>')


def hill(y, color, amp=60, seed=1, base=H):
    r = random.Random(seed)
    pts = [(0, y)]
    x = 0
    while x < W:
        x += r.uniform(110, 190)
        pts.append((min(x, W), y - r.uniform(-amp, amp)))
    d = f"M0,{base} L0,{y} "
    for (x0, y0), (x1, y1) in zip(pts, pts[1:]):
        mx = (x0 + x1) / 2
        d += f"C{mx:.0f},{y0:.0f} {mx:.0f},{y1:.0f} {x1:.0f},{y1:.0f} "
    d += f"L{W},{base} Z"
    return f'<path d="{d}" fill="{color}"/>'


def tree(x, y, s, trunk="#4b3a3a", leaf="#2f5d50", leaf2="#3f7a63"):
    return (f'<g transform="translate({x},{y}) scale({s})">'
            f'<rect x="-9" y="-10" width="18" height="70" rx="6" fill="{trunk}"/>'
            f'<circle cx="0" cy="-48" r="56" fill="{leaf}"/><circle cx="-34" cy="-22" r="38" fill="{leaf}"/>'
            f'<circle cx="34" cy="-24" r="40" fill="{leaf}"/><circle cx="-12" cy="-62" r="30" fill="{leaf2}" opacity=".8"/></g>')


def mushroom(x, y, s, cap="#ff9fb8", glow=True):
    g = f'<circle cx="{x}" cy="{y - 18 * s}" r="{54 * s}" fill="url(#bluglow)"/>' if glow else ""
    return (g + f'<g transform="translate({x},{y}) scale({s})"><rect x="-8" y="-22" width="16" height="24" rx="6" fill="#fbf0e0"/>'
            f'<path d="M-30,-20 C-30,-58 30,-58 30,-20 Z" fill="{cap}"/>'
            f'<circle cx="-12" cy="-34" r="5" fill="#fff" opacity=".85"/><circle cx="10" cy="-40" r="4" fill="#fff" opacity=".85"/>'
            f'<circle cx="16" cy="-27" r="3" fill="#fff" opacity=".85"/></g>')


def lantern(x, y, s=1.0, color="#ffb347"):
    return (f'<circle cx="{x}" cy="{y}" r="{46 * s}" fill="url(#glow)"/>'
            f'<g transform="translate({x},{y}) scale({s})"><rect x="-2" y="-34" width="4" height="14" fill="#6b4a3a"/>'
            f'<ellipse cx="0" cy="0" rx="18" ry="22" fill="{color}"/><ellipse cx="0" cy="0" rx="9" ry="22" fill="#ffd77a" opacity=".7"/>'
            f'<rect x="-10" y="-23" width="20" height="5" rx="2" fill="#6b4a3a"/><rect x="-10" y="18" width="20" height="5" rx="2" fill="#6b4a3a"/></g>')


def string_lights(x0, y0, x1, y1, n, sag=26, seed=3):
    r = random.Random(seed)
    out = [f'<path d="M{x0},{y0} Q{(x0 + x1) / 2},{(y0 + y1) / 2 + sag * 2} {x1},{y1}" fill="none" stroke="#5b4636" stroke-width="3"/>']
    for i in range(1, n + 1):
        t = i / (n + 1)
        x = (1 - t) ** 2 * x0 + 2 * t * (1 - t) * (x0 + x1) / 2 + t * t * x1
        y = (1 - t) ** 2 * y0 + 2 * t * (1 - t) * ((y0 + y1) / 2 + sag * 2) + t * t * y1
        out.append(lantern(round(x), round(y + 22), r.uniform(.5, .7), r.choice(["#ffb347", "#ff8f6b", "#ffd36b"])))
    return "".join(out)


def moth(x, y, s=1.0, flip=1, glow=True):
    g = f'<circle cx="{x}" cy="{y}" r="{90 * s}" fill="url(#glow)"/>' if glow else ""
    return (g + f'<g transform="translate({x},{y}) scale({s * flip},{s})">'
            '<path d="M0,-6 C-70,-60 -96,-6 -62,34 C-40,52 -14,28 0,10 Z" fill="#fff3b0"/>'
            '<path d="M0,-6 C70,-60 96,-6 62,34 C40,52 14,28 0,10 Z" fill="#fff3b0"/>'
            '<path d="M-4,8 C-40,28 -50,60 -30,70 C-14,66 -6,40 0,14 Z" fill="#ffe27a"/>'
            '<path d="M4,8 C40,28 50,60 30,70 C14,66 6,40 0,14 Z" fill="#ffe27a"/>'
            '<circle cx="-46" cy="-4" r="9" fill="#ffb347" opacity=".8"/><circle cx="46" cy="-4" r="9" fill="#ffb347" opacity=".8"/>'
            '<ellipse cx="0" cy="12" rx="9" ry="26" fill="#b98a4a"/><circle cx="0" cy="-18" r="10" fill="#b98a4a"/>'
            '<path d="M-3,-26 C-12,-48 -22,-50 -26,-46 M3,-26 C12,-48 22,-50 26,-46" fill="none" stroke="#b98a4a" stroke-width="3" stroke-linecap="round"/>'
            '<circle cx="-4" cy="-19" r="2.2" fill="#3b2a24"/><circle cx="4" cy="-19" r="2.2" fill="#3b2a24"/></g>')


def teahouse(x, y, s=1.0, lit=True, smoke=True):
    win = "#ffd36b" if lit else "#8aa0b8"
    glow = f'<circle cx="{x}" cy="{y - 70 * s}" r="{210 * s}" fill="url(#glow)" opacity=".55"/>' if lit else ""
    sm = ""
    if smoke:
        sm = "".join(f'<circle cx="{x + 74 * s + i * 12 * s}" cy="{y - 230 * s - i * 44 * s}" r="{(14 + i * 5) * s}" fill="#f4eef0" opacity="{.55 - i * .12:.2f}"/>'
                     for i in range(4))
    return (glow + f'<g transform="translate({x},{y}) scale({s})">'
            '<rect x="62" y="-210" width="34" height="80" rx="4" fill="#7a5a4a"/>'
            '<ellipse cx="0" cy="-10" rx="170" ry="26" fill="#2a2038" opacity=".35"/>'
            '<rect x="-140" y="-130" width="280" height="130" rx="22" fill="#f6dfc0"/>'
            '<path d="M-176,-120 C-176,-230 -60,-250 0,-250 C60,-250 176,-230 176,-120 Z" fill="#d6665b"/>'
            '<path d="M-176,-120 C-120,-96 -60,-112 0,-112 C60,-112 120,-96 176,-120 L176,-132 L-176,-132 Z" fill="#b9473f"/>'
            '<circle cx="0" cy="-196" r="14" fill="#fbe9c8"/>'
            f'<rect x="-92" y="-98" width="60" height="58" rx="10" fill="{win}"/><rect x="-92" y="-98" width="60" height="58" rx="10" fill="none" stroke="#7a5a4a" stroke-width="5"/>'
            f'<line x1="-62" y1="-98" x2="-62" y2="-40" stroke="#7a5a4a" stroke-width="4"/>'
            f'<rect x="32" y="-98" width="60" height="58" rx="10" fill="{win}"/><rect x="32" y="-98" width="60" height="58" rx="10" fill="none" stroke="#7a5a4a" stroke-width="5"/>'
            f'<line x1="62" y1="-98" x2="62" y2="-40" stroke="#7a5a4a" stroke-width="4"/>'
            '<path d="M-26,0 L-26,-70 C-26,-100 26,-100 26,-70 L26,0 Z" fill="#8b5e4a"/>'
            '<circle cx="14" cy="-38" r="4" fill="#ffd36b"/>'
            '<rect x="-34" y="-8" width="68" height="10" rx="4" fill="#c9a37f"/></g>' + sm)


def pond(cx, cy, rx, ry, tint="#3b5f8f"):
    return (f'<ellipse cx="{cx}" cy="{cy}" rx="{rx}" ry="{ry}" fill="{tint}"/>'
            f'<ellipse cx="{cx}" cy="{cy}" rx="{rx * .88}" ry="{ry * .8}" fill="#4d78ad" opacity=".55"/>'
            f'<ellipse cx="{cx - rx * .25}" cy="{cy - ry * .2}" rx="{rx * .3}" ry="{ry * .12}" fill="#fff" opacity=".18"/>')


def flower(x, y, s, color="#ffd1dc", center="#ffd36b"):
    petals = "".join(f'<circle cx="{14 * __import__("math").cos(a * 1.2566):.1f}" cy="{14 * __import__("math").sin(a * 1.2566):.1f}" r="9" fill="{color}"/>' for a in range(5))
    return (f'<g transform="translate({x},{y}) scale({s})"><rect x="-1.5" y="6" width="3" height="40" fill="#4e8f5a"/>{petals}'
            f'<circle r="7" fill="{center}"/></g>')


def keeper(x, y, s=1.0):
    """The tea house keeper, Granny Yuzu: a round citrus-coloured spirit with small ears, an apron and a ladle."""
    return (f'<g transform="translate({x},{y}) scale({s})">'
            '<ellipse cx="0" cy="8" rx="84" ry="14" fill="#2a2038" opacity=".3"/>'
            '<ellipse cx="0" cy="-70" rx="78" ry="82" fill="#ffc94d"/>'
            '<path d="M-46,-136 L-34,-176 L-12,-142 Z" fill="#ffc94d"/><path d="M46,-136 L34,-176 L12,-142 Z" fill="#ffc94d"/>'
            '<path d="M-40,-142 L-33,-164 L-20,-145 Z" fill="#ff9aa2"/><path d="M40,-142 L33,-164 L20,-145 Z" fill="#ff9aa2"/>'
            '<path d="M-60,-60 Q0,-20 60,-60 L66,2 L-66,2 Z" fill="#fff6e8"/>'
            '<path d="M-60,-60 Q0,-20 60,-60" fill="none" stroke="#e8c9a0" stroke-width="3"/>'
            '<circle cx="-26" cy="-92" r="7" fill="#3b2a24"/><circle cx="26" cy="-92" r="7" fill="#3b2a24"/>'
            '<circle cx="-24" cy="-94" r="2.4" fill="#fff"/><circle cx="28" cy="-94" r="2.4" fill="#fff"/>'
            '<ellipse cx="-44" cy="-76" rx="11" ry="7" fill="#ff9aa2" opacity=".7"/><ellipse cx="44" cy="-76" rx="11" ry="7" fill="#ff9aa2" opacity=".7"/>'
            '<path d="M-10,-78 Q0,-68 10,-78" fill="none" stroke="#3b2a24" stroke-width="3" stroke-linecap="round"/>'
            '<ellipse cx="-80" cy="-38" rx="14" ry="12" fill="#ffc94d"/><ellipse cx="80" cy="-38" rx="14" ry="12" fill="#ffc94d"/></g>')


def teapot(x, y, s=1.0, steam=True):
    st = ""
    if steam:
        st = "".join(f'<path d="M{x - 10 + i * 14},{y - 70 * s} q-12,-24 0,-44 q12,-20 0,-40" fill="none" stroke="#fff" stroke-width="{5 * s}" opacity=".5" stroke-linecap="round"/>' for i in range(3))
    return (st + f'<g transform="translate({x},{y}) scale({s})"><ellipse cx="0" cy="-30" rx="46" ry="38" fill="#7fc4b5"/>'
            '<rect x="-20" y="-72" width="40" height="10" rx="5" fill="#5da595"/><circle cx="0" cy="-78" r="7" fill="#5da595"/>'
            '<path d="M44,-40 C76,-56 78,-24 50,-16" fill="none" stroke="#7fc4b5" stroke-width="9" stroke-linecap="round"/>'
            '<path d="M-44,-30 C-70,-34 -78,-62 -56,-58" fill="none" stroke="#7fc4b5" stroke-width="8" stroke-linecap="round"/>'
            '<path d="M-46,-18 C-22,-4 22,-4 46,-18" fill="none" stroke="#5da595" stroke-width="4"/></g>')


def cup(x, y, s=1.0, color="#ffe9d2"):
    return (f'<g transform="translate({x},{y}) scale({s})"><path d="M-26,-30 L26,-30 C24,0 14,10 0,10 C-14,10 -24,0 -26,-30 Z" fill="{color}"/>'
            '<ellipse cx="0" cy="-30" rx="26" ry="7" fill="#c98f5a"/><path d="M26,-24 C44,-26 42,-6 22,-6" fill="none" stroke="#ffe9d2" stroke-width="6"/></g>')


def bun(x, y, s=1.0):
    return (f'<g transform="translate({x},{y}) scale({s})"><ellipse cx="0" cy="-20" rx="42" ry="30" fill="#f5c98a"/>'
            '<ellipse cx="0" cy="-30" rx="30" ry="16" fill="#f9dcae"/><path d="M-12,-38 q12,-10 24,0" fill="none" stroke="#d9a35c" stroke-width="3" stroke-linecap="round"/>'
            '<ellipse cx="0" cy="-2" rx="42" ry="6" fill="#d9a35c" opacity=".5"/></g>')


def fireflies(seed, n, box):
    r = random.Random(seed)
    x0, y0, x1, y1 = box
    out = []
    for _ in range(n):
        x, y = r.uniform(x0, x1), r.uniform(y0, y1)
        out.append(f'<circle cx="{x:.0f}" cy="{y:.0f}" r="14" fill="url(#glow)" opacity=".8"/><circle cx="{x:.0f}" cy="{y:.0f}" r="3" fill="#fff6b0"/>')
    return "".join(out)


def path_road(color="#e8cfa4"):
    return (f'<path d="M250,{H} C300,1180 420,1120 390,1020 C370,950 300,930 330,860 L372,860 C340,930 430,960 456,1030 '
            f'C500,1130 430,1200 470,{H} Z" fill="{color}" opacity=".9"/>')


# ----- scenes -----

def scene_01():  # dusk path, the moth appears
    d, bg = sky("#35306b", "#9b5e8f", "#ffb59a")
    b = bg + stars(1, 40, 520) + moon(500, 260, 56)
    b += hill(800, "#6a4a7e", 70, 2) + hill(900, "#4d3b6e", 60, 3) + hill(1010, "#33475f", 50, 4)
    b += tree(110, 940, 1.0) + tree(560, 920, .85, leaf="#2a5348") + tree(40, 1010, 1.25, leaf="#24493f")
    b += hill(1120, "#2f5a4a", 30, 5) + path_road("#e3c79b")
    b += moth(330, 520, 1.05) + fireflies(11, 10, (60, 600, 600, 1000))
    b += flower(120, 1150, 1.0) + flower(520, 1170, 1.1, "#fff1a8") + flower(90, 1230, .8, "#ffd1dc")
    return svg(W, H, b, d + GLOW)


def scene_02():  # first view of the tea house
    d, bg = sky("#2b2a5e", "#7a5a96", "#f4a58a")
    b = bg + stars(2, 36, 460) + moon(120, 220, 48)
    b += hill(760, "#5c4a80", 60, 6) + hill(860, "#40406a", 50, 7)
    b += string_lights(40, 700, 600, 740, 5, 40, 21)
    b += tree(560, 900, .9, leaf="#264a42") + tree(70, 930, 1.0, leaf="#2a5348")
    b += hill(980, "#356650", 30, 8)
    b += hill(1130, "#2f5a4a", 24, 9) + path_road("#e3c79b")
    b += teahouse(320, 1000, 1.18)
    b += moth(150, 600, .7) + fireflies(12, 9, (40, 560, 600, 1000))
    b += flower(110, 1200, 1.0) + flower(560, 1210, 1.0, "#fff1a8")
    return svg(W, H, b, d + GLOW)


def scene_03():  # glowing mushroom wood
    d, bg = sky("#10253f", "#1d4a5a", "#2f6a62")
    b = bg + stars(3, 30, 300, "#d8f6ff")
    b += tree(80, 900, 1.5, leaf="#17413f", leaf2="#1f5650") + tree(560, 940, 1.6, leaf="#17413f", leaf2="#1f5650")
    b += tree(320, 760, 1.0, leaf="#1c4a47", leaf2="#255f58")
    b += hill(1000, "#1f5a4c", 30, 10) + hill(1100, "#194a40", 24, 11, H)
    cols = ["#ff9fb8", "#c9a5ff", "#9fe3ff", "#ffd36b"]
    for i, (x, y, s) in enumerate([(120, 1080, 1.5), (230, 1130, 1.0), (360, 1050, 1.3), (500, 1120, 1.6), (590, 1060, .9), (40, 1150, 1.0), (440, 1180, .8)]):
        b += mushroom(x, y, s, cols[i % 4])
    b += moth(300, 560, .95) + fireflies(13, 16, (40, 300, 600, 1000))
    return svg(W, H, b, d + GLOW)


def scene_04():  # moonlit pond with floating lanterns
    d, bg = sky("#141f4d", "#33467f", "#7d83b8")
    b = bg + stars(4, 70, 600) + moon(430, 280, 70)
    b += hill(820, "#2c3a68", 50, 12) + hill(900, "#233358", 40, 13)
    b += pond(320, 1030, 290, 150) + f'<ellipse cx="430" cy="1040" rx="26" ry="70" fill="#fff8dc" opacity=".3"/>'
    for x, y, s, c in [(180, 1010, 1.0, "#ffb347"), (300, 1060, 1.2, "#ff8f6b"), (440, 1000, .9, "#ffd36b"), (380, 1110, 1.0, "#ffb347"), (230, 1100, .8, "#ff8f6b")]:
        b += f'<ellipse cx="{x}" cy="{y + 20 * s}" rx="{26 * s}" ry="8" fill="#223a66" opacity=".6"/>' + lantern(x, y, s * 1.05, c)
    b += tree(60, 900, 1.2, leaf="#1d3e55") + tree(590, 880, 1.1, leaf="#1d3e55")
    b += moth(320, 540, 1.0) + fireflies(14, 8, (60, 700, 580, 950))
    b += hill(1230, "#1d3a48", 20, 15)
    return svg(W, H, b, d + GLOW)


def scene_05():  # inside the tea house
    d = grad("wall", [(0, "#f2cf9a"), (1, "#e3a86c")]) + grad("floor", [(0, "#9a6a4a"), (1, "#7a4f38")])
    b = f'<rect width="{W}" height="{H}" fill="url(#wall)"/>'
    b += f'<rect y="1020" width="{W}" height="{H - 1020}" fill="url(#floor)"/>'
    for i in range(0, W, 80):
        b += f'<rect x="{i}" y="0" width="3" height="1020" fill="#d9a35c" opacity=".35"/>'
    # window with night sky
    b += '<rect x="400" y="170" width="190" height="230" rx="18" fill="#24305f"/>' + '<circle cx="520" cy="250" r="30" fill="#fff8dc"/>'
    b += '<rect x="400" y="170" width="190" height="230" rx="18" fill="none" stroke="#7a5a4a" stroke-width="10"/><line x1="495" y1="170" x2="495" y2="400" stroke="#7a5a4a" stroke-width="8"/><line x1="400" y1="285" x2="590" y2="285" stroke="#7a5a4a" stroke-width="8"/>'
    b += "".join(f'<circle cx="{x}" cy="{y}" r="2.4" fill="#fff7d6"/>' for x, y in [(430, 210), (470, 330), (560, 200), (545, 360), (440, 370)])
    # shelves with jars
    for sy in (330, 520):
        b += f'<rect x="30" y="{sy}" width="330" height="14" rx="5" fill="#7a5a4a"/>'
        for j, c in enumerate(["#7fc4b5", "#ff9fb8", "#ffd36b", "#c9a5ff", "#9fe3ff"]):
            b += f'<rect x="{50 + j * 62}" y="{sy - 54}" width="46" height="54" rx="10" fill="{c}"/><rect x="{58 + j * 62}" y="{sy - 64}" width="30" height="12" rx="4" fill="#fbf0e0"/>'
    b += string_lights(30, 90, 610, 110, 6, 30, 22)
    # counter + table
    b += '<rect x="0" y="880" width="640" height="150" fill="#b57b52"/><rect x="0" y="870" width="640" height="22" fill="#d9a06b"/>'
    b += teapot(150, 880, 1.2) + cup(300, 880, 1.0) + cup(380, 880, 1.0, "#ffd1dc") + bun(500, 880, 1.0)
    b += keeper(320, 1080, 1.35) + moth(560, 560, .55)
    b += f'<circle cx="320" cy="560" r="260" fill="url(#glow)" opacity=".35"/>'
    return svg(W, H, b, d + GLOW)


def scene_06():  # ending A: tea party at dusk on the porch
    d, bg = sky("#3a2f6b", "#c0679a", "#ffc08a")
    b = bg + stars(6, 24, 380) + moon(540, 200, 40)
    b += hill(840, "#6a4a7e", 60, 16) + hill(940, "#4d3b6e", 50, 17)
    b += teahouse(320, 1010, 1.1) + string_lights(20, 740, 620, 780, 6, 36, 23)
    b += '<rect x="40" y="1040" width="560" height="26" rx="10" fill="#b57b52"/>' + '<rect x="60" y="1066" width="20" height="90" fill="#8b5e4a"/><rect x="560" y="1066" width="20" height="90" fill="#8b5e4a"/>'
    b += teapot(260, 1040, 1.0) + cup(360, 1040, .9) + cup(430, 1040, .9, "#ffd1dc") + bun(520, 1040, .9)
    b += keeper(110, 1070, .9) + moth(540, 650, .6) + fireflies(18, 14, (40, 560, 600, 1000))
    b += hill(1180, "#2f5a4a", 20, 19)
    return svg(W, H, b, d + GLOW)


def scene_07():  # ending B: lanterns released over the pond
    d, bg = sky("#10173f", "#2a3a7a", "#6a78b8")
    b = bg + stars(7, 80, 700) + moon(180, 240, 60)
    b += hill(900, "#233358", 50, 20)
    b += pond(320, 1050, 300, 140)
    r = random.Random(77)
    for i in range(9):
        x, y = r.uniform(60, 580), r.uniform(330, 820)
        b += lantern(round(x), round(y), r.uniform(.6, 1.15), r.choice(["#ffb347", "#ff8f6b", "#ffd36b", "#ffa6c9"]))
    b += moth(330, 640, 1.3) + tree(560, 930, 1.0, leaf="#1d3e55") + tree(60, 960, 1.1, leaf="#1d3e55")
    b += hill(1240, "#1d3a48", 20, 21)
    return svg(W, H, b, d + GLOW)


def scene_08():  # ending C: sunrise on the flower hill
    d, bg = sky("#6a8fd0", "#f7b7a3", "#ffe6a8")
    b = bg + f'<circle cx="320" cy="760" r="300" fill="url(#glow)"/><circle cx="320" cy="780" r="86" fill="#fff4c2"/>'
    b += hill(840, "#9fcf9a", 50, 22) + hill(930, "#7ab88a", 40, 23) + hill(1040, "#57a073", 30, 24)
    b += teahouse(480, 940, .55, lit=False, smoke=True)
    r = random.Random(25)
    cols = ["#ffd1dc", "#fff1a8", "#ffffff", "#c9a5ff", "#ff9fb8"]
    for _ in range(22):
        b += flower(round(r.uniform(30, 610)), round(r.uniform(1060, 1260)), r.uniform(.8, 1.4), r.choice(cols))
    b += moth(250, 440, .9) + moth(430, 360, .5, -1)
    return svg(W, H, b, d + GLOW)


def scene_09():  # secret: moonlit window, moth constellation
    d, bg = sky("#07102e", "#1a2a66", "#3b4c93")
    b = bg + stars(9, 140, 1100, "#fff7d6") + moon(320, 520, 110)
    # moth constellation of linked stars
    pts = [(120, 300), (200, 240), (320, 300), (440, 240), (520, 300), (440, 380), (320, 340), (200, 380)]
    b += '<polyline points="' + " ".join(f"{x},{y}" for x, y in pts + [pts[0]]) + '" fill="none" stroke="#fff7d6" stroke-width="2" opacity=".6"/>'
    for x, y in pts:
        b += f'<circle cx="{x}" cy="{y}" r="22" fill="url(#glow)"/><circle cx="{x}" cy="{y}" r="5" fill="#fff"/>'
    # window frame
    b += '<rect x="40" y="130" width="560" height="860" rx="40" fill="none" stroke="#8b5e4a" stroke-width="26"/>'
    b += '<line x1="320" y1="130" x2="320" y2="990" stroke="#8b5e4a" stroke-width="16"/><line x1="40" y1="560" x2="600" y2="560" stroke="#8b5e4a" stroke-width="16"/>'
    b += '<rect x="10" y="990" width="620" height="40" rx="12" fill="#b57b52"/>'
    b += cup(120, 990, 1.0) + teapot(520, 990, 1.0, steam=True)
    b += moth(320, 760, 1.2)
    b += f'<rect y="1030" width="{W}" height="{H - 1030}" fill="#2c2142"/>'
    return svg(W, H, b, d + GLOW)


def scene_10():  # secret reward: a wish lantern rising
    d, bg = sky("#0c1440", "#32307a", "#a06aa8")
    b = bg + stars(10, 120, 900, "#fff7d6") + moon(520, 180, 50)
    b += f'<circle cx="320" cy="640" r="320" fill="url(#glow)" opacity=".7"/>'
    b += lantern(320, 640, 3.2, "#ffb347")
    b += moth(150, 420, .6) + moth(500, 520, .5, -1) + moth(240, 860, .45)
    b += fireflies(30, 24, (20, 200, 620, 1000))
    b += hill(1180, "#1d2a52", 30, 31) + hill(1260, "#141d3f", 22, 32)
    return svg(W, 1380, b, d + GLOW)


def banner():  # list banner 440x640, the book cover's shape: Choose Story draws it at its size on the cover, the Story
    # Book tab stretches it to the small cover (a square overflowed both, Simulator 2026-12-04)
    d = grad("bsky", [(0, "#3a2f6b"), (0.6, "#c0679a"), (1, "#ffc08a")])
    d += '<clipPath id="frame"><rect width="440" height="640" rx="18"/></clipPath>'
    b = '<rect width="440" height="640" fill="url(#bsky)"/>' + stars(8, 22, 300)
    b += moon(350, 105, 36)
    b += hill(430, "#6a4a7e", 40, 40, 640) + hill(500, "#4d3b6e", 30, 41, 640) + hill(570, "#33475f", 24, 42, 640)
    b += teahouse(220, 520, .7) + string_lights(0, 300, 440, 330, 4, 30, 43)
    b += moth(105, 210, .75) + fireflies(44, 8, (20, 250, 420, 560))
    return svg(440, 640, f'<g clip-path="url(#frame)">{b}</g>', d + GLOW)


def list_banner():  # Choose Story banner 640x640: the cover art inside the big book's gold frame, the rest transparent
    return (f'<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="640" height="640" '
            f'viewBox="0 0 640 640"><image x="112" y="10" width="436" height="620" preserveAspectRatio="none" '
            f'xlink:href="data:image/png;base64,{base64.b64encode((OUT / "banner-lantern-moth-cover.png").read_bytes()).decode()}"/></svg>')


SCENES = {
    "scene-01-dusk-path": scene_01, "scene-02-tea-house": scene_02, "scene-03-glow-wood": scene_03,
    "scene-04-moon-pond": scene_04, "scene-05-inside": scene_05, "scene-06-porch-tea": scene_06,
    "scene-07-lanterns": scene_07, "scene-08-sunrise-hill": scene_08, "scene-09-star-window": scene_09,
    "scene-10-wish-lantern": scene_10, "banner-lantern-moth-cover": banner, "banner-lantern-moth-list": list_banner,
}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--rsvg", default="rsvg-convert")
    args = ap.parse_args()
    SRC.mkdir(parents=True, exist_ok=True)
    for name, fn in SCENES.items():
        path = SRC / f"{name}.svg"
        path.write_text(fn(), encoding="utf-8")
        subprocess.run([args.rsvg, "-o", str(OUT / f"{name}.png"), str(path)], check=True)
        print("wrote", OUT / f"{name}.png")


if __name__ == "__main__":
    main()
