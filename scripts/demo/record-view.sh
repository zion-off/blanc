#!/bin/sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
src=${BLANC_SRC:-$repo}
dest=${1:-$repo/assets/interactive-view.gif}

p10k_theme=${P10K_THEME:-$HOME/powerlevel10k/powerlevel10k.zsh-theme}
p10k_config=${P10K_CONFIG:-$HOME/.p10k.zsh}
highlighting=/usr/share/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh

workdir=${DEMO:-${TMPDIR:-/tmp}/blanc-demo-view}
mkdir -p "$workdir"
demo=$(cd "$workdir" && pwd -P)

for tool in vhs ttyd ffmpeg tmux go git zsh; do
  if ! command -v "$tool" >/dev/null; then
    echo "record-view.sh: $tool is not on PATH" >&2
    exit 1
  fi
done

for file in "$p10k_theme" "$p10k_config"; do
  if [ ! -f "$file" ]; then
    echo "record-view.sh: $file does not exist; set P10K_THEME and P10K_CONFIG" >&2
    exit 1
  fi
done

tmux -L blanc-demo-view kill-server 2>/dev/null || true
trap 'tmux -L blanc-demo-view kill-server 2>/dev/null || true' EXIT

rm -rf "${demo:?}/home" "${demo:?}/xdg" "${demo:?}/zsh" "${demo:?}/blanc.log"
mkdir -p "$demo/bin" "$demo/out" "$demo/zsh" "$demo/home/alex/acme-api" "$demo/xdg/config/blanc" "$demo/xdg/data"
make -C "$src" build BINDIR="$demo/bin" VERSION=demo

cat >"$demo/xdg/config/blanc/config.toml" <<CONFIG
user = "alex"
theme = "dark"
CONFIG

cp "$p10k_config" "$demo/zsh/p10k.zsh"
cat >"$demo/zsh/.zshrc" <<ZSHRC
HISTFILE=/dev/null
export GITSTATUS_CACHE_DIR="$HOME/.cache/gitstatus"
POWERLEVEL9K_DISABLE_CONFIGURATION_WIZARD=true
source "$p10k_theme"
source "$demo/zsh/p10k.zsh"
[[ ! -f $highlighting ]] || source $highlighting
ZSHRC

git -C "$demo/home/alex/acme-api" init -q -b main
git -C "$demo/home/alex/acme-api" -c user.name=alex -c user.email=alex@example.com commit -q --allow-empty -m init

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
