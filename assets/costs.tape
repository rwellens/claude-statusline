Output assets/costs.gif

Set FontSize 16
Set Width 1100
Set Height 230
Set Padding 16

Hide
Type "export CLAUDE_STATUSLINE_CONFIG=$PWD/examples/laptop.json XDG_STATE_HOME=$(mktemp -d)"
Enter
Type "bash assets/make-demo-ledger.sh $XDG_STATE_HOME/claude-statusline/costs && BIN=$(mktemp -d) && go build -o $BIN/claude-statusline . && export PATH=$BIN:$PATH && clear"
Enter
Sleep 8s
Show

Type "claude-statusline costs 3"
Enter
Sleep 3s
