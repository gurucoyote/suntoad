#!/usr/bin/env python3
"""Reproduce suntoad-cp4: one word per line, caused by @font-face.

The engine takes the first @font-face rule of a family and ignores
unicode-range; if that file lacks the text's glyphs, the paragraph breaks one
word per line (docs/design/engine-linewrap.md, "Die Ursache ist gefunden").

Needs the network once, to fetch the font subsets and the CSS of vuejs.org. Puts
everything into a temporary directory, then runs the engine against it with
./st --plain, so nothing of it is written into the repository.

    scripts/repro-fontfaces.py            (from the repository root)
"""
import os
import re
import subprocess
import sys
import tempfile
import urllib.request

BASE = "https://vuejs.org"
PARAGRAPH = ("A rich, incrementally adoptable ecosystem that scales between a "
             "library and a full-featured framework.")


def fetch(url, cache):
    name = os.path.join(cache, os.path.basename(url))
    if not os.path.exists(name):
        data = urllib.request.urlopen(url, timeout=60).read()
        open(name, "wb").write(data)
    return "file://" + name


def faces(cache, order):
    """@font-face rules for the given subsets, in the given order."""
    out = []
    for subset in order:
        url = os.path.join(BASE, "assets", SUBSETS[subset])
        out.append(f'@font-face{{font-family:X;src:url({fetch(url, cache)})'
                   f'format("woff2");}}')
    return "".join(out)


SUBSETS = {
    "latin": "inter-roman-latin.Cy4MYw_J.woff2",
    "cyrillic": "inter-roman-cyrillic.CD0kT8R4.woff2",
}

CASES = [
    ("eine Regel, lateinische Glyphen", ["latin"]),
    ("eine Regel, keine lateinischen Glyphen", ["cyrillic"]),
    ("lateinisch zuerst, dann cyrillisch", ["latin", "cyrillic"]),
    ("cyrillisch zuerst, dann lateinisch", ["cyrillic", "latin"]),
]


def run(html, tmp):
    path = os.path.join(tmp, "repro.html")
    open(path, "w", encoding="utf-8").write(html)
    r = subprocess.run(["./st", "--plain", "--cols", "100", "--renderer=engine", path],
                       capture_output=True, text=True, timeout=300)
    lines = [l.rstrip() for l in r.stdout.split("\n")
             if l.strip() and not l.startswith("st:")]
    para = lines[1:] if lines and lines[0] == "T" else lines
    return len(para), len([l for l in para if len(l.split()) == 1]), para


def main():
    if not os.path.isdir("scripts"):
        sys.exit("run this from the repository root")
    with tempfile.TemporaryDirectory() as cache:
        print(f"{'Fall':42} {'Zeilen':>6} {'1-Wort':>6}")
        for label, order in CASES:
            html = ('<!doctype html><html><head><meta charset="utf-8"><title>T</title>'
                    f'<style>{faces(cache, order)} p{{font-size:22px;font-family:X;}}'
                    f'</style></head><body><h1>T</h1><p>{PARAGRAPH}</p></body></html>')
            n, one, para = run(html, cache)
            print(f"{label:42} {n:6d} {one:6d}")
            for line in para:
                print("     ", line)
        print("\nExpected after an engine fix: every case two lines, no word alone.")


if __name__ == "__main__":
    main()
