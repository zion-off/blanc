#!/bin/sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
src=${BLANC_SRC:-$repo}
dest=${1:-$repo/assets/interactive-view.gif}

workdir=${DEMO:-${TMPDIR:-/tmp}/blanc-demo-view}
mkdir -p "$workdir"
demo=$(cd "$workdir" && pwd -P)

for tool in vhs ttyd ffmpeg tmux go; do
  if ! command -v "$tool" >/dev/null; then
    echo "record-view.sh: $tool is not on PATH" >&2
    exit 1
  fi
done

tmux -L blanc-demo-view kill-server 2>/dev/null || true
trap 'tmux -L blanc-demo-view kill-server 2>/dev/null || true' EXIT

rm -rf "${demo:?}/home" "${demo:?}/xdg" "${demo:?}/blanc.log"
mkdir -p "$demo/bin" "$demo/out" "$demo/home/alex" "$demo/xdg/config/blanc" "$demo/xdg/data"
make -C "$src" build BINDIR="$demo/bin" VERSION=demo

cat >"$demo/xdg/config/blanc/config.toml" <<CONFIG
user = "alex"
theme = "dark"
CONFIG

DEMO=$demo DEMO_SRC=$here PATH="$demo/bin:$PATH" sh -c '. "$DEMO_SRC/env.sh" && sh "$DEMO_SRC/seed.sh"'

cd "$demo/out"
rm -f view.gif view.mp4
env -i HOME="$HOME" PATH="$demo/bin:$PATH" DEMO="$demo" DEMO_SRC="$here" vhs "$here/view.tape"

items() {
  DEMO=$demo DEMO_SRC=$here PATH="$demo/bin:$PATH" sh -c '. "$DEMO_SRC/env.sh" && blanc item ls "$1"' sh "$1"
}

if ! items "Release 2.4" | grep -q "Cache feature flag lookups"; then
  echo "record-view.sh: the drag did not move the item; record again" >&2
  exit 1
fi

if ! items "Release 2.4" | grep -q "Check the changelog"; then
  echo "record-view.sh: the typed command did not add the item; record again" >&2
  exit 1
fi

mkdir -p "$(dirname "$dest")"
cp view.gif "$dest"
echo "record-view.sh: wrote $dest ($(wc -c <"$dest") bytes)"
echo "record-view.sh: review the frames in $demo/out/view.mp4 before committing the GIF"
