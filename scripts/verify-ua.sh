#!/bin/sh
# veraPDF as an independent witness, out of a container: the host needs podman,
# no Java and no veraPDF package (suntoad-05f.4).
#
#   scripts/verify-ua.sh FILE.pdf [FILE.pdf ...]
#   scripts/verify-ua.sh                      build the probe and check it
#
# The flavour is always ua1: PDF/UA-1 is the claim this project makes, and a
# green run of anything else would say nothing about it.
set -eu

IMAGE="${VERAPDF_IMAGE:-ghcr.io/verapdf/cli:latest}"
FLAVOUR="${VERAPDF_FLAVOUR:-ua1}"
ROOT=$(cd "$(dirname "$0")/.." && pwd)

if ! command -v podman >/dev/null 2>&1; then
	echo "verify-ua: podman is missing; there is no veraPDF without it" >&2
	exit 1
fi

# One pull decides whether the image is there; a second call would only cost time.
if ! podman image exists "$IMAGE"; then
	echo "verify-ua: pulling $IMAGE" >&2
	podman pull "$IMAGE" >/dev/null
fi

WORK=""
if [ "$#" -eq 0 ]; then
	WORK=$(mktemp -d)
	trap 'rm -rf "$WORK"' EXIT
	BIN="$WORK/html2pdf"
	GOTOOLCHAIN=auto go build -o "$BIN" "$ROOT/cmd/html2pdf"
	for page in probe figure; do
		"$BIN" --file "$ROOT/testdata/$page.html" --out "$WORK/$page.pdf" --ua >&2
	done
	# A page that starts at h2 fails PDF/UA-1 (rule 7.4.2-1) unless the
	# headings are renumbered; that is what the option is for.
	"$BIN" --file "$ROOT/testdata/headings.html" --out "$WORK/headings.pdf" --ua --normalize-headings >&2
	# A page whose lang attribute says de_DE fails rule 7.2-29 unless the tag is
	# written the way RFC 3066 wants it.
	"$BIN" --file "$ROOT/testdata/lang.html" --out "$WORK/lang.pdf" --ua --normalize-lang >&2
	# A page with form fields: since suntoad-cfa every field carries its own
	# appearance and the file embeds the face it is drawn in, so nothing is left
	# for the reader to invent (that is what rules 7.21.4.1-1 and 7.21.7-1 ask).
	"$BIN" --file "$ROOT/testdata/form.html" --out "$WORK/form.pdf" --ua >&2
	set -- "$WORK/probe.pdf" "$WORK/figure.pdf" "$WORK/headings.pdf" "$WORK/lang.pdf" "$WORK/form.pdf"
fi

# The container sees one directory at /data: the directory of the first file.
# All files have to live there, or the mounts would fight over the same name.
BASE=$(cd "$(dirname "$1")" && pwd)
FILES=""
for f in "$@"; do
	[ -f "$f" ] || { echo "verify-ua: no such file: $f" >&2; exit 1; }
	dir=$(cd "$(dirname "$f")" && pwd)
	[ "$dir" = "$BASE" ] || {
		echo "verify-ua: all files must sit in one directory ($BASE)" >&2
		exit 1
	}
	FILES="$FILES /data/$(basename "$f")"
done

# --user 0:0 is not tidiness: the image's default user cannot traverse /root
# (drwx-----x), so a file under the home directory is invisible to it and veraPDF
# reports "doesn't exist" for a file that is right there.
# shellcheck disable=SC2086 # $FILES is a word list on purpose
podman run --rm --user 0:0 -v "$BASE":/data:z "$IMAGE" --format text --flavour "$FLAVOUR" $FILES
