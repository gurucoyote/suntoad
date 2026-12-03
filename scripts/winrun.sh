#!/bin/sh
# Runs a program on the Windows side of this machine and hands its report back.
#
#   scripts/winrun.sh <exe> [logfile] [argumente...]
#
# The program is copied to the Windows temp folder, started through cmd.exe and
# waited for; the log file (default: st-conpty-probe.log) is printed afterwards.
# Why this exists: Windows-only code (ConPTY, handles, jobs) can be built from
# here but not run here, and a report on disk is the only thing that survives a
# program that dies without a screen.
set -e
exe=${1:?Aufruf: scripts/winrun.sh <exe> [logfile] [argumente...]}
log=${2:-st-conpty-probe.log}
shift 2 2>/dev/null || true
args=""
for a in "$@"; do args="$args $a"; done
win_temp=${WINDIR_TEMP:-/mnt/c/Users/Spernau/AppData/Local/Temp}
cmd=/mnt/c/Windows/System32/cmd.exe
[ -x "$cmd" ] || { echo "cmd.exe nicht gefunden: $cmd" >&2; exit 2; }
[ -d "$win_temp" ] || { echo "Windows-Temp nicht gefunden: $win_temp" >&2; exit 2; }
name=$(basename "$exe")
cp "$exe" "$win_temp/$name"
rm -f "$win_temp/$log"
"$cmd" /c "C:\\Users\\Spernau\\AppData\\Local\\Temp\\$name$args" >/dev/null 2>&1 || true
if [ -f "$win_temp/$log" ]; then
	cat "$win_temp/$log"
else
	echo "kein Bericht: $win_temp/$log" >&2
	exit 1
fi
