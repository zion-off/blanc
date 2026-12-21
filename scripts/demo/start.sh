#!/bin/sh
set -eu

tmux -u -L blanc-demo -f "$DEMO_SRC/tmux.conf" new-session -d -s demo -n blanc blanc
tmux -L blanc-demo new-window -d -n claude -c "$HOME/acme-api" "$(command -v claude) --model sonnet --name acme-api"
