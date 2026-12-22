#[path = "../../common/mod.rs"]
mod common;

// The bits RotateLeft32 case of scripts/stdcount/cases.go.
fn case_rotl32(n: i64) -> i64 {
    let xs = common::ints();
    let mut acc = 0i64;
    for i in 0..n {
        let x = xs[(i % 64) as usize];
        let r = (((x % 1000 + 1000) as u32).rotate_left(5) % 1000) as i64;
        acc += r;
    }
    acc
}

fn main() {
    let (case, n) = common::parse_case_args();
    let acc = match case.as_str() {
        "rotl32" => case_rotl32(n),
        _ => {
            eprintln!("rival-bits: no such case {}", case);
            std::process::exit(2);
        }
    };
    common::finish(acc);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rotate_left_wraps() {
        assert_eq!(0x80000001u32.rotate_left(1), 0x00000003);
        assert_eq!(0x00000001u32.rotate_left(4), 0x00000010);
        assert_eq!(0x12345678u32.rotate_left(0), 0x12345678);
        assert_eq!(0x12345678u32.rotate_left(32), 0x12345678);
    }

    #[test]
    fn case_is_fixed() {
        // x = 0: uint32(1000) <<< 5 = 32000, 32000 % 1000 = 0
        // x = 1: uint32(1001) <<< 5 = 32032, 32032 % 1000 = 32
        assert_eq!((1000u32.rotate_left(5) % 1000) as i64, 0);
        assert_eq!((1001u32.rotate_left(5) % 1000) as i64, 32);
        assert_eq!(case_rotl32(0), 0);
    }
}
