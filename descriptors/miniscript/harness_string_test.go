package miniscript

// Writes one JSON row per sane corpus expression, with the keys A..Z replaced
// by their hex, the descriptor Core is asked about and what String writes, for
// corediff_string.py to compare. A harness, not for upstream; see
// testdata/harness/README.md.

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

// numsKey is the x-only NUMS point of BIP341, used as the internal key of the
// tr() descriptors so that it never repeats a leaf key.
const numsKey = "50929b74c1a04954b78b4b6035e97a5e078a5a0f28ec96d547bfee9ace803ac0"

var keyPlaceholder = regexp.MustCompile(`\b[A-Z]\b`)

func TestHarnessStringRows(t *testing.T) {
	out := os.Getenv("COREDIFF_ROWS")
	if out == "" {
		t.Skip("harness, see testdata/harness/README.md")
	}

	f, err := os.Create(out)
	require.NoError(t, err)
	defer f.Close()
	enc := json.NewEncoder(f)

	for _, ctx := range []Context{P2WSH, P2TR} {
		keys := corpusKeys(ctx)
		for _, vector := range readScriptVectors(t, ctx) {
			expr := keyPlaceholder.ReplaceAllStringFunc(
				vector.expr, func(k string) string {
					return hex.EncodeToString(keys[k])
				},
			)
			node, err := Parse(expr, ctx)
			if err != nil {
				continue
			}

			desc := "wsh(" + expr + ")"
			if ctx == P2TR {
				desc = "tr(" + numsKey + "," + expr + ")"
			}
			require.NoError(t, enc.Encode(map[string]string{
				"ctx":  ctx.String(),
				"expr": expr,
				"desc": desc,
				"go":   node.String(),
			}))
		}
	}
}
