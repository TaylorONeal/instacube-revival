#!/usr/bin/env python3
"""Resize a folder of photos for the cube, keeping your category folders.

  python3 tools/prep_photos.py ~/Pictures/for-the-cube photos

Input:  <src>/<category>/*.jpg|jpeg|png|heic(if pillow-heif is installed)
Output: <dst>/<category>/<name>.jpg, scaled to fit 800x600, never cropped, EXIF rotation applied,
        and ALL metadata (GPS location, camera, dates) dropped, because only pixels are re-saved.
render.py then fits each whole photo inside the visible 600x600 square with a blurred fill.
"""
import os, sys
from PIL import Image, ImageOps

try:  # optional: iPhone HEIC support
    from pillow_heif import register_heif_opener
    register_heif_opener()
except ImportError:
    pass

W, H = 800, 600
EXT = (".jpg", ".jpeg", ".png", ".heic", ".heif", ".webp")


def prep(src, dst):
    im = ImageOps.exif_transpose(Image.open(src)).convert("RGB")
    im = ImageOps.contain(im, (W, H), Image.LANCZOS)
    clean = Image.new("RGB", im.size)  # copy pixels only: no EXIF, no GPS, no ICC surprises
    clean.paste(im)
    clean.save(dst, "JPEG", quality=88, optimize=True)


def main(src_root, out_root):
    n = 0
    for cat in sorted(os.listdir(src_root)):
        cdir = os.path.join(src_root, cat)
        if not os.path.isdir(cdir) or cat.startswith("."):
            continue
        os.makedirs(os.path.join(out_root, cat), exist_ok=True)
        for f in sorted(os.listdir(cdir)):
            if not f.lower().endswith(EXT):
                continue
            dst = os.path.join(out_root, cat, os.path.splitext(f)[0] + ".jpg")
            try:
                prep(os.path.join(cdir, f), dst)
                n += 1
            except Exception as e:
                print("skip", f, e, file=sys.stderr)
    print(n, "photos written to", out_root)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(sys.argv[1], sys.argv[2])
