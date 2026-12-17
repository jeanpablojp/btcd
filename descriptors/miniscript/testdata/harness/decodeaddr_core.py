"""Core side of the address check of the decoder.

    python3 -I decodeaddr_core.py <rows.tsv> <rpc-url> <cookie-file> <out.tsv>

Reads the `id<TAB>ctx<TAB>desc<TAB>addr` rows decodeaddr_test.go wrote. For
each, asks a running bitcoind for the descriptor's checksum and normalized
form (getdescriptorinfo) and for its address (deriveaddresses), and writes
`id<TAB>ctx<TAB>verdict<TAB>detail`. The verdict is `same` when Core's address
is the address of the decoded script and Core writes the miniscript the way
String does, `addr` or `string` when one of the two differs, and `error` when
Core refuses the descriptor. Prints the count of each verdict per context.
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


def main():
    rows_path, url, cookie_path, out_path = sys.argv[1:5]
    with open(cookie_path) as f:
        auth = base64.b64encode(f.read().strip().encode()).decode()
    rows = [line.rstrip("\n").split("\t") for line in open(rows_path)]

    counts = collections.Counter()
    with open(out_path, "w") as out:
        for i in range(0, len(rows), 500):
            chunk = rows[i:i + 500]
            infos = rpc_batch(url, auth, [
                ("getdescriptorinfo", [desc]) for _, _, desc, _ in chunk
            ])
            derive = []
            for (_, _, desc, _), info in zip(chunk, infos):
                if info.get("error") is None:
                    derive.append(desc + "#" + info["result"]["checksum"])
                else:
                    derive.append(None)
            addrs = rpc_batch(url, auth, [
                ("deriveaddresses", [d]) for d in derive if d is not None
            ])
            addrs = iter(addrs)
            for (rid, ctx, desc, want), info, d in zip(chunk, infos, derive):
                if d is None:
                    verdict, detail = "error", info["error"]["message"]
                else:
                    reply = next(addrs)
                    normal = info["result"]["descriptor"].split("#")[0]
                    if reply.get("error") is not None:
                        verdict = "error"
                        detail = reply["error"]["message"]
                    elif reply["result"] != [want]:
                        verdict, detail = "addr", json.dumps(reply["result"])
                    elif normal != desc:
                        verdict, detail = "string", normal
                    else:
                        verdict, detail = "same", ""
                counts[(ctx, verdict)] += 1
                out.write(f"{rid}\t{ctx}\t{verdict}\t{detail}\n")

    for (ctx, verdict), n in sorted(counts.items()):
        print(f"{ctx}\t{verdict}\t{n}")


if __name__ == "__main__":
    main()
