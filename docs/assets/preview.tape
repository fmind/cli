# Docs: https://github.com/charmbracelet/vhs
# Regenerate docs/assets/preview.png from docs/assets/: vhs preview.tape
Require fmind
Set Shell bash
Set FontFamily "GoogleSansCode Nerd Font Mono"
Set FontSize 20
Set LineHeight 1.28
Set Width 1120
Set Height 680
Set Padding 36
Set BorderRadius 16
Set TypingSpeed 0ms
Set CursorBlink false
Set Theme {"name": "fmind-dark", "background": "#202124", "foreground": "#F1F3F4", "cursor": "#202124", "cursorAccent": "#202124", "selection": "#3C4043", "black": "#202124", "red": "#F28B82", "green": "#81C995", "yellow": "#FDD663", "blue": "#8AB4F8", "magenta": "#C58AF9", "cyan": "#78D9EC", "white": "#F1F3F4", "brightBlack": "#9AA0A6", "brightRed": "#F28B82", "brightGreen": "#81C995", "brightYellow": "#FDD663", "brightBlue": "#8AB4F8", "brightMagenta": "#C58AF9", "brightCyan": "#78D9EC", "brightWhite": "#FFFFFF"}

Type "fmind"
Enter
Wait+Screen@15s /lists every command/
Sleep 300ms
Screenshot preview.png
Sleep 200ms
