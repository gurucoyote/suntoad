#!/bin/sh
# Build st for the Ubuntu WSL distribution and put it in that user's path.
#
# Martin works in two distributions on the same laptop: this one (Alpine, where
# the repository lives) and Ubuntu 24.04 (where his day job runs). The same
# source serves both; this script crosses the line, because a binary that only
# exists here is useless over there.
#
# Usage: scripts/install-ubuntu.sh [distro] [target-dir]
set -e

distro=${1:-Ubuntu-24.04}
# The tilde must be expanded over there, not here: this shell runs as root.
target=${2:-}  
if [ -z "$target" ]; then target='$HOME/.local/bin'; fi
out="${TMPDIR:-/tmp}/st-linux-amd64"

export GOTOOLCHAIN=auto
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$out" ./cmd/st
printf 'gebaut: %s\n' "$out"

# wsl.exe lives under Windows; only reachable from here through its own path.
win=/mnt/c/Windows/System32
if [ ! -x "$win/wsl.exe" ]; then
	printf 'wsl.exe nicht gefunden unter %s\n' "$win" >&2
	exit 1
fi

cd "$win"
./wsl.exe -d "$distro" -- bash -lc "mkdir -p \"$target\" && cat > \"$target/st\" && chmod +x \"$target/st\"" < "$out"
printf 'kopiert nach %s in %s\n' "$target" "$distro"

# Say plainly whether that directory is on the path over there; a binary nobody
# can call is not installed.
./wsl.exe -d "$distro" -- bash -lc "case \":\$PATH:\" in *:\$HOME/.local/bin:*) echo 'steht im PATH';; *) echo 'ACHTUNG: ~/.local/bin steht dort NICHT im PATH; eine Zeile in ~/.bashrc ergaenzen: export PATH=\"\$HOME/.local/bin:\$PATH\"';; esac"
