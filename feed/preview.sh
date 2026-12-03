#!/usr/bin/env bash
# Render a local preview into ./out/preview and print where to look. Publishes nothing.
#   ./preview.sh                       winter theme, sample photos, offline sample weather
#   ./preview.sh --theme themes/everyday --date 2026-07-04
set -euo pipefail
cd "$(dirname "$0")"
python3 render.py --photos "${CUBE_PHOTOS:-samples/photos}" --out out/preview --weather-json samples/sample-weather.json "$@"
echo "open out/preview/   (card-*.jpg are the cards, p-*.jpg the photos, manifest.json the playlist)"
