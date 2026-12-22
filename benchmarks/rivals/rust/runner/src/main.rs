// rival-runner counts the Ergo, Go and Rust forms of each std-count case
// in one run on one machine and writes the receipt
// docs/receipts/rust-rivals.md. The Ergo and Go binaries are the ones
// `go run ./scripts/stdcount -check -only RE` builds (count.sh); the Rust
// binaries are this workspace's. Every form must print the Go form's
// checksum at n = 1000 before any count is taken (Go is the oracle).
//
// Instructions: user-space instructions retired by the child and its
// threads (perf_event_open, inherited, enabled at exec), the counter
// scripts/stdcount reads. Allocations: each program's own count printed
// on stderr as `ALLOCS mallocs=N bytes=B` (Go's MemStats.Mallocs; for Rust,
// calls of the global allocator's alloc, alloc_zeroed and realloc).
// Per operation = (count at N - count at N/4) / (3N/4), median over the
// interleaved rounds; spread = (max - min) / median of a form's slopes.
use std::fmt::Write as _;
use std::process::Command;

#[repr(C)]
#[derive(Default)]
struct PerfAttr {
    typ: u32,
    size: u32,
    config: u64,
    sample: u64,
    sample_type: u64,
    read_format: u64,
    flags: u64,
    wakeup: u32,
    bp_type: u32,
    bp_addr: u64,
    bp_len: u64,
    branch_sample_type: u64,
    sample_regs_user: u64,
    sample_stack_user: u32,
    clockid: i32,
    sample_regs_intr: u64,
    aux_watermark: u32,
    sample_max_stack: u16,
    _pad1: u16,
    aux_sample_size: u32,
    _pad2: u32,
    sig_data: u64,
    config3: u64,
}

const FORMAT_ENABLED: u64 = 1 << 0;
const FORMAT_RUNNING: u64 = 1 << 1;
const FLAG_DISABLED: u64 = 1 << 0;
const FLAG_INHERIT: u64 = 1 << 1;
const FLAG_EXCL_KERNEL: u64 = 1 << 5;
const FLAG_EXCL_HV: u64 = 1 << 6;
const FLAG_ENABLE_ON_EXEC: u64 = 1 << 12;

#[derive(Clone, Copy, Default)]
struct Sample {
    instr: f64,
    mallocs: f64,
    bytes: f64,
}

// run_once runs one form and gives its checksum (last stdout line) and counts.
fn run_once(bin: &str, arg: &str, n: u64) -> Result<(String, Sample), String> {
    let mut attr = PerfAttr {
        typ: 0,    // PERF_TYPE_HARDWARE
        config: 1, // PERF_COUNT_HW_INSTRUCTIONS
        read_format: FORMAT_ENABLED | FORMAT_RUNNING,
        flags: FLAG_DISABLED | FLAG_INHERIT | FLAG_EXCL_KERNEL | FLAG_EXCL_HV | FLAG_ENABLE_ON_EXEC,
        ..Default::default()
    };
    attr.size = std::mem::size_of::<PerfAttr>() as u32;
    // The counter is on this (the only) thread; the child inherits it.
    let fd = unsafe {
        libc::syscall(libc::SYS_perf_event_open, &attr as *const PerfAttr, 0, -1, -1, 0)
    };
    if fd < 0 {
        return Err(format!(
            "perf_event_open: {} (kernel.perf_event_paranoid must be 2 or lower)",
            std::io::Error::last_os_error()
        ));
    }
    let fd = fd as i32;
    let out = Command::new(bin)
        .arg(arg)
        .arg(n.to_string())
        .env("GOMAXPROCS", "1")
        .env("GODEBUG", "asyncpreemptoff=1")
        .output();
    let mut v = [0u64; 3];
    let got = unsafe { libc::read(fd, v.as_mut_ptr() as *mut libc::c_void, 24) };
    unsafe { libc::close(fd) };
    let out = out.map_err(|e| format!("{bin}: {e}"))?;
    if got != 24 {
        return Err("read the counter".into());
    }
    if !out.status.success() {
        return Err(format!("{bin} {arg} {n}: {}: {}", out.status, String::from_utf8_lossy(&out.stderr)));
    }
    if v[1] == 0 || v[2] < v[1] {
        return Err("the counter was multiplexed; the count would be scaled, not counted".into());
    }
    let stdout = String::from_utf8_lossy(&out.stdout);
    let sum = stdout.trim_end().lines().last().unwrap_or("").to_string();
    let mut s = Sample { instr: v[0] as f64, ..Default::default() };
    let mut found = false;
    for line in String::from_utf8_lossy(&out.stderr).lines() {
        if let Some(rest) = line.strip_prefix("ALLOCS ") {
            found = true;
            for field in rest.split_whitespace() {
                let (k, val) = field.split_once('=').unwrap_or((field, "0"));
                let x: f64 = val.parse().map_err(|_| format!("bad ALLOCS field {field}"))?;
                match k {
                    "mallocs" => s.mallocs = x,
                    "bytes" => s.bytes = x,
                    _ => {}
                }
            }
        }
    }
    if !found {
        return Err(format!("{bin} {arg}: no ALLOCS line"));
    }
    Ok((sum, s))
}

struct Case {
    pkg: &'static str,
    name: &'static str,
    n: u64,
    // (kind, binary key, argument): kind is ergo, go, hand or rust.
    forms: Vec<(&'static str, &'static str, String)>,
    note: &'static str,
}

const CHEAP: u64 = 2_000_000;
const MID: u64 = 400_000;
const HEAVY: u64 = 50_000;

// The cases, in the order scripts/stdcount numbers them under count.sh's
// -only regexp: c<i> and g<i> are the i-th selected case.
#[allow(clippy::too_many_arguments)]
fn case(i: usize, pkg: &'static str, name: &'static str, n: u64, rust_bin: &'static str, rust_arg: &str, hand: bool, note: &'static str) -> Case {
    let mut forms = vec![("ergo", "ergo", format!("c{i}")), ("go", "go", format!("g{i}"))];
    if hand {
        forms.push(("hand", "go", format!("h{i}")));
    }
    forms.push(("rust", rust_bin, rust_arg.to_string()));
    Case { pkg, name, n, forms, note }
}

fn cases() -> Vec<Case> {
    vec![
        case(0, "prelude", "Map Get (string key)", CHEAP, "rival-prelude", "get-string", false,
            "half the lookups miss. Different work: Rust's std map hashes with SipHash-1-3 (DoS-resistant); Go's and Ergo's map with the runtime's AES hash"),
        case(1, "prelude", "Map Put (string key, present)", CHEAP, "rival-prelude", "put-string", false,
            "every key is present, an update in place. Different work: SipHash-1-3 against the AES hash, as above"),
        case(2, "prelude", "Map build (16 small-int keys)", MID, "rival-prelude", "build-16", true,
            "a new map of 16 inserts per op. Different work: Rust's map is made with_capacity(16), as a Rust programmer sizes it, where the Go and Ergo forms start empty and grow; SipHash-1-3 against the AES hash"),
        case(3, "prelude", "Map Get (small-int key)", CHEAP, "rival-prelude", "get-small-int", true,
            "every lookup hits. Different work: SipHash-1-3 against the AES hash"),
        case(4, "base64", "Encode (1 KiB)", HEAVY, "rival-base64", "encode", false,
            "Rust: the base64 crate 0.22.1, a scalar encoder as Go's and Ergo's are. Different work: the Rust input is bytes, so it makes no copy where Go's []byte(x) does; Ergo's body checks its slice bounds, the crate's loop mostly does not"),
        case(5, "crc32", "Checksum (1 KiB)", HEAVY, "rival-crc32", "checksum", false,
            "Different work: Rust's crc32fast 1.4.2 and Go's hash/crc32 both fold with carry-less multiply (PCLMULQDQ, picked at run time); Ergo's std body is a scalar loop over a 256-entry table, one byte a step, with a bounds check on each read. Rust makes no copy of the input; Go and Ergo copy the string to bytes"),
        case(6, "bits", "RotateLeft32", CHEAP, "rival-bits", "rotl32", false, "Different work: Ergo checks the narrowing conversion uint32(...) of the case's own expression for overflow, Go and Rust (overflow checks off in release) do not; the rotate is one ROL instruction on all three"),
        case(7, "cmp", "Compare (int)", CHEAP, "rival-cmp", "compare", false, "the same work; Rust's loop is LLVM's, Go's and Ergo's the Go compiler's"),
    ]
}

fn median(xs: &mut [f64]) -> f64 {
    xs.sort_by(|a, b| a.partial_cmp(b).unwrap());
    let n = xs.len();
    if n % 2 == 1 { xs[n / 2] } else { (xs[n / 2 - 1] + xs[n / 2]) / 2.0 }
}

fn fmt_instr(x: f64) -> String {
    if x >= 100.0 { format!("{x:.0}") } else { format!("{x:.1}") }
}

fn trim(x: f64) -> String {
    if x.abs() < 0.005 {
        return "0".into();
    }
    if x == x.trunc() {
        return format!("{}", x as i64);
    }
    let s = format!("{x:.2}");
    s.trim_end_matches('0').trim_end_matches('.').to_string()
}

fn sh(cmd: &str, args: &[&str]) -> String {
    Command::new(cmd)
        .args(args)
        .output()
        .ok()
        .map(|o| String::from_utf8_lossy(&o.stdout).trim().to_string())
        .unwrap_or_default()
}

fn cpu_model() -> String {
    std::fs::read_to_string("/proc/cpuinfo")
        .ok()
        .and_then(|t| {
            t.lines()
                .find(|l| l.starts_with("model name"))
                .and_then(|l| l.split_once(':'))
                .map(|(_, v)| v.trim().to_string())
        })
        .unwrap_or_else(|| "unknown CPU".into())
}

fn loadavg() -> String {
    std::fs::read_to_string("/proc/loadavg")
        .map(|t| t.split_whitespace().take(3).collect::<Vec<_>>().join(" "))
        .unwrap_or_else(|_| "unknown".into())
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let get = |flag: &str| -> Option<String> {
        args.iter().position(|a| a == flag).and_then(|i| args.get(i + 1)).cloned()
    };
    let (Some(ergo), Some(gobin), Some(rustdir), Some(out)) =
        (get("-ergo"), get("-go"), get("-rust"), get("-out"))
    else {
        eprintln!("usage: rival-runner -ergo BIN -go BIN -rust TARGET_RELEASE_DIR -out FILE [-rounds 5] [-repo DIR] [-machine TEXT]");
        std::process::exit(2);
    };
    let rounds: usize = get("-rounds").and_then(|s| s.parse().ok()).unwrap_or(5);
    let repo = get("-repo").unwrap_or_else(|| ".".into());
    let machine = get("-machine").unwrap_or_default();
    let bin = |key: &str| -> String {
        match key {
            "ergo" => ergo.clone(),
            "go" => gobin.clone(),
            other => format!("{rustdir}/{other}"),
        }
    };
    let cs = cases();
    // The oracle: every form prints the Go form's checksum.
    for c in &cs {
        let mut want: Option<String> = None;
        for (kind, key, arg) in &c.forms {
            let (sum, _) = run_once(&bin(key), arg, 1000).unwrap_or_else(|e| fail(c, kind, e));
            match &want {
                None => want = Some(sum),
                Some(w) if *w != sum => fail(c, kind, format!("prints {sum}, the Ergo form {w}")),
                _ => {}
            }
        }
    }
    eprintln!("rival-runner: {} cases agree across Ergo, Go and Rust", cs.len());
    let load_before = loadavg();
    let mut slopes: Vec<Vec<Vec<Sample>>> = cs.iter().map(|c| vec![Vec::new(); c.forms.len()]).collect();
    for r in 0..rounds {
        for (ci, c) in cs.iter().enumerate() {
            for (fi, (kind, key, arg)) in c.forms.iter().enumerate() {
                let (small, large) = (c.n / 4, c.n);
                let (_, a) = run_once(&bin(key), arg, small).unwrap_or_else(|e| fail(c, kind, e));
                let (_, b) = run_once(&bin(key), arg, large).unwrap_or_else(|e| fail(c, kind, e));
                let d = (large - small) as f64;
                slopes[ci][fi].push(Sample {
                    instr: (b.instr - a.instr) / d,
                    mallocs: (b.mallocs - a.mallocs) / d,
                    bytes: (b.bytes - a.bytes) / d,
                });
            }
        }
        eprintln!("rival-runner: round {} of {rounds} done", r + 1);
    }
    let load_after = loadavg();
    let per: Vec<Vec<(Sample, f64)>> = slopes
        .iter()
        .map(|fs| fs.iter().map(|ss| summarize(ss)).collect())
        .collect();
    let text = receipt(&cs, &per, rounds, &repo, &machine, &load_before, &load_after);
    std::fs::write(&out, text).unwrap_or_else(|e| {
        eprintln!("rival-runner: write {out}: {e}");
        std::process::exit(1);
    });
}

// summarize is a form's median sample and its instruction spread.
fn summarize(ss: &[Sample]) -> (Sample, f64) {
    let m = |g: fn(&Sample) -> f64| median(&mut ss.iter().map(g).collect::<Vec<_>>());
    let s = Sample { instr: m(|s| s.instr), mallocs: m(|s| s.mallocs), bytes: m(|s| s.bytes) };
    let lo = ss.iter().map(|s| s.instr).fold(f64::INFINITY, f64::min);
    let hi = ss.iter().map(|s| s.instr).fold(f64::NEG_INFINITY, f64::max);
    let spread = if s.instr != 0.0 { (hi - lo) / s.instr } else { 0.0 };
    (s, spread)
}

fn fail(c: &Case, kind: &str, e: String) -> ! {
    eprintln!("rival-runner: {} {} ({kind}): {e}", c.pkg, c.name);
    std::process::exit(1);
}

// verdict reads a ratio against its noise: a difference inside the wider
// spread of the two forms is no difference.
fn verdict(e: (Sample, f64), r: (Sample, f64)) -> &'static str {
    let noise = e.1.max(r.1);
    let ratio = e.0.instr / r.0.instr;
    if (ratio - 1.0).abs() <= noise {
        "no difference"
    } else if ratio > 1.0 {
        "Ergo loses"
    } else {
        "Ergo wins"
    }
}

fn receipt(cs: &[Case], per: &[Vec<(Sample, f64)>], rounds: usize, repo: &str, machine: &str, lb: &str, la: &str) -> String {
    // In a unit VM the tree arrives as a snapshot commit ("vmrun: …") on
    // top of the lane's head: name that head, and call the tree clean
    // only when the snapshot changes nothing but this receipt.
    let mut head = sh("git", &["-C", repo, "rev-parse", "HEAD"]);
    let mut changed = sh("git", &["-C", repo, "status", "--porcelain", "--untracked-files=no", "--", ".", ":!docs/receipts/rust-rivals.md"]);
    if sh("git", &["-C", repo, "log", "-1", "--format=%s"]).starts_with("vmrun:") {
        head = sh("git", &["-C", repo, "rev-parse", "HEAD^"]);
        changed.push_str(&sh("git", &["-C", repo, "diff", "--name-only", "HEAD^", "HEAD", "--", ".", ":!docs/receipts/rust-rivals.md"]));
    }
    let dirty = if changed.is_empty() { "clean" } else { "with changes" };
    let mut b = String::new();
    b.push_str("# Rust rivals: Ergo's std against Go's and Rust's, in counted instructions and allocations\n\n");
    b.push_str("Written by `sh benchmarks/rivals/rust/count.sh` (`rival-runner`, [README](../../benchmarks/rivals/rust/README.md)). Do not edit by hand: run it again.\n\n");
    let _ = writeln!(b, "Measured head: `{head}` ({dirty}). Rounds: {rounds}, the three sides interleaved in each.\n");
    b.push_str("## Method\n\n");
    b.push_str("- The cases are the ones of [std-count](std-count.md) whose package has a Rust rival under `benchmarks/rivals/rust/`. The **Ergo** and **Go** forms are the programs `go run ./scripts/stdcount -check` writes and builds from `scripts/stdcount/cases.go`; the **Rust** form is the same loop over the same 64 seeded inputs, written as a Rust programmer writes it (std first; a crate only where Go uses its standard library for the job).\n");
    b.push_str("- Before any count, every form of a case prints the same checksum at n = 1000: Go is the oracle of the result.\n");
    b.push_str("- **Instructions**: user-space instructions retired by the process and its threads (`perf_event_open`, kernel excluded, inherited, enabled at exec). **Allocations**: Go's `runtime.MemStats` `Mallocs` and `TotalAlloc`; Rust's calls of the global allocator's `alloc`, `alloc_zeroed` and `realloc`, and their bytes.\n");
    b.push_str("- **Per operation** = (count at N - count at N/4) / (3N/4): start-up and set-up cancel. Median of the rounds; *spread* is (max - min) / median of a form's instruction slopes. A ratio whose distance from 1 is inside the wider spread of the two forms is reported as no difference. `GOMAXPROCS=1`, `GODEBUG=asyncpreemptoff=1`.\n");
    b.push_str("- **Code generation**: Go, and Ergo on its Go route, build for `GOAMD64=v1`, the default; Rust builds `--release` (opt-level 3, no LTO) for its default `x86-64` target CPU, with no `target-cpu=native`. Each side's CRC-32 picks carry-less multiply at run time, as its library does.\n\n");
    let _ = writeln!(b, "Machine: {}{}. Toolchains: {}; {}; {}. Load average {lb} at the start and {la} at the end.\n",
        cpu_model(), if machine.is_empty() { String::new() } else { format!(", {machine}") },
        sh("go", &["version"]), sh("rustc", &["--version"]), sh("cargo", &["--version"]));
    b.push_str("## Counts\n\nPer operation. A ratio above 1.00 means the Ergo form does more work than the rival.\n\n");
    b.push_str("| Package | Case | Ergo instr | Go instr | Rust instr | Ergo/Go | Ergo/Rust | Against Rust | Hand Go instr | Ergo allocs (B) | Go allocs (B) | Rust allocs (B) | Spread (Ergo, Go, Rust) | Note |\n");
    b.push_str("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n");
    for (ci, c) in cs.iter().enumerate() {
        let f = |kind: &str| c.forms.iter().position(|x| x.0 == kind).map(|i| per[ci][i]);
        let (e, g, r) = (f("ergo").unwrap(), f("go").unwrap(), f("rust").unwrap());
        let hand = f("hand").map(|h| fmt_instr(h.0.instr)).unwrap_or_else(|| "—".into());
        let ratio = |a: f64, d: f64| if d > 0.0 { format!("{:.2}x", a / d) } else { "—".into() };
        let al = |s: Sample| {
            let bytes = if s.bytes >= 10.0 { format!("{:.0}", s.bytes) } else { trim(s.bytes) };
            format!("{} ({bytes})", trim(s.mallocs))
        };
        let _ = writeln!(b, "| `{}` | {} | {} | {} | {} | {} | {} | {} | {} | {} | {} | {} | {:.1} %, {:.1} %, {:.1} % | {} |",
            c.pkg, c.name, fmt_instr(e.0.instr), fmt_instr(g.0.instr), fmt_instr(r.0.instr),
            ratio(e.0.instr, g.0.instr), ratio(e.0.instr, r.0.instr), verdict(e, r), hand,
            al(e.0), al(g.0), al(r.0), 100.0 * e.1, 100.0 * g.1, 100.0 * r.1, c.note);
    }
    b
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn perf_attr_is_version_8() {
        assert_eq!(std::mem::size_of::<PerfAttr>(), 136);
    }

    #[test]
    fn noise_wins_over_a_small_ratio() {
        let s = |instr| Sample { instr, ..Default::default() };
        assert_eq!(verdict((s(103.0), 0.05), (s(100.0), 0.01)), "no difference");
        assert_eq!(verdict((s(130.0), 0.05), (s(100.0), 0.01)), "Ergo loses");
        assert_eq!(verdict((s(70.0), 0.05), (s(100.0), 0.01)), "Ergo wins");
    }
}
