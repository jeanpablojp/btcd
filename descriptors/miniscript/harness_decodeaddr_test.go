package miniscript

// For every P2WSH and P2TR input of the comparison that Decode takes as sane,
// writes the descriptor of the expression it decoded, with the keys in hex, and
// the regtest address of the script itself, P2WSH for a witness script and
// P2TR for a leaf under the NUMS internal key of BIP341. decodeaddr_core.py then
// asks Core for the address of each descriptor, which covers what decodescript
// cannot, Tapscript and P2WSH with pk_h. A harness, not for upstream; see
// testdata/harness/README.md.

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/address/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcd/txscript/v2"
	"github.com/stretchr/testify/require"
)

func TestHarnessDecodeAddrRows(t *testing.T) {
	in, out := os.Getenv("DECODEADDR_IN"), os.Getenv("DECODEADDR_OUT")
	if in == "" || out == "" {
		t.Skip("harness, see testdata/harness/README.md")
	}

	numsBytes, err := hex.DecodeString(numsKey)
	require.NoError(t, err)
	internalKey, err := schnorr.ParsePubKey(numsBytes)
	require.NoError(t, err)

	inFile, err := os.Open(in)
	require.NoError(t, err)
	defer inFile.Close()
	outFile, err := os.Create(out)
	require.NoError(t, err)
	defer outFile.Close()
	w := bufio.NewWriter(outFile)
	defer w.Flush()

	counts := map[string]int{}
	scanner := bufio.NewScanner(inFile)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		require.Len(t, fields, 3)
		id, ctxName, scriptHex := fields[0], fields[1], fields[2]

		var ctx Context
		switch ctxName {
		case "P2WSH":
			ctx = P2WSH
		case "P2TR":
			ctx = P2TR
		default:
			continue
		}

		script, err := hex.DecodeString(scriptHex)
		require.NoError(t, err)

		keys := KeySource{LookupPubKey: corpusKeySource(ctx).LookupPubKey}
		node, err := Decode(script, ctx, keys)
		if err != nil {
			counts[ctxName+" not sane or refused"]++
			continue
		}
		counts[ctxName+" sane"]++

		var desc string
		var addr address.Address
		if ctx == P2WSH {
			desc = "wsh(" + node.String() + ")"
			addr, err = address.NewAddressWitnessScriptHash(
				chainhash.HashB(script), &chaincfg.RegressionNetParams,
			)
		} else {
			desc = "tr(" + numsKey + "," + node.String() + ")"
			tree := txscript.AssembleTaprootScriptTree(
				txscript.NewBaseTapLeaf(script),
			)
			root := tree.RootNode.TapHash()
			outputKey := txscript.ComputeTaprootOutputKey(
				internalKey, root[:],
			)
			addr, err = address.NewAddressTaproot(
				schnorr.SerializePubKey(outputKey),
				&chaincfg.RegressionNetParams,
			)
		}
		require.NoError(t, err)

		_, err = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", id, ctxName, desc,
			addr.EncodeAddress())
		require.NoError(t, err)
	}
	require.NoError(t, scanner.Err())
	t.Log(counts)
}
