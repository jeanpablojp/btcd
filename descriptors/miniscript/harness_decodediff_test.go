package miniscript

// The inputs of the decoder's comparison with rust-miniscript and Core, and the
// comparison itself. The inputs are the scripts of the rust-miniscript corpora,
// in their context and, for the P2WSH ones that fit, in the Legacy context,
// plus two variants of each with one opcode, never a data push, replaced,
// deleted or inserted. A harness, not for upstream, whose tests skip unless
// their environment is set; testdata/harness/README.md has the steps.

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/address/v2"
	"github.com/btcsuite/btcd/txscript/v2"
	"github.com/stretchr/testify/require"
)

var mutationOps = []byte{
	txscript.OP_0, txscript.OP_1, txscript.OP_2, txscript.OP_3,
	txscript.OP_16, txscript.OP_IF, txscript.OP_NOTIF, txscript.OP_ELSE,
	txscript.OP_ENDIF, txscript.OP_VERIFY, txscript.OP_TOALTSTACK,
	txscript.OP_FROMALTSTACK, txscript.OP_IFDUP, txscript.OP_DUP,
	txscript.OP_SWAP, txscript.OP_SIZE, txscript.OP_EQUAL,
	txscript.OP_EQUALVERIFY, txscript.OP_0NOTEQUAL, txscript.OP_ADD,
	txscript.OP_BOOLAND, txscript.OP_BOOLOR, txscript.OP_NUMEQUAL,
	txscript.OP_NUMEQUALVERIFY, txscript.OP_RIPEMD160, txscript.OP_SHA256,
	txscript.OP_HASH160, txscript.OP_HASH256, txscript.OP_CHECKSIG,
	txscript.OP_CHECKSIGVERIFY, txscript.OP_CHECKMULTISIG,
	txscript.OP_CHECKMULTISIGVERIFY, txscript.OP_CHECKLOCKTIMEVERIFY,
	txscript.OP_CHECKSEQUENCEVERIFY, txscript.OP_CHECKSIGADD,
}

// opcodeSpans returns the [start, end) of every operation of the script, and
// whether it is a data push of one or more bytes.
func opcodeSpans(script []byte) ([][2]int, []bool) {
	var spans [][2]int
	var isPush []bool
	tok := txscript.MakeScriptTokenizer(0, script)
	for start := 0; tok.Next(); start = int(tok.ByteIndex()) {
		spans = append(spans, [2]int{start, int(tok.ByteIndex())})
		op := tok.Opcode()
		isPush = append(isPush, op > txscript.OP_0 &&
			op <= txscript.OP_PUSHDATA4)
	}
	return spans, isPush
}

func mutate(rng *rand.Rand, script []byte) []byte {
	spans, isPush := opcodeSpans(script)
	var cands []int
	for i := range spans {
		if !isPush[i] {
			cands = append(cands, i)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	i := cands[rng.IntN(len(cands))]
	s, e := spans[i][0], spans[i][1]
	op := mutationOps[rng.IntN(len(mutationOps))]
	var out []byte
	switch rng.IntN(3) {
	case 0: // replace
		out = append(append(append(out, script[:s]...), op),
			script[e:]...)
	case 1: // delete
		out = append(append(out, script[:s]...), script[e:]...)
	default: // insert before
		out = append(append(append(out, script[:s]...), op),
			script[s:]...)
	}
	return out
}

func TestHarnessDecodeInputs(t *testing.T) {
	path := os.Getenv("DECODEDIFF_IN")
	if path == "" {
		t.Skip("harness, see testdata/harness/README.md")
	}
	f, err := os.Create(path)
	require.NoError(t, err)
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()

	rng := rand.New(rand.NewPCG(2026, 1217))
	seen := map[string]bool{}
	for _, ctx := range []Context{P2WSH, P2TR} {
		for i, v := range readScriptVectors(t, ctx) {
			script, err := hex.DecodeString(v.scriptHex)
			require.NoError(t, err)
			fmt.Fprintf(w, "c-%v-%d\t%v\t%s\n", ctx, i, ctx, v.scriptHex)
			if ctx == P2WSH && len(script) <= 520 {
				fmt.Fprintf(w, "l-%d\tLegacy\t%s\n", i, v.scriptHex)
			}
			for j := 0; j < 2; j++ {
				m := mutate(rng, script)
				key := ctx.String() + hex.EncodeToString(m)
				if m == nil || seen[key] {
					continue
				}
				seen[key] = true
				fmt.Fprintf(w, "m-%v-%d-%d\t%v\t%x\n", ctx, i, j, ctx, m)
			}
		}
	}
}

type diffInput struct {
	id, ctx, hex string
}

func readTSV(t *testing.T, path string, cols int) [][]string {
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<22)
	var rows [][]string
	for sc.Scan() {
		rows = append(rows, strings.SplitN(sc.Text(), "\t", cols))
	}
	require.NoError(t, sc.Err())
	return rows
}

func diffKeySource(ctx Context) KeySource {
	byHash := map[string][]byte{}
	for _, key := range corpusKeys(ctx) {
		byHash[string(address.Hash160(key))] = key
	}
	return KeySource{LookupPubKey: func(h []byte) ([]byte, bool) {
		k, ok := byHash[string(h)]
		return k, ok
	}}
}

func parseCtx(s string) Context {
	switch s {
	case "P2TR":
		return P2TR
	case "Legacy":
		return Legacy
	}
	return P2WSH
}

func TestHarnessDecodeCompare(t *testing.T) {
	if os.Getenv("DECODEDIFF_RUST") == "" {
		t.Skip("harness, see testdata/harness/README.md")
	}

	var inputs []diffInput
	for _, r := range readTSV(t, os.Getenv("DECODEDIFF_IN"), 3) {
		inputs = append(inputs, diffInput{r[0], r[1], r[2]})
	}
	rust := map[string][]string{}
	for _, r := range readTSV(t, os.Getenv("DECODEDIFF_RUST"), 4) {
		rust[r[0]] = r[1:]
	}
	core := map[string]string{}
	if p := os.Getenv("DECODEDIFF_CORE"); p != "" {
		for _, r := range readTSV(t, p, 2) {
			core[r[0]] = r[1]
		}
	}

	out, err := os.Create(os.Getenv("DECODEDIFF_OUT"))
	require.NoError(t, err)
	defer out.Close()
	w := bufio.NewWriter(out)
	defer w.Flush()

	counts := map[string]int{}
	examples := map[string]int{}
	note := func(cat, id, detail string) {
		counts[cat]++
		if examples[cat] < 5 {
			examples[cat]++
			fmt.Fprintf(w, "%s\t%s\t%s\n", cat, id, detail)
		}
	}

	for _, in := range inputs {
		ctx := parseCtx(in.ctx)
		kind := in.id[:1]
		script, err := hex.DecodeString(in.hex)
		require.NoError(t, err)
		keys := diffKeySource(ctx)

		node, insaneErr := DecodeInsane(script, ctx, keys)
		_, saneErr := Decode(script, ctx, keys)

		// rust
		r, ok := rust[in.id]
		require.True(t, ok, in.id)
		rustOK := r[0] == "ok"
		switch {
		case rustOK && insaneErr == nil:
			rn, err := ParseInsane(r[1], ctx)
			if err != nil {
				note(kind+" rust: both decode, Go cannot parse rust's expression",
					in.id, r[1]+" | "+err.Error())
				break
			}
			if rn.String() != node.String() {
				note(kind+" rust: both decode, DIFFERENT TREES", in.id,
					"go="+node.String()+" rust="+r[1])
				break
			}
			rustSane := r[2] == "sane"
			goSane := saneErr == nil
			switch {
			case rustSane == goSane:
				note(fmt.Sprintf("%s rust: same tree, same sanity (%v)", kind, goSane), in.id, "")
			default:
				note(fmt.Sprintf("%s rust: same tree, SANITY DIFFERS go=%v rust=%v", kind, goSane, rustSane),
					in.id, node.String()+" | go: "+fmt.Sprint(saneErr)+" | rust: "+r[2])
			}

		case !rustOK && insaneErr != nil:
			note(kind+" rust: both refuse", in.id, "go: "+insaneErr.Error()+" | rust: "+r[1])

		case rustOK:
			note(kind+" rust: ONLY RUST DECODES", in.id,
				"rust="+r[1]+" | go: "+insaneErr.Error())

		default:
			note(kind+" rust: ONLY GO DECODES", in.id,
				"go="+node.String()+" | rust: "+r[1])
		}

		// Core, P2WSH only: decodescript infers a miniscript only for a
		// sane one, and cannot resolve pk_h without a key provider.
		desc, ok := core[in.id]
		if !ok {
			continue
		}
		coreMs := ""
		if strings.HasPrefix(desc, "wsh(") {
			coreMs = strings.TrimSuffix(strings.SplitN(desc, "#", 2)[0][4:], ")")
		}
		hasPkh := insaneErr == nil && strings.Contains(node.String(), "pkh(") ||
			insaneErr == nil && strings.Contains(node.String(), "pk_h(")
		switch {
		case coreMs != "" && saneErr == nil:
			goNode, _ := Decode(script, ctx, keys)
			if goNode.String() == coreMs {
				note(kind+" core: both sane, same expression", in.id, "")
			} else {
				note(kind+" core: both sane, DIFFERENT EXPRESSION", in.id,
					"go="+goNode.String()+" core="+coreMs)
			}
		case coreMs == "" && saneErr != nil:
			note(kind+" core: neither infers a sane miniscript", in.id, "")
		case coreMs == "" && hasPkh:
			note(kind+" core: Go sane, Core cannot resolve pk_h", in.id, "")
		case coreMs == "":
			note(kind+" core: ONLY GO SANE", in.id, node.String()+" | core: "+desc)
		default:
			note(kind+" core: ONLY CORE SANE", in.id, coreMs+" | go: "+saneErr.Error())
		}
	}

	var cats []string
	for c := range counts {
		cats = append(cats, c)
	}
	sort.Strings(cats)
	for _, c := range cats {
		fmt.Fprintf(w, "COUNT\t%s\t%d\n", c, counts[c])
		t.Logf("%-70s %d", c, counts[c])
	}
}
