// Package kernelcheck holds the law of the host kernels in
// compiler/nativert's ergo_net.c, ergo_rpc.c and ergo_rand.c: the host
// primitives std net, rpc and rand link on the native route (their rows
// are std/native.externs', their laws std/native.laws' go: rows naming
// TestNativeHostKernelsAgreeWithGo). It lives in a package of its own
// because Go refuses a directory holding both C sources and a Go package.
package kernelcheck

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
	v1net "github.com/cevr/ergo/runtime/v1/net"
	rpc "github.com/cevr/ergo/runtime/v1/rpc"
)

// TestNativeHostKernelsAgreeWithGo is the law of the native host kernels
// (compiler/nativert ergo_net.c, ergo_rpc.c, ergo_rand.c): on this host,
// each kernel's answer equals the Go route's —
//
//   - net.LoopbackAddress over the addresses a provider is asked to bind,
//     Go's quirks included: the host is cut at the first ':', a bracketed
//     host is "::1", and the port is a decimal below 65536;
//   - rpc.RPCNextID's ids (the decimal texts of the integers from 0) and
//     rpc.RPCRequest's Request text over ids, tags and payloads that hold a
//     quote, a backslash, a control byte, U+2028, and bytes that are not
//     UTF-8 (an overlong form, a surrogate, a value past U+10FFFF, a lone
//     continuation), so the kernel's quoter round-trips every byte;
//   - rand's host draws, held to the contract Go's bodies have rather than
//     compared with Go's (two draws of a random source differ by design):
//     a Uint64 that advances and is not a constant, an IntN in 0..n-1 (0
//     for n of 1) that covers many values, a Float64 in [0, 1), the
//     operating system's bytes for SecureBytes, and Go's panic text and
//     status 2 for an IntN of zero and a negative length.
//
// It builds C because the kernels are C, and because rand's draw and
// SecureBytes make the kernel's system calls: no in-process Go check
// reaches them. The build is C only and takes under a second, so the test
// runs in the fast tier; it is not a Go build of a program (no
// needsBuild). Every driver process is started by proclimit under the
// default memory limit (RLIMIT_DATA, oom_score_adj 1000), so a driver that
// grows is bounded by the kernel and is the first process stopped.
func TestNativeHostKernelsAgreeWithGo(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the kernels make Linux system calls (ergo_sys_fs.c)")
	}
	if _, err := os.Stat("/usr/bin/cc"); err != nil {
		t.Skip("no /usr/bin/cc")
	}
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	drv := buildDriver(t, ctx)

	t.Run("net.LoopbackAddress", func(t *testing.T) {
		addrs := []string{
			"", ":", "127.0.0.1", "127.0.0.1:", "127.0.0.1:0", "127.0.0.1:80",
			"127.0.0.1:65535", "127.0.0.1:65536", "127.0.0.1:00080",
			"127.0.0.1:+80", "127.0.0.1:-1", "127.0.0.1:1:2", "127.0.0.1:80x",
			"127.0.0.1:99999999999999999999", " 127.0.0.1:80", "127.0.0.1:80 ",
			"localhost:0", "0.0.0.0:0", "::1:80", "[::1]:0", "[::1]:65535",
			"[::1]:", "[::1]", "[::2]:0", "[::1]:80x", "[::1]:00080",
			"[127.0.0.1]:80", "[]:80", "[::1]x:80", "[::1:80", "[[::1]]:80",
			"[::1]:0x50", "ÿ:80",
		}
		var in bytes.Buffer
		for _, a := range addrs {
			fmt.Fprintf(&in, "loopback %s\n", field(a))
		}
		got := runBatch(t, ctx, drv, in.String())
		if len(got) != len(addrs) {
			t.Fatalf("driver answered %d lines, want %d", len(got), len(addrs))
		}
		for i, a := range addrs {
			want := "0"
			if v1net.LoopbackAddress(a) {
				want = "1"
			}
			if got[i] != want {
				t.Errorf("loopbackAddress(%q) = %s, Go says %s", a, got[i], want)
			}
		}
	})

	t.Run("rpc.RPCNextID", func(t *testing.T) {
		const n = 8
		var in bytes.Buffer
		for i := 0; i < n; i++ {
			fmt.Fprintln(&in, "nextid")
		}
		got := runBatch(t, ctx, drv, in.String())
		if len(got) != n {
			t.Fatalf("driver answered %d lines, want %d", len(got), n)
		}
		for i, hexid := range got {
			id := mustUnhex(t, hexid)
			if want := strconv.FormatUint(uint64(i), 10); id != want {
				t.Errorf("nextID #%d = %q, want the decimal of %d", i, id, i)
			}
		}
		// Go's body is one counter: each call's id is the next integer's text.
		prev, err := strconv.ParseUint(rpc.RPCNextID(), 10, 64)
		if err != nil {
			t.Fatalf("Go's RPCNextID is not decimal: %v", err)
		}
		for i := 0; i < 4; i++ {
			next, err := strconv.ParseUint(rpc.RPCNextID(), 10, 64)
			if err != nil || next != prev+1 {
				t.Fatalf("Go's RPCNextID %d after %d: %v", next, prev, err)
			}
			prev = next
		}
	})

	t.Run("rpc.RPCRequest", func(t *testing.T) {
		ids := []string{"0", "1", "42", "18446744073709551615"}
		tags := []string{
			"", "ping", "a\"b\\c", "line\nfeed\ttab\r", "\x00\x01\x1f",
			"\xff\xfe\x80", "\xe2\x80\xa8", "\xe2\x80\xa9",
			"\xf0\x9f\x98\x80", "\xc3", "\xed\xa0\x80", "\xf4\x90\x80\x80",
			"\xc0\xaf", "\xef\xbf\xbd", "\x7f", "plain tag with spaces",
			strings.Repeat("t", 300) + "\xe2\x80\xa8",
		}
		payloads := []string{"{}", "{\"a\":1}", "[1,2,3]", "", "\xff", "\xe2\x80\xa8"}
		var want []string
		var in bytes.Buffer
		for _, id := range ids {
			for _, tag := range tags {
				for _, payload := range payloads {
					fmt.Fprintf(&in, "request %s %s %s\n", field(id), field(tag), field(payload))
					want = append(want, rpc.RPCRequest(id, tag, payload))
				}
			}
		}
		got := runBatch(t, ctx, drv, in.String())
		if len(got) != len(want) {
			t.Fatalf("driver answered %d lines, want %d", len(got), len(want))
		}
		for i, hextext := range got {
			if text := mustUnhex(t, hextext); text != want[i] {
				t.Fatalf("RPCRequest #%d = %q, Go says %q", i, text, want[i])
			}
		}
	})

	t.Run("rand", func(t *testing.T) {
		t.Run("Uint64", func(t *testing.T) {
			draws := drawsOf(t, ctx, drv, "uint64 4096\n", 4096)
			seen := map[string]bool{}
			for _, d := range draws {
				v, err := strconv.ParseUint(d, 16, 64)
				if err != nil {
					t.Fatalf("uint64 %q: %v", d, err)
				}
				seen[strconv.FormatUint(v, 10)] = true
			}
			if len(seen) < 4000 {
				t.Errorf("%d draws of Uint64 gave %d distinct values, want many", len(draws), len(seen))
			}
		})
		t.Run("IntN", func(t *testing.T) {
			for _, n := range []int64{1, 2, 3, 7, 100, 1000, 1 << 40} {
				count := 200
				draws := drawsOf(t, ctx, drv, fmt.Sprintf("intn %d %d\n", n, count), count)
				seen := map[int64]bool{}
				for _, d := range draws {
					v, err := strconv.ParseInt(d, 10, 64)
					if err != nil {
						t.Fatalf("intn %d: %q: %v", n, d, err)
					}
					if v < 0 || v >= n {
						t.Fatalf("IntN(%d) drew %d, outside 0..%d", n, v, n-1)
					}
					seen[v] = true
				}
				if n == 1 && (len(seen) != 1 || !seen[0]) {
					t.Errorf("IntN(1) drew %v, want only 0", seen)
				}
				if n >= 7 && len(seen) < 3 {
					t.Errorf("IntN(%d) covered %d values in %d draws, want many", n, len(seen), count)
				}
			}
		})
		t.Run("Float64", func(t *testing.T) {
			draws := drawsOf(t, ctx, drv, "float64 200\n", 200)
			seen := map[string]bool{}
			for _, d := range draws {
				f, err := strconv.ParseFloat(d, 64)
				if err != nil {
					t.Fatalf("float64 %q: %v", d, err)
				}
				if f < 0 || f >= 1 {
					t.Fatalf("Float64 drew %v, outside [0, 1)", f)
				}
				seen[d] = true
			}
			if len(seen) < 2 {
				t.Errorf("Float64 drew one value %v times", len(draws))
			}
		})
		t.Run("SecureBytes", func(t *testing.T) {
			for _, n := range []int{0, 1, 32, 1000} {
				hexs := strings.TrimSpace(runDriver(t, ctx, drv, fmt.Sprintf("secure %d\n", n)))
				if got := len(mustUnhex(t, hexs)); got != n {
					t.Fatalf("SecureBytes(%d) gave %d bytes", n, got)
				}
			}
			a := strings.TrimSpace(runDriver(t, ctx, drv, "secure 32\nsecure 32\n"))
			lines := strings.Split(a, "\n")
			if len(lines) != 2 || lines[0] == lines[1] {
				t.Errorf("SecureBytes(32) twice gave %q", lines)
			}
		})
	})

	t.Run("panics", func(t *testing.T) {
		for _, c := range []struct{ cmd, text string }{
			{"intn0", "panic: invalid argument to IntN\n"},
			{"secureneg", "panic: runtime error: makeslice: len out of range\n"},
		} {
			var out, errb bytes.Buffer
			cmd := exec.CommandContext(ctx, drv)
			cmd.Stdin = strings.NewReader(c.cmd + "\n")
			cmd.Stdout, cmd.Stderr = &out, &errb
			if err := proclimit.Start(cmd, proclimit.DefaultLimit); err != nil {
				t.Fatalf("%s: %v", c.cmd, err)
			}
			err := cmd.Wait()
			code := 0
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else if err != nil {
				t.Fatalf("%s: %v", c.cmd, err)
			}
			if code != 2 {
				t.Errorf("%s: exit %d, want 2", c.cmd, code)
			}
			if got := errb.String(); got != c.text {
				t.Errorf("%s: stderr %q, want %q", c.cmd, got, c.text)
			}
		}
	})
}

// driverSources are the C files the driver links: the runtime's host
// primitives (internal/selfhostcheck's hostSources, the Makefile's
// HOST_SRCS), the std kernel that raises a panic (ergo_std.c) and the
// exits a panic unwinds (ergo_task.c, over ergo_desc.c, ergo_map.c,
// ergo_ref.c and ergo_queue.c), and the kernels under test.
var driverSources = []string{
	"ergo_sys.c", "ergo_thread.c", "ergo_alloc.c", "ergo_rc.c", "ergo_rc_alloc.c",
	"ergo_io.c", "ergo_sys_fs.c", "ergo_fs.c", "ergo_os.c", "ergo_exec.c",
	"ergo_std.c", "ergo_desc.c", "ergo_map.c", "ergo_ref.c", "ergo_queue.c",
	"ergo_task.c",
	"ergo_net.c", "ergo_rpc.c", "ergo_rand.c",
}

// buildDriver compiles kernelcheck's driver (driver.c) with the kernels it
// calls, and gives its path.
func buildDriver(t *testing.T, ctx context.Context) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	rt := filepath.Join(filepath.Dir(file), "..")
	drv := filepath.Join(t.TempDir(), "kernelcheck_driver")
	// -iquote, not -I: the runtime's own sched.h must not shadow libc's.
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror", "-O2", "-iquote", rt, "-o", drv}
	for _, s := range driverSources {
		args = append(args, filepath.Join(rt, s))
	}
	args = append(args, filepath.Join(rt, "kernelcheck", "testdata", "driver.c"))
	if out, err := exec.CommandContext(ctx, "/usr/bin/cc", args...).CombinedOutput(); err != nil {
		t.Fatalf("cc driver.c: %v\n%s", err, out)
	}
	return drv
}

// runDriver runs the driver over in and gives what it wrote to standard
// output.
func runDriver(t *testing.T, ctx context.Context, drv, in string) string {
	t.Helper()
	var out, errb bytes.Buffer
	cmd := exec.CommandContext(ctx, drv)
	cmd.Stdin = strings.NewReader(in)
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := proclimit.Start(cmd, proclimit.DefaultLimit); err != nil {
		t.Fatalf("driver: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("driver: %v\nstderr: %s", err, errb.String())
	}
	return out.String()
}

// runBatch runs the driver over in and gives its answer lines.
func runBatch(t *testing.T, ctx context.Context, drv, in string) []string {
	t.Helper()
	out := runDriver(t, ctx, drv, in)
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

// drawsOf runs one draw command and gives its count lines.
func drawsOf(t *testing.T, ctx context.Context, drv, in string, count int) []string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(runDriver(t, ctx, drv, in), "\n"), "\n")
	if len(lines) != count {
		t.Fatalf("%q gave %d lines, want %d", strings.TrimSpace(in), len(lines), count)
	}
	return lines
}

// field is a word's hex in a driver command line: the hex of its bytes, "-"
// for the empty word (an empty word would end the line's tokens).
func field(s string) string {
	if s == "" {
		return "-"
	}
	return hex.EncodeToString([]byte(s))
}

// mustUnhex is the bytes of a hex line.
func mustUnhex(t *testing.T, s string) string {
	t.Helper()
	b, err := hex.DecodeString(strings.TrimSpace(s))
	if err != nil {
		t.Fatalf("hex %q: %v", s, err)
	}
	return string(b)
}
