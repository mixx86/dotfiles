#!/usr/bin/env python3
"""phosphor wallpapers. python3 gen.py -> ~/.local/share/backgrounds/phosphor/<name>-<WxH>.png"""
import os, platform, random, socket
from PIL import Image, ImageDraw, ImageFont

OUT = os.path.expanduser("~/.local/share/backgrounds/phosphor")
FONT = "/usr/share/fonts/ax86-terminus-ttf-fonts/TerminusTTF-4.49.3.ttf"
SIZES = [(1920, 1080), (1440, 900)]
BG = (10, 10, 10)


def font(px):
    return ImageFont.truetype(FONT, px)


def sig(d, w, h, col=(48, 48, 48)):
    t = f"{socket.gethostname()}  {platform.system().lower()} {platform.release().split('-')[0]}"
    f = font(14)
    d.text((24, h - 32), t, font=f, fill=col)


def grid(w, h):
    im = Image.new("RGB", (w, h), BG); d = ImageDraw.Draw(im)
    for y in range(0, h, 24):
        for x in range(0, w, 24):
            d.point((x, y), fill=(34, 34, 34))
    sig(d, w, h)
    return im


def scan(w, h):
    im = Image.new("RGB", (w, h), BG); d = ImageDraw.Draw(im)
    for y in range(0, h, 3):
        d.line([(0, y), (w, y)], fill=(14, 14, 14))
    sig(d, w, h)
    return im


def prompt(w, h):
    im = Image.new("RGB", (w, h), BG); d = ImageDraw.Draw(im)
    f = font(28)
    user = os.environ.get("USER", "root")
    a = f"{user}@{socket.gethostname()} ~ $ "
    tw = d.textlength(a, font=f)
    cw = d.textlength("M", font=f)
    x = (w - tw - cw) // 2; y = h // 2 - 14
    d.text((x, y), a, font=f, fill=(56, 56, 56))
    d.rectangle([x + tw, y + 2, x + tw + cw - 2, y + 30], fill=(80, 80, 80))
    return im


def hexdump(w, h):
    im = Image.new("RGB", (w, h), BG); d = ImageDraw.Draw(im)
    f = font(14); lh = 18
    src = "/usr/bin/ls"
    data = open(src, "rb").read()
    rows = h // lh + 1
    hl = random.Random(7).randrange(rows // 3, rows // 3 * 2)
    for r in range(rows):
        off = r * 16
        chunk = data[off:off + 16]
        hx = " ".join(f"{b:02x}" for b in chunk)
        asc = "".join(chr(b) if 32 <= b < 127 else "." for b in chunk)
        line = f"{off:08x}  {hx:<47}  |{asc}|"
        col = (70, 70, 70) if r == hl else (22, 22, 22)
        d.text((24, 12 + r * lh), line, font=f, fill=col)
        if r == hl:
            d.text((24 + d.textlength(line + "  ", font=f), 12 + r * lh),
                   "<- pc", font=f, fill=(208, 112, 112))
    return im


def mono(w, h):
    im = Image.new("RGB", (w, h), BG); d = ImageDraw.Draw(im)
    sig(d, w, h)
    return im


def topo(w, h):
    """curvas de nivel de ruido suave, muy tenues"""
    from PIL import ImageFilter
    rnd = random.Random(86)
    small = Image.new("L", (12, 8))
    small.putdata([rnd.randrange(40, 216) for _ in range(12 * 8)])
    field = small.resize((w, h), Image.BICUBIC).filter(ImageFilter.GaussianBlur(40))
    from PIL import ImageOps
    field = ImageOps.autocontrast(field)
    levels = field.point(lambda v: (v // 18) * 18)         # cuantizar
    edges = levels.filter(ImageFilter.FIND_EDGES).point(lambda v: 255 if v else 0)
    im = Image.new("RGB", (w, h), BG)
    im.paste((30, 30, 30), mask=edges)
    sig(ImageDraw.Draw(im), w, h)
    return im


def dither(w, h):
    """degradado radial con dithering Floyd-Steinberg en 1 bit, retro"""
    g = Image.radial_gradient("L").resize((w, h), Image.BICUBIC)
    g = g.point(lambda v: int(max(0, 255 - v * 1.6) * 0.55))   # centro-abajo mas claro
    g = g.transform((w, h), Image.AFFINE, (1, 0, 0, 0, 1, -h * 0.35), Image.BICUBIC)
    bits = g.convert("1", dither=Image.Dither.FLOYDSTEINBERG)
    im = Image.new("RGB", (w, h), BG)
    im.paste((26, 26, 26), mask=bits)
    return im


STYLES = {"grid": grid, "scan": scan, "prompt": prompt, "hexdump": hexdump, "mono": mono,
          "topo": topo, "dither": dither}

if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    for name, fn in STYLES.items():
        for w, h in SIZES:
            fn(w, h).save(f"{OUT}/{name}-{w}x{h}.png", optimize=True)
            print(f"{OUT}/{name}-{w}x{h}.png")
