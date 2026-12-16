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


ASM = """\
    .section .text.vectors, "ax"
    .align 11
el2_vectors:
    // current EL, SP0
    ventry  sync_invalid_el2t
    ventry  irq_invalid_el2t
    ventry  fiq_invalid_el2t
    ventry  serror_invalid_el2t
    // current EL, SPx
    ventry  el2_sync
    ventry  el2_irq
    ventry  fiq_invalid_el2h
    ventry  el2_serror
    // lower EL, AArch64
    ventry  guest_sync
    ventry  guest_irq
    ventry  guest_fiq
    ventry  guest_serror

guest_sync:
    stp     x0, x1, [sp, #-16]!
    mrs     x0, esr_el2
    lsr     x1, x0, #26             // EC
    cmp     x1, #0x16               // HVC64
    b.eq    handle_hvc
    cmp     x1, #0x24               // DABT_LOW
    b.eq    handle_dabt
    mrs     x1, far_el2
    mrs     x0, hpfar_el2
    b       guest_trap

handle_hvc:
    ldp     x0, x1, [sp], #16
    save_guest_regs
    mov     x0, sp
    bl      do_hvc
    restore_guest_regs
    eret
"""


def asm(w, h):
    im = Image.new("RGB", (w, h), BG); d = ImageDraw.Draw(im)
    f = font(16); lh = 20
    lines = ASM.splitlines()
    x = w - 520; y = (h - len(lines) * lh) // 2
    for k, ln in enumerate(lines):
        hot = "eret" in ln
        d.text((x - 56, y + k * lh), f"{k + 1:3d}", font=f, fill=(24, 24, 24))
        d.text((x, y + k * lh), ln, font=f, fill=(84, 84, 84) if hot else (34, 34, 34))
    return im


def regs(w, h):
    """volcado de registros aarch64 abajo a la derecha, como un panic"""
    im = Image.new("RGB", (w, h), BG); d = ImageDraw.Draw(im)
    f = font(14); lh = 18
    rnd = random.Random(0x86)
    out = ["(XEN) ----[ Xen-4.21  arm64  debug=y  Not tainted ]----",
           "(XEN) CPU:    0",
           "(XEN) PC:     00000a00002a4c18 do_trap_guest_sync+0x1a0/0x5f8",
           "(XEN) LR:     00000a00002a4b9c",
           "(XEN) SP:     00008000fff2fd60",
           "(XEN) CPSR:   0000000080000249 MODE:64-bit EL2h (Hypervisor, handler)",
           "(XEN)"]
    for r in range(0, 30, 3):
        cells = [f"X{n}: {rnd.getrandbits(64):016x}" for n in range(r, min(r + 3, 30))]
        out.append("(XEN)      " + "  ".join(f"{c:<24}" for c in cells))
    out += ["(XEN)",
            "(XEN)  ESR_EL2: 0000000093c08007  EC=0x24 DABT_LOW  ISV=1 SAS=2 SRT=1 WnR=0",
            "(XEN)  HPFAR_EL2: 0000000000900000  FAR_EL2: 0000000009000018",
            "(XEN)"]
    y = h - 48 - len(out) * lh
    x = w - 24 - max(d.textlength(s, font=f) for s in out)
    for k, s in enumerate(out):
        col = (70, 60, 60) if "ESR" in s else (30, 30, 30)
        d.text((x, y + k * lh), s, font=f, fill=col)
    return im


STYLES = {"grid": grid, "scan": scan, "prompt": prompt, "hexdump": hexdump, "mono": mono,
          "topo": topo, "dither": dither, "asm": asm, "regs": regs}

if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    for name, fn in STYLES.items():
        for w, h in SIZES:
            fn(w, h).save(f"{OUT}/{name}-{w}x{h}.png", optimize=True)
            print(f"{OUT}/{name}-{w}x{h}.png")
