# Recording the demo GIF

The README shows a GIF of blanc, recorded with [vhs](https://github.com/charmbracelet/vhs) by `scripts/demo/record.sh`. The script builds blanc and the Claude Code plugin, stages a throwaway environment with mock data, records a tape and copies the GIF to `assets/demo.gif`. Re-record it when the interactive view or the Claude Code plugin changes in a way a viewer would notice. Change the story by editing `scripts/demo/demo.tape` and `scripts/demo/seed.sh`, not by recording by hand.

## Run it

```sh
scripts/demo/record.sh [OUTPUT]
```

`OUTPUT` defaults to `assets/demo.gif`. `BLANC_SRC` is the checkout to build from and defaults to this one. `DEMO` is the work directory and defaults to `$TMPDIR/blanc-demo`. When the main worktree holds unfinished work, build from a separate worktree of `origin/main` with `BLANC_SRC`, so the GIF shows released behavior.

The script needs `vhs`, `ttyd`, `ffmpeg`, `tmux`, `go` and `claude` on `PATH`, and Chrome or Chromium for vhs. It records a real Claude Code session, so `claude` must already be authenticated, and the recording uses your tokens. The script was written and tested on Linux with Claude Code on Vertex AI. It passes the Anthropic and Vertex variables listed in `record.sh` into the recording and links `~/.config/gcloud` into the fake home. Another kind of login needs its variables or credential files added there.

The script stops without writing the GIF if item 1 did not reach `in-review` or the session left the code unchanged. Claude's output varies from run to run, so record again. Always read the recording before you commit it. `record.sh` prints the path of the MP4, and `ffmpeg -i demo.mp4 -vf "fps=1/2,scale=720:-1,tile=3x4" -frames:v 1 sheet.png` makes a contact sheet. Look for personal data, truncated titles, a dialog in the Claude window and a first frame that already shows blanc.

## Why the recording looks the way it does

Everything is throwaway. The build, the SQLite store, the Claude configuration directory and `HOME` all live under `DEMO`, so the recording never reads or writes your lists or your Claude sessions. `record.sh` starts vhs with `env -i` and a short list of variables, because a recording started from inside a Claude Code session would otherwise inherit that session's variables. The fake `HOME` also keeps your username and paths out of the picture, because Claude prints its working directory.

The setup is not part of the story. The tape starts a Claude session in a second tmux window inside `Hide`, and the recording begins on the blanc view. The tape also waits for Claude to finish inside `Hide`, with `Wait+Screen`, so the GIF skips the idle time.

The item is assigned to a session that is already running, never to `claude:new`. A new session receives the assignment as its first prompt, which Claude Code shows in full. A running session receives it as `Message from @blanc`, collapsed, which is what a user sees.

The picture has no decoration. The padding is zero, the tmux status line is off, and the terminal background is a neutral grey instead of a themed color.

The picture is sharp because it is recorded at twice the size it is shown at. The tape uses 2400 by 1280 pixels with a font size of 34, which gives about 117 columns. Narrower than about 104 columns, the cards stack into one column. The mock titles stay short so that no row truncates.

The colors match a real terminal when the recording sets `CLAUDE_CODE_TMUX_TRUECOLOR=1` and `COLORTERM=truecolor` and tmux passes 24-bit color through. tmux runs with `-u` and a UTF-8 locale, because otherwise it draws every non-ASCII character, such as `●` and `＋`, as `_`.

Each pause between blanc actions lasts about as long as it takes to read the dialog on screen. Anything longer reads as slow.

## When Claude Code changes

The stage answers Claude Code's one-time questions in `stage.sh`, because a dialog in the session stops it from reading the message. After an upgrade, a new dialog can appear. Answer it once in a scratch session with the same `CLAUDE_CONFIG_DIR`, diff `.claude.json`, and copy the key Claude recorded into `stage.sh`. `vertexDeclinedUpgrades` and `hasSeenAutoDefaultNotice` were added this way. The tape also waits for the text `· done` in Claude's footer, so a change to that text needs a change to the `Wait+Screen` line.
