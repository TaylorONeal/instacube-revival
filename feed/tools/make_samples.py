#!/usr/bin/env python3
"""Generate the neutral sample content that ships with this repo, so a fresh clone renders a feed
without anyone's personal photos or art.

  python3 tools/make_samples.py

Writes (deterministic, safe to re-run):
  samples/photos/<category>/*.jpg         abstract stand-ins for photos (landscapes, shapes)
  themes/winter/art/*.jpg                 procedural backgrounds for the example winter theme
  themes/everyday/art/*.jpg               procedural backgrounds for the example everyday theme
  samples/calibration-800x600.jpg         the slide used to find the visible area of the screen
  samples/sample-weather.json             fake forecast so --weather-json works offline
Everything here is generated from code. No photos of real people or places.
"""
import json, math, os, random
from PIL import Image, ImageDraw, ImageFilter, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
W, H = 800, 600


def grad(w, h, top, bottom):
    img = Image.new("RGB", (w, h))
    d = ImageDraw.Draw(img)
    for y in range(h):
        t = y / (h - 1)
        d.line((0, y, w, y), fill=tuple(int(top[i] + (bottom[i] - top[i]) * t) for i in range(3)))
    return img


def mountains(rnd, w, h, sky_top, sky_bot, layers):
    img = grad(w, h, sky_top, sky_bot)
    d = ImageDraw.Draw(img)
    if rnd.random() < 0.7:  # sun or moon
        r = rnd.randint(30, 60); x = rnd.randint(150, w - 150); y = rnd.randint(60, h // 3)
        d.ellipse((x - r, y - r, x + r, y + r), fill=(255, 246, 220))
    for i, col in enumerate(layers):
        base = h * (0.45 + 0.15 * i)
        pts, x = [(0, h)], 0
        while x < w:
            pts.append((x, base - rnd.randint(0, int(h * 0.22 / (i + 1)))))
            x += rnd.randint(40, 120)
        pts += [(w, base - rnd.randint(0, int(h * 0.22 / (i + 1)))), (w, h)]
        d.polygon(pts, fill=col)
    return img.filter(ImageFilter.GaussianBlur(0.6))


def shapes(rnd, w, h, palette):
    img = Image.new("RGB", (w, h), palette[0])
    d = ImageDraw.Draw(img, "RGBA")
    for _ in range(14):
        c = palette[rnd.randint(1, len(palette) - 1)] + (rnd.randint(90, 200),)
        r = rnd.randint(40, 220); x = rnd.randint(0, w); y = rnd.randint(0, h)
        if rnd.random() < 0.5:
            d.ellipse((x - r, y - r, x + r, y + r), fill=c)
        else:
            d.rectangle((x - r, y - r // 2, x + r, y + r // 2), fill=c)
    return img.filter(ImageFilter.GaussianBlur(1.5))


def snowfall(img, rnd, n=180, col=(255, 255, 255)):
    d = ImageDraw.Draw(img, "RGBA")
    for _ in range(n):
        x, y, r = rnd.randint(0, img.width), rnd.randint(0, img.height), rnd.choice([1, 1, 2, 2, 3])
        d.ellipse((x - r, y - r, x + r, y + r), fill=col + (rnd.randint(120, 230),))
    return img


def flake(d, x, y, r, col, w=2):
    for a in range(0, 180, 60):
        dx, dy = r * math.cos(math.radians(a)), r * math.sin(math.radians(a))
        d.line((x - dx, y - dy, x + dx, y + dy), fill=col, width=w)
        for s in (0.55, -0.55):
            bx, by = x + dx * s, y + dy * s
            for b in (-35, 35):
                ang = math.radians(a + b)
                d.line((bx, by, bx + r * 0.3 * math.cos(ang) * (1 if s > 0 else -1),
                        by + r * 0.3 * math.sin(ang) * (1 if s > 0 else -1)), fill=col, width=w)


def save(img, path, q=86):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    img.convert("RGB").save(path, "JPEG", quality=q, optimize=True)


def sample_photos():
    rnd = random.Random(42)
    out = os.path.join(ROOT, "samples", "photos")
    skies = [((24, 40, 84), (240, 160, 120)), ((120, 170, 220), (230, 240, 250)), ((10, 14, 40), (60, 70, 120)),
             ((250, 200, 150), (255, 240, 220)), ((70, 110, 160), (200, 220, 230))]
    greens = [[(70, 90, 110), (40, 60, 70), (20, 30, 35)], [(110, 130, 150), (70, 90, 100), (30, 40, 50)],
              [(150, 160, 180), (90, 100, 130), (40, 50, 70)]]
    pals = [[(245, 240, 230), (220, 90, 70), (60, 120, 160), (240, 190, 80)],
            [(30, 34, 44), (90, 200, 190), (240, 120, 160), (250, 220, 120)],
            [(236, 230, 220), (120, 150, 110), (200, 160, 110), (90, 110, 140)]]
    sizes = [(800, 600), (600, 800), (800, 800), (800, 450)]  # mixed orientations, like real photos
    for cat, kind, n in (("Landscapes", "mtn", 6), ("Abstract", "shape", 6), ("Night", "night", 4)):
        for i in range(n):
            w, h = sizes[(i + len(cat)) % len(sizes)]
            if kind == "mtn":
                img = mountains(rnd, w, h, *skies[i % len(skies)], greens[i % len(greens)])
            elif kind == "shape":
                img = shapes(rnd, w, h, pals[i % len(pals)])
            else:
                img = snowfall(mountains(rnd, w, h, (6, 8, 24), (30, 40, 80), [(20, 24, 40), (10, 12, 22)]), rnd, 260)
            save(img, os.path.join(out, cat, f"sample-{i + 1:02d}.jpg"))


def winter_art():
    rnd = random.Random(7)
    d0 = os.path.join(ROOT, "themes", "winter", "art")
    bg = snowfall(mountains(rnd, 1600, 1200, (40, 70, 110), (200, 220, 235),
                            [(160, 180, 200), (110, 130, 160), (70, 90, 120)]), rnd, 500)
    save(bg, os.path.join(d0, "countdown.jpg"))
    bg2 = snowfall(grad(1600, 1200, (16, 40, 60), (60, 110, 120)), rnd, 700)
    save(bg2, os.path.join(d0, "weather.jpg"))
    bg3 = grad(1600, 1200, (220, 232, 240), (180, 200, 220))
    dd = ImageDraw.Draw(bg3)
    for _ in range(40):
        flake(dd, rnd.randint(0, 1600), rnd.randint(0, 1200), rnd.randint(20, 70), (255, 255, 255), 4)
    save(bg3, os.path.join(d0, "snow.jpg"))
    title = snowfall(mountains(rnd, 1600, 1200, (20, 30, 60), (120, 90, 120),
                               [(70, 60, 90), (40, 36, 60), (20, 18, 34)]), rnd, 600)
    save(title, os.path.join(d0, "title.jpg"))


def everyday_art():
    rnd = random.Random(11)
    d0 = os.path.join(ROOT, "themes", "everyday", "art")
    save(mountains(rnd, 1600, 1200, (120, 170, 220), (240, 230, 210),
                   [(120, 150, 130), (80, 110, 90), (40, 60, 50)]), os.path.join(d0, "weather.jpg"))
    save(shapes(rnd, 1600, 1200, [(245, 240, 230), (230, 180, 120), (140, 170, 160), (200, 120, 100)]),
         os.path.join(d0, "quote.jpg"))
    save(grad(1600, 1200, (30, 40, 60), (220, 150, 110)), os.path.join(d0, "title.jpg"))


def calibration():
    img = Image.new("RGB", (W, H), (200, 0, 0))  # red = the part you should NOT see
    d = ImageDraw.Draw(img)
    d.rectangle((100, 0, 699, 599), fill=(0, 140, 60))  # green = visible square if the bezel crops to 600x600
    d.rectangle((110, 10, 689, 589), outline=(255, 255, 255), width=2)
    for x in range(0, W, 50):
        d.line((x, 0, x, 12), fill=(255, 255, 255), width=1)
        d.text((x + 2, 14), str(x), fill=(255, 255, 255))
    for y in range(0, H, 50):
        d.line((0, y, 12, y), fill=(255, 255, 255), width=1)
        d.text((14, y + 2), str(y), fill=(255, 255, 255))
    try:
        f = ImageFont.truetype(os.path.join(ROOT, "fonts", "PlayfairDisplaySC-Bold.ttf"), 34)
    except OSError:
        f = None
    d.text((400, 280), "If you can see red,", fill=(255, 255, 255), anchor="mm", font=f)
    d.text((400, 330), "your visible area is wider.", fill=(255, 255, 255), anchor="mm", font=f)
    save(img, os.path.join(ROOT, "samples", "calibration-800x600.jpg"), 92)


def weather():
    rnd = random.Random(3)
    out = []
    for i in range(6):  # matches the 6 example cities in the themes
        tmax = [rnd.uniform(-8, 28) for _ in range(3)]
        out.append({"daily": {
            "time": ["2026-01-01", "2026-01-02", "2026-01-03"],
            "weather_code": [rnd.choice([0, 2, 3, 61, 71, 73]) for _ in range(3)],
            "temperature_2m_max": [round(t, 1) for t in tmax],
            "temperature_2m_min": [round(t - rnd.uniform(4, 10), 1) for t in tmax],
            "precipitation_probability_max": [rnd.randint(0, 90) for _ in range(3)],
            "snowfall_sum": [round(rnd.choice([0, 0, 0.5, 2.0]), 1) for _ in range(3)],
            "rain_sum": [round(rnd.choice([0, 0, 1.2, 4.0]), 1) for _ in range(3)],
            "showers_sum": [0, 0, 0]}})
    json.dump(out, open(os.path.join(ROOT, "samples", "sample-weather.json"), "w"), indent=1)


if __name__ == "__main__":
    sample_photos(); winter_art(); everyday_art(); calibration(); weather()
    print("samples written")
