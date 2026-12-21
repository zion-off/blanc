Output "demo.gif"
Output "demo.mp4"

Set Shell "bash"
Set FontFamily "DejaVu Sans Mono"
Set FontSize 34
Set Width 2400
Set Height 1280
Set Padding 0
Set Theme { "name": "Neutral", "black": "#45475a", "red": "#f38ba8", "green": "#a6e3a1", "yellow": "#f9e2af", "blue": "#89b4fa", "magenta": "#f5c2e7", "cyan": "#94e2d5", "white": "#bac2de", "brightBlack": "#585b70", "brightRed": "#f38ba8", "brightGreen": "#a6e3a1", "brightYellow": "#f9e2af", "brightBlue": "#89b4fa", "brightMagenta": "#f5c2e7", "brightCyan": "#94e2d5", "brightWhite": "#a6adc8", "background": "#161616", "foreground": "#d4d4d4", "selection": "#2a2a2a", "cursor": "#d4d4d4" }
Set Framerate 25
Set TypingSpeed 60ms
Set WaitTimeout 120s

Hide
Type "source $DEMO_SRC/env.sh && sh $DEMO_SRC/start.sh && clear"
Enter
Sleep 10s
Type "exec tmux -u -L blanc-demo attach -t demo"
Enter
Sleep 3s
Show

Sleep 1.5s
Type "z"
Sleep 2s
Escape
Sleep 600ms

Type "A"
Sleep 700ms
Down
Sleep 500ms
Enter
Sleep 1.2s

Type "p"
Sleep 600ms
Down
Sleep 400ms
Enter
Sleep 7s

Hide
Wait+Screen /· done/
Sleep 500ms
Show
Sleep 4s

Ctrl+B
Type "0"
Sleep 1.2s
Type "z"
Sleep 3.5s
