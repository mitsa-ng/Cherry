#!/usr/bin/env python3
"""Draws Cherry's interior stand-in sprites (SVG). Run: python3 gen.py  (writes *.svg next to it), then render with
rsvg-convert -w <w> -h <h> name.svg -o ../name.png (render.sh does both). Isometric 2:1, soft flat cartoon style."""
import math, os

OUT = os.path.dirname(os.path.abspath(__file__))
TALL = (96, 96, 48, 76)   # w, h, ground centre x, y: the footprint diamond sits at the bottom
FLAT = (96, 52, 48, 26)

def mix(c, t, f):
    c = c.lstrip('#'); c = ''.join(ch * 2 for ch in c) if len(c) == 3 else c; r, g, b = (int(c[i:i+2], 16) for i in (0, 2, 4))
    T = 255 if t == 'w' else 0
    return '#%02x%02x%02x' % tuple(round(v + (T - v) * f) for v in (r, g, b))
def lt(c, f=.25): return mix(c, 'w', f)
def dk(c, f=.2): return mix(c, 'k', f)
def P(pts): return ' '.join('%.1f,%.1f' % p for p in pts)
def poly(pts, fill, stroke=None, w=1):
    s = f' stroke="{stroke}" stroke-width="{w}" stroke-linejoin="round"' if stroke else ''
    return f'<polygon points="{P(pts)}" fill="{fill}"{s}/>'
def rect(x, y, w, h, fill, r=0, stroke=None):
    s = f' stroke="{stroke}" stroke-width="1"' if stroke else ''
    return f'<rect x="{x:.1f}" y="{y:.1f}" width="{w:.1f}" height="{h:.1f}" rx="{r}" fill="{fill}"{s}/>'
def circ(x, y, r, fill, op=1):
    return f'<circle cx="{x:.1f}" cy="{y:.1f}" r="{r:.1f}" fill="{fill}" opacity="{op}"/>'
def ell(x, y, rx, ry, fill, op=1):
    return f'<ellipse cx="{x:.1f}" cy="{y:.1f}" rx="{rx:.1f}" ry="{ry:.1f}" fill="{fill}" opacity="{op}"/>'
def path(d, fill, stroke=None, w=1):
    s = f' stroke="{stroke}" stroke-width="{w}" stroke-linecap="round" stroke-linejoin="round"' if stroke else ''
    return f'<path d="{d}" fill="{fill}"{s}/>'

def corners(cx, cy, ex, ey, z=0):
    cy -= z
    return {'N': (cx - ex + ey, cy - ex/2 - ey/2), 'E': (cx + ex + ey, cy + ex/2 - ey/2),
            'S': (cx + ex - ey, cy + ex/2 + ey/2), 'W': (cx - ex - ey, cy - ex/2 + ey/2)}
def up(p, h): return (p[0], p[1] - h)

def box(cx, cy, ex, ey, h, c, z=0, top=None):
    """iso box, base centre (cx, cy), half extents ex (screen down-right) and ey (screen down-left), height h, lifted z."""
    k = corners(cx, cy, ex, ey, z); line = dk(c, .35)
    out = [poly([k['W'], k['S'], up(k['S'], h), up(k['W'], h)], c, line, .8),
           poly([k['S'], k['E'], up(k['E'], h), up(k['S'], h)], dk(c, .18), line, .8),
           poly([up(k['N'], h), up(k['E'], h), up(k['S'], h), up(k['W'], h)], top or lt(c, .28), line, .8)]
    return ''.join(out)

def cyl(cx, cy, r, h, c, z=0, top=None):
    cy -= z; ry = r / 2; line = dk(c, .35)
    body = f'M{cx-r:.1f},{cy-h:.1f} L{cx-r:.1f},{cy:.1f} A{r:.1f},{ry:.1f} 0 0 0 {cx+r:.1f},{cy:.1f} L{cx+r:.1f},{cy-h:.1f} Z'
    dx = r * .35; yy = ry * math.sqrt(1 - (dx / r) ** 2)
    shade = f'M{cx+dx:.1f},{cy-h:.1f} L{cx+dx:.1f},{cy+yy:.1f} A{r:.1f},{ry:.1f} 0 0 0 {cx+r:.1f},{cy:.1f} L{cx+r:.1f},{cy-h:.1f} Z'
    return path(body, c, line, .8) + path(shade, dk(c, .16)) + f'<ellipse cx="{cx:.1f}" cy="{cy-h:.1f}" rx="{r:.1f}" ry="{ry:.1f}" fill="{top or lt(c, .3)}" stroke="{line}" stroke-width=".8"/>'

def ball(x, y, r, c):
    return circ(x, y, r, c) + f'<path d="M{x-r*.1:.1f},{y+r:.1f} A{r:.1f},{r:.1f} 0 0 0 {x+r*.95:.1f},{y-r*.3:.1f} A{r*1.1:.1f},{r*1.1:.1f} 0 0 1 {x-r*.1:.1f},{y+r:.1f}Z" fill="{dk(c,.16)}"/>' + \
        circ(x - r*.33, y - r*.38, r*.32, lt(c, .5), .8)

def at(x, y, t, s=0):
    """screen point t along the box's x axis (down-right) and s along its y axis (down-left) from (x, y)."""
    return x + t - s, y + t / 2 + s / 2
def boxat(x, y, t, s, ex, ey, h, c, z=0, top=None):
    px, py = at(x, y, t, s)
    return box(px, py, ex, ey, h, c, z, top)

def shadow(g, rx=30):
    return ell(g[2], g[3] + 1, rx, rx * .5, '#000', .17)
def diamond(g, a, c, line=True, z=0):
    cx, cy = g[2], g[3] - z
    return poly([(cx, cy - a/2), (cx + a, cy), (cx, cy + a/2), (cx - a, cy)], c, dk(c, .3) if line else None, .8)

def svg(g, body):
    w, h = g[0], g[1]
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w} {h}" width="{w}" height="{h}">\n{body}\n</svg>\n'

S = {}   # name -> (grid, body)
def sprite(name, g=TALL):
    def deco(f):
        S[name] = (g, f(g[2], g[3])); return f
    return deco

WOOD, WOOD2, GREEN, GREY = '#c98d52', '#e0b27a', '#6fbf6a', '#a9b1b8'

# ---------------- GO: outdoor garden objects ----------------
@sprite('go_lamp')
def _(x, y):
    return shadow(TALL, 16) + box(x, y, 10, 10, 5, '#8d96a0') + rect(x-2.2, 26, 4.4, 48, '#777f89', 1) + \
        circ(x, 30, 17, '#ffe58a', .28) + box(x, 33, 8, 8, 14, '#ffdf6e', top='#fff3b0') + box(x, 20, 10, 10, 3, '#5d6670') + circ(x, 14, 3, '#5d6670')
@sprite('go_sign')
def _(x, y):
    return shadow(TALL, 18) + box(x, y, 8, 8, 3, '#9a7a56') + rect(x-3, 36, 6, 40, WOOD, 1) + rect(x+.4, 36, 2.6, 40, dk(WOOD, .18)) + \
        poly([(22, 22), (74, 48), (74, 70), (22, 44)], WOOD2, dk(WOOD, .35), 1) + \
        poly([(26, 28), (70, 50)], 'none') + path('M27,31 L69,52', 'none', dk(WOOD2, .25), 1.5) + path('M27,37 L69,58', 'none', dk(WOOD2, .25), 1.5) + \
        circ(27, 33, 1.4, dk(WOOD, .4)) + circ(69, 58, 1.4, dk(WOOD, .4))
@sprite('go_bench')
def _(x, y):
    leg = '#8a5a33'; s = shadow(TALL, 34)
    for t, sd in ((-17, -5), (17, -5), (-17, 5), (17, 5)):
        s += boxat(x, y, t, sd, 2.4, 2.4, 14, leg)
    s += boxat(x, y, 0, 0, 22, 7.5, 4, WOOD2, z=14) + boxat(x, y, 0, -6, 22, 2, 18, WOOD, z=14)
    return s
@sprite('go_barrel')
def _(x, y):
    c = '#b0773f'
    return shadow(TALL, 24) + cyl(x, y, 20, 40, c) + path(f'M{x-20},{y-28} A20,10 0 0 0 {x+20},{y-28}', 'none', '#6b4a2a', 3) + \
        path(f'M{x-20},{y-10} A20,10 0 0 0 {x+20},{y-10}', 'none', '#6b4a2a', 3) + ell(x, y-40, 14, 7, dk(c, .25))
@sprite('go_crate')
def _(x, y):
    c = '#d7a45f'; s = shadow(TALL, 28) + box(x, y, 17, 17, 34, c)
    k = corners(x, y, 17, 17); w, sv, e = k['W'], k['S'], k['E']
    s += path(f'M{w[0]},{w[1]-30} L{sv[0]},{sv[1]-4} M{w[0]},{w[1]-4} L{sv[0]},{sv[1]-30}', 'none', dk(c, .35), 2)
    s += path(f'M{sv[0]},{sv[1]-30} L{e[0]},{e[1]-4} M{sv[0]},{sv[1]-4} L{e[0]},{e[1]-30}', 'none', dk(c, .45), 2)
    return s
@sprite('go_fence')
def _(x, y):
    c = '#f4f0e6'; s = shadow(TALL, 34)
    s += boxat(x, y, 0, 0, 24, 1.8, 7, c, z=10) + boxat(x, y, 0, 0, 24, 1.8, 7, c, z=24)
    for t in (-22, 0, 22):
        s += boxat(x, y, t, 0, 3.4, 3.4, 40, c) + boxat(x, y, t, 0, 3.8, 3.8, 3, lt(c, .3), z=40)
    return s
@sprite('go_bush')
def _(x, y):
    g = '#5fb765'; s = shadow(TALL, 32)
    s += ball(x-16, y-16, 18, dk(g, .12)) + ball(x+16, y-14, 18, dk(g, .06)) + ball(x, y-26, 22, g) + ball(x-4, y-12, 16, lt(g, .05))
    for dx, dy in ((-12, -26), (8, -34), (14, -14), (-4, -10)):
        s += circ(x+dx, y+dy, 2.4, '#ff8fa8') + circ(x+dx, y+dy, 1, '#ffe3ea')
    return s
@sprite('go_rock')
def _(x, y):
    c = '#a4abb2'
    return shadow(TALL, 32) + path(f'M{x-30},{y-2} Q{x-34},{y-24} {x-14},{y-34} Q{x+2},{y-46} {x+20},{y-34} Q{x+36},{y-22} {x+30},{y-2} Q{x},{y+14} {x-30},{y-2}Z', c, dk(c, .35), 1) + \
        path(f'M{x-12},{y-28} Q{x},{y-40} {x+14},{y-30} Q{x},{y-26} {x-12},{y-28}Z', lt(c, .4)) + path(f'M{x+10},{y-30} Q{x+32},{y-20} {x+30},{y-2} Q{x+16},{y+4} {x+8},{y+2} Q{x+20},{y-14} {x+10},{y-30}Z', dk(c, .14)) + \
        circ(x-30, y+2, 3, '#6bbf6b') + circ(x-25, y+3, 2.5, '#6bbf6b')
@sprite('go_flowerpot')
def _(x, y):
    t = '#d9805a'
    s = shadow(TALL, 22) + path(f'M{x-15},{y-26} L{x-11},{y-4} A11,5.5 0 0 0 {x+11},{y-4} L{x+15},{y-26}Z', t, dk(t, .35), .8)
    s += path(f'M{x+3},{y-26} L{x+6},{y-3} A11,5.5 0 0 0 {x+11},{y-4} L{x+15},{y-26}Z', dk(t, .15)) + ell(x, y-26, 15, 7.5, dk(t, .3)) + ell(x, y-27, 12, 5.5, '#6b4a2a')
    s += ''.join(path(f'M{x},{y-27} Q{x+a},{y-40} {x+b},{y-50}', 'none', '#4fa75a', 2) for a, b in ((-10, -12), (0, 0), (10, 12)))
    for fx, fy, fc in ((x-12, y-52, '#ff7f9a'), (x, y-56, '#ffd24f'), (x+12, y-52, '#ff9ae0')):
        s += ''.join(circ(fx + math.cos(a) * 4.4, fy + math.sin(a) * 4.4, 3.2, fc) for a in [i * math.pi * 2 / 5 for i in range(5)]) + circ(fx, fy, 2.4, '#fff3b0')
    return s
@sprite('go_mailbox')
def _(x, y):
    r = '#e8604f'
    return shadow(TALL, 18) + rect(x-2.5, y-38, 5, 38, '#9a7a56', 1) + box(x, y, 8, 8, 3, '#8f7352') + \
        box(x-1, y-36, 13, 7, 11, r, top=lt(r, .3)) + path(f'M{x+13},{y-47} L{x+13},{y-64} L{x+22},{y-64}', 'none', '#ffd24f', 2.5) + rect(x+13, y-66, 10, 6, '#ffd24f', 1)

# ---------------- TD: flat floor decor ----------------
def tdshadow(): return ''
@sprite('td_rug', FLAT)
def _(x, y):
    c = '#d65f6a'
    return diamond(FLAT, 34, c) + diamond(FLAT, 28, lt(c, .55), False) + diamond(FLAT, 22, c, False) + diamond(FLAT, 12, '#ffd9a0', False) + diamond(FLAT, 5, c, False)
@sprite('td_stone', FLAT)
def _(x, y):
    c = '#aeb5bb'
    return ell(x+2, y+4, 30, 15, '#000', .15) + path(f'M{x-28},{y} Q{x-24},{y-12} {x-6},{y-14} Q{x+16},{y-16} {x+26},{y-5} Q{x+30},{y+8} {x+8},{y+13} Q{x-20},{y+16} {x-28},{y}Z', c, dk(c, .3), .8) + \
        path(f'M{x-14},{y-6} Q{x},{y-12} {x+12},{y-8}', 'none', lt(c, .5), 2) + circ(x+14, y+3, 2, dk(c, .15)) + circ(x-12, y+4, 1.6, dk(c, .15))
@sprite('td_flowers', FLAT)
def _(x, y):
    s = ell(x, y+1, 32, 16, '#58ad5f') + ell(x-3, y-1, 25, 11, '#6fc06f')
    for i, (dx, dy, fc) in enumerate(((-18, 0, '#ff7f9a'), (-8, -6, '#ffd24f'), (4, 3, '#ff9ae0'), (14, -4, '#ffffff'), (22, 4, '#ffb066'), (-2, -9, '#ffffff'), (-14, 7, '#ffd24f'), (10, 9, '#ff7f9a'))):
        s += ''.join(circ(x+dx + math.cos(a) * 2.6, y+dy + math.sin(a) * 1.5, 1.9, fc) for a in [k * math.pi * 2 / 5 for k in range(5)]) + circ(x+dx, y+dy, 1.2, '#f6b73c')
    return s
@sprite('td_puddle', FLAT)
def _(x, y):
    c = '#5ab8e6'
    return path(f'M{x-30},{y+1} Q{x-26},{y-11} {x-6},{y-13} Q{x+18},{y-15} {x+28},{y-3} Q{x+32},{y+9} {x+6},{y+13} Q{x-22},{y+14} {x-30},{y+1}Z', c, dk(c, .22), .8) + \
        path(f'M{x-18},{y-1} Q{x-6},{y-8} {x+8},{y-6}', 'none', lt(c, .6), 1.6) + ell(x+10, y+5, 7, 2.5, lt(c, .35)) + ell(x-8, y+3, 4, 1.5, lt(c, .35))
@sprite('td_path', FLAT)
def _(x, y):
    c = '#cdb99b'; s = diamond(FLAT, 34, c)
    for dx, dy, a in ((-16, 0, 9), (0, -8, 9), (0, 8, 9), (16, 0, 9), (0, 0, 7)):
        s += diamond((0, 0, x+dx, y+dy), a, lt(c, .35) if (dx + dy) % 2 else '#e4d5bb', True)
    return s
@sprite('td_leaves', FLAT)
def _(x, y):
    s = ell(x, y+2, 30, 14, '#000', .08)
    for dx, dy, r, c in ((-16, 2, 20, '#e8892f'), (2, -7, -30, '#d9553a'), (10, 5, 40, '#f2b83b'), (-6, 6, -10, '#c46a2a'), (20, -2, 70, '#e8892f'), (-22, -4, 50, '#f2b83b')):
        s += f'<g transform="translate({x+dx} {y+dy}) rotate({r}) scale(1 .55)">' + path('M-8,0 Q0,-9 8,0 Q0,9 -8,0Z', c, dk(c, .3), .7) + path('M-8,0 L8,0', 'none', dk(c, .3), .8) + '</g>'
    return s

# ---------------- indoor categories ----------------
@sprite('ch_wood')
def _(x, y):
    s = shadow(TALL, 24)
    s += box(x-12, y+2, 2.5, 2.5, 22, '#9a6a3c') + box(x+12, y+2, 2.5, 2.5, 22, '#9a6a3c') + box(x, y-8, 2.5, 2.5, 22, '#9a6a3c') + box(x, y+12, 2.5, 2.5, 22, '#9a6a3c')
    s += box(x, y+2, 14, 14, 5, WOOD2, z=22) + box(x+6, y-8, 14, 2.4, 26, WOOD, z=22) + box(x, y+2, 11, 11, 3, '#ef8f8f', z=27, top='#ffb3b3')
    return s
@sprite('ch_armchair')
def _(x, y):
    c = '#5b9bd5'; s = shadow(TALL, 30)
    s += box(x, y, 17, 14, 10, dk(c, .1)) + boxat(x, y, -14, 0, 3.5, 14, 30, c) + boxat(x, y, 0, -11.5, 17, 3, 20, dk(c, .06))
    s += boxat(x, y, 3, 0, 14, 11, 5, lt(c, .12), z=10, top=lt(c, .5)) + boxat(x, y, 0, 11.5, 17, 3, 20, c)
    return s
@sprite('pl_leafy')
def _(x, y):
    t = '#c9784f'; g = '#58b05e'; s = shadow(TALL, 22)
    s += path(f'M{x-14},{y-24} L{x-10},{y-4} A10,5 0 0 0 {x+10},{y-4} L{x+14},{y-24}Z', t, dk(t, .35), .8) + path(f'M{x+3},{y-24} L{x+6},{y-3} A10,5 0 0 0 {x+10},{y-4} L{x+14},{y-24}Z', dk(t, .15)) + ell(x, y-24, 14, 7, dk(t, .3)) + ell(x, y-25, 11, 5, '#6b4a2a')
    for a, l, c in ((-62, 40, dk(g, .1)), (62, 40, dk(g, .1)), (-30, 52, g), (30, 52, g), (0, 56, lt(g, .1))):
        r = math.radians(a - 90); ex, ey = x + math.cos(r) * l * .62, y - 25 + math.sin(r) * l * .9
        s += f'<g transform="translate({x} {y-25}) rotate({a})">' + path(f'M0,0 Q-11,-{l*.5} 0,-{l} Q11,-{l*.5} 0,0Z', c, dk(c, .3), .7) + path(f'M0,0 L0,-{l*.85}', 'none', lt(c, .35), 1) + '</g>'
    return s
@sprite('pl_cactus')
def _(x, y):
    t = '#e2b76f'; g = '#6bb877'; s = shadow(TALL, 20)
    s += cyl(x, y, 13, 16, t) + rect(x-8, y-52, 16, 40, g, 8, dk(g, .3)) + rect(x+2, y-48, 6, 34, dk(g, .12), 3) + \
        path(f'M{x-8},{y-34} L{x-18},{y-34} Q{x-22},{y-34} {x-22},{y-40} L{x-22},{y-46}', 'none', g, 7) + path(f'M{x+8},{y-28} L{x+18},{y-28} Q{x+22},{y-28} {x+22},{y-34} L{x+22},{y-40}', 'none', g, 7)
    return s + circ(x-2, y-52, 2.5, '#ff8fa8') + circ(x+2, y-54, 2, '#ff8fa8')
@sprite('ta_round')
def _(x, y):
    s = shadow(TALL, 30) + cyl(x, y, 5, 20, '#9a6a3c') + cyl(x, y, 12, 3, '#8a5a33') + cyl(x, y, 28, 5, WOOD2, z=20)
    return s + ell(x+4, y-27, 8, 3, '#fff', .25)
@sprite('ta_rect')
def _(x, y):
    leg = '#9a6a3c'; s = shadow(TALL, 34)
    for t, sd in ((-18, -7), (18, -7), (-18, 7), (18, 7)):
        s += boxat(x, y, t, sd, 2.4, 2.4, 24, leg)
    return s + box(x, y, 22, 10, 4, WOOD2, z=24)
@sprite('be_blue')
def _(x, y):
    f = '#b98250'; s = shadow(TALL, 34)
    s += box(x, y, 22, 10.5, 8, f) + boxat(x, y, -20, 0, 2.5, 10.5, 26, dk(f, .1))
    s += boxat(x, y, 2, 0, 20, 9.5, 6, '#7fb2e5', z=8, top='#a9cdf2') + boxat(x, y, -14, 0, 5, 8, 4, '#fff', z=14, top='#fff')
    return s
@sprite('be_pink')
def _(x, y):
    s = shadow(TALL, 32)
    s += box(x, y, 21, 10.5, 7, '#e7c9a0') + boxat(x, y, -19, 0, 2.5, 10.5, 24, '#d8aa7a')
    s += boxat(x, y, 2, 0, 19, 9.5, 8, '#ff9db8', z=7, top='#ffc2d3') + boxat(x, y, -13, 0, 5, 8, 4, '#fff', z=15, top='#fff')
    return s
@sprite('el_tv')
def _(x, y):
    s = shadow(TALL, 28) + box(x, y+4, 20, 12, 12, '#a07040') + box(x+4, y-6, 18, 3, 32, '#3a4048', z=12)
    k = corners(x+4, y-6, 18, 3, 12)
    return s + poly([(k['W'][0], k['W'][1]-3), (k['S'][0], k['S'][1]-3), (k['S'][0], k['S'][1]-29), (k['W'][0], k['W'][1]-29)], '#7fd0e8') + \
        path(f'M{k["W"][0]+5},{k["W"][1]-8} L{k["S"][0]-6},{k["S"][1]-8}', 'none', '#d6f3fb', 2)
@sprite('el_speaker')
def _(x, y):
    c = '#454d56'; s = shadow(TALL, 24) + box(x, y, 16, 12, 44, c)
    k = corners(x, y, 16, 12)
    cx2 = (k['W'][0] + k['S'][0]) / 2; cy2 = (k['W'][1] + k['S'][1]) / 2
    return s + circ(cx2, cy2-30, 7, '#2a3037') + circ(cx2, cy2-30, 3.5, '#6b7580') + circ(cx2, cy2-12, 9, '#2a3037') + circ(cx2, cy2-12, 5, '#6b7580') + circ(cx2, cy2-12, 1.8, '#2a3037')
@sprite('fd_cake')
def _(x, y):
    s = shadow(TALL, 24) + cyl(x, y, 21, 3, '#f3f3f3') + cyl(x, y-3, 16, 14, '#f8d7a8', top='#ffe8c4') + cyl(x, y-17, 14, 8, '#ffb3c7', top='#ffc9d8') + \
        ''.join(circ(x+dx, y-28+dy, 3, '#e8473f') for dx, dy in ((-9, 2), (0, 5), (9, 2), (-4, -2), (5, -2)))
    return s + rect(x-1, y-44, 2, 12, '#fff3b0') + circ(x, y-46, 2.5, '#ffc84a')
@sprite('fd_basket')
def _(x, y):
    c = '#c9955a'; s = shadow(TALL, 26)
    s += cyl(x, y, 22, 20, c) + path(f'M{x-21},{y-14} A21,10.5 0 0 0 {x+21},{y-14}', 'none', dk(c, .3), 1.5) + path(f'M{x-22},{y-6} A22,11 0 0 0 {x+22},{y-6}', 'none', dk(c, .3), 1.5)
    for dx, dy, fc in ((-9, -22, '#e8473f'), (9, -22, '#ffb23f'), (0, -28, '#8fd05a'), (-3, -18, '#ffd24f'), (11, -28, '#e8473f')):
        s += ball(x+dx, y+dy, 8, fc)
    return s
@sprite('gc_capsule')
def _(x, y):
    c = '#e85a6a'; s = shadow(TALL, 26)
    s += box(x, y, 16, 16, 22, '#f2b94b') + cyl(x, y-22, 14, 4, '#5d6670') + circ(x, y-48, 20, '#bfe6f5', .85) + \
        ball(x-8, y-46, 6, '#e85a6a') + ball(x+6, y-52, 6, '#4aa8e8') + ball(x+3, y-42, 6, '#ffd24f') + ball(x-7, y-56, 5, '#7bd65a')
    return s + path(f'M{x-18},{y-50} A20,20 0 0 1 {x+4},{y-67}', 'none', '#fff', 2.5)
@sprite('gc_chest')
def _(x, y):
    c = '#a8703a'; s = shadow(TALL, 30)
    s += box(x, y, 20, 12, 18, c) + box(x, y, 20.6, 12.6, 9, '#c98d52', z=18, top='#e0a96b') + boxat(x, y, 0, 0, 20.8, 2.8, 27, '#f2b94b')
    k = corners(x, y, 20, 12); mx, my = (k['W'][0] + k['S'][0]) / 2, (k['W'][1] + k['S'][1]) / 2
    return s + rect(mx-3, my-24, 6, 7, '#ffe27a', 1, '#b98a1c')
@sprite('ki_stove')
def _(x, y):
    c = '#f0f0ee'; s = shadow(TALL, 28) + box(x, y, 18, 16, 34, c)
    k = corners(x, y, 18, 16, 34)
    s += box(x, y, 15, 13, 2, '#454d56', z=34) + circ(x-6, y-35, 5, '#2a3037') + circ(x+6, y-30, 5, '#2a3037')
    ww, ss = k['W'], k['S']
    return s + poly([(ww[0]+5, ww[1]+5), (ss[0]-5, ss[1]-1), (ss[0]-5, ss[1]+14), (ww[0]+5, ww[1]+17)], '#6b7580') + circ(ww[0]+16, ww[1]-2, 1.8, '#ff6b5a') + circ(ww[0]+10, ww[1]-3, 1.8, '#ffd24f')
@sprite('ki_fridge')
def _(x, y):
    c = '#cfe8f2'; s = shadow(TALL, 24) + box(x, y, 15, 13, 58, c)
    k = corners(x, y, 15, 13); a, b = k['W'], k['S']
    return s + path(f'M{a[0]},{a[1]-36} L{b[0]},{b[1]-36}', 'none', dk(c, .3), 1.5) + rect(b[0]-24, b[1]-22, 3, 10, '#8d96a0', 1) + rect(b[0]-24, b[1]-52, 3, 12, '#8d96a0', 1)
@sprite('cl_wardrobe')
def _(x, y):
    c = '#c38a5a'; s = shadow(TALL, 28) + box(x, y, 17, 14, 60, c)
    k = corners(x, y, 17, 14); a, b = k['W'], k['S']; mx, my = (a[0]+b[0])/2, (a[1]+b[1])/2
    return s + path(f'M{mx},{my-4} L{mx},{my-56}', 'none', dk(c, .35), 1.2) + circ(mx-3, my-30, 1.8, '#ffe27a') + circ(mx+3, my-30, 1.8, '#ffe27a') + \
        poly([(a[0]+4, a[1]-8), (mx-3, my-5), (mx-3, my-52), (a[0]+4, a[1]-55)], lt(c, .08), None) .replace('fill="', 'fill-opacity=".35" fill="')
@sprite('cl_dresser')
def _(x, y):
    c = '#e0b27a'; s = shadow(TALL, 30) + box(x, y, 20, 14, 38, c)
    k = corners(x, y, 20, 14); a, b = k['W'], k['S']; mx, my = (a[0]+b[0])/2, (a[1]+b[1])/2
    for i in range(3):
        yy = 8 + i * 12
        s += path(f'M{a[0]+3},{a[1]-yy+2} L{b[0]-3},{b[1]-yy+2}', 'none', dk(c, .3), 1.2) + circ(mx, my-yy-4+2, 1.7, '#8a5a33')
    return s
@sprite('ba_tub')
def _(x, y):
    c = '#f4f7f8'; s = shadow(TALL, 34) + box(x, y, 22, 11, 20, c)
    k = corners(x, y, 22, 11, 20); cx2 = (k['N'][0] + k['S'][0]) / 2; cy2 = (k['N'][1] + k['S'][1]) / 2
    return s + ell(cx2, cy2, 19, 7.5, '#6cc3ec') + ell(cx2-3, cy2, 12, 3.5, '#9fdbf5') + circ(cx2-8, cy2-8, 4, '#fff', .9) + circ(cx2-3, cy2-11, 3, '#fff', .9)
@sprite('ba_sink')
def _(x, y):
    c = '#f4f7f8'; s = shadow(TALL, 24) + cyl(x, y, 5, 28, '#dfe6ea') + box(x, y, 17, 13, 6, c, z=28)
    k = corners(x, y, 17, 13, 34); cx2 = (k['N'][0]+k['S'][0])/2; cy2 = (k['N'][1]+k['S'][1])/2
    return s + ell(cx2, cy2, 11, 4.5, '#cfe3ee') + ell(cx2, cy2+.5, 7, 2.5, '#9fdbf5') + rect(cx2-1.2, cy2-14, 2.4, 10, '#9aa3ad', 1) + rect(cx2-1.2, cy2-15, 7, 2.4, '#9aa3ad', 1)
@sprite('pr_vase')
def _(x, y):
    c = '#4f9fb8'; s = shadow(TALL, 20)
    s += path(f'M{x-6},{y-48} Q{x-8},{y-36} {x-16},{y-24} Q{x-18},{y-6} {x},{y-3} Q{x+18},{y-6} {x+16},{y-24} Q{x+8},{y-36} {x+6},{y-48}Z', c, dk(c, .3), .8) + \
        path(f'M{x+4},{y-45} Q{x+8},{y-34} {x+15},{y-24} Q{x+17},{y-8} {x+4},{y-4} Q{x+12},{y-12} {x+8},{y-26} Q{x+6},{y-36} {x+4},{y-45}Z', dk(c, .16)) + ell(x, y-48, 6, 3, dk(c, .3)) + path(f'M{x-14},{y-26} Q{x},{y-20} {x+14},{y-26}', 'none', '#fff', 1.5)
    s += ''.join(path(f'M{x},{y-48} Q{x+a},{y-60} {x+b},{y-68}', 'none', '#4fa75a', 1.8) + circ(x+b, y-69, 4, fc) for a, b, fc in ((-8, -10, '#ff7f9a'), (0, 2, '#ffd24f'), (8, 12, '#ff9ae0')))
    return s
@sprite('pr_books')
def _(x, y):
    s = shadow(TALL, 26)
    s += box(x, y, 18, 13, 8, '#d95f5f') + box(x+2, y, 17, 12, 8, '#5f9bd9', z=8) + box(x-1, y, 15, 11, 7, '#7fc26a', z=16) + box(x+1, y, 12, 9, 6, '#ffd24f', z=23)
    return s
@sprite('gen_gift')
def _(x, y):
    c = '#8f7ae0'; s = shadow(TALL, 26) + box(x, y, 18, 18, 26, c) + box(x, y, 21, 21, 7, lt(c, .12), z=26)
    return s + box(x, y, 3.2, 22, 6, '#ffd24f', z=26) + \
        path(f'M{x},{y-37} Q{x-14},{y-52} {x-12},{y-41} Q{x-8},{y-36} {x},{y-37}', '#ffd24f', dk('#ffd24f', .3), .8) + path(f'M{x},{y-37} Q{x+14},{y-52} {x+12},{y-41} Q{x+8},{y-36} {x},{y-37}', '#ffd24f', dk('#ffd24f', .3), .8) + circ(x, y-37, 3, '#f2b330')
@sprite('gen_pouf')
def _(x, y):
    c = '#f29f6b'; s = shadow(TALL, 28) + cyl(x, y, 24, 26, c) + path(f'M{x-24},{y-14} A24,12 0 0 0 {x+24},{y-14}', 'none', dk(c, .25), 1.5) + circ(x, y-26, 2.4, dk(c, .3))
    return s + ell(x, y-26, 14, 6, lt(c, .12), .6)

if __name__ == '__main__':
    for name, (g, body) in S.items():
        open(os.path.join(OUT, name + '.svg'), 'w').write(svg(g, body))
    print(len(S), 'svg')
