#!/bin/sh
# st in a shared tmux session.
#
# Why a shell stays behind: the tmux session runs whatever command it was given
# as long as that command lives. Started with st alone, quitting st with QQ ends
# the pane, the session disappears and a client is thrown out with "[exited]"
# (Martin, 04.12.). With a shell behind it the session stays: st can be started
# again, and leaving the session is an explicit act.
#
#   scripts/st-session.sh                 # session sta, live:hermes
#   scripts/st-session.sh test live:fake  # other name, other agent
set -e
name=${1:-sta}
addr=${2:-live:hermes}
dir=$(cd "$(dirname "$0")/.." && pwd)

if tmux has-session -t "$name" 2>/dev/null; then
	exec tmux attach -t "$name"
fi

tmux new-session -d -s "$name" -x 100 -y 30 \
	"cd $dir && ./st --ai $addr; printf '\nst beendet. Nochmal: ./st --ai $addr\nDie Sitzung endet mit exit oder Strg+D.\n'; exec sh"
exec tmux attach -t "$name"
