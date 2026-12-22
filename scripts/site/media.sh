#!/usr/bin/env bash
# Regenerates the site's short clips, episode posters and screenshots.
#
#   bash scripts/site/media.sh                  clips and posters
#   SCREENS=<dir> bash scripts/site/media.sh    the screenshots as well
#
# The voiced videos in docs/video/ are the source of every clip and poster:
#   docs/video/[uk/][light/]swarmery-<name>.mp4   English at the root, dark by default
# scripts/site/cuts.tsv says where each clip and poster starts. The two languages
# are voiced separately, so every row has its own times per language; the light
# twin of a video has the same timing as the dark one.
#
# SCREENS holds the app screenshots (16:9, 2400 px wide or more, fictional data):
#   <dir>/{dark,light}-{en,uk}/<shot>.{png,jpg}   shot names as in data.py SHOT_CAPTIONS
#
# Outputs (light twins one folder down in light/, Ukrainian in uk/):
#   site/assets/clips/[uk/][light/]<name>.mp4|.jpg   muted 1280x720 loops
#   site/assets/posters/[uk/][light/]<episode>.jpg   poster frames for the full videos
#   site/assets/img/[uk/][light/]<shot>{,-sm,-lg}.webp   1600 / 800 / 2400 px wide
# The site swaps to the light twins when the reader picks the light theme
# (site.js themeMedia).
# Needs ffmpeg and, for the screenshots, python3 with Pillow.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

cut_one() { # <theme> <kind> <lang> <name> <episode> <start> <dur>
  local t="" out in
  [ "$3" = en ] || t="$3/"
  [ "$1" = dark ] || t="${t}light/"
  in="docs/video/${t}swarmery-$5.mp4"
  if [ "$2" = poster ]; then
    mkdir -p "site/assets/posters/$t"
    ffmpeg -nostdin -v error -y -ss "$6" -i "$in" -frames:v 1 -vf scale=1280:-2 -q:v 3 "site/assets/posters/$t$4.jpg"
  else
    mkdir -p "site/assets/clips/$t"
    out="site/assets/clips/$t$4"
    ffmpeg -nostdin -v error -y -ss "$6" -t "$7" -i "$in" -an -vf "scale=1280:-2,fps=30" \
      -c:v libx264 -preset medium -crf 27 -pix_fmt yuv420p -profile:v high -movflags +faststart "$out.mp4"
    # the still is a moment into the clip, after the caption has settled
    ffmpeg -nostdin -v error -y -ss 2 -i "$out.mp4" -frames:v 1 -q:v 4 "$out.jpg"
  fi
  echo "$2 $t$4"
}
export -f cut_one

{ grep -v '^#' scripts/site/cuts.tsv | sed 's/^/dark\t/'
  grep -v '^#' scripts/site/cuts.tsv | sed 's/^/light\t/'
} | tr '\t' ' ' | xargs -P "${JOBS:-3}" -I{} bash -c 'set -euo pipefail; cut_one {}'

[ -n "${SCREENS:-}" ] || exit 0
python3 - "$SCREENS" <<'PY'
import glob, os, sys
from PIL import Image
for theme in ("dark", "light"):
    for lang in ("en", "uk"):
        out = "site/assets/img/" + ("" if lang == "en" else lang + "/") + ("" if theme == "dark" else "light/")
        os.makedirs(out, exist_ok=True)
        for p in sorted(glob.glob(f"{sys.argv[1]}/{theme}-{lang}/*.[pj][np]g")):
            n = os.path.splitext(os.path.basename(p))[0]
            im = Image.open(p).convert("RGB")
            for w, suf, q in ((1600, "", 82), (800, "-sm", 82), (2400, "-lg", 80)):
                im.resize((w, round(im.height * w / im.width)), Image.LANCZOS).save(f"{out}{n}{suf}.webp", "WEBP", quality=q, method=6)
        print("screenshots", out)
PY
