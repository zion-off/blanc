#!/bin/sh
set -eu

title="Cache feature flag lookups"
target="Bump the SDK to 3.1"
board=demo:0.0

t() {
  tmux -u -L blanc-demo-view "$@"
}

locate() {
  t capture-pane -p -t "$board" | LC_ALL=C.UTF-8 awk -v text="$1" 'i = index($0, text) { print i + 2, NR; exit }'
}

mouse() {
  t send-keys -t "$board" -l "$(printf '\033[<%s;%s;%s%s' "$1" "$2" "$3" "$4")"
}

hover() {
  mouse 32 "$1" "$2" M
  sleep 0.4
}

from=$(locate "$title")
to=$(locate "$target")
if [ -z "$from" ] || [ -z "$to" ]; then
  echo "view-drag.sh: row not on screen: from='$from' to='$to'" >&2
  exit 1
fi
x0=${from% *} y0=${from#* }
x1=${to% *} top=${to#* }

mouse 35 "$x0" "$y0" M
sleep 0.6
mouse 0 "$x0" "$y0" M
sleep 0.4
for y in $((y0 - 1)) $((y0 - 2)) $((y0 - 3)); do
  hover "$x0" "$y"
done
for y in $((top + 1)) $((top + 2)) $((top + 3)) $((top + 2)); do
  hover "$x1" "$y"
done
sleep 0.6
mouse 0 "$x1" $((top + 2)) m
mouse 35 1 1 M
