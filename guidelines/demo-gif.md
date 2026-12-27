# Recording the demo GIFs

The README shows a GIF of blanc, recorded with [vhs](https://github.com/charmbracelet/vhs) by `scripts/demo/record.sh`. The script builds blanc and the Claude Code plugin, stages a throwaway environment with mock data, records a tape and copies the GIF to `assets/demo.gif`. Re-record it when the interactive view or the Claude Code plugin changes in a way a viewer would notice. Change the story by editing `scripts/demo/demo.tape` and `scripts/demo/seed.sh`, not by recording by hand.

## Run it

```sh
scripts/demo/record.sh [OUTPUT]
```

`OUTPUT` defaults to `assets/demo.gif`. `BLANC_SRC` is the checkout to build from and defaults to this one. `DEMO` is the work directory and defaults to `$TMPDIR/blanc-demo`. When the main worktree holds unfinished work, build from a separate worktree of `origin/main` with `BLANC_SRC`, so the GIF shows released behavior.

The script needs `vhs`, `ttyd`, `ffmpeg`, `tmux`, `go` and `claude` on `PATH`, and Chrome or Chromium for vhs. It records a real Claude Code session, so `claude` must already be authenticated, and the recording uses your tokens. The script was written and tested on Linux with Claude Code on Vertex AI. It passes the Anthropic and Vertex variables listed in `record.sh` into the recording and links `~/.config/gcloud` into the fake home. Another kind of login needs its variables or credential files added there.

The script stops without writing the GIF if item 1 did not reach `in-review`, the session did not add the test that the edit asks for, or the edit did not reach the session while it was working. Claude's output varies from run to run, so record again. Always read the recording before you commit it. `record.sh` prints the path of the MP4, and `ffmpeg -i demo.mp4 -vf "fps=1/2,scale=720:-1,tile=3x4" -frames:v 1 sheet.png` makes a contact sheet. Look for personal data, truncated titles, a dialog in the Claude window and a first frame that already shows blanc.

## Why the recording looks the way it does

Everything is throwaway. The build, the SQLite store, the Claude configuration directory and `HOME` all live under `DEMO`, so the recording never reads or writes your lists or your Claude sessions. `record.sh` starts vhs with `env -i` and a short list of variables, because a recording started from inside a Claude Code session would otherwise inherit that session's variables. The fake `HOME` also keeps your username and paths out of the picture, because Claude prints its working directory.

The story is a requirement that changes while the session works. The viewer assigns an item, adds a requirement to its notes, and watches Claude act on it. The added requirement asks for something visible, a new test, so the mock project must not have that test already.

blanc and Claude Code share the screen in two tmux panes, so the viewer sees the edit and the session's reaction together. The setup is not part of the story. The tape starts both panes inside `Hide`, and the recording begins with them on screen. Nothing after that is hidden. The tape waits for Claude to finish with `Wait+Screen`.

The edit has to be saved before Claude finishes, which can take under 20 seconds for a task this small. Keep the steps before the save short.

The item is assigned to a session that is already running, never to `claude:new`. A new session receives the assignment as its first prompt, which Claude Code shows in full. A running session receives it as `Message from @blanc`, collapsed, which is what a user sees.

The picture has no decoration. The padding is zero, the tmux status line is off, and the terminal background is a neutral grey instead of a themed color.

The picture is sharp because it is recorded at more than twice the size it is shown at. The tape uses 2880 by 1720 pixels with a font size of 32, which gives about 150 columns, and `start.sh` sets the width of the Claude pane. The GIF shows two of the lists, stacked, so that neither pane is cramped. The mock titles stay short so that no row truncates.

The colors match a real terminal when the recording sets `CLAUDE_CODE_TMUX_TRUECOLOR=1` and `COLORTERM=truecolor` and tmux passes 24-bit color through. blanc also needs `TERM=xterm-256color` in both start scripts. It starts in a detached tmux session, where no client exists yet to report truecolor, so under `TERM=tmux-256color` it falls back to 256 colors. tmux runs with `-u` and a UTF-8 locale, because otherwise it draws every non-ASCII character, such as `●` and `＋`, as `_`.

Each pause between blanc actions lasts about as long as it takes to read the dialog on screen. Anything longer reads as slow.

## The interactive view GIF

The interactive view page of the docs shows a second GIF, `assets/interactive-view.gif`, recorded by `scripts/demo/record-view.sh`. It takes the same `OUTPUT`, `BLANC_SRC` and `DEMO` settings, uses the same mock data and needs no Claude Code, so it costs no tokens. Re-record it when the cards, the lists bar or dragging change. Edit `scripts/demo/view.tape` and `scripts/demo/view-drag.sh` to change the story.

The board is in the top tmux pane and a shell is in the bottom one. The shell is zsh with the recorder's own powerlevel10k prompt, taken from `~/powerlevel10k` and `~/.p10k.zsh` or from `P10K_THEME` and `P10K_CONFIG`. It never loads `~/.zshrc`, which can hold secrets and history. Check the prompt in the recording for a username or a hostname. vhs cannot drag, so `view-drag.sh` sends mouse events to the board through tmux. The recording shows no pointer, so the drag moves one row at a time and pauses on each, and the viewer follows the row as the others make room. A quick sweep looks like the row jumped.

## When Claude Code changes

The stage answers Claude Code's one-time questions in `stage.sh`, because a dialog in the session stops it from reading the message. After an upgrade, a new dialog can appear. Answer it once in a scratch session with the same `CLAUDE_CONFIG_DIR`, diff `.claude.json`, and copy the key Claude recorded into `stage.sh`. `vertexDeclinedUpgrades` and `hasSeenAutoDefaultNotice` were added this way. The tape also waits for the text `· done` in Claude's footer, so a change to that text needs a change to the `Wait+Screen` line.
