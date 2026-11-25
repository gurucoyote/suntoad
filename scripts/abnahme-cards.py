#!/usr/bin/env python3
"""Abnahme 2026-11-25: gohkr gegen suntoad auf den drei Karten.

    python3 scripts/abnahme-cards.py

Laeuft /tmp/gohkr und /tmp/stocr auf testdata/cards und zaehlt, wie viele der
gohkr-Zeilen in suntoads Text wieder auftauchen. Beides sind dieselben
Gewichte, also muss das Ergebnis fast gleich sein; was fehlt, wird benannt.
"""
import re
import subprocess
import sys

MODELS = "/root/.hermes/cache/scratch/gohkr-models"
CARDS = "/root/suntoad/testdata/cards/card-%s.png"
GOHKR = "/tmp/gohkr"
STOCR = "/tmp/stocr"


def norm(s):
    return re.sub(r"[^\w]", "", s.lower())


def gohkr_lines(card):
    out = subprocess.run(
        [GOHKR, "-det", MODELS + "/det_small.onnx", "-rec", MODELS + "/rec_small.onnx",
         "-dict", MODELS + "/dict_small.txt", card],
        capture_output=True, text=True, check=True).stdout
    lines = []
    for line in out.splitlines():
        if line.startswith("--- Block"):
            continue
        if line.strip():
            lines.append(line.strip())
    return lines


def suntoad_text(card, pdf):
    subprocess.run([STOCR, card, pdf], capture_output=True, check=True,
                   env={"SUNTOAD_OCR_MODELS": "/root/.hermes/cache/scratch/ingot_test",
                        "PATH": "/usr/bin:/bin:/usr/local/bin"})
    return subprocess.run(["pdftotext", pdf, "-"], capture_output=True, text=True,
                          check=True).stdout


def main():
    total = found = 0
    for n in ("01", "02", "03"):
        card = CARDS % n
        theirs = gohkr_lines(card)
        ours = norm(suntoad_text(card, "/tmp/abnahme-card-%s.pdf" % n))
        # A line of pure punctuation is no word to look for; counting it as a
        # miss would make the number worse than the reading is.
        theirs = [l for l in theirs if norm(l)]
        hit = [l for l in theirs if norm(l) in ours]
        total += len(theirs)
        found += len(hit)
        print("card-%s: gohkr %d Zeilen, davon %d in suntoads Text (%.0f%%)"
              % (n, len(theirs), len(hit), 100.0 * len(hit) / len(theirs)))
        for l in theirs:
            if norm(l) and norm(l) not in ours:
                print("   fehlt: %r" % l)
    print("zusammen: %d von %d Zeilen (%.1f%%)" % (found, total, 100.0 * found / total))
    return 0 if total else 1


if __name__ == "__main__":
    sys.exit(main())
