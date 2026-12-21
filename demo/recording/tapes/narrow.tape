# gh-desk on a narrow terminal, such as a phone held upright: two pull
# requests selected and approved at once, then one read on the whole screen.
#
# Run with: mise run demo narrow
# gh-desk runs for real against a made-up GitHub and Claude (demo/internal/recording).

Output narrow.mp4

# The colors of gh-desk's default theme
Set Theme { "name": "gh-desk", "black": "#1e1e2e", "red": "#f5a3b5", "green": "#b5f0b0", "yellow": "#ffe5a0", "blue": "#96bfff", "magenta": "#d4b0ff", "cyan": "#94e2d5", "white": "#d0d6e8", "brightBlack": "#706f87", "brightRed": "#f5a3b5", "brightGreen": "#b5f0b0", "brightYellow": "#ffe5a0", "brightBlue": "#96bfff", "brightMagenta": "#d4b0ff", "brightCyan": "#94e2d5", "brightWhite": "#e0e4f0", "background": "#1e1e2e", "foreground": "#e0e4f0", "selection": "#3b3b52", "cursor": "#e0e4f0" }

Set Shell "bash"
Set FontSize 16
Set Width 540
Set Height 960
Set Padding 16
Set TypingSpeed 60ms

Hide
Type "export COLORTERM=truecolor PS1='$ '; gh() { /data/.gh-desk-demo; }; clear"
Enter
Sleep 500ms
Show

Sleep 500ms
Type "gh desk"
Sleep 400ms
Enter
Sleep 3s

# Select two pull requests; space moves on to the next row
Type "j"
Sleep 600ms
Space
Sleep 600ms
Space
Sleep 1s

# Approve both: the confirm popup, then the answer
Type "A"
Sleep 2.5s
Enter
Sleep 2.5s

# The next one, read on the whole screen down to its end
Type "P"
Sleep 2s
Type "J"
Sleep 250ms
Type "J"
Sleep 250ms
Type "J"
Sleep 250ms
Type "J"
Sleep 250ms
Type "J"
Sleep 250ms
Type "J"
Sleep 2s
Escape
Sleep 800ms
Type "q"
Sleep 800ms
