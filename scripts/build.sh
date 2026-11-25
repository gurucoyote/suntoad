#!/bin/sh
# Build the commands into the repository root.
#
# AGENTS.md asks for a runnable, current binary in the root after every
# development step: `st` is the browser, `html2pdf` and `stocr` are the two
# converters. All three are gitignored, so the tree stays clean while the
# binaries are one command away.
#
# No -trimpath, no -ldflags -s -w: this is the binary used for debugging, and a
# panic should name the file and line it came from. The install script strips.
set -e
cd "$(dirname "$0")/.."
export GOTOOLCHAIN=auto

for cmd in st html2pdf stocr; do
	go build -o "$cmd" "./cmd/$cmd"
done

ls -l st html2pdf stocr
