import math, sys
from PIL import Image, ImageDraw

out_png, out_ico = sys.argv[1], sys.argv[2]
S = 1024
img = Image.new("RGBA", (S, S), (0, 0, 0, 0))

# Rounded-square background with a soft vertical gradient
bg = Image.new("RGBA", (S, S))
top, bot = (44, 56, 82), (24, 31, 47)
for y in range(S):
    t = y / (S - 1)
    c = tuple(int(top[i] + (bot[i] - top[i]) * t) for i in range(3)) + (255,)
    ImageDraw.Draw(bg).line([(0, y), (S, y)], fill=c)
mask = Image.new("L", (S, S), 0)
ImageDraw.Draw(mask).rounded_rectangle([40, 40, S - 40, S - 40], radius=220, fill=255)
img.paste(bg, (0, 0), mask)

d = ImageDraw.Draw(img)
cx, cy, r, w = S / 2, S / 2, 290, 74
amber = (243, 177, 60, 255)

# Refresh arc (open at the top-right) with an arrowhead
start, end = -50, 250  # degrees, PIL measures clockwise from 3 o'clock
d.arc([cx - r, cy - r, cx + r, cy + r], start=start, end=end, fill=amber, width=w)
# round cap at the tail
a0 = math.radians(start)
tx, ty = cx + (r - w / 2) * math.cos(a0), cy + (r - w / 2) * math.sin(a0)
d.ellipse([tx - w / 2, ty - w / 2, tx + w / 2, ty + w / 2], fill=amber)
# arrowhead at the end of the arc, pointing along the clockwise direction
a1 = math.radians(end)
mid_r = r - w / 2
px, py = cx + mid_r * math.cos(a1), cy + mid_r * math.sin(a1)
tang = (-math.sin(a1), math.cos(a1))      # clockwise tangent
norm = (math.cos(a1), math.sin(a1))       # outward normal
L, H = 150, 120
tip = (px + tang[0] * L * 0.85, py + tang[1] * L * 0.85)
b1 = (px + norm[0] * H, py + norm[1] * H)
b2 = (px - norm[0] * H, py - norm[1] * H)
d.polygon([tip, b1, b2], fill=amber)

# Play triangle in the middle
pr = 125
pts = [(cx - pr * 0.55, cy - pr), (cx - pr * 0.55, cy + pr), (cx + pr * 0.95, cy)]
d.polygon(pts, fill=(231, 235, 243, 255))

big = img
big.resize((256, 256), Image.LANCZOS).save(out_png)
big.resize((256, 256), Image.LANCZOS).save(
    out_ico, sizes=[(16, 16), (20, 20), (24, 24), (32, 32), (40, 40), (48, 48), (64, 64), (128, 128), (256, 256)])
print("ok")
