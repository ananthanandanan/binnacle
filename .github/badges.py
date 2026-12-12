"""Writes the README's status bar, as SVG pieces, into the built docs site.

Run by .github/workflows/docs.yml after `zensical build`, so the badges are
served at https://ananthanandanan.github.io/binnacle/badges/NAME.svg and
stay current: the workflow runs on every push to main and after every CI and
Release run. Python's standard library only.

    python3 .github/badges.py site/badges

GITHUB_TOKEN, when set, is used for the two API reads (the latest release
and the latest CI run on main). A read that fails gives "unknown" in grey:
a badge is never a reason to fail the docs.
"""

import json
import os
import re
import sys
import urllib.request

REPO = "ananthanandanan/binnacle"

# The badges are one bar, like Binnacle's own top bar: segments on the
# logo's dark brown, placed edge to edge in the README so each keeps its own
# link. Words in muted cream, values in the logo's colours, and the build
# and Homebrew as coloured chips, like the app's STAGING and PRODUCTION.
BAR = "#3b2a22"
MUTED = "#c9b79c"
CREAM = "#fbf4e4"
MUSTARD = "#f2b33d"
ORANGE = "#ee8a2f"
RUST = "#e07a55"
GREEN = "#4cc27a"
RED = "#ef5b5b"
INK = "#1d1410"  # text on a chip

FONT = "ui-monospace,SFMono-Regular,Menlo,Consolas,'Liberation Mono',monospace"
SIZE = 12  # font size
CHAR = 7.22  # width of one character at SIZE, set with textLength
HEIGHT = 24
RADIUS = 6
PAD = 10  # space inside the bar's two ends

# The logo's split needle, 14 by 14, for the bar's first segment.
NEEDLE = ('<path d="M9.6 1.4 L11.6 6.9 L6.1 4.9 Z" fill="#f2b33d"/>'
          '<path d="M4.4 12.6 L2.4 7.1 L7.9 9.1 Z" fill="#c9b79c"/>')


def esc(s):
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def shape(width, left, right):
    """The segment's background: rounded only at the bar's two ends."""
    r, w, h = RADIUS, width, HEIGHT
    lr, rr = (r if left else 0), (r if right else 0)
    return (f'<path d="M{lr} 0 H{w - rr} '
            + (f"A{r} {r} 0 0 1 {w} {r} V{h - r} A{r} {r} 0 0 1 {w - r} {h}" if right else f"V{h}")
            + f" H{lr} "
            + (f"A{r} {r} 0 0 1 0 {h - r} V{r} A{r} {r} 0 0 1 {r} 0" if left else "V0")
            + f' Z" fill="{BAR}"/>')


def segment(parts, *, label, left=False, right=False, icon=False, chip=None):
    """One piece of the bar. parts: (text, colour, bold) runs, in order.
    chip: (text, background) drawn as a coloured block instead."""
    x = PAD if left else 0
    body = ""
    if icon:
        body += f'<g transform="translate({x} 5)">{NEEDLE}</g>'
        x += 14 + 7
    y = 16.2
    font = f'font-family="{FONT}" font-size="{SIZE}"'
    for text, colour, bold in parts:
        w = len(text) * CHAR
        weight = ' font-weight="700"' if bold else ""
        body += (f'<text x="{x:.1f}" y="{y}" {font}{weight} fill="{colour}" xml:space="preserve" '
                 f'textLength="{w:.1f}" lengthAdjust="spacingAndGlyphs">{esc(text)}</text>')
        x += w
    if chip:
        text, bg = chip
        w = len(text) * CHAR + 12
        x += 4
        body += (f'<rect x="{x:.1f}" y="4" width="{w:.1f}" height="{HEIGHT - 8}" rx="3" fill="{bg}"/>'
                 f'<text x="{x + 6:.1f}" y="{y - 0.4}" {font} font-weight="700" fill="{INK}" '
                 f'letter-spacing=".3" textLength="{w - 12:.1f}" lengthAdjust="spacingAndGlyphs">{esc(text)}</text>')
        x += w + 4
    width = round(x + (PAD if right else 0))
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{HEIGHT}" '
            f'viewBox="0 0 {width} {HEIGHT}" role="img" aria-label="{esc(label)}">'
            f"<title>{esc(label)}</title>{shape(width, left, right)}{body}</svg>\n")


def api(path):
    req = urllib.request.Request(f"https://api.github.com/repos/{REPO}/{path}")
    req.add_header("Accept", "application/vnd.github+json")
    token = os.environ.get("GITHUB_TOKEN")
    if token:
        req.add_header("Authorization", f"Bearer {token}")
    with urllib.request.urlopen(req, timeout=20) as r:
        return json.load(r)


def latest_release():
    try:
        return api("releases/latest")["tag_name"], ORANGE
    except Exception as e:  # no release yet, or the API failed
        print(f"badges: latest release: {e}", file=sys.stderr)
        return "unknown", MUTED


def build_status():
    """The latest finished CI run on main, or the one running now."""
    try:
        runs = api("actions/workflows/ci.yml/runs?branch=main&per_page=1")["workflow_runs"]
        if not runs:
            return "UNKNOWN", MUTED
        run = runs[0]
        if run["status"] != "completed":
            return "RUNNING", MUSTARD
        if run["conclusion"] == "success":
            return "PASSING", GREEN
        return "FAILING", RED
    except Exception as e:
        print(f"badges: build status: {e}", file=sys.stderr)
        return "UNKNOWN", MUTED


def go_version():
    try:
        with open("go.mod") as f:
            m = re.search(r"^go (\S+)", f.read(), re.M)
        return m.group(1) if m else "unknown"
    except OSError:
        return "unknown"


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else "site/badges"
    os.makedirs(out, exist_ok=True)
    release, release_colour = latest_release()
    build, build_colour = build_status()
    sep = (" · ", MUTED, False)
    badges = {
        # in the bar's order, left to right
        "name": segment([("binnacle", CREAM, True)], label="binnacle", left=True, icon=True),
        "release": segment([sep, ("release ", MUTED, False), (release, release_colour, True)],
                           label=f"release {release}"),
        "go": segment([sep, ("go ", MUTED, False), (go_version(), RUST, True)], label=f"go {go_version()}"),
        "license": segment([sep, ("license ", MUTED, False), ("MIT", RUST, True)], label="license MIT"),
        "platform": segment([sep, ("macOS · Linux", CREAM, False), ("  ", MUTED, False)],
                            label="macOS and Linux"),
        "build": segment([], label=f"build {build.lower()}", chip=(build, build_colour)),
        "brew": segment([], label="brew install ananthanandanan/tap/binnacle", right=True,
                        chip=("BREW", MUSTARD)),
    }
    for name, svg in badges.items():
        with open(os.path.join(out, f"{name}.svg"), "w") as f:
            f.write(svg)
    print(f"badges: release={release} build={build} -> {out}")


if __name__ == "__main__":
    main()
