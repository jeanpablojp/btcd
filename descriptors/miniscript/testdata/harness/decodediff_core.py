"""Core side of the decoder differential.

    python3 -I decodediff_core.py <in.tsv> <rpc-url> <cookie-file> <out.tsv>

Reads the `id<TAB>ctx<TAB>hex` rows the Go harness wrote, asks a running
bitcoind to decodescript each P2WSH one, and writes `id<TAB>desc`, the
descriptor Core infers for the script as a witness script (segwit.desc), or
`-` when there is none.
"""

import base64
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


def main():
    in_path, url, cookie_path, out_path = sys.argv[1:5]
    with open(cookie_path) as f:
        auth = base64.b64encode(f.read().strip().encode()).decode()
    rows = []
    for line in open(in_path):
        rid, ctx, hexs = line.rstrip("\n").split("\t")
        if ctx == "P2WSH":
            rows.append((rid, hexs))

    with open(out_path, "w") as out:
        for i in range(0, len(rows), 500):
            chunk = rows[i:i + 500]
            replies = rpc_batch(url, auth, [
                ("decodescript", [h]) for _, h in chunk
            ])
            for (rid, _), reply in zip(chunk, replies):
                desc = "-"
                if reply.get("error") is None:
                    seg = reply["result"].get("segwit")
                    if seg and "desc" in seg:
                        desc = seg["desc"]
                out.write(f"{rid}\t{desc}\n")


if __name__ == "__main__":
    main()
