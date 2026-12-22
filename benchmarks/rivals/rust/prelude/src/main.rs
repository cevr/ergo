#[path = "../../common/mod.rs"]
mod common;

use std::collections::HashMap;

// The prelude Map cases of scripts/stdcount/cases.go. The map keys borrow
// the x inputs, as Go's map keys borrow the strings in xs, so an update in
// place and a lookup allocate nothing per operation.
fn case_get_string(n: i64) -> i64 {
    let xs = common::words();
    let mut m: HashMap<&str, i64> = HashMap::with_capacity(32);
    for (k, w) in xs.iter().take(32).enumerate() {
        m.insert(w.as_str(), k as i64);
    }
    let mut acc = 0i64;
    for i in 0..n {
        let x = xs[(i % 64) as usize].as_str();
        let r = match m.get(x) {
            Some(v) => *v,
            None => -1,
        };
        acc += r;
    }
    acc
}

fn case_put_string(n: i64) -> i64 {
    let xs = common::words();
    let mut m: HashMap<&str, i64> = HashMap::with_capacity(64);
    for (k, w) in xs.iter().enumerate() {
        m.insert(w.as_str(), k as i64);
    }
    let mut acc = 0i64;
    for i in 0..n {
        let x = xs[(i % 64) as usize].as_str();
        m.insert(x, i);
        let r = m.len() as i64;
        acc += r;
    }
    acc
}

fn case_build_16(n: i64) -> i64 {
    let xs = common::ints();
    let mut acc = 0i64;
    for i in 0..n {
        let x = xs[(i % 64) as usize];
        let mut m: HashMap<i64, i64> = HashMap::with_capacity(16);
        for k in 0..16 {
            m.insert((x + k) % 16, k);
        }
        let r = m.len() as i64;
        acc += r;
    }
    acc
}

fn case_get_small_int(n: i64) -> i64 {
    let xs = common::ints();
    let mut m: HashMap<i64, i64> = HashMap::with_capacity(16);
    for k in 0..16 {
        m.insert(k, k * 3);
    }
    let mut acc = 0i64;
    for i in 0..n {
        let x = xs[(i % 64) as usize];
        let r = match m.get(&(x % 16)) {
            Some(v) => *v,
            None => -1,
        };
        acc += r;
    }
    acc
}

fn main() {
    let (case, n) = common::parse_case_args();
    let acc = match case.as_str() {
        "get-string" => case_get_string(n),
        "put-string" => case_put_string(n),
        "build-16" => case_build_16(n),
        "get-small-int" => case_get_small_int(n),
        _ => {
            eprintln!("rival-prelude: no such case {}", case);
            std::process::exit(2);
        }
    };
    common::finish(acc);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn inputs_have_sixty_four_values() {
        assert_eq!(common::words().len(), 64);
        assert_eq!(common::ints().len(), 64);
        assert!(common::words().iter().all(|w| !w.is_empty()));
        assert!(common::ints().iter().all(|x| (0..10000).contains(x)));
    }

    #[test]
    fn get_string_is_deterministic() {
        assert_eq!(case_get_string(1000), case_get_string(1000));
        assert_eq!(case_get_string(0), 0);
    }

    #[test]
    fn put_present_keeps_the_length() {
        let len = case_put_string(64) / 64;
        let unique = {
            let mut ws = common::words();
            ws.sort();
            ws.dedup();
            ws.len() as i64
        };
        assert_eq!(len, unique);
        let expected: i64 = common::ints().iter().map(|x| (x % 16) * 3).sum();
        assert_eq!(case_get_small_int(64), expected);
        assert_eq!(case_build_16(64), 64 * 16);
    }
}
