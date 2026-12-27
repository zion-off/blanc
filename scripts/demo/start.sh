#!/bin/sh
set -eu

tmux -u -L blanc-demo -f "$DEMO_SRC/tmux.conf" new-session -d -s demo -x 150 -y 42 'TERM=xterm-256color blanc --lists "Backlog,Release 2.4"'
tmux -L blanc-demo split-window -h -d -l 62 -c "$HOME/acme-api" "$(command -v claude) --model sonnet --name acme-api"
