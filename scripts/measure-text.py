#!/usr/bin/env python3
"""How much text does each way lose? Characters and words, CDP against engine.

Part of suntoad-6ao.7: "der CDP-Weg verliert Text" should be a number, not a
guess. Both ways read the same address at the same width; the counts come from
the plain output, which is the same text the screen shows.

    scripts/measure-text.py https://example.com/ https://vuejs.org/

A page the CDP way cannot read at all (no obscura, a broken page) says so instead
of counting zero.
"""
import subprocess
import sys


def read(url, extra):
    r = subprocess.run(["./st", "--plain", "--cols", "100", *extra, url],
                       capture_output=True, text=True, timeout=300)
    lines = [l.rstrip() for l in r.stdout.split("\n")
             if l.strip() and not l.startswith("st: ")]
    text = " ".join(" ".join(lines).split())
    return len(lines), len(text.split()), len(text), r.stderr.strip()


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    print(f"{'Seite':34} {'Weg':6} {'Zeilen':>6} {'Woerter':>8} {'Zeichen':>8} "
          f"{'vs Engine':>10}")
    for url in sys.argv[1:]:
        base = None
        for way, extra in (("engine", ["--renderer=engine"]), ("cdp", ["--cdp"])):
            try:
                lines, words, chars, err = read(url, extra)
            except subprocess.TimeoutExpired:
                print(f"{url[:34]:34} {way:6} Zeitgrenze erreicht")
                continue
            if lines == 0:
                print(f"{url[:34]:34} {way:6} nichts gelesen ({err[:40] or 'kein Text'})")
                continue
            diff = ""
            if way == "cdp" and base:
                diff = f"{(chars - base) / base * 100:+.0f}%"
            if way == "engine":
                base = chars
            print(f"{url[:34]:34} {way:6} {lines:6d} {words:8d} {chars:8d} {diff:>10}")


if __name__ == "__main__":
    main()
