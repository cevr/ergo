// Shared by the Rust rivals for the std-count claims: the same seeded
// inputs as scripts/stdcount/inputs.go and the ALLOCS hook that the Go and
// Ergo programs built there print at exit. Each bench uses part of it.
#![allow(dead_code)]
use std::alloc::{GlobalAlloc, Layout, System};
use std::sync::atomic::{AtomicU64, Ordering};

static ALLOC_CALLS: AtomicU64 = AtomicU64::new(0);
static ALLOC_BYTES: AtomicU64 = AtomicU64::new(0);

pub struct CountingAlloc;

unsafe impl GlobalAlloc for CountingAlloc {
    unsafe fn alloc(&self, layout: Layout) -> *mut u8 {
        let p = unsafe { System.alloc(layout) };
        if !p.is_null() {
            ALLOC_CALLS.fetch_add(1, Ordering::Relaxed);
            ALLOC_BYTES.fetch_add(layout.size() as u64, Ordering::Relaxed);
        }
        p
    }
    unsafe fn alloc_zeroed(&self, layout: Layout) -> *mut u8 {
        let p = unsafe { System.alloc_zeroed(layout) };
        if !p.is_null() {
            ALLOC_CALLS.fetch_add(1, Ordering::Relaxed);
            ALLOC_BYTES.fetch_add(layout.size() as u64, Ordering::Relaxed);
        }
        p
    }
    unsafe fn dealloc(&self, ptr: *mut u8, layout: Layout) {
        unsafe { System.dealloc(ptr, layout) };
    }
    unsafe fn realloc(&self, ptr: *mut u8, layout: Layout, new_size: usize) -> *mut u8 {
        let p = unsafe { System.realloc(ptr, layout, new_size) };
        if !p.is_null() {
            ALLOC_CALLS.fetch_add(1, Ordering::Relaxed);
            ALLOC_BYTES.fetch_add(new_size as u64, Ordering::Relaxed);
        }
        p
    }
}

#[global_allocator]
static GLOBAL: CountingAlloc = CountingAlloc;

// Lcg is the generator of every seeded input (inputs.go).
struct Lcg {
    x: i64,
}

impl Lcg {
    fn new(x: i64) -> Self {
        Self { x }
    }
    fn next(&mut self, n: i64) -> i64 {
        self.x = (self.x * 1103515245 + 12345) % 2147483648;
        (self.x / 65536) % n
    }
}

const SYLLABLES: [&str; 14] = [
    "al", "be", "ka", "do", "re", "mi", "su", "to", "va", "ne", "lo", "pi", "zé", "rü",
];

fn word(g: &mut Lcg) -> String {
    let mut s = String::new();
    // Go's `for k := 0; k < 2+g.next(4); k++` draws at every test.
    let mut k = 0;
    while k < 2 + g.next(4) {
        let syl = SYLLABLES[g.next(14) as usize];
        if k == 0 && g.next(3) == 0 {
            s.push_str(&syl.to_uppercase());
        } else {
            s.push_str(syl);
        }
        k += 1;
    }
    if g.next(4) == 0 {
        s.push_str(&g.next(100).to_string());
    }
    s
}

// text_inputs runs the whole generator, in Go's evaluation order, so the
// 64 words and 64 lines are the ones the Go and Ergo programs see even
// though only those two string kinds are returned.
fn text_inputs() -> (Vec<String>, Vec<String>) {
    let mut g = Lcg::new(7);
    let mut words = Vec::with_capacity(64);
    let mut lines = Vec::with_capacity(64);
    let seps = [" = ", "=", ": "];
    for i in 0..64 {
        words.push(word(&mut g));
        let pad = " ".repeat(g.next(3) as usize);
        let sep = seps[g.next(3) as usize];
        let w1 = word(&mut g);
        let w2 = word(&mut g);
        let mut line = format!("{}key{}{}value {} {}{}", pad, i, sep, w1, w2, pad);
        if g.next(4) == 0 {
            let a = word(&mut g);
            let b = word(&mut g);
            let c = word(&mut g);
            line = format!("{}{} {} {}{}", pad, a, b, c, pad);
        }
        lines.push(line);
        // csv: 3+g.next(5) words
        let mut k = 0;
        while k < 3 + g.next(5) {
            let _ = word(&mut g);
            k += 1;
        }
        // intText, badText
        let _ = g.next(2_000_000) - 1_000_000;
        let _ = g.next(8);
        // floatText evaluates all three elements before the index
        let _ = g.next(1000);
        let _ = g.next(1000);
        let _ = g.next(100);
        let _ = g.next(20);
        let _ = g.next(100000);
        let _ = g.next(3);
        // path: leading empty part, parts, then the final word
        if g.next(2) == 0 {
            // leading ""
        }
        let mut k = 0;
        while k < 2 + g.next(4) {
            let _ = word(&mut g);
            let _ = word(&mut g);
            let _ = g.next(5);
            k += 1;
        }
        let _ = word(&mut g);
    }
    (words, lines)
}

pub fn words() -> Vec<String> {
    text_inputs().0
}

pub fn ints() -> Vec<i64> {
    let mut g = Lcg::new(11);
    (0..64).map(|_| g.next(10000)).collect()
}

// blobs is the Go blobs(): each line repeated and cut to 1024 bytes. A
// cut may split a rune, so the blob is bytes, as Go's []byte(x) is.
pub fn blobs() -> Vec<Vec<u8>> {
    let (_, lines) = text_inputs();
    lines
        .iter()
        .map(|l| {
            let n = 1024 / l.len() + 1;
            let mut v = Vec::with_capacity(n * l.len());
            for _ in 0..n {
                v.extend_from_slice(l.as_bytes());
            }
            v.truncate(1024);
            v
        })
        .collect()
}

// finish prints the checksum on stdout and the ALLOCS line on stderr, as
// scripts/stdcount's exit hook does for the Go and Ergo programs.
pub fn finish(acc: i64) {
    let mallocs = ALLOC_CALLS.load(Ordering::Relaxed);
    let bytes = ALLOC_BYTES.load(Ordering::Relaxed);
    let mut syscw = 0u64;
    if let Ok(io) = std::fs::read_to_string("/proc/self/io") {
        for line in io.lines() {
            if let Some(v) = line.strip_prefix("syscw: ") {
                syscw = v.trim().parse().unwrap_or(0);
            }
        }
    }
    println!("{}", acc);
    eprintln!("ALLOCS mallocs={} bytes={} syscw={}", mallocs, bytes, syscw);
}

pub fn parse_case_args() -> (String, i64) {
    let args: Vec<String> = std::env::args().collect();
    if args.len() != 3 {
        eprintln!("usage: {} CASE N", args.first().map(String::as_str).unwrap_or("rival"));
        std::process::exit(2);
    }
    match args[2].parse::<i64>() {
        Ok(n) => (args[1].clone(), n),
        Err(_) => {
            eprintln!("{}: N is not a count", args[0]);
            std::process::exit(2);
        }
    }
}
