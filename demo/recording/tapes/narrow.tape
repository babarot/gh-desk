# gh-desk on a narrow terminal, such as a phone held upright: the packed
# rows, the menu, the preview on the whole screen, and a confirm popup.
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
Sleep 3.5s

# Move down the packed rows
Type "j"
Sleep 700ms
Type "j"
Sleep 700ms
Type "k"
Sleep 1.2s

# The menu: one line an item, what it does under them
Enter
Sleep 1.5s
Type "j"
Sleep 900ms
Type "j"
Sleep 900ms
Escape
Sleep 800ms

# The preview on the whole screen, and the next pull request in it
Type "P"
Sleep 2s
Type "J"
Sleep 300ms
Type "J"
Sleep 1.2s
Type "j"
Sleep 1.5s
Escape
Sleep 1s

# The confirm popup, with its buttons
Type "k"
Sleep 800ms
Type "A"
Sleep 3.5s
Escape
Sleep 800ms
Type "q"
Sleep 1s
