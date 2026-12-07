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

# pdfkit needs the patch from docs/design/patches before it compiles
# (pdfkit.NewRawDict). The cache is writable by the user; the script is
# idempotent and stops the build if the patch neither applies nor is present.
go mod download
./scripts/apply-pdfkit-patch.sh

for cmd in st html2pdf stocr; do
	go build -o "$cmd" "./cmd/$cmd"
done

ls -l st html2pdf stocr
