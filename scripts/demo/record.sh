#!/bin/sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
src=${BLANC_SRC:-$repo}
dest=${1:-$repo/assets/demo.gif}

workdir=${DEMO:-${TMPDIR:-/tmp}/blanc-demo}
mkdir -p "$workdir"
demo=$(cd "$workdir" && pwd -P)

for tool in vhs ttyd ffmpeg tmux go claude; do
  if ! command -v "$tool" >/dev/null; then
    echo "record.sh: $tool is not on PATH" >&2
    exit 1
  fi
done

tmux -L blanc-demo kill-server 2>/dev/null || true
trap 'tmux -L blanc-demo kill-server 2>/dev/null || true' EXIT

mkdir -p "$demo/bin" "$demo/out"
make -C "$src" build BINDIR="$demo/bin" VERSION=demo
make -C "$src/plugins/claude-code" build BINDIR="$demo/bin" VERSION=demo

DEMO=$demo DEMO_SRC=$here REAL_HOME=$HOME PATH="$demo/bin:$PATH" sh "$here/stage.sh"

set -- \
  HOME="$HOME" \
  PATH="$demo/bin:$PATH" \
  DEMO="$demo" \
  DEMO_SRC="$here"
for name in \
  ANTHROPIC_API_KEY \
  ANTHROPIC_DEFAULT_HAIKU_MODEL \
  ANTHROPIC_DEFAULT_OPUS_MODEL \
  ANTHROPIC_DEFAULT_SONNET_MODEL \
  ANTHROPIC_VERTEX_PROJECT_ID \
  CLAUDE_CODE_USE_VERTEX \
  CLOUD_ML_REGION; do
  if value=$(printenv "$name"); then
    set -- "$@" "$name=$value"
  fi
done

cd "$demo/out"
rm -f demo.gif demo.mp4
env -i "$@" vhs "$here/demo.tape"

status=$(DEMO=$demo DEMO_SRC=$here PATH="$demo/bin:$PATH" sh -c '. "$DEMO_SRC/env.sh" && blanc item show 1' | awk -F'\t' '$1 == "status" { print $2 }')
if [ "$status" != in-review ]; then
  echo "record.sh: item 1 is $status, not in-review, so the session did not finish the task; record again" >&2
  exit 1
fi

if ! grep -q expired "$demo/home/alex/acme-api/test_login.py"; then
  echo "record.sh: the session did not add the test the edit asked for; record again" >&2
  exit 1
fi

if ! cat "$demo"/claude-config/projects/*/*.jsonl | grep '"type":"queued_command"' | grep -q 'was changed by alex'; then
  echo "record.sh: the edit did not reach the session while it was working; record again" >&2
  exit 1
fi

mkdir -p "$(dirname "$dest")"
cp demo.gif "$dest"
echo "record.sh: wrote $dest ($(wc -c <"$dest") bytes)"
echo "record.sh: review the frames in $demo/out/demo.mp4 before committing the GIF"
