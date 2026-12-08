#!/usr/bin/env python3
"""Write THIRD_PARTY_NOTICES.md for the binaries we hand out.

suntoad's NOTICE names the modules and what their licences ask for; the
licence texts themselves travel only with a binary, so they are generated here
instead of being copied into the repository by hand (AGENTS.md, "Lizenzprüfung
bei Abhängigkeiten"). A module that ends up in st, html2pdf or stocr is listed
with the full text of its licence file and its copyright lines; modules that
share one text share one entry.

    scripts/third-party-notices.py            # writes THIRD_PARTY_NOTICES.md
    scripts/third-party-notices.py --check    # only says whether it is current

A module without a licence file is not silently dropped: it fails the run,
because "no licence" means all rights reserved and must not be shipped.
"""
import hashlib
import os
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "THIRD_PARTY_NOTICES.md")
COMMANDS = ["./cmd/st", "./cmd/html2pdf", "./cmd/stocr"]
LICENCE_NAMES = ("LICENSE", "LICENCE", "COPYING", "COPYRIGHT", "NOTICE")


def modules():
    """Every module in the three binaries, with its directory and version."""
    env = dict(os.environ, GOTOOLCHAIN=os.environ.get("GOTOOLCHAIN", "auto"))
    listing = subprocess.run(
        ["go", "list", "-deps", "-f", "{{if .Module}}{{.Module.Path}}\t{{.Module.Version}}{{end}}", *COMMANDS],
        cwd=ROOT, capture_output=True, text=True, env=env, check=True,
    ).stdout
    seen, out = set(), []
    for line in listing.splitlines():
        if not line.strip():
            continue
        path, _, version = line.partition("\t")
        if path == "github.com/gurucoyote/suntoad" or (path, version) in seen:
            continue
        seen.add((path, version))
        out.append((path, version))
    out.sort()
    return out


def directory(path, version):
    env = dict(os.environ, GOTOOLCHAIN=os.environ.get("GOTOOLCHAIN", "auto"))
    spec = f"{path}@{version}" if version else path
    result = subprocess.run(["go", "list", "-m", "-f", "{{.Dir}}", spec],
                            cwd=ROOT, capture_output=True, text=True, env=env)
    return result.stdout.strip() if result.returncode == 0 else ""


def licence_text(folder):
    """The licence file of a module: its text and the name it had."""
    if not folder or not os.path.isdir(folder):
        return None, None
    names = sorted(os.listdir(folder))
    for wanted in ("LICENSE", "LICENSE.md", "LICENSE.txt", "LICENCE", "COPYING", "COPYING.md"):
        if wanted in names:
            with open(os.path.join(folder, wanted), encoding="utf-8", errors="replace") as f:
                return wanted, f.read().strip()
    for name in names:
        if name.upper().startswith(LICENCE_NAMES[:3]):
            with open(os.path.join(folder, name), encoding="utf-8", errors="replace") as f:
                return name, f.read().strip()
    return None, None


def copyright_lines(text):
    """The copyright lines of a licence, not the sentences about copyright."""
    out = []
    for line in text.splitlines():
        stripped = line.strip(" *#/>-\t")
        if not re.match(r"copyright\b", stripped, re.I):
            continue
        if re.search(r"shall|notice that is|owner or entity|license to reproduce|"
                     r"\[yyyy\]|name of copyright owner|derivative works", stripped, re.I):
            continue
        if stripped.endswith(",") or stripped.endswith(";"):
            continue
        if 4 < len(stripped) <= 140 and stripped not in out:
            out.append(stripped)
    return out[:2]


def notice_text(folder):
    """A module's NOTICE file, which travels with an Apache-2.0 binary."""
    if not folder or not os.path.isdir(folder):
        return None
    for name in sorted(os.listdir(folder)):
        if name.upper() == "NOTICE" and os.path.isfile(os.path.join(folder, name)):
            with open(os.path.join(folder, name), encoding="utf-8", errors="replace") as f:
                return f.read().strip()
    return None


def main():
    check = "--check" in sys.argv
    entries = modules()
    groups, missing, notices = {}, [], {}
    for path, version in entries:
        folder = directory(path, version)
        name, text = licence_text(folder)
        if text is None:
            missing.append(f"{path}@{version}")
            continue
        key = hashlib.sha256(re.sub(r"\s+", " ", text).encode()).hexdigest()[:16]
        group = groups.setdefault(key, {"text": text, "modules": [], "file": name})
        group["modules"].append((path, version, copyright_lines(text)))
        notice = notice_text(folder)
        if notice:
            nkey = hashlib.sha256(re.sub(r"\s+", " ", notice).encode()).hexdigest()[:16]
            notices.setdefault(nkey, {"text": notice, "modules": []})["modules"].append(
                f"{path} {version}" if version else path)

    if missing:
        print("modules without a licence file, not shipped:", file=sys.stderr)
        for item in missing:
            print("  " + item, file=sys.stderr)
        return 1

    lines = [
        "Third-party notices",
        "",
        "suntoad ships three binaries: st, html2pdf and stocr. Each module linked",
        "into them is listed below with its licence text and copyright lines, so",
        "that a binary handed out carries what its licences ask for (NOTICE,",
        "AGENTS.md). The list is generated - do not edit it by hand:",
        "",
        "    scripts/third-party-notices.py",
        "",
        "Modules sharing one licence text share one entry; the list of modules",
        f"follows the text. {len(entries)} modules, {len(groups)} distinct licences.",
        "",
    ]
    for index, (key, group) in enumerate(sorted(groups.items(), key=lambda kv: kv[1]["modules"][0][0].lower()), 1):
        lines.append(f"## {index}. {group['file']} - {len(group['modules'])} module(s)")
        lines.append("")
        for path, version, credits in group["modules"]:
            shown = f"{path} {version}" if version else path
            lines.append(f"- {shown}" + (": " + "; ".join(credits) if credits else ""))
        lines.append("")
        lines.append("```")
        lines.extend(group["text"].splitlines())
        lines.append("```")
        lines.append("")

    if notices:
        lines.append("# NOTICE files")
        lines.append("")
        lines.append("Apache-2.0 asks for the module's own NOTICE file to travel with")
        lines.append("the binary; these are copied verbatim.")
        lines.append("")
        for index, (key, notice) in enumerate(sorted(
                notices.items(), key=lambda kv: kv[1]["modules"][0].lower()), 1):
            lines.append(f"## NOTICE {index}: {', '.join(notice['modules'])}")
            lines.append("")
            lines.append("```")
            lines.extend(notice["text"].splitlines())
            lines.append("```")
            lines.append("")

    document = "\n".join(lines).rstrip() + "\n"
    if check:
        current = ""
        if os.path.exists(OUT):
            with open(OUT, encoding="utf-8") as f:
                current = f.read()
        if current != document:
            print("THIRD_PARTY_NOTICES.md is out of date; run scripts/third-party-notices.py")
            return 1
        print("THIRD_PARTY_NOTICES.md is current")
        return 0
    with open(OUT, "w", encoding="utf-8") as f:
        f.write(document)
    print(f"wrote {OUT}: {len(entries)} modules, {len(groups)} distinct licences, {len(document)} characters")
    return 0


if __name__ == "__main__":
    sys.exit(main())
