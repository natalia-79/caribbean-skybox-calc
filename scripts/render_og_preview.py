#!/usr/bin/env python3
"""Render the 1200x630 LandedTT social preview card (public/og-preview.png).

Usage: python3 scripts/render_og_preview.py [output.png]

Requires Pillow. Uses the Fraunces and Outfit fonts when installed and falls
back to common serif/sans fonts otherwise, so it also runs on CI runners.
"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT_PATH = Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT / 'public' / 'og-preview.png'


def find_font(candidates):
    for c in candidates:
        if Path(c).exists():
            return c
    return None

from PIL import Image, ImageDraw, ImageFont, ImageFilter
W, H = 1200, 630
img = Image.new('RGB', (W, H), '#f3efe6')
d = ImageDraw.Draw(img)
# soft teal glow top-left
glow = Image.new('RGBA', (W, H), (0, 0, 0, 0))
gd = ImageDraw.Draw(glow)
gd.ellipse((-260, -300, 620, 420), fill=(15, 110, 107, 34))
glow = glow.filter(ImageFilter.GaussianBlur(60))
img = Image.alpha_composite(img.convert('RGBA'), glow)
d = ImageDraw.Draw(img)

FR = find_font([
    '/usr/share/fonts/truetype/sand-box/google/Fraunces/Fraunces-VariableFont_SOFT,WONK,opsz,wght.ttf',
    '/usr/share/fonts/truetype/dejavu/DejaVuSerif-Bold.ttf',
    '/usr/share/fonts/truetype/liberation/LiberationSerif-Bold.ttf',
])
OUT = find_font([
    '/usr/share/fonts/truetype/sand-box/google/Outfit/Outfit-VariableFont_wght.ttf',
    '/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf',
    '/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf',
])
def fraunces(size, weight=700):
    f = ImageFont.truetype(FR, size)
    try:
        f.set_variation_by_name('Bold' if weight >= 700 else 'Regular')
    except Exception:
        pass
    return f
def outfit(size, weight=500):
    f = ImageFont.truetype(OUT, size)
    try:
        f.set_variation_by_name({450: 'Regular', 500: 'Medium', 600: 'SemiBold', 700: 'Bold'}[weight])
    except Exception:
        pass
    return f

teal = '#0f6e6b'; teal_dark = '#0a4f4d'; ink = '#14202b'; muted = '#5d6b76'; red = '#c8102e'; paper = '#fffdf8'; line = '#e2d9c8'; good = '#1f7a4d'

# brand mark
mx, my, ms = 72, 64, 76
d.rounded_rectangle((mx, my, mx + ms, my + ms), radius=22, fill=teal)
d.polygon([(mx + 17, my + 50), (mx + 38, my + 17), (mx + 59, my + 50)], fill='#f4efe4')
d.rectangle((mx + 24, my + 54, mx + 52, my + 61), fill=red)
d.text((mx + ms + 20, my + 4), 'LandedTT', font=outfit(40, 700), fill=ink)
d.text((mx + ms + 22, my + 50), 'Skybox rates & landed cost', font=outfit(22, 500), fill=muted)

# eyebrow
d.text((72, 190), 'TRINIDAD & TOBAGO  ·  13 MIAMI SKYBOX COURIERS', font=outfit(21, 600), fill=teal_dark)

# headline
h = fraunces(56, 700)
d.text((70, 232), 'Compare T&T', font=h, fill=ink)
d.text((70, 300), 'skybox shipping', font=h, fill=ink)
d.text((70, 368), 'costs in seconds.', font=h, fill=teal)

# description
b = outfit(27, 450)
d.text((72, 486), 'See exact freight, customs duty,', font=b, fill=muted)
d.text((72, 522), '7% OPT, and VAT before you order.', font=b, fill=muted)

# right card: ranked totals
cx0, cy0, cx1, cy1 = 660, 150, 1136, 540
shadow = Image.new('RGBA', (W, H), (0, 0, 0, 0))
sd = ImageDraw.Draw(shadow)
sd.rounded_rectangle((cx0, cy0 + 14, cx1, cy1 + 18), radius=30, fill=(20, 32, 43, 40))
shadow = shadow.filter(ImageFilter.GaussianBlur(18))
img = Image.alpha_composite(img, shadow)
d = ImageDraw.Draw(img)
d.rounded_rectangle((cx0, cy0, cx1, cy1), radius=30, fill=paper, outline=line, width=2)
d.text((cx0 + 30, cy0 + 26), 'Ranked landed cost', font=fraunces(32, 700), fill=ink)
d.text((cx0 + 30, cy0 + 70), 'Example: US$80 clothing · 2 lb · Trinidad', font=outfit(19, 500), fill=muted)

rows = [('1', 'Blue Sky Shipping', 'TT$850.42', 'US$125.59', True),
        ('2', 'Swiftbox T&T', 'TT$851.20', 'US$125.70', False),
        ('3', 'CAL Jetpak', 'TT$857.20', 'US$126.59', False)]
y = cy0 + 112
for rank, name, ttd, usd, best in rows:
    d.rounded_rectangle((cx0 + 22, y, cx1 - 22, y + 82), radius=18, fill='#f3faf9' if best else '#fbf8f1', outline='#9dcdc8' if best else line, width=2)
    d.rounded_rectangle((cx0 + 36, y + 18, cx0 + 82, y + 64), radius=14, fill=teal if best else '#efe8d8')
    rw = d.textlength(rank, font=outfit(24, 700))
    d.text((cx0 + 59 - rw / 2, y + 26), rank, font=outfit(24, 700), fill='white' if best else ink)
    d.text((cx0 + 96, y + 26), name, font=outfit(23, 600), fill=ink)
    tw = d.textlength(ttd, font=outfit(25, 700))
    d.text((cx1 - 38 - tw, y + 16), ttd, font=outfit(25, 700), fill=good if best else ink)
    uw = d.textlength(usd, font=outfit(18, 500))
    d.text((cx1 - 38 - uw, y + 48), usd, font=outfit(18, 500), fill=muted)
    y += 92

# bottom accent stripe
d.rectangle((0, H - 12, W, H), fill=teal)
d.rectangle((0, H - 12, 400, H), fill=red)
img.convert('RGB').save(OUT_PATH, optimize=True)
print('saved')
