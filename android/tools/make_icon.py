"""Vẽ icon 192x192 cho Crossplay Host: khối cỏ (Java) + điện thoại (Bedrock) nối nhau."""
import sys
from PIL import Image, ImageDraw
S = 4  # vẽ to rồi thu nhỏ cho mịn
W = 192 * S
im = Image.new("RGBA", (W, W), (0, 0, 0, 0))
d = ImageDraw.Draw(im)
d.rounded_rectangle([0, 0, W - 1, W - 1], radius=44 * S, fill=(28, 32, 40, 255))
# khối trái (PC / Java) – kiểu khối cỏ
def block(x, y, s, top, side):
    d.rectangle([x, y, x + s, y + s], fill=side)
    d.rectangle([x, y, x + s, y + s // 3], fill=top)
    for i in range(0, s, s // 4):
        d.rectangle([x + i, y + s // 3, x + i + s // 8, y + s // 3 + s // 8], fill=top)
block(26 * S, 70 * S, 56 * S, (106, 190, 70, 255), (134, 96, 67, 255))
# khối phải (điện thoại / Bedrock)
d.rounded_rectangle([118 * S, 56 * S, 166 * S, 140 * S], radius=8 * S, fill=(74, 158, 255, 255))
d.rounded_rectangle([124 * S, 64 * S, 160 * S, 128 * S], radius=3 * S, fill=(20, 40, 70, 255))
d.ellipse([138 * S, 131 * S, 146 * S, 137 * S], fill=(20, 40, 70, 255))
# cây cầu
d.arc([60 * S, 60 * S, 140 * S, 130 * S], 200, 340, fill=(240, 240, 240, 255), width=7 * S)
d.rectangle([78 * S, 92 * S, 122 * S, 99 * S], fill=(240, 240, 240, 255))
im = im.resize((192, 192), Image.LANCZOS)
im.save(sys.argv[1])
