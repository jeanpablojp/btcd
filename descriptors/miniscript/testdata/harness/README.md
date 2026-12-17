# Decoder test vectors

Not for upstream. These tools generate `decoded_from_rust.tsv` and
`decoded_from_rust_tap.tsv` in the folder above, and run the comparisons with
Core its README describes. The Go parts are the `harness_*_test.go` files of the
package, which skip unless their environment is set.

The commands run from `descriptors/`, with `D` an empty folder given by its
absolute path. Relative paths in the environment are read from
`descriptors/miniscript`, where the tests run.

The first command writes the inputs, every script of `scripts_from_rust*.tsv`,
the P2WSH ones again in the Legacy context when they fit, and two variants of
each with one opcode replaced, removed or added. The second decodes every input
with rust-miniscript at `698b97f`, the commit the package's rust vectors come
from, which `Cargo.toml` pins. The third writes the two files, and `git diff`
then shows no change.

```sh
DECODEDIFF_IN=$D/in.tsv go test -run TestHarnessDecodeInputs ./miniscript/
CARGO_TARGET_DIR=$D/target cargo run --release \
    --manifest-path miniscript/testdata/harness/rustdecode/Cargo.toml \
    < $D/in.tsv > $D/rust.tsv
DECODEDIFF_IN=$D/in.tsv DECODEDIFF_RUST=$D/rust.tsv DECODEVECTORS_DIR=testdata \
    go test -run TestHarnessDecodeVectors ./miniscript/
```

The comparisons with Core need a `bitcoind` in regtest, with `URL` its RPC URL
and `COOKIE` its cookie file. The first asks `decodescript` about every P2WSH
input, then counts, for each kind of input, where the decoder agrees with rust
and with Core, and writes examples of each count to `out.tsv`.

```sh
python3 -I miniscript/testdata/harness/decodediff_core.py \
    $D/in.tsv $URL $COOKIE $D/core.tsv
DECODEDIFF_IN=$D/in.tsv DECODEDIFF_RUST=$D/rust.tsv DECODEDIFF_CORE=$D/core.tsv \
    DECODEDIFF_OUT=$D/out.tsv go test -v -run TestHarnessDecodeCompare ./miniscript/
```

The second checks that `deriveaddresses` gives the descriptor of every sane
decoded expression the address of its script.

```sh
DECODEADDR_IN=$D/in.tsv DECODEADDR_OUT=$D/rows.tsv \
    go test -run TestHarnessDecodeAddrRows ./miniscript/
python3 -I miniscript/testdata/harness/decodeaddr_core.py \
    $D/rows.tsv $URL $COOKIE $D/addr.tsv
```

The third checks that `String` writes every sane corpus expression the way
`getdescriptorinfo` does.

```sh
COREDIFF_ROWS=$D/string.jsonl go test -run TestHarnessStringRows ./miniscript/
python3 -I miniscript/testdata/harness/corediff_string.py \
    $D/string.jsonl $URL $COOKIE $D/string-out.jsonl
```

Two more vector files are copies. `tests_from_core.tsv` is read out of Core's
own tests by the command below, with `BITCOIN` a Bitcoin Core checkout at
`e5c0f0b3eea`, and `limits.txt` and `limits_tap.txt` are BIP379's, copied from
`bip-0379/` in https://github.com/bitcoin/bips.

```sh
python3 -I miniscript/testdata/harness/core_tests_tsv.py \
    $BITCOIN/src/test/miniscript_tests.cpp miniscript/testdata/tests_from_core.tsv
```
