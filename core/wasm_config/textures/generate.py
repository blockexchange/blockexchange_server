# generates the loading screen textures: BX logo in the top third, the progress bar of the client below
# usage: see wasm/README.md
import sys
from PIL import Image
logo_src, bg_src, fill_src, out = sys.argv[1:5]
W, H, TOP = 256, 72, 24

logo = Image.open(logo_src).convert("RGBA")
# key out the dark background (also the holes of the B)
px = logo.load()
for y in range(logo.height):
    for x in range(logo.width):
        r, g, b, a = px[x, y]
        if max(r, g, b) < 45 or (b > r + 10 and b > g + 10):
            px[x, y] = (0, 0, 0, 0)
logo = logo.crop(logo.getbbox())
h = TOP - 2
logo = logo.resize((round(logo.width * h / logo.height), h), Image.LANCZOS)

def compose(bar_src, with_logo):
    img = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    img.paste(Image.open(bar_src).convert("RGBA"), (0, TOP))
    if with_logo:
        img.alpha_composite(logo, ((W - logo.width) // 2, (TOP - h) // 2))
    return img

compose(bg_src, True).save(out + "/progress_bar_bg.png", optimize=True)
# the fill is drawn over the same rect with the size of the bg image: same size, transparent top
compose(fill_src, False).save(out + "/progress_bar.png", optimize=True)
