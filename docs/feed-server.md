# The feed server for your Instacube / Hashtag Cube

The cube downloads everything from one folder on a static web host. There's no backend, database or
login: a build renders JPEGs and a `manifest.json` into `public/<CUBE_TOKEN>/`, and the host serves it.

## The security model, in one paragraph

The feed lives at `https://<your-host>/<CUBE_TOKEN>/manifest.json`, where `CUBE_TOKEN` is 22+ random
characters. That unguessable path segment is the only thing between the internet and your photos, the
same model as an "anyone with the link" share. So: generate it randomly, keep it in your host's secret
environment settings and on the cube, and nowhere else (not in git, issues, screenshots or logs). The
build adds `robots.txt`, `X-Robots-Tag: noindex` and a blank index page, and the player scrubs the URL from
its own logs. If you need more than that, put the feed on your LAN (below) or behind your own proxy.

```bash
python3 -c "import secrets; print(secrets.token_urlsafe(18))"    # 24 characters
```

## Hosting on Vercel (what we used)

1. Fork this repo (make the fork **private** if you'll commit your own photos to it).
2. Import it in Vercel and set **Root Directory** to `feed`. `feed/vercel.json` already sets the build
   command (`bash build.sh`), output folder and cache headers.
3. Add environment variables (Production only, marked sensitive):
   - `CUBE_TOKEN`: your random token
   - `CUBE_THEME`: e.g. `themes/everyday`
   - `CUBE_PHOTOS`: e.g. `photos` once you've added your own (defaults to `samples/photos`)
   - `TZ`: your IANA zone, e.g. `Europe/Berlin` (for dates on cards and moment schedules)
4. Deploy. Check `https://<project>.vercel.app/status.json`: it's a token-free build receipt (theme, slide count, time).
5. Put `https://<project>.vercel.app/<CUBE_TOKEN>/manifest.json` in the cube's `feed_url`.

Preview deploys for pull requests don't get `CUBE_TOKEN`, so `build.sh` renders a test build and publishes
nothing. That keeps your photos off guessable preview URLs.

## Other hosts

`build.sh` only needs Python 3 and writes static files to `feed/public/`, so it works on Netlify, Cloudflare
Pages, GitHub Actions + any bucket, or a cron job on a home server. Set the same env vars. Copy the cache
headers from `vercel.json`: `p-*.jpg`, `audio/*` and `moments/*` are immutable; `card-*.jpg` and
`manifest.json` change.

If you'd rather upload than build in the cloud, `feed/tools/publish_blob.mjs` uploads a locally rendered feed
to Vercel Blob (manifest last, so the cube never sees a half-uploaded set).

## Keeping daily cards fresh

The countdown, date and weather cards are drawn at build time. Rebuild a couple of times a day:
`.github/workflows/refresh.yml` calls a deploy hook twice daily. Create a deploy hook in your host, save it
as the repository secret `DEPLOY_HOOK_URL`, and adjust the cron times. GitHub pauses scheduled workflows
in repos with no activity for 60 days; re-enable it from the Actions tab.

## On your LAN instead

```bash
cd feed && python3 render.py --photos ~/cube-photos --out /srv/cube/feed
python3 -m http.server 8080 --directory /srv/cube      # or nginx, Caddy...
```

On the cube: `feed_url=http://192.168.x.y:8080/feed/manifest.json` and `allow_http=1`.

## Manifest format

The cube depends on this. Change it only together with the player.

```json
{
  "theme": "winter",
  "generated": "2026-12-20T11:07:12+00:00",
  "date": "2026-12-20",
  "slide_seconds": 20,
  "width": 800, "height": 600,
  "refresh_after_seconds": 21600,
  "slides": ["card-title.jpg", "p-3c175de938.jpg", "p-6d4a98aff4.jpg", "card-countdown.jpg"],
  "audio": [
    {"file": "audio/jingle-bells--music-box.ogg", "title": "Jingle Bells (Music Box)", "seconds": 188.8, "sha256": "..."}
  ],
  "audio_crossfade_seconds": 2.0,
  "player": {"url": "https://example.com/player-v1.4", "sha256": "..."},
  "moments": [
    {"id": "fireplace", "title": "By the fire", "fade_seconds": 1.5,
     "video": {"file": "moments/fireplace/fireplace-v2.mjpg", "format": "mjpeg-concat", "width": 300, "height": 300,
               "scale": 2, "x": 100, "y": 0, "fps": 8, "frames": 96, "loop": true, "frame_bytes": [27311, "..."], "sha256": "..."},
     "audio": {"file": "moments/fireplace/fireplace-v1.ogg", "seconds": 180.0, "sha256": "..."},
     "schedule": {"minute": 0, "hours": [8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21],
                  "duration_seconds": 180, "timezone": "UTC", "utc_offset_minutes": 0}}
  ]
}
```

| Key | Meaning |
|---|---|
| `slides` | file names relative to the manifest's folder, played in order |
| `p-<hash>.jpg` | photo slides, named by content hash: never change, cached forever |
| `card-*.jpg` | cards: same names daily, new content. The player re-fetches them when `generated` changes |
| `audio[]` | optional playlist, `audio/<name>.ogg`, verified by `sha256`, played in order and looped |
| `refresh_after_seconds` | how long until the next manifest check (min 300) |
| `player` | optional self-update: a URL (https or a relative name) and the binary's sha256 |
| `moments` | optional scheduled full-screen video interludes. At `minute` past each listed local hour (local = UTC + `utc_offset_minutes`, refreshed every build), fade out, loop the video pixel-doubled by `scale` at `x,y` for `duration_seconds`, play the moment's audio once (silent if muted), fade back. `mjpeg-concat` = complete baseline JPEGs back to back; frame *i* starts at the sum of `frame_bytes[0..i-1]`. **The reference player doesn't play moments yet**; it ignores the key |

Name rules the player enforces: no `..`, no leading `/`, no backslashes, and only the `audio/` subfolder.
