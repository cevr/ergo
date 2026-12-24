#[path = "../../common/mod.rs"]
mod common;

use std::cmp::Ordering;

// The cmp Compare (int) case of scripts/stdcount/cases.go.
fn case_compare(n: i64) -> i64 {
    let xs = common::ints();
    let mut acc = 0i64;
    for i in 0..n {
        let x = xs[(i % 64) as usize];
        let r = match x.cmp(&500) {
            Ordering::Less => -1,
            Ordering::Equal => 0,
            Ordering::Greater => 1,
        };
        acc += r;
    }
    acc
}

fn main() {
    let (case, n) = common::parse_case_args();
    let acc = match case.as_str() {
        "compare" => case_compare(n),
        _ => {
            eprintln!("rival-cmp: no such case {}", case);
            std::process::exit(2);
        }
    };
    common::finish(acc);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ordering_is_minus_one_zero_one() {
        let r = |x: i64| match x.cmp(&500) {
            Ordering::Less => -1,
            Ordering::Equal => 0,
            Ordering::Greater => 1,
        };
        assert_eq!(r(499), -1);
        assert_eq!(r(500), 0);
        assert_eq!(r(501), 1);
        assert_eq!(case_compare(0), 0);
    }
}
