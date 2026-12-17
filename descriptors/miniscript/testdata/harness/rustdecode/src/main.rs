//! Reads `id<TAB>ctx<TAB>script hex` lines and prints, for each, what
//! rust-miniscript at 698b97f decodes the script to in that context:
//!
//!   id<TAB>ok<TAB>expression<TAB>sane
//!   id<TAB>ok<TAB>expression<TAB>insane: reason
//!   id<TAB>err<TAB>reason
//!
//! The script is decoded with decode_consensus, the raw pk_h nodes are
//! substituted with the keys A..Z of the btcd corpora (secret keys 1..26), and
//! the result is checked with validate(&Ctx::SANE), which is what decode()
//! checks.
//! Keys print as hex.

use std::collections::BTreeMap;
use std::io::{self, BufRead, BufWriter, Write};

use miniscript::bitcoin::hashes::{hash160, Hash};
use miniscript::bitcoin::secp256k1::{PublicKey as SecpPublicKey, Secp256k1, SecretKey, XOnlyPublicKey};
use miniscript::bitcoin::{PublicKey, ScriptBuf};
use miniscript::{Legacy, Miniscript, ScriptContext, Segwitv0, Tap};

fn secp_keys() -> Vec<SecpPublicKey> {
    let secp = Secp256k1::new();
    (1u8..=26)
        .map(|i| {
            let mut b = [0u8; 32];
            b[31] = i;
            SecpPublicKey::from_secret_key(&secp, &SecretKey::from_slice(&b).unwrap())
        })
        .collect()
}

fn decode<Pk, Ctx>(script: &ScriptBuf, map: &BTreeMap<hash160::Hash, Pk>) -> String
where
    Pk: miniscript::MiniscriptKey + miniscript::ToPublicKey,
    Ctx: ScriptContext<Key = Pk>,
{
    match Miniscript::<Pk, Ctx>::decode_consensus(script) {
        Ok(ms) => {
            let ms = ms.substitute_raw_pkh(map);
            let sane = match ms.validate(&Ctx::SANE) {
                Ok(()) => "sane".to_string(),
                Err(e) => format!("insane: {}", e),
            };
            format!("ok\t{}\t{}", ms, sane.replace(['\t', '\n'], " "))
        }
        Err(e) => format!("err\t{}", e.to_string().replace(['\t', '\n'], " ")),
    }
}

fn main() {
    let keys = secp_keys();
    let full: BTreeMap<hash160::Hash, PublicKey> = keys
        .iter()
        .map(|k| {
            let pk = PublicKey::new(*k);
            (hash160::Hash::hash(&pk.to_bytes()), pk)
        })
        .collect();
    let xonly: BTreeMap<hash160::Hash, XOnlyPublicKey> = keys
        .iter()
        .map(|k| {
            let x = XOnlyPublicKey::from(*k);
            (hash160::Hash::hash(&x.serialize()), x)
        })
        .collect();

    let stdin = io::stdin();
    let mut out = BufWriter::new(io::stdout().lock());
    for line in stdin.lock().lines() {
        let line = line.expect("read");
        let mut parts = line.splitn(3, '\t');
        let (id, ctx, hex) = (
            parts.next().expect("id"),
            parts.next().expect("ctx"),
            parts.next().expect("hex"),
        );
        let result = match ScriptBuf::from_hex(hex) {
            Err(e) => format!("err\tbad hex: {}", e),
            Ok(script) => match ctx {
                "P2WSH" => decode::<PublicKey, Segwitv0>(&script, &full),
                "Legacy" => decode::<PublicKey, Legacy>(&script, &full),
                "P2TR" => decode::<XOnlyPublicKey, Tap>(&script, &xonly),
                other => format!("err\tunknown context {}", other),
            },
        };
        writeln!(out, "{}\t{}", id, result).expect("write");
    }
}
