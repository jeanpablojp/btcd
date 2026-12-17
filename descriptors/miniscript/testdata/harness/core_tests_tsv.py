"""Writes testdata/tests_from_core.tsv from Core's miniscript_tests.cpp.

    python3 -I core_tests_tsv.py <src/test/miniscript_tests.cpp> <out.tsv>

One line per Test(...) call written out with a literal expression, in the
order of the file: the expression, the P2WSH script, the Tapscript script and
the modes. The scripts are Core's strings, `?` where the test gives none and
`=` where the Tapscript script is the P2WSH one. The modes are Core's
TESTMODE_ names without the prefix, joined by `|`.
"""

import re
import sys

TEST = re.compile(r'^\s*Test\("([^"]*)",\s*"([^"]*)",\s*"([^"]*)",\s*'
                  r'(TESTMODE_[A-Z0-9_]+(?:\s*\|\s*TESTMODE_[A-Z0-9_]+)*)')


def main():
    src, out = sys.argv[1], sys.argv[2]
    rows = []
    for line in open(src):
        m = TEST.match(line)
        if not m:
            continue
        modes = [mode.strip().removeprefix("TESTMODE_")
                 for mode in m.group(4).split("|")]
        rows.append("\t".join([m.group(1), m.group(2), m.group(3),
                               "|".join(modes)]))

    calls = sum(1 for line in open(src) if re.match(r'^\s*Test\("', line))
    if calls != len(rows):
        sys.exit(f"{calls} Test(\"...\") calls, {len(rows)} read")
    with open(out, "w") as f:
        f.write("\n".join(rows) + "\n")
    print(f"{len(rows)} tests")


if __name__ == "__main__":
    main()
