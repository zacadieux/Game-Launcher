#!/bin/sh
# Publish a browser game to the launcher.
#   ./publish-game.sh slinger 1.0.0 ~/Downloads/slinger.html "Better swinging"
# Takes an .html file or a .zip of the game's folder, copies it into
# games/<id>/, and writes games/<id>/latest.json. Commit and push afterwards.
set -e
[ $# -ge 3 ] || { echo "usage: $0 <game-id> <version> <file.html|file.zip> [notes]"; exit 1; }
id=$1; ver=$2; src=$3; notes=${4:-}
dir="$(dirname "$0")/games/$id"; mkdir -p "$dir"
case "$src" in *.zip) name="$id-$ver.zip";; *) name="$id-$ver.html";; esac
find "$dir" -maxdepth 1 -name "$id-*" ! -name "$name" -delete
cp "$src" "$dir/$name"
sum=$(sha256sum "$dir/$name" | cut -d' ' -f1)
build=$(echo "$ver" | awk -F. '{printf "%d%02d%02d", $1, $2, $3}')
notes_json=$(printf '%s' "$notes" | sed 's/\\/\\\\/g; s/"/\\"/g')
cat > "$dir/latest.json" <<JSON
{
 "build": $build,
 "version": "$ver",
 "notes": "$notes_json",
 "web": { "file": "$name", "sha256": "$sum" }
}
JSON
echo "Wrote $dir/latest.json. Now: git add -A && git commit -m \"$id $ver\" && git push"
