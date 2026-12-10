# Settings and hidden shell setup shared by the Cloud Manager demos (sourced by release.tape and failure.tape).
Set Shell bash
Set FontSize 17
Set Width 1280
Set Height 720
Set Padding 24
Set Theme "Catppuccin Mocha"
Set TypingSpeed 30ms

Hide
# The shell's own profile may put another 'aem' first and set Cloud Manager variables: the demo binary and config win
Type 'export PATH="$DEMO_BIN:$PATH" && unset $(compgen -e | grep "^AEM_CM_") && hash -r && [ "$(command -v aem)" = "$DEMO_BIN/aem" ] && cd "$DEMO_DIR" && export PS1="\[\e[32m\]$ \[\e[0m\]" PS2="  " && clear'
Enter
Show
