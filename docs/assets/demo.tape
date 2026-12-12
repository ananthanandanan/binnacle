# Records docs/assets/demo.gif from the demo's made-up data. To record it again:
#   CGO_ENABLED=0 go build -o /tmp/vhs-bin/binnacle .
#   docker run --rm -v "$PWD":/vhs -v /tmp/vhs-bin:/vhs-bin ghcr.io/charmbracelet/vhs docs/assets/demo.tape
# It ends on the last screen, so the GIF loops from there.

Output docs/assets/demo.gif

Set Shell bash
Set FontSize 15
Set Width 1300
Set Height 760
Set Padding 16
Set TypingSpeed 70ms

Hide
Type "export PATH=/vhs-bin:$PATH PS1='$ ' && clear"
Enter
Show

Type "binnacle --demo"
Sleep 400ms
Enter
Sleep 1.5s

# Pick acme-main: staging and production in one account
Down 4
Sleep 600ms
Enter
Sleep 3.5s

# Open storefront in staging
Down 3
Sleep 600ms
Enter
Sleep 3.5s

# Its logs, filtered to errors
Type "l"
Sleep 2.5s
Type "/"
Sleep 300ms
Type "ERROR"
Sleep 800ms
Enter
Sleep 2.5s
Escape
Sleep 300ms
Escape
Sleep 1.5s

# The same app in every environment: the odd ones out come first
Type "e"
Sleep 5s
