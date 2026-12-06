#!/usr/bin/env bash
# Draws the share images of the site (og:image) from demo/site/ogimage/og.html
# with headless Chrome: demo/site/web/ogimage/PATTERN.png, 1200x630 each,
# kept in git. The pages of the site name one of them as their og:image
# (demo/site/web/index.html, play/index.html, docs/site/hugo.yaml).
#
# The screen pattern shows the playground, so the site is built and served
# on localhost for the run.
#
# Usage: ogimage.sh [PATTERN ...]
#   PATTERN  desk or screen; both when none
# CHROME names the Chrome or Chromium to run when it is not found.
set -euo pipefail

site=$(cd "$(dirname "$0")" && pwd)
out_dir="$site/web/ogimage"
patterns=("$@")
[[ ${#patterns[@]} -gt 0 ]] || patterns=(desk screen)
for pattern in "${patterns[@]}"; do
  case "$pattern" in
    desk | screen) ;;
    *) echo "ogimage: no pattern $pattern; desk or screen" >&2; exit 1 ;;
  esac
done

chrome="${CHROME:-}"
if [[ -z "$chrome" ]]; then
  for c in "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
    "/Applications/Chromium.app/Contents/MacOS/Chromium" \
    google-chrome chromium chromium-browser; do
    if command -v "$c" >/dev/null 2>&1 || [[ -x "$c" ]]; then
      chrome="$c"
      break
    fi
  done
fi
if [[ -z "$chrome" ]]; then
  echo "ogimage: no Chrome found; set CHROME to the browser to run" >&2
  exit 1
fi

work=$(mktemp -d)
server=""
cleanup() {
  [[ -z "$server" ]] || kill "$server" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

"$site/build.sh" "$work/root/gh-desk" >/dev/null
mkdir -p "$work/root/gh-desk/og"
cp "$site/ogimage/og.html" "$work/root/gh-desk/og/index.html"

# a port of the system's choosing, written to a file once it is taken
(cd "$work/root" && exec python3 -c '
import http.server, sys
s = http.server.ThreadingHTTPServer(("127.0.0.1", 0), http.server.SimpleHTTPRequestHandler)
open(sys.argv[1], "w").write(str(s.server_address[1]))
s.serve_forever()
' "$work/port") >/dev/null 2>&1 &
server=$!
for _ in $(seq 50); do
  [[ -s "$work/port" ]] && break
  sleep 0.1
done
port=$(cat "$work/port")

mkdir -p "$out_dir"
for pattern in "${patterns[@]}"; do
  # a profile of its own, so that a Chrome already open does not take the
  # run; the time budget lets the fonts come in and gh-desk start
  "$chrome" --headless=new --disable-gpu --hide-scrollbars --no-first-run \
    --user-data-dir="$work/profile" --force-device-scale-factor=1 \
    --window-size=1200,630 --virtual-time-budget=15000 \
    --screenshot="$out_dir/$pattern.png" \
    "http://127.0.0.1:$port/gh-desk/og/?v=$pattern" 2>/dev/null
  echo "ogimage: wrote demo/site/web/ogimage/$pattern.png"
done
