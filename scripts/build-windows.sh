#!/bin/sh
# Build st as a Windows executable.
#
# No cgo anywhere in the tree, so a plain cross build is enough; nothing here
# needs a Windows machine to produce.
#
# Running it: WSL2 starts a .exe directly (the interop goes through /init), which
# is how akmesh tests its own .exe. Two rules learned there:
#   - copy the built file to a fresh name before every run. The interop keeps the
#     image of a path, so "go build -o st.exe && ./st.exe" can hand back the old
#     program while the new one is on disk.
#   - the .exe resolves a relative path against its own folder, and its output
#     may carry CR: strip it (tr -d '\r') before comparing text.
# The interactive screen needs a real console window; started through a WSL pipe
# it has nothing to draw on (suntoad-0v4).
set -e
cd "$(dirname "$0")/.."
export GOTOOLCHAIN=auto
GOOS=${GOOS:-windows}
GOARCH=${GOARCH:-amd64}
# The binary does not belong into the repository (AGENTS.md, "Sicherheit"):
# the default is beside it, not in it, and the path is printed.
out=${1:-/tmp/win/st.exe}
mkdir -p "$(dirname "$out")"
GOOS=$GOOS GOARCH=$GOARCH go build -trimpath -ldflags "-s -w" -o "$out" ./cmd/st
ls -l "$out"
echo "built $out for $GOOS/$GOARCH"
