Output "view.gif"
Output "view.mp4"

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
Type "source $DEMO_SRC/env.sh && sh $DEMO_SRC/view-start.sh && clear"
Enter
Sleep 4s
Type "exec tmux -u -L blanc-demo-view attach -t demo"
Enter
Sleep 2s
Show

Sleep 1.5s
Ctrl+G
Sleep 6s

Type "blanc item done 8"
Sleep 600ms
Enter
Sleep 2s

Type 'blanc item add "Release 2.4" "Check the changelog" --author priya'
Sleep 600ms
Enter
Sleep 2.5s

Type "blanc item set-status 2 in-review"
Sleep 600ms
Enter
Sleep 4s
