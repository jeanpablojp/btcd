package miniscript

// Writes testdata/decoded_from_rust.tsv and decoded_from_rust_tap.tsv, which
// hold, for the P2WSH and P2TR inputs of the comparison, the script and what
// rust-miniscript at 698b97f decodes it to, with the corpus keys written as
// their letters. Three kinds of rows are kept, the corpus scripts whose decoded
// expression is not the expression of the corpus, every variant rust decodes,
// and every 115th variant it refuses. A harness, not for upstream; see
// testdata/harness/README.md.

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var hexKey = regexp.MustCompile(`\b[0-9a-f]{64,66}\b`)

func TestHarnessDecodeVectors(t *testing.T) {
	dir := os.Getenv("DECODEVECTORS_DIR")
	if dir == "" {
		t.Skip("harness, see testdata/harness/README.md")
	}

	rust := map[string][]string{}
	for _, r := range readTSV(t, os.Getenv("DECODEDIFF_RUST"), 4) {
		rust[r[0]] = r[1:]
	}

	for _, ctx := range []Context{P2WSH, P2TR} {
		letters := map[string]string{}
		for name, key := range corpusKeys(ctx) {
			letters[hex.EncodeToString(key)] = name
		}
		toLetters := func(expr string) string {
			return hexKey.ReplaceAllStringFunc(expr, func(k string) string {
				if l, ok := letters[k]; ok {
					return l
				}
				return k
			})
		}

		corpus := readScriptVectors(t, ctx)
		name := "decoded_from_rust.tsv"
		if ctx == P2TR {
			name = "decoded_from_rust_tap.tsv"
		}
		f, err := os.Create(filepath.Join(dir, name))
		require.NoError(t, err)
		w := bufio.NewWriter(f)

		kept := map[string]int{}
		refused := 0
		for _, r := range readTSV(t, os.Getenv("DECODEDIFF_IN"), 3) {
			id, rowCtx, scriptHex := r[0], r[1], r[2]
			if rowCtx != ctx.String() || strings.HasPrefix(id, "l-") {
				continue
			}
			res := rust[id]
			require.NotNil(t, res, id)

			if res[0] == "err" {
				if !strings.HasPrefix(id, "m-") {
					t.Fatalf("rust refuses corpus row %s", id)
				}
				refused++
				if refused%115 != 0 {
					continue
				}
				fmt.Fprintf(w, "%s\tERR\n", scriptHex)
				kept["refused mutant"]++
				continue
			}

			expr := toLetters(res[1])
			sanity := "sane"
			if res[2] != "sane" {
				sanity = "insane"
			}

			if strings.HasPrefix(id, "c-") {
				var idx int
				_, err := fmt.Sscanf(id[len("c-"+ctx.String()+"-"):],
					"%d", &idx)
				require.NoError(t, err)
				want, err := ParseInsane(corpus[idx].expr, ctx)
				require.NoError(t, err)
				got, err := ParseInsane(expr, ctx)
				require.NoError(t, err, expr)
				if want.String() == got.String() {
					continue
				}
				kept["corpus, other expression"]++
			} else {
				// The documented d: divergence never reaches
				// here: rust refuses those scripts.
				kept["decoded mutant"]++
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", scriptHex, expr, sanity)
		}
		require.NoError(t, w.Flush())
		require.NoError(t, f.Close())
		t.Logf("%v: %v", ctx, kept)
	}
}
