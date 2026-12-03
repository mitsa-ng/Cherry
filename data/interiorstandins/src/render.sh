#!/bin/sh
# Rebuild the PNGs (../*.png, 2x supersampled down by rsvg at the SVG's own size) from gen.py.
set -e
cd "$(dirname "$0")"
python3 gen.py
for f in *.svg; do
  w=$(sed -n 's/.* width="\([0-9]*\)" height.*/\1/p' "$f" | head -1); h=$(sed -n 's/.* height="\([0-9]*\)">.*/\1/p' "$f" | head -1)
  rsvg-convert -w "$w" -h "$h" "$f" -o "../${f%.svg}.png"
done
