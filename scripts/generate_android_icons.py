#!/usr/bin/env python3
"""Generate legacy Android launcher PNGs from the CubeDock icon geometry.

Adaptive icons (API 26+) use the vector drawables in res/drawable; these PNGs
are the legacy/round fallbacks and store/preview assets.
"""

from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter

ROOT = Path(__file__).resolve().parent.parent
RES = ROOT / "android" / "app" / "src" / "main" / "res"
S = 1024
DENSITIES = {
    "mdpi": 48,
    "hdpi": 72,
    "xhdpi": 96,
    "xxhdpi": 144,
    "xxxhdpi": 192,
}


def render_square() -> Image.Image:
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    px = img.load()
    c1, c2 = (21, 22, 41), (43, 36, 69)
    for y in range(S):
        for x in range(S):
            t = (x + y) / (2 * (S - 1))
            px[x, y] = (
                round(c1[0] + (c2[0] - c1[0]) * t),
                round(c1[1] + (c2[1] - c1[1]) * t),
                round(c1[2] + (c2[2] - c1[2]) * t),
                255,
            )

    glow = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    gd = ImageDraw.Draw(glow)
    gd.ellipse((40, 40, 600, 600), fill=(242, 160, 188, 36))
    gd.ellipse((520, 560, 1160, 1200), fill=(143, 227, 210, 28))
    img = Image.alpha_composite(img, glow.filter(ImageFilter.GaussianBlur(160)))

    mask = Image.new("L", (S, S), 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, S - 1, S - 1), radius=224, fill=255)
    img.putalpha(mask)

    d = ImageDraw.Draw(img, "RGBA")
    d.ellipse((250, 770, 790, 825), fill=(0, 0, 0, 55))
    d.rounded_rectangle((230, 716, 794, 772), radius=28, fill=(242, 160, 188, 240))
    d.rounded_rectangle((230, 758, 794, 778), radius=10, fill=(200, 116, 148, 190))
    d.rounded_rectangle((270, 724, 560, 734), radius=5, fill=(255, 235, 245, 120))

    t = (512, 250)
    r = (784, 394)
    b = (512, 538)
    left = (240, 394)
    lb = (240, 570)
    b2 = (512, 714)
    rb = (784, 570)
    d.polygon([t, r, b, left], fill=(255, 194, 214, 255))
    d.polygon([left, b, b2, lb], fill=(190, 172, 255, 255))
    d.polygon([r, rb, b2, b], fill=(127, 224, 204, 255))
    for a, c in [
        (t, r), (t, left), (left, b), (r, b), (b, b2),
        (left, lb), (r, rb), (lb, b2), (rb, b2),
    ]:
        d.line([a, c], fill=(20, 22, 37, 55), width=6)
    return img


def circle_crop(img: Image.Image) -> Image.Image:
    mask = Image.new("L", (S, S), 0)
    ImageDraw.Draw(mask).ellipse((0, 0, S - 1, S - 1), fill=255)
    out = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    out.paste(img, (0, 0), mask)
    return out


def main() -> None:
    square = render_square()
    round_icon = circle_crop(square)
    for density, size in DENSITIES.items():
        target = RES / f"mipmap-{density}"
        target.mkdir(parents=True, exist_ok=True)
        square.resize((size, size), Image.Resampling.LANCZOS).save(target / "ic_launcher.png")
        round_icon.resize((size, size), Image.Resampling.LANCZOS).save(target / "ic_launcher_round.png")
    (ROOT / "build").mkdir(parents=True, exist_ok=True)
    square.resize((512, 512), Image.Resampling.LANCZOS).save(ROOT / "build" / "icon-preview.png")
    print("generated launcher PNGs")


if __name__ == "__main__":
    main()
