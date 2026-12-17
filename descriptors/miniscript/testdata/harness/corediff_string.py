"""Compare AST.String with Core's ToString through getdescriptorinfo.

    python3 -I corediff_string.py <rows.jsonl> <rpc-url> <cookie-file> <out.jsonl>

Each row carries the descriptor built from a corpus expression and what
String writes for it. Core normalizes the descriptor with its own ToString;
the miniscript inside wsh(...) or tr(NUMS,...) must equal String's output.
"""

import base64
import collections
import json
import sys
import urllib.request


def rpc_batch(url, auth, calls):
    body = json.dumps([
        {"jsonrpc": "2.0", "id": i, "method": m, "params": p}
        for i, (m, p) in enumerate(calls)
    ]).encode()
    req = urllib.request.Request(url, data=body, headers={
        "Authorization": "Basic " + auth,
        "Content-Type": "application/json",
    })
    with urllib.request.urlopen(req, timeout=600) as resp:
        replies = json.loads(resp.read())
    by_id = {r["id"]: r for r in replies}
    return [by_id[i] for i in range(len(calls))]


def inner(desc):
    body = desc.split("#", 1)[0]
    if body.startswith("wsh("):
        return body[len("wsh("):-1]
    head, _, rest = body.partition(",")
    assert head.startswith("tr("), body
    return rest[:-1]


def main():
    rows_path, url, cookie_path, out_path = sys.argv[1:5]
    with open(cookie_path) as f:
        auth = base64.b64encode(f.read().strip().encode()).decode()
    rows = [json.loads(line) for line in open(rows_path)]

    infos = []
    for i in range(0, len(rows), 500):
        chunk = rows[i:i + 500]
        infos += rpc_batch(url, auth, [
            ("getdescriptorinfo", [r["desc"]]) for r in chunk
        ])

    counts = collections.Counter()
    with open(out_path, "w") as out:
        for row, info in zip(rows, infos):
            if info.get("error") is not None:
                cat = "core refuses"
                core = info["error"]["message"]
            else:
                core = inner(info["result"]["descriptor"])
                cat = "same" if core == row["go"] else "DIFFERENT"
            counts[(row["ctx"], cat)] += 1
            out.write(json.dumps({**row, "core": core, "cat": cat}) + "\n")

    for (ctx, cat), n in sorted(counts.items()):
        print(f"{ctx}\t{cat}\t{n}")


if __name__ == "__main__":
    main()
