#[path = "../../common/mod.rs"]
mod common;

// The crc32 Checksum (1 KiB) case of scripts/stdcount/cases.go: IEEE
// checksum of the blob, mod 1000. The blob is already bytes.
fn case_checksum(n: i64) -> i64 {
    let xs = common::blobs();
    let mut acc = 0i64;
    for i in 0..n {
        let r = (crc32fast::hash(xs[(i % 64) as usize].as_slice()) % 1000) as i64;
        acc += r;
    }
    acc
}

fn main() {
    let (case, n) = common::parse_case_args();
    let acc = match case.as_str() {
        "checksum" => case_checksum(n),
        _ => {
            eprintln!("rival-crc32: no such case {}", case);
            std::process::exit(2);
        }
    };
    common::finish(acc);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ieee_check_vector() {
        assert_eq!(crc32fast::hash(b"123456789"), 0xcbf43926);
        assert_eq!(crc32fast::hash(b""), 0);
    }

    #[test]
    fn blobs_are_a_kib() {
        let xs = common::blobs();
        assert_eq!(xs.len(), 64);
        assert!(xs.iter().all(|b| b.len() == 1024));
        assert_eq!(case_checksum(0), 0);
    }
}
