#!/usr/bin/env bash
# Record the tapes in this directory with VHS in Docker, then make each MP4 a
# GIF with ffmpeg. The GIF is made apart because VHS's own GIF output is
# unreliable when several containers run at once on macOS.
#
# Each tape is recorded twice, on a dark terminal and on a light one, into
# NAME.gif and NAME-light.gif. The light tape is made from the dark one, with
# the colors in light.theme, so that both take the same steps; gh-desk picks
# its light theme by itself, from the terminal's background.
#
# Usage: vhs.sh [NAME ...]
#   NAME  a tape to record, without .tape; all of them when none
set -euo pipefail

dir="$(cd "$(dirname "$0")" && pwd)"
image="ghcr.io/charmbracelet/vhs:v0.12.1"

tapes=()
for name in "$@"; do
  if [[ ! -f "$dir/$name.tape" ]]; then
    echo "no tape named $name (looked for $dir/$name.tape)" >&2
    exit 2
  fi
  tapes+=("$dir/$name.tape")
done
if [[ ${#tapes[@]} -eq 0 ]]; then
  tapes=("$dir"/*.tape)
fi

trap 'rm -f "$dir"/.*-light.tape' EXIT

names=()
files=()
for tape in "${tapes[@]}"; do
  name="$(basename "$tape" .tape)"
  for line in '^Set Theme ' "^Output $name\\.mp4\$"; do
    if [[ "$(grep -c "$line" "$tape")" -ne 1 ]]; then
      echo "$tape needs one line matching $line, to make the light tape from it" >&2
      exit 1
    fi
  done
  sed -e "/^Set Theme /{
r $dir/light.theme
d
}" -e "s/^Output .*/Output $name-light.mp4/" "$tape" > "$dir/.$name-light.tape"
  names+=("$name" "$name-light")
  files+=("$name.tape" ".$name-light.tape")
done

echo "Recording ${#names[@]} GIF(s) ..."
pids=()
for i in "${!names[@]}"; do
  echo "  > ${names[$i]}"
  docker run --rm --memory=2g --cpus=2 -v "$dir":/data -w /data "$image" "${files[$i]}" > /dev/null &
  pids+=($!)
done
failures=0
for i in "${!pids[@]}"; do
  if wait "${pids[$i]}"; then
    echo "  ok ${names[$i]}"
  else
    echo "  failed ${names[$i]}" >&2
    failures=$((failures + 1))
  fi
done
if [[ $failures -gt 0 ]]; then
  exit 1
fi

# The VHS image has ffmpeg, so no other image is pulled
echo "Converting MP4 to GIF ..."
for name in "${names[@]}"; do
  docker run --rm -v "$dir":/data -w /data --entrypoint ffmpeg "$image" -y -loglevel error -i "$name.mp4" \
    -vf "fps=12,scale=1200:-1:flags=lanczos,split[s0][s1];[s0]palettegen=max_colors=256[p];[s1][p]paletteuse=dither=sierra2_4a" \
    "$name.gif"
  echo "  ok $name.gif"
done
