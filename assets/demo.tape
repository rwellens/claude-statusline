Output assets/demo.gif

Set FontSize 16
Set Width 1400
Set Height 150
Set Padding 16

Hide
Type "export CLAUDE_STATUSLINE_CONFIG=$PWD/examples/laptop.json XDG_STATE_HOME=$(mktemp -d)"
Enter
Type "BIN=$(mktemp -d) && go build -o $BIN/claude-statusline . && export PATH=$BIN:$PATH && clear"
Enter
Sleep 8s
Show

Type "claude-statusline < assets/demo-payload.json"
Enter
Sleep 3s
