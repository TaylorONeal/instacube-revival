#!/usr/bin/env python3
"""Instacube / Hashtag Cube (#Cube) feed renderer.

Builds every slide for one theme as 800x600 baseline JPEGs plus manifest.json.
Art is made once (AI or hand). Text that changes (dates, countdown, weather)
is drawn here, every run, so it is always correct and never AI-garbled.

  python3 render.py --theme themes/winter --photos samples/photos --out /tmp/feed
  python3 render.py ... --weather-json wx.json   # use cached weather (offline)
  python3 render.py ... --date 2026-12-20        # preview another day
"""
import argparse, datetime as dt, hashlib, json, math, os, random, shutil, sys, urllib.request
from PIL import Image, ImageDraw, ImageFilter, ImageFont, ImageOps

ROOT = os.path.dirname(os.path.abspath(__file__))
W, H = 800, 600
SAFE_L, SAFE_R = 100, 700  # visible square if the bezel crops to 600x600


# ---------- helpers ----------
def hexrgb(h):
    h = h.lstrip("#"); return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4))


class Ctx:
    def __init__(self, theme_dir):
        self.dir = theme_dir
        self.t = json.load(open(os.path.join(theme_dir, "theme.json")))
        self.p = {k: hexrgb(v) for k, v in self.t["palette"].items()}
        self._fonts = {}

    def font(self, key, size):
        k = (key, size)
        if k not in self._fonts:
            path = self.t["fonts"][key]
            for base in (self.dir, ROOT):
                if os.path.exists(os.path.join(base, path)):
                    path = os.path.join(base, path); break
            self._fonts[k] = ImageFont.truetype(path, size)
        return self._fonts[k]

    def art(self, rel):
        path = os.path.join(self.dir, rel) if rel else None
        if path and os.path.exists(path):
            img = ImageOps.fit(Image.open(path).convert("RGB"), (W, H), Image.LANCZOS)
            if rel in self.t.get("printed_footers", []):
                img.info["printed_footer"] = True
            return img
        return None


def parchment(ctx, seed=1):
    """Procedural fallback: aged paper, vignette, double gold rule."""
    rnd = random.Random(seed)
    base = Image.new("RGB", (W, H), ctx.p["parchment"])
    noise = Image.effect_noise((W, H), 18).convert("L").filter(ImageFilter.GaussianBlur(1.2))
    base = Image.composite(base, Image.new("RGB", (W, H), (222, 205, 170)), noise.point(lambda v: 150 + v // 3))
    vig = Image.new("L", (W, H), 0)
    ImageDraw.Draw(vig).ellipse((-160, -140, W + 160, H + 140), fill=255)
    vig = vig.filter(ImageFilter.GaussianBlur(90))
    base = Image.composite(base, Image.new("RGB", (W, H), (176, 150, 110)), vig)
    d = ImageDraw.Draw(base)
    g = ctx.p["gold"]
    d.rectangle((14, 14, W - 15, H - 15), outline=g, width=3)
    d.rectangle((22, 22, W - 23, H - 23), outline=g, width=1)
    for _ in range(26):  # a few drifting flakes in the margins
        x = rnd.choice([rnd.randint(30, 95), rnd.randint(705, 770)]); y = rnd.randint(30, 570)
        flake(d, x, y, rnd.randint(4, 9), ctx.p["teal"])
    return base


def flake(d, x, y, r, col, w=1):
    for a in range(0, 180, 60):
        dx, dy = r * math.cos(math.radians(a)), r * math.sin(math.radians(a))
        d.line((x - dx, y - dy, x + dx, y + dy), fill=col, width=w)


def panel(img, box, alpha=200, radius=18, color=(243, 233, 210)):
    ov = Image.new("RGBA", img.size, (0, 0, 0, 0))
    ImageDraw.Draw(ov).rounded_rectangle(box, radius, fill=color + (alpha,), outline=(176, 141, 60, 255), width=2)
    result = Image.alpha_composite(img.convert("RGBA"), ov).convert("RGB")
    result.info.update(img.info)
    return result


def text_c(d, xy, s, font, fill, shadow=None, anchor="mm"):
    if shadow:
        d.text((xy[0] + 2, xy[1] + 2), s, font=font, fill=shadow, anchor=anchor)
    d.text(xy, s, font=font, fill=fill, anchor=anchor)


def fit_font(ctx, key, s, max_w, start, min_size=14):
    size = start
    while size > min_size and ctx.font(key, size).getlength(s) > max_w:
        size -= 2
    return ctx.font(key, size)


def footer(ctx, img, text=None, color=None):
    if img.info.get("printed_footer") and text is None:
        return img
    if not (text or ctx.t.get("footer")):
        return img
    d = ImageDraw.Draw(img)
    d.text((W // 2, H - 30), text or ctx.t["footer"], font=ctx.font("script", 30), fill=color or ctx.p["cranberry"],
           anchor="mm", stroke_width=3, stroke_fill=ctx.p["parchment"])
    return img


def nice_date(day):
    return day.strftime("%A, %B ") + str(day.day) + day.strftime(", %Y")


# ---------- weather ----------
WMO = {0: "Clear", 1: "Mostly clear", 2: "Partly cloudy", 3: "Cloudy", 45: "Fog", 48: "Fog",
       51: "Drizzle", 53: "Drizzle", 55: "Drizzle", 56: "Icy drizzle", 57: "Icy drizzle",
       61: "Rain", 63: "Rain", 65: "Heavy rain", 66: "Icy rain", 67: "Icy rain",
       71: "Snow", 73: "Snow", 75: "Heavy snow", 77: "Snow grains", 80: "Showers", 81: "Showers",
       82: "Downpours", 85: "Snow showers", 86: "Snow showers", 95: "Storms", 96: "Storms", 99: "Storms"}


def fetch_weather(cities):
    # Open-Meteo: free, no API key, attribution appreciated (https://open-meteo.com/).
    q = ("https://api.open-meteo.com/v1/forecast?latitude=%s&longitude=%s"
         "&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,"
         "snowfall_sum,rain_sum,showers_sum&timezone=auto&forecast_days=3"
         % (",".join(str(c["lat"]) for c in cities), ",".join(str(c["lon"]) for c in cities)))
    req = urllib.request.Request(q, headers={"User-Agent": "instacube-revival/1.0"})
    data = json.load(urllib.request.urlopen(req, timeout=30))
    return data if isinstance(data, list) else [data]


def snow_chance(daily):
    """Chance of any snow in the next 3 days, from precip probability x snow share."""
    miss = 1.0
    for i in range(len(daily["time"])):
        p = (daily["precipitation_probability_max"][i] or 0) / 100
        snow_cm = daily["snowfall_sum"][i] or 0
        rain = (daily["rain_sum"][i] or 0) + (daily["showers_sum"][i] or 0)
        tmax, tmin = daily["temperature_2m_max"][i], daily["temperature_2m_min"][i]
        if snow_cm + rain > 0:
            snow_mm = snow_cm / 0.7  # Open-Meteo: 1 mm water ~ 0.7 cm snow
            frac = snow_mm / (snow_mm + rain)
        else:
            frac = 1.0 if tmax <= 1 else (0.4 if tmin <= 0 else 0.0)
        miss *= 1 - p * frac
    return int(round((1 - miss) * 20)) * 5  # nearest 5%


def temp(ctx, c):
    """Open-Meteo returns Celsius. theme.json weather.units: "F" or "C"."""
    return round(c * 9 / 5 + 32) if ctx.t["weather"].get("units", "C").upper() == "F" else round(c)


def wx_icon(d, x, y, code, ink, r=14):
    cloud = lambda: [d.ellipse((x - r, y - r * .4, x, y + r * .5), outline=ink, width=2),
                     d.ellipse((x - r * .5, y - r * .9, x + r * .6, y + r * .3), outline=ink, width=2),
                     d.ellipse((x, y - r * .4, x + r, y + r * .5), outline=ink, width=2)]
    if code in (0, 1):
        d.ellipse((x - r * .5, y - r * .5, x + r * .5, y + r * .5), outline=ink, width=2)
        for a in range(0, 360, 45):
            c, s = math.cos(math.radians(a)), math.sin(math.radians(a))
            d.line((x + c * r * .75, y + s * r * .75, x + c * r * 1.1, y + s * r * 1.1), fill=ink, width=2)
        return
    cloud()
    if code in (51, 53, 55, 61, 63, 65, 80, 81, 82, 56, 57, 66, 67):
        for dx in (-7, 0, 7):
            d.line((x + dx, y + r * .7, x + dx - 3, y + r * 1.2), fill=ink, width=2)
    elif code in (71, 73, 75, 77, 85, 86):
        for dx in (-8, 0, 8):
            flake(d, x + dx, y + r * 1.0, 3, ink)
    elif code in (95, 96, 99):
        d.line((x, y + r * .5, x - 4, y + r * 1.0, x + 2, y + r * 1.0, x - 2, y + r * 1.5), fill=ink, width=2)


# ---------- cards ----------
def card_countdown(ctx, day):
    cd = ctx.t["countdown"]
    target = dt.date(day.year, cd["month"], cd["day"])
    if day > target:
        target = dt.date(day.year + 1, cd["month"], cd["day"])
    n = (target - day).days
    img = ctx.art(cd.get("art")) or parchment(ctx, 7)
    img = panel(img, (177, 332, 623, 526), alpha=218)
    d = ImageDraw.Draw(img)
    ink, red, pine = ctx.p["ink"], ctx.p["cranberry"], ctx.p["pine"]
    if n == 0:
        text_c(d, (400, 405), cd.get("today_text", "Today!"), fit_font(ctx, "script", cd.get("today_text", "Today!"), 420, 62), red)
    else:
        text_c(d, (400, 379), str(n), ctx.font("display", 76), red)
        label = (cd.get("unit_many", "days") if n > 1 else cd.get("unit_one", "day")) + " until " + cd.get("event", "the big day")
        text_c(d, (400, 447), label, fit_font(ctx, "caps", label, 420, 31), pine)
    text_c(d, (400, 494), nice_date(day), ctx.font("italic", 22), ink)
    return footer(ctx, img)


def card_weather(ctx, day, wx):
    cities = ctx.t["weather"]["cities"]
    img = ctx.art(ctx.t["weather"].get("art")) or parchment(ctx, 11)
    img = panel(img, (110, 40, 690, 535), alpha=225)
    d = ImageDraw.Draw(img)
    ink, red, pine = ctx.p["ink"], ctx.p["cranberry"], ctx.p["pine"]
    title = ctx.t["weather"].get("title", "Weather")
    text_c(d, (400, 82), title, fit_font(ctx, "display", title, 540, 34), red)
    text_c(d, (400, 118), nice_date(day), ctx.font("italic", 22), ink)
    y0, step = 165, 50
    for i, (c, w) in enumerate(zip(cities, wx)):
        dl = w["daily"]; y = y0 + i * step
        code = dl["weather_code"][0]
        if i % 2 == 0:
            d.rectangle((130, y - 23, 670, y + 23), fill=(234, 221, 192))
        d.text((145, y), c["name"], font=ctx.font("body", 28), fill=ink, anchor="lm")
        wx_icon(d, 418, y - 3, code, pine)
        d.text((448, y), WMO.get(code, ""), font=ctx.font("italic", 20), fill=ink, anchor="lm")
        hi, lo = temp(ctx, dl["temperature_2m_max"][0]), temp(ctx, dl["temperature_2m_min"][0])
        d.text((655, y), f"{hi}° / {lo}°", font=ctx.font("body", 26), fill=red, anchor="rm")
    return footer(ctx, img)


def card_snow(ctx, day, wx):
    cities = ctx.t["weather"]["cities"]
    img = ctx.art(ctx.t["weather"].get("snow_art")) or parchment(ctx, 13)
    img = panel(img, (110, 158, 690, 563), alpha=225, color=(236, 242, 246))
    d = ImageDraw.Draw(img)
    ink, red, teal = ctx.p["ink"], ctx.p["cranberry"], ctx.p["teal"]
    text_c(d, (400, 189), ctx.t["weather"].get("snow_title", "Will It Snow?"), ctx.font("display", 38), teal)
    text_c(d, (400, 220), "Chance of snow, next 3 days  ·  " + day.strftime("%b ") + str(day.day), ctx.font("italic", 22), ink)
    rows = sorted(((snow_chance(w["daily"]), c["name"]) for c, w in zip(cities, wx)), reverse=True)
    y0, step = 260, 44
    for i, (pct, name) in enumerate(rows):
        y = y0 + i * step
        d.text((145, y), name, font=ctx.font("body", 28), fill=ink, anchor="lm")
        bx0, bx1 = 370, 560  # bar
        d.rounded_rectangle((bx0, y - 9, bx1, y + 9), 9, outline=teal, width=2)
        if pct:
            d.rounded_rectangle((bx0, y - 9, bx0 + max(18, (bx1 - bx0) * pct // 100), y + 9), 9, fill=teal)
        quip = "not a flake" if pct == 0 else f"{pct}%"
        d.text((655, y), quip, font=ctx.font("italic" if pct == 0 else "body", 24 if pct == 0 else 28),
               fill=red if pct >= 50 else ink, anchor="rm")
    return footer(ctx, img)


def card_static(ctx, spec):
    img = ctx.art(spec.get("art")) or parchment(ctx, 3)
    t = spec.get("text")
    if t:
        d = ImageDraw.Draw(img)
        x0, y0, x1, y1 = t["box"]
        f = fit_font(ctx, t["font"], t["value"], x1 - x0, t["size"])
        text_c(d, ((x0 + x1) // 2, (y0 + y1) // 2), t["value"], f, hexrgb(t["color"]))
    if spec["id"] == "title" and not ctx.art(spec.get("art")):
        # No title art yet: letter the theme's title card text onto the procedural background.
        tc = ctx.t.get("title_card", {})
        d = ImageDraw.Draw(img)
        l1, l2 = tc.get("line1", ctx.t.get("title", "")), tc.get("line2", "")
        text_c(d, (400, 250), l1, fit_font(ctx, "script", l1, 520, 110), ctx.p["cranberry"])
        if l2:
            text_c(d, (400, 360), l2, fit_font(ctx, "display", l2, 520, 52), ctx.p["pine"])
    return img


def card_lyric(ctx, spec):
    art = ctx.art(spec.get("art"))
    img = art or parchment(ctx, int(hashlib.md5(spec["id"].encode()).hexdigest()[:6], 16))
    lines = spec["lines"]
    box = (150, 150, 650, 450) if not art else (150, 312, 650, 494)
    img = panel(img, box, alpha=210)
    d = ImageDraw.Draw(img)
    cy = (box[1] + box[3]) // 2
    lh = 40 if not art else 36
    top = cy - lh * (len(lines) - 1) / 2 - 14
    for i, ln in enumerate(lines):
        f = fit_font(ctx, "italic", ln, box[2] - box[0] - 40, 34 if not art else 30)
        text_c(d, (400, top + i * lh), ln, f, ctx.p["ink"])
    text_c(d, (400, box[3] - 22), f"{spec['song']}  ·  {spec['year']}", ctx.font("caps", 18), ctx.p["pine"])
    return footer(ctx, img)


def trim_bars(im, tol=10):
    """Remove flat letterbox/pillarbox bars (any uniform color, e.g. #181818)."""
    g = im.convert("L"); w, h = g.size; px = g.load()
    ref = px[0, 0]
    flat_row = lambda y: all(abs(px[x, y] - ref) <= tol for x in range(0, w, 4))
    flat_col = lambda x: all(abs(px[x, y] - ref) <= tol for y in range(0, h, 4))
    t, b, l, r = 0, h - 1, 0, w - 1
    while t < b and flat_row(t): t += 1
    while b > t and flat_row(b): b -= 1
    while l < r and flat_col(l): l += 1
    while r > l and flat_col(r): r -= 1
    if (r - l) * (b - t) < 0.3 * w * h:
        return im
    return im.crop((l, t, r + 1, b + 1))


def photo_slide(path):
    im = Image.open(path)
    im = ImageOps.exif_transpose(im).convert("RGB")
    # photos from tools/prep_photos.py have no bars; trim_bars() is kept for old letterboxed files only
    if im.size == (600, 600) and im.convert("L").getpixel((0, 0)) < 40:
        im = trim_bars(im)
    bg = ImageOps.fit(im, (W, H), Image.LANCZOS).filter(ImageFilter.GaussianBlur(24))
    bg = Image.blend(bg, Image.new("RGB", (W, H), (20, 18, 14)), 0.35)
    # The cube only shows the centered 600x600 square (x 100..700, measured with a calibration slide).
    # Whole photo goes inside it, uncropped; the blurred copy fills the hidden sides and any gaps.
    fg = ImageOps.contain(im, (600, 600), Image.LANCZOS)
    bg.paste(fg, (100 + (600 - fg.width) // 2, (600 - fg.height) // 2))
    return bg


# ---------- build ----------
def save(img, out, name):
    img.save(os.path.join(out, name), "JPEG", quality=84, optimize=True, progressive=False)
    return name


def build_moments(ctx, out):
    """Scheduled full-screen moments (e.g. an hourly fireplace). Files are immutable (versioned names),
    copied to out/moments/<id>/. The schedule is in local time; utc_offset_minutes is today's offset for
    the build's TZ environment variable, refreshed on every build, so DST is handled within half a day."""
    res = []
    offset = int(dt.datetime.now().astimezone().utcoffset().total_seconds() // 60)
    for m in ctx.t.get("moments", []):
        src = os.path.join(ROOT, m["dir"])
        meta_path = os.path.join(src, "moment.json")
        if not os.path.exists(meta_path):
            print(f"moment {m['id']}: {meta_path} missing, skipped", file=sys.stderr)
            continue
        meta = json.load(open(meta_path))
        dst = os.path.join(out, "moments", m["id"])
        os.makedirs(dst, exist_ok=True)
        entry = {"id": m["id"], "title": meta.get("title", m["id"]), "fade_seconds": m.get("fade_seconds", 1.5)}
        for kind in ("video", "audio"):
            if kind not in meta:
                continue
            f = dict(meta[kind])
            shutil.copyfile(os.path.join(src, f["file"]), os.path.join(dst, f["file"]))
            f["file"] = f"moments/{m['id']}/{f['file']}"
            entry[kind] = f
        entry["schedule"] = dict(m["schedule"], timezone=os.environ.get("TZ", "UTC"), utc_offset_minutes=offset)
        res.append(entry)
    return res


def build(theme_dir, photos_dir, out, day, wx_json=None, max_photos=None, audio_dir=None):
    ctx = Ctx(theme_dir)
    os.makedirs(out, exist_ok=True)
    cards = {}
    # Every card kind is optional: leave a section out of theme.json and that card is simply skipped.
    for s in ctx.t.get("static_cards", []):
        cards.setdefault(s.get("group", s["id"]), []).append(save(card_static(ctx, s), out, f"card-{s['id']}.jpg"))
    if ctx.t.get("lyric_cards"):
        cards["lyric"] = [save(card_lyric(ctx, s), out, f"card-{s['id']}.jpg") for s in ctx.t["lyric_cards"]]
    if "countdown" in ctx.t:
        cards["countdown"] = [save(card_countdown(ctx, day), out, "card-countdown.jpg")]
    wx = None
    if "weather" in ctx.t:
        try:
            wx = json.load(open(wx_json)) if wx_json else fetch_weather(ctx.t["weather"]["cities"])
            if not wx_json:
                json.dump(wx, open(os.path.join(out, "weather.json"), "w"))
        except Exception as e:
            print("weather unavailable, skipping weather cards:", e, file=sys.stderr)
    if wx:
        cards["weather"] = [save(card_weather(ctx, day, wx), out, "card-weather.jpg")]
        if "snow" in ctx.t.get("rotation", {}).get("special_order", []):
            cards["snow"] = [save(card_snow(ctx, day, wx), out, "card-snow.jpg")]

    # photos, by category, shuffled with a stable seed per day so order changes daily
    pc = ctx.t["photos"]
    rnd = random.Random(day.toordinal())
    pools = {}
    for cat in pc["categories"]:
        folder = os.path.join(photos_dir, cat)
        files = sorted(f for f in os.listdir(folder) if f.lower().endswith((".jpg", ".jpeg", ".png"))) if os.path.isdir(folder) else []
        rnd.shuffle(files); pools[cat] = [os.path.join(folder, f) for f in files]
    photo_names, pat, i = [], pc["pattern"], 0
    total = sum(len(v) for v in pools.values())
    if max_photos: total = min(total, max_photos)
    while len(photo_names) < total:
        cat = pat[i % len(pat)]; i += 1
        if not pools.get(cat):
            if not any(pools.values()): break
            continue
        src = pools[cat].pop()
        name = "p-" + hashlib.sha1(b"v2" + open(src, "rb").read()).hexdigest()[:10] + ".jpg"  # content hash: cube caches p-* forever
        if not os.path.exists(os.path.join(out, name)):
            save(photo_slide(src), out, name)
        photo_names.append(name)

    # interleave: open with title, then a special card every N photos
    rot = ctx.t["rotation"]
    order, used = list(rot["special_order"]), {k: 0 for k in cards}
    slides = [cards[rot["open_with"]][0]] if rot.get("open_with") in cards else []
    k = 0
    for j, pn in enumerate(photo_names):
        slides.append(pn)
        if (j + 1) % rot["insert_every"] == 0:
            for _ in range(len(order)):
                key = order[k % len(order)]; k += 1
                if key in cards:
                    slides.append(cards[key][used[key] % len(cards[key])]); used[key] += 1
                    break
    manifest = {
        "theme": ctx.t["id"], "generated": dt.datetime.now(dt.timezone.utc).isoformat(timespec="seconds"),
        "date": day.isoformat(), "slide_seconds": ctx.t["slide_seconds"], "width": W, "height": H,
        "refresh_after_seconds": 6 * 3600, "slides": slides,
    }
    # music: copy tracks (immutable names) and list them in playlist order
    if audio_dir and os.path.exists(os.path.join(audio_dir, "playlist.json")):
        pl = json.load(open(os.path.join(audio_dir, "playlist.json")))
        os.makedirs(os.path.join(out, "audio"), exist_ok=True)
        manifest["audio"] = []
        for t in pl["tracks"]:
            dst = os.path.join(out, "audio", t["file"])
            if not os.path.exists(dst) or os.path.getsize(dst) != t.get("bytes", -1):
                shutil.copyfile(os.path.join(audio_dir, t["file"]), dst)
            manifest["audio"].append({"file": "audio/" + t["file"], "title": t["title"],
                                      "seconds": t["seconds"], "sha256": t["sha256"]})
        manifest["audio_crossfade_seconds"] = pl.get("crossfade_seconds", 2.0)
    moments = build_moments(ctx, out)
    if moments:
        manifest["moments"] = moments
    json.dump(manifest, open(os.path.join(out, "manifest.json"), "w"), indent=1)
    return manifest


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--theme", default=os.path.join(ROOT, "themes/winter"))
    ap.add_argument("--photos", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--date")
    ap.add_argument("--weather-json")
    ap.add_argument("--max-photos", type=int)
    ap.add_argument("--audio", default=os.path.join(ROOT, "audio", "tracks"), help="folder with playlist.json + .ogg (made by audio/arrange.py)")
    a = ap.parse_args()
    day = dt.date.fromisoformat(a.date) if a.date else dt.date.today()
    m = build(a.theme, a.photos, a.out, day, a.weather_json, a.max_photos, a.audio)
    print(f"{len(m['slides'])} slides -> {a.out}")
