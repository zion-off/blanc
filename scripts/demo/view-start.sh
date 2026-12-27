#!/bin/sh
set -eu

t() {
  tmux -u -L blanc-demo-view "$@"
}

t -f "$DEMO_SRC/tmux.conf" new-session -d -s demo -x 150 -y 42 'TERM=xterm-256color blanc --lists "Backlog,Release 2.4"'
t split-window -v -l 11 -c "$HOME/acme-api" "ZDOTDIR='$DEMO/zsh' exec zsh -d"
t bind-key -n C-g run-shell -b "sh '$DEMO_SRC/view-drag.sh'"
