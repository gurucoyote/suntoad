#!/bin/sh
# Install the commands into the PATH, so `st` works from any directory.
#
# Usage:
#   scripts/install.sh            # into /usr/local/bin (needs write permission)
#   scripts/install.sh ~/bin      # into a directory of your own
#   BINDIR=~/bin scripts/install.sh
#
# Builds first, so the installed program is the current source. -trimpath and
# -s -w: path names of this checkout have no business in an installed binary,
# and the symbols are of no use there.
set -e
cd "$(dirname "$0")/.."
export GOTOOLCHAIN=auto

bin=${1:-${BINDIR:-/usr/local/bin}}
mkdir -p "$bin"
if [ ! -w "$bin" ]; then
	echo "install: $bin is not writable; pass a directory of your own" >&2
	exit 1
fi

for cmd in st html2pdf stocr; do
	go build -trimpath -ldflags "-s -w" -o "$bin/$cmd" "./cmd/$cmd"
done

ls -l "$bin/st" "$bin/html2pdf" "$bin/stocr"
# A binary nobody finds is not installed. ~/bin is commonly absent from PATH;
# say so instead of reporting success.
case ":$PATH:" in
*":$bin:"*) ;;
*) echo "install: $bin is not in PATH - add it, or call the binary by its full path" >&2 ;;
esac
