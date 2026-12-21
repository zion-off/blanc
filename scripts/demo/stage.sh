#!/bin/sh
set -eu

: "${DEMO:?}" "${DEMO_SRC:?}" "${REAL_HOME:?}"

home=$DEMO/home/alex
project=$home/acme-api
claude_bin=$(command -v claude)

rm -rf "${DEMO:?}/home" "${DEMO:?}/xdg" "${DEMO:?}/claude-config" "${DEMO:?}/blanc.log"
mkdir -p "$home/.config" "$DEMO/xdg/config/blanc/plugins/claude-code" "$DEMO/xdg/data" "$DEMO/claude-config"

if [ -d "$REAL_HOME/.config/gcloud" ]; then
  ln -s "$REAL_HOME/.config/gcloud" "$home/.config/gcloud"
fi

cat >"$DEMO/xdg/config/blanc/config.toml" <<CONFIG
user = "alex"
plugins = ["claude"]
theme = "dark"
CONFIG

cat >"$DEMO/xdg/config/blanc/plugins/claude-code/config.toml" <<CONFIG
[session]
claude_command = "$claude_bin"
claude_args = ["--model", "sonnet"]
config_dir = "$DEMO/claude-config"
CONFIG

cat >"$DEMO/claude-config/.claude.json" <<CONFIG
{
  "hasCompletedOnboarding": true,
  "theme": "dark",
  "numStartups": 5,
  "hasSeenAutoDefaultNotice": true,
  "vertexDeclinedUpgrades": { "sonnet": "sonnet55-to-sonnet56" },
  "projects": {
    "$project": {
      "hasTrustDialogAccepted": true,
      "hasCompletedProjectOnboarding": true,
      "allowedTools": []
    }
  }
}
CONFIG

cat >"$DEMO/claude-config/settings.json" <<'CONFIG'
{
  "permissions": {
    "allow": ["Bash(blanc:*)", "Bash(python3:*)", "Edit", "Read"]
  },
  "spinnerTipsEnabled": false,
  "skipDangerousModePermissionPrompt": true
}
CONFIG

mkdir -p "$project"
cp "$DEMO_SRC/project/auth.py" "$DEMO_SRC/project/test_login.py" "$project/"
cp "$DEMO_SRC/project/CLAUDE.md.txt" "$project/CLAUDE.md"
git -C "$project" init -q
git -C "$project" config user.name demo
git -C "$project" config user.email demo@example.com
git -C "$project" add -A
git -C "$project" commit -qm "Add login tokens"

sh -c '. "$DEMO_SRC/env.sh" && sh "$DEMO_SRC/seed.sh"'
