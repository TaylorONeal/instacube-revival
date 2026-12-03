# Themes for the Instacube / Hashtag Cube

A theme is a folder: `feed/themes/<id>/theme.json` plus an `art/` folder. Two examples ship with the repo:

- `themes/winter`: countdown (to New Year by default), world weather, snow chance, public-domain verses.
- `themes/everyday`: weather and public-domain quotes, no countdown.

Pick one at build time with `CUBE_THEME=themes/<id>` (or `--theme` locally). Swapping seasons is just
changing that variable and redeploying.

## Make your own

```bash
cp -r feed/themes/everyday feed/themes/garden
$EDITOR feed/themes/garden/theme.json
cd feed && ./preview.sh --theme themes/garden
```

Then set `CUBE_THEME=themes/garden` on your host.

## theme.json reference

Every section is optional except `id`, `palette`, `fonts`, `photos` and `rotation`. Leave a section out and
that card is skipped.

```jsonc
{
  "id": "winter",                           // shown in the manifest and status.json
  "title": "Winter",
  "title_card": {"line1": "Winter", "line2": "SEASON'S GREETINGS"},   // lettered onto the title card if it has no art
  "footer": "Season's Greetings",           // small script line at the bottom of cards; null for none
  "printed_footers": ["art/x.jpg"],         // art that already has the footer painted in (don't draw it twice)
  "slide_seconds": 20,
  "palette": {"parchment": "#F3E9D2", "ink": "#2B2A26", "pine": "#1F4D3A", "cranberry": "#9E2A2B",
              "gold": "#B08D3C", "teal": "#3E7C7B", "snow": "#FFFFFF"},
  "fonts": {"display": "fonts/...ttf", "body": "...", "italic": "...", "caps": "...", "script": "..."},

  "countdown": {"month": 1, "day": 1, "event": "the New Year", "unit_one": "day", "unit_many": "days",
                "today_text": "Happy New Year!", "art": "art/countdown.jpg"},

  "weather": {"art": "art/weather.jpg", "snow_art": "art/snow.jpg",
              "title": "Weather Around the World", "snow_title": "Will It Snow?", "units": "C",   // or "F"
              "cities": [{"name": "Tokyo", "lat": 35.6762, "lon": 139.6503}]},                   // up to 7 fit

  "static_cards": [                         // fixed cards; "group" lets several art variants share one rotation slot
    {"id": "title", "art": "art/title.jpg",
     "text": {"value": "Hello", "font": "script", "size": 96, "box": [150, 240, 650, 360], "color": "#FFFFFF"}}
  ],
  "lyric_cards": [                          // verses or quotes; keep them public domain
    {"id": "quote-emerson", "art": "art/quote.jpg", "song": "Ralph Waldo Emerson", "year": "1841",
     "lines": ["Adopt the pace of nature:", "her secret is patience."]}
  ],

  "photos": {
    "categories": ["Landscapes", "Abstract", "Night"],      // subfolders of the photos folder
    "pattern": ["Landscapes", "Abstract", "Landscapes", "Night"]   // the order categories are drawn from
  },
  "rotation": {
    "open_with": "title",                   // first slide
    "insert_every": 4,                      // a card after every N photos
    "special_order": ["countdown", "lyric", "weather", "snow", "title"]   // card kinds, cycled
  },
  "moments": [                              // optional, see feed-server.md
    {"id": "fireplace", "dir": "moments/fireplace", "fade_seconds": 1.5,
     "schedule": {"minute": 0, "hours": [8, 9, 10, 20, 21], "duration_seconds": 180}}
  ]
}
```

Card kinds you can put in `special_order`: `countdown`, `weather`, `snow`, `lyric`, and any `static_cards`
id or `group`. The snow card is only rendered if `snow` is in the order.

Photos are shuffled with a seed that changes daily, so the order is new each day but stable within a day.

## Art

- 4:3, at least 1600x1200, JPEG. It's scaled to 800x600.
- Keep the subject and any lettering inside the **center square** (the middle 75% of the width), about 5%
  in from the square's corners. The sides are hidden by the bezel.
- Leave calm space where the card's text panel goes: the lower third for countdown and verse cards, the
  middle for weather.
- Don't paint dates, numbers or names that change into AI art. `render.py` draws those every build so
  they're always right and never garbled.
- Only use art you made, art made for you, or public domain/CC0. Missing art falls back to a procedural
  parchment background, so you can start with none.

`feed/tools/make_samples.py` shows how the example art was generated with plain Pillow.

## Adding a new kind of card

1. Write `card_<kind>(ctx, day, ...)` in `feed/render.py`, returning an 800x600 `Image`. Use `panel()`,
   `text_c()`, `fit_font()` and `footer()` for a consistent look, and keep text inside x 100..700.
2. Register it in `build()`: `cards["<kind>"] = [save(card_<kind>(ctx, day), out, "card-<kind>.jpg")]`.
3. Add `<kind>` to `rotation.special_order` in your theme.

Ideas: a calendar card from an ICS feed, sunrise and sunset, a moon phase, a "this day N years ago" photo,
a transit departure board, a sports schedule. Anything you can draw with Pillow.

## Music per theme

`feed/audio/arrange.py` writes original arrangements of public-domain melodies into `feed/audio/tracks/`
with a `playlist.json`; `render.py` picks them up with `--audio`. To make a different set, edit the `TUNES`
and `STYLES` tables. Only use public-domain melodies and your own arrangements, or recordings you have the
rights to publish. See [media-specs.md](media-specs.md) for the encoding the cube needs.
