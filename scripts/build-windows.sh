#!/bin/sh
# Build st as a Windows executable.
#
# Until now st was only ever built for Linux. It cross-compiles without a hitch
# (see docs/messungen.md), but it has never been run on Windows - that is a
# separate step and a separate ticket (suntoad-?).
#
# No cgo anywhere in the tree, so a plain cross build is enough; nothing here
# needs a Windows machine to produce.
set -e
cd "$(dirname "$0")/.."
export GOTOOLCHAIN=auto
GOOS=${GOOS:-windows}
GOARCH=${GOARCH:-amd64}
out=${1:-st.exe}
GOOS=$GOOS GOARCH=$GOARCH go build -trimpath -ldflags "-s -w" -o "$out" ./cmd/st
ls -l "$out"
echo "built $out for $GOOS/$GOARCH"
