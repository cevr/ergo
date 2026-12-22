#[path = "../../common/mod.rs"]
mod common;

use base64::engine::general_purpose::STANDARD;
use base64::Engine;

// The base64 Encode (1 KiB) case of scripts/stdcount/cases.go. The blob is
// already bytes here, so no []byte(x) copy is made before encoding.
fn case_encode(n: i64) -> i64 {
    let xs = common::blobs();
    let mut acc = 0i64;
    for i in 0..n {
        let r = STANDARD.encode(xs[(i % 64) as usize].as_slice()).len() as i64;
        acc += r;
    }
    acc
}

fn main() {
    let (case, n) = common::parse_case_args();
    let acc = match case.as_str() {
        "encode" => case_encode(n),
        _ => {
            eprintln!("rival-base64: no such case {}", case);
            std::process::exit(2);
        }
    };
    common::finish(acc);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rfc4648_vectors() {
        for (plain, encoded) in [
            ("", ""),
            ("f", "Zg=="),
            ("fo", "Zm8="),
            ("foo", "Zm9v"),
            ("foob", "Zm9vYg=="),
            ("fooba", "Zm9vYmE="),
            ("foobar", "Zm9vYmFy"),
        ] {
            assert_eq!(STANDARD.encode(plain.as_bytes()), encoded);
        }
    }

    #[test]
    fn a_kib_encodes_to_1368_bytes() {
        let xs = common::blobs();
        assert_eq!(xs.len(), 64);
        assert!(xs.iter().all(|b| b.len() == 1024));
        assert_eq!(STANDARD.encode(xs[0].as_slice()).len(), 1368);
        assert_eq!(case_encode(0), 0);
    }
}
