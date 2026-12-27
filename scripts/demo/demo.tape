Output "demo.gif"
Output "demo.mp4"

Set Shell "bash"
Set FontFamily "DejaVu Sans Mono"
Set FontSize 32
Set Width 2880
Set Height 1720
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

Sleep 2s
Type "A"
Sleep 700ms
Down
Sleep 500ms
Enter
Sleep 1500ms

Type "N"
Sleep 800ms
Type@45ms " Also add a test that an expired token is rejected."
Sleep 900ms
Ctrl+S

Wait+Screen /· done/
Sleep 3.5s
Type "I"
Sleep 4s
