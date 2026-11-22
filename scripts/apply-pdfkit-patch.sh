#!/bin/sh
# Applies suntoad's pdfkit patch: raw objects, a catalog hook, a page-annotation
# hook and the Form role (suntoad-54q, docs/design/pdf-forms.md).
#
# pdfkit keeps the object model private, so an /AcroForm cannot be added from
# outside. The patch is small and sits on the pinned version; after a module
# cache reset or a pdfkit bump it has to run again (or be rebased).
#
#   scripts/apply-pdfkit-patch.sh          apply, or say it is already there
#   scripts/apply-pdfkit-patch.sh --check   only report, change nothing
set -eu

VER=0.21.0
ROOT=$(cd "$(dirname "$0")/.." && pwd)
PATCH="$ROOT/docs/design/patches/pdfkit-$VER-raw-objects.patch"
MODCACHE=$(GOTOOLCHAIN=auto go env GOMODCACHE)
DIR="$MODCACHE/github.com/go-pdfkit/pdfkit@v$VER"

if [ ! -d "$DIR" ]; then
	echo "apply-pdfkit-patch: $DIR is missing; run go mod download first" >&2
	exit 1
fi
if [ ! -f "$PATCH" ]; then
	echo "apply-pdfkit-patch: no patch at $PATCH" >&2
	exit 1
fi

# The marker is a function the patch adds. It sits in objects.go and not in a
# new file, because Go keeps a cached directory listing for the module cache:
# a file added there stays invisible to the build until that listing is
# invalidated (measured 2026-11-21: raw.go was on disk, go list did not see it,
# a fresh GOCACHE did). Changing a file that already exists is noticed at once.
if grep -q "func NewRawDict" "$DIR/objects.go" 2>/dev/null; then
	echo "apply-pdfkit-patch: already applied to $DIR"
	exit 0
fi
if [ "${1:-}" = "--check" ]; then
	echo "apply-pdfkit-patch: NOT applied to $DIR" >&2
	exit 1
fi

# The module cache is read-only by design; the patch has to write.
chmod -R u+w "$DIR"
patch -p1 -d "$DIR" --batch <"$PATCH"
echo "apply-pdfkit-patch: applied to $DIR"
