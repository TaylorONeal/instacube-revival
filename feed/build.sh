#!/usr/bin/env bash
# Static-host build (Vercel, Netlify, Cloudflare Pages, or any CI): render today's feed into public/<CUBE_TOKEN>/.
#
# Env:
#   CUBE_TOKEN   required. The secret path segment, 22+ random characters. Set it in your host's env settings,
#                never in git. Generate one: python3 -c "import secrets;print(secrets.token_urlsafe(18))"
#   CUBE_THEME   theme folder (default themes/winter)
#   CUBE_PHOTOS  photos folder (default samples/photos; point it at your own, e.g. photos/)
#   TZ           IANA time zone for dates on cards and moment schedules (default UTC)
set -euo pipefail
cd "$(dirname "$0")"
export TZ=${TZ:-UTC}
THEME=${CUBE_THEME:-themes/winter}
PHOTOS=${CUBE_PHOTOS:-samples/photos}
python3 -m venv .venv
.venv/bin/pip install --quiet --disable-pip-version-check "Pillow>=10,<13"
rm -rf public && mkdir -p public
printf 'User-agent: *\nDisallow: /\n' > public/robots.txt
printf '<!doctype html><title>Nothing here</title>' > public/index.html
if [ -z "${CUBE_TOKEN:-}" ]; then
  # Preview builds (pull requests) usually don't get secrets. Prove the render works, publish nothing,
  # so your photos never land on a guessable preview URL.
  .venv/bin/python render.py --theme "$THEME" --photos "$PHOTOS" --out /tmp/feed-check
  echo "check ok: $(ls /tmp/feed-check/*.jpg | wc -l) slides rendered, none published (CUBE_TOKEN not set)"
  exit 0
fi
[ ${#CUBE_TOKEN} -ge 22 ] || { echo "CUBE_TOKEN must be at least 22 characters"; exit 1; }
mkdir -p "public/$CUBE_TOKEN"
.venv/bin/python render.py --theme "$THEME" --photos "$PHOTOS" --out "public/$CUBE_TOKEN"
# Token-free build receipt, so you can confirm a deploy without revealing the feed URL.
.venv/bin/python - "$CUBE_TOKEN" <<'PY'
import json, os, sys
m = json.load(open(f"public/{sys.argv[1]}/manifest.json"))
json.dump({"generated": m["generated"], "date": m["date"], "theme": m["theme"], "slides": len(m["slides"]),
           "audio_tracks": len(m.get("audio", [])), "commit": os.environ.get("VERCEL_GIT_COMMIT_SHA", "")},
          open("public/status.json", "w"), indent=1)
PY
echo "slides: $(ls public/$CUBE_TOKEN/*.jpg | wc -l)"
