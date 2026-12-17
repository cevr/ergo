package selfhostcheck

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
	"github.com/cevr/ergo/runtime/rt"
	v1 "github.com/cevr/ergo/runtime/v1"
	v1exec "github.com/cevr/ergo/runtime/v1/exec"
)

// hostSources are the C files the host primitives' driver is built from
// (compiler/nativert's Makefile, HOST_SRCS and host_test.c).
var hostSources = []string{"ergo_sys.c", "ergo_thread.c", "ergo_alloc.c", "ergo_rc.c", "ergo_rc_alloc.c", "ergo_io.c", "ergo_sys_fs.c", "ergo_fs.c", "ergo_os.c", "ergo_exec.c", "ergo_queue.c", "ergo_desc.c", "ergo_unwind.c", "ergo_task.c", "ergo_ref.c", "ergo_map.c", "ergo_std.c", "host_test.c"}

// TestNativeHostPrimitivesAgreeWithGo is the law of the native host
// primitives (compiler/nativert ergo_fs.c, ergo_os.c; HOST-EXTERNS-NATIVE):
// on a seeded tree of files (names with spaces and non-UTF-8 bytes, an
// embedded NUL, links that resolve, dangle, loop and lead out, a directory
// of 10,000 entries, a denied file, a 4 KiB and a 1 MiB file, a name past
// PATH_MAX), each primitive's answer equals the Go route's: os.ReadFile,
// os.Stat, os.Lstat and os.ReadDir with their errno, runtime/v1's
// FSConfine and FSConfineLast, and, from this test binary re-run as the
// oracle in the driver's environment and folder (hostOracle),
// os.LookupEnv, os.Getenv, os.Environ, syscall.Getwd and os.Args. Standard
// input's ReadAll and lines are held to the lineReader's contract on
// empty, one byte, 1 MiB, lines with and without a last line feed, and a
// pipe its writer closes mid-read.
//
// It builds C because the primitives make direct system calls: no
// in-process check reaches them. The driver runs with a kernel memory
// bound, which ASan's shadow mapping cannot run under: make -C
// compiler/nativert test-host runs its laws under ASan and UBSan.
func TestNativeHostPrimitivesAgreeWithGo(t *testing.T) {
	needsBuild(t)
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the host primitives make x86-64 Linux system calls")
	}
	if _, err := os.Stat("/usr/bin/cc"); err != nil {
		t.Skip("no /usr/bin/cc")
	}
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	tmp := t.TempDir()
	drv := filepath.Join(tmp, "host_test_bin")
	rtDir := filepath.Join(repoRoot(), "compiler", "nativert")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror", "-O2", "-o", drv}
	for _, s := range hostSources {
		args = append(args, filepath.Join(rtDir, s))
	}
	if out, err := exec.CommandContext(ctx, "/usr/bin/cc", args...).CombinedOutput(); err != nil {
		t.Fatalf("cc host_test.c: %v\n%s", err, out)
	}
	root := filepath.Join(tmp, "tree")
	paths := seedHostTree(t, root, 1)

	t.Run("fs", func(t *testing.T) {
		var in strings.Builder
		for _, p := range paths {
			for _, op := range []string{"readfile", "stat", "lstat", "readdir"} {
				fmt.Fprintf(&in, "%s %s\n", op, hex.EncodeToString([]byte(p)))
			}
		}
		got := runHostDriver(t, ctx, drv, root, nil, in.String(), "batch")
		oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=batch"}, in.String(), "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
	t.Run("confine", func(t *testing.T) {
		var in strings.Builder
		rel := []string{"", ".", "..", "../x", "sub", "sub/../plain", "link", "dirlink/inner", "esc", "esc/etc", "dangling", "dangling/x", "loop1", "loop1/x", "missing/deeper/x", "/", root, root + "/sub", root + "x", "a//b/./../c/", "sub/", "with space", "\xff\xfe", "plain/x", "uplink", "uplink/x"}
		for _, p := range append(rel, paths...) {
			for _, op := range []string{"confine", "confinelast"} {
				fmt.Fprintf(&in, "%s %s %s\n", op, hex.EncodeToString([]byte(root)), hex.EncodeToString([]byte(p)))
			}
		}
		got := runHostDriver(t, ctx, drv, root, nil, in.String(), "batch")
		oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=batch"}, in.String(), "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
	t.Run("eprint", func(t *testing.T) {
		// Go's IOEprint writes its text as it is on standard error, after
		// what standard output holds: the driver's two streams are that.
		for _, text := range []string{"", "a line\n", "\xff\x00 no feed", strings.Repeat("z", 60000)} {
			cmd := exec.CommandContext(ctx, drv, "eprint", hex.EncodeToString([]byte(text)))
			var out, errb bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &errb
			if err := cmd.Run(); err != nil {
				t.Fatalf("eprint: %v", err)
			}
			if out.String() != "out" || errb.String() != text {
				t.Errorf("eprint %q: stdout %q, stderr %q", text, out.String(), errb.String())
			}
		}
	})
	t.Run("writes", func(t *testing.T) {
		// The writes (fs.Writes' twins) change the tree, so the driver
		// and the oracle each run the script in a tree of their own.
		var in strings.Builder
		for _, l := range hostWriteScript {
			fmt.Fprintf(&in, "%s", l[0])
			for _, a := range l[1:] {
				fmt.Fprintf(&in, " %s", hex.EncodeToString([]byte(a)))
			}
			in.WriteString("\n")
		}
		mine, theirs := filepath.Join(tmp, "wc"), filepath.Join(tmp, "wgo")
		seedWriteTree(t, mine)
		seedWriteTree(t, theirs)
		got := runHostDriver(t, ctx, drv, mine, nil, in.String(), "batch")
		oracle := runHostDriver(t, ctx, os.Args[0], theirs, []string{"ERGO_HOST_ORACLE=batch"}, in.String(), "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
	t.Run("exec", func(t *testing.T) {
		// std exec's Run (ergo_exec_run against ExecHostRun): each answer,
		// then whether a child is left unreaped (wait4 WNOHANG: ECHILD).
		// The last request starts a program that leaves a process in its
		// group holding the output: the call ends at the delay after the
		// leader's exit, kills the group and reaps the leader. The test
		// waits on the driver's exit; the context only stops a hang.
		var in strings.Builder
		for _, r := range hostExecRequests() {
			fmt.Fprintf(&in, "exec %s\n", hex.EncodeToString([]byte(r)))
		}
		got := runHostDriver(t, ctx, drv, root, nil, in.String(), "batch")
		oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=batch"}, in.String(), "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
	t.Run("args", func(t *testing.T) {
		for _, as := range [][]string{{}, {""}, {"a b", "\xff", "--x=1", strings.Repeat("y", 5000)}} {
			got := runHostDriver(t, ctx, drv, root, nil, "", append([]string{"args"}, as...)...)
			oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=args"}, "", append([]string{"-test.run=^TestNativeHostOracle$", "--"}, as...)...)
			compareHostAnswers(t, got, oracle)
		}
	})
	t.Run("env", func(t *testing.T) {
		// os/exec keeps a duplicate name's last entry, so the raw
		// environment travels hex-encoded: the driver reads it as its
		// envp, and the oracle execs itself with it (hostOracleEnv).
		env := []string{"A=1", "B=", "A=2", "NOEQ", "=empty", "C==x", "D=\xff", "E=a=b"}
		raw := hex.EncodeToString([]byte(strings.Join(env, "\x00")))
		keys := []string{"A", "B", "C", "D", "E", "NOEQ", "", "A=1", "missing", "C="}
		for _, k := range keys {
			for _, op := range []string{"has", "get"} {
				got := runHostDriver(t, ctx, drv, root, nil, "", op, raw, hex.EncodeToString([]byte(k)))
				oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=" + op, "ERGO_HOST_KEY=" + hex.EncodeToString([]byte(k)), "ERGO_HOST_ENV=" + raw}, "", "-test.run=^TestNativeHostOracle$")
				compareHostAnswers(t, got, oracle)
			}
		}
		got := runHostDriver(t, ctx, drv, root, nil, "", "environ", raw)
		var want []string
		for _, e := range env {
			want = append(want, fmt.Sprintf("%d:%s", len(e), e))
		}
		compareHostAnswers(t, got, append([]string{strconv.Itoa(len(env))}, want...))
		// std os's Environ keeps a name's first entry and skips one with
		// no '=' or an empty name: the Go route's map from the same envp.
		var oracle []string
		for _, l := range runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=environ", "ERGO_HOST_ENV=" + raw}, "", "-test.run=^TestNativeHostOracle$") {
			// The test binary's own start sets variables of its own.
			_, kv, _ := strings.Cut(l, ":")
			k, _, _ := strings.Cut(kv, "=")
			if slices.ContainsFunc(env, func(e string) bool { return strings.HasPrefix(e, k+"=") }) {
				oracle = append(oracle, l)
			}
		}
		first := map[string]string{}
		for _, e := range env {
			if k, v, ok := strings.Cut(e, "="); ok && k != "" {
				if _, seen := first[k]; !seen {
					first[k] = v
				}
			}
		}
		var model []string
		for k, v := range first {
			model = append(model, fmt.Sprintf("%d:%s=%s", len(k)+1+len(v), k, v))
		}
		slices.Sort(model)
		compareHostAnswers(t, oracle, model)
	})
	t.Run("getwd", func(t *testing.T) {
		for _, dir := range []string{root, filepath.Join(root, "sub"), filepath.Join(root, "with space")} {
			got := runHostDriver(t, ctx, drv, dir, nil, "", "getwd", "--")
			oracle := runHostDriver(t, ctx, os.Args[0], dir, []string{"ERGO_HOST_ORACLE=getwd"}, "", "-test.run=^TestNativeHostOracle$", "--")
			compareHostAnswers(t, got, oracle)
		}
		// A working directory over PATH_MAX: getcwd fails with
		// ENAMETOOLONG and Go walks up through "..": found, and failing
		// at an ancestor that cannot be read.
		for _, deny := range []int{-1, 7} {
			comps := deepFolder(t, root, fmt.Sprintf("deep%d", deny+1), 20, deny)
			got := runHostDriver(t, ctx, drv, root, nil, "", append([]string{"getwd", "--"}, comps...)...)
			oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=getwd"}, "", append([]string{"-test.run=^TestNativeHostOracle$", "--"}, comps...)...)
			compareHostAnswers(t, got, oracle)
			if deny < 0 && !strings.HasPrefix(got[0], "T 0 ") {
				t.Fatalf("the deep folder's Getwd failed: %.300q", got[0])
			}
		}
	})
	t.Run("stdin", func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 2))
		big := make([]byte, 1<<20)
		for i := range big {
			big[i] = byte('a' + r.IntN(27))
			if big[i] == 'a'+26 {
				big[i] = '\n'
			}
		}
		for _, in := range []string{"", "x", "\n", "a\nb", "a\nb\n", "\n\n", "a\r\n\xff\n", string(big)} {
			got := runHostDriver(t, ctx, drv, root, nil, in, "stdin-all")
			compareHostAnswers(t, got, []string{fmt.Sprintf("T 0 %d:%s", len(in), in)})
			got = runHostDriver(t, ctx, drv, root, nil, in, "stdin-lines")
			compareHostAnswers(t, got, linesOf(in))
			// Read (IOHostRead) gives what has landed, at most max bytes:
			// how a pipe splits the input is the host's, so the chunks
			// are held to their bound and their join, then the end.
			for _, max := range []int{1, 3, 65536, 0} {
				bound := max
				if bound <= 0 {
					bound = 65536
				}
				got = runHostDriver(t, ctx, drv, root, nil, in, "stdin-read", strconv.Itoa(max))
				var joined strings.Builder
				for i, l := range got {
					n, text, _ := strings.Cut(strings.TrimPrefix(l, "T 0 "), ":")
					if !strings.HasPrefix(l, "T 0 ") || n != strconv.Itoa(len(text)) || len(text) > bound || (len(text) == 0) != (i == len(got)-1) {
						t.Fatalf("stdin-read %d of %d bytes: answer %d is %.80q", max, len(in), i, l)
					}
					joined.WriteString(text)
				}
				if joined.String() != in {
					t.Errorf("stdin-read %d: the chunks join to %d bytes, want %d", max, joined.Len(), len(in))
				}
			}
		}
		// A pipe whose writer closes mid-read: the bytes before are the input.
		pr, pw, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, drv, "stdin-lines")
		cmd.Stdin = pr
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		pr.Close()
		if _, err := pw.Write([]byte("one\ntw")); err != nil {
			t.Fatal(err)
		}
		pw.Close()
		if err := cmd.Wait(); err != nil {
			t.Fatalf("stdin-lines on a closed pipe: %v", err)
		}
		compareHostAnswers(t, strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n"), linesOf("one\ntw"))
		// IsTerminal of a pipe (no terminal here to hold the other answer).
		got := runHostDriver(t, ctx, drv, root, nil, "x", "tty")
		oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=tty"}, "x", "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
}

// TestNativeHostOracle is the Go route's answer for
// TestNativeHostPrimitivesAgreeWithGo when that test re-runs this binary
// with ERGO_HOST_ORACLE set; otherwise it does nothing.
func TestNativeHostOracle(t *testing.T) {
	op := os.Getenv("ERGO_HOST_ORACLE")
	if op == "" {
		t.Skip("run only as TestNativeHostPrimitivesAgreeWithGo's oracle")
	}
	key, _ := hex.DecodeString(os.Getenv("ERGO_HOST_KEY"))
	if raw := os.Getenv("ERGO_HOST_ENV"); raw != "" {
		// Exec this binary again with the raw environment, as the
		// process's own: the oracle's answers then read it.
		b, err := hex.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		env := append(strings.Split(string(b), "\x00"), "ERGO_HOST_ORACLE="+op, "ERGO_HOST_KEY="+os.Getenv("ERGO_HOST_KEY"))
		t.Fatal(syscall.Exec(os.Args[0], os.Args, env))
	}
	var out strings.Builder
	switch op {
	case "batch":
		in, err := io.ReadAll(os.Stdin)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSuffix(string(in), "\n"), "\n") {
			f := strings.Fields(line)
			var a [2]string
			for i, h := range f[1:] {
				b, err := hex.DecodeString(h)
				if err != nil {
					t.Fatal(err)
				}
				a[i] = string(b)
			}
			out.WriteString(goHostAnswer(f[0], a[0], a[1]) + "\n")
		}
	case "environ":
		var lines []string
		for k, v := range v1.OSEnviron() {
			if !strings.HasPrefix(k, "ERGO_HOST_") {
				lines = append(lines, fmt.Sprintf("%d:%s=%s", len(k)+1+len(v), k, v))
			}
		}
		slices.Sort(lines)
		for _, l := range lines {
			out.WriteString(l + "\n")
		}
	case "args":
		as := os.Args[slices.Index(os.Args, "--")+1:]
		fmt.Fprintf(&out, "%d\n", len(as))
		for _, a := range as {
			fmt.Fprintf(&out, "%d:%s\n", len(a), a)
		}
	case "has":
		_, ok := os.LookupEnv(string(key))
		fmt.Fprintf(&out, "%d\n", map[bool]int{false: 0, true: 1}[ok])
	case "get":
		v := os.Getenv(string(key))
		fmt.Fprintf(&out, "%d:%s\n", len(v), v)
	case "tty":
		b := map[bool]int{false: 0, true: 1}
		fmt.Fprintf(&out, "T %d %d\n", b[v1.IOStdinIsTerminal()], b[v1.IOStderrIsTerminal()])
	case "getwd":
		for _, c := range os.Args[slices.Index(os.Args, "--")+1:] {
			if err := os.Chdir(c); err != nil {
				t.Fatal(err)
			}
		}
		os.Unsetenv("PWD")
		d, e := v1.OSHostGetwd()
		fmt.Fprintf(&out, "T %d %d:%s\n", e, len(d), d)
	}
	os.Stdout.WriteString(out.String())
	os.Exit(0)
}

// linesOf is what the driver's stdin-lines writes for input in: the
// lineReader's lines (each without its line feed, a last one without a
// feed included), then the end.
func linesOf(in string) []string {
	var out []string
	for in != "" {
		line, rest, _ := strings.Cut(in, "\n")
		out = append(out, fmt.Sprintf("L %d:%s", len(line), line))
		in = rest
	}
	return append(out, "E 0")
}

// errnoOf is err's errno, 0 for nil; any other error fails the law, since
// every failure the host primitives answer is an errno.
func errnoOf(err error) int {
	if err == nil {
		return 0
	}
	var e syscall.Errno
	if errors.As(err, &e) {
		return int(e)
	}
	return -1
}

// goHostAnswer is the Go route's answer to the driver's op on p (and q,
// the path a confinement takes in the folder p), in the driver's form.
func goHostAnswer(op, p, q string) string {
	switch op {
	case "exec":
		status, out, errText, kind, e := v1exec.ExecHostRun(rt.Root("host oracle"), p)
		_, werr := syscall.Wait4(-1, nil, syscall.WNOHANG, nil)
		return fmt.Sprintf("X %d %d %d %d:%s %d:%s\nZ %d", status, kind, e, len(out), out, len(errText), errText, errnoOf(werr))
	case "mkdir", "chmod":
		perm, _ := strconv.ParseInt(q, 8, 64)
		if op == "mkdir" {
			return fmt.Sprintf("E %d", v1.FSHostMkdir(p, int(perm)))
		}
		return fmt.Sprintf("E %d", v1.FSHostChmod(p, int(perm)))
	case "remove":
		return fmt.Sprintf("E %d", v1.FSHostRemove(p))
	case "rename":
		return fmt.Sprintf("E %d", v1.FSHostRename(p, q))
	case "write", "writemode", "append":
		how := map[string]int{"write": 0, "writemode": 1, "append": 2}[op]
		return fmt.Sprintf("E %d", v1.FSHostWriteFile(p, q, 0o640, how))
	case "perm":
		fi, err := os.Lstat(p)
		if err != nil {
			return fmt.Sprintf("P %d 0", errnoOf(err))
		}
		return fmt.Sprintf("P 0 %o", fi.Sys().(*syscall.Stat_t).Mode&0o7777)
	case "confine", "confinelast":
		f := v1.FSConfine
		if op == "confinelast" {
			f = v1.FSConfineLast
		}
		s, err := f(p, q)
		if err != nil {
			return "C 0 0:"
		}
		return fmt.Sprintf("C 1 %d:%s", len(s), s)
	case "readfile":
		b, err := os.ReadFile(p)
		return fmt.Sprintf("T %d %d:%s", errnoOf(err), len(b), b)
	case "stat", "lstat":
		f := os.Stat
		if op == "lstat" {
			f = os.Lstat
		}
		fi, err := f(p)
		if err != nil {
			return fmt.Sprintf("S %d 0 0 0 0", errnoOf(err))
		}
		st := fi.Sys().(*syscall.Stat_t)
		return fmt.Sprintf("S 0 %d %d %d %d", st.Size, st.Mode, st.Dev, st.Ino)
	}
	es, err := os.ReadDir(p)
	if err != nil {
		return fmt.Sprintf("D %d 0", errnoOf(err))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "D 0 %d", len(es))
	for _, e := range es {
		fmt.Fprintf(&b, "\n%d:%s", len(e.Name()), e.Name())
	}
	return b.String()
}

// hostExecRequests are the exec subtest's requests, in ergo_exec.c's
// shape: output on both streams and a status, input read in full and
// left unread past a pipe's buffer, a signal's status, a directory (there,
// missing, a file), a lookup (found, none, a relative PATH entry skipped,
// a file found that may not run), a start the kernel refuses, a NUL in an
// argument, the environment as given, and a process outliving the leader.
func hostExecRequests() []string {
	req := func(name, dir, stdin, path string, args []string, env ...string) string {
		var b strings.Builder
		for _, f := range append(append([]string{name, dir, stdin, path, strconv.Itoa(len(args))}, args...), env...) {
			fmt.Fprintf(&b, "%d:%s", len(f), f)
		}
		return b.String()
	}
	const bin = "/usr/bin:/bin"
	big := strings.Repeat("0123456789", 6000)
	return []string{
		req("/bin/sh", "", "", bin, []string{"-c", "echo out; echo err >&2; exit 3"}),
		req("cat", "", "hello\nno feed", bin, nil),
		req("cat", "", big, bin, nil),
		req("sh", "", big, bin, []string{"-c", "exit 0"}),
		req("sh", "", "", bin, []string{"-c", "kill -9 $$"}),
		req("pwd", "/tmp", "", bin, nil),
		req("pwd", "/no/such/dir", "", bin, nil),
		req("pwd", "/etc/hostname", "", bin, nil),
		req("no-such-program", "", "", bin, nil),
		req("sh", "", "", "relative:"+bin, []string{"-c", "echo found"}),
		req("hostname", "", "", "/etc", nil),
		req("/etc/hostname", "", "", bin, nil),
		req("/no/such/program", "", "", bin, nil),
		req("echo", "", "", bin, []string{"a\x00b"}),
		req("env", "", "", bin, nil, "A=a=b", "B=", "PATH=/x"),
		req("sh", "", "", bin, []string{"-c", "sleep 1000 & echo started"}),
	}
}

// hostWriteScript is the writes subtest's script, run from an empty tree
// with the links seedWriteTree makes: each op's errno, then the tree it
// leaves (contents, modes, names). Each failure the twins name is here:
// EEXIST, ENOENT, ENOTDIR, EISDIR, ELOOP, EINVAL, ENOTEMPTY, EACCES.
var hostWriteScript = [][]string{
	{"write", "plain", "hello"}, {"perm", "plain"}, {"readfile", "plain"},
	{"writemode", "plain", "x"}, {"perm", "plain"}, {"chmod", "plain", "600"}, {"write", "plain", "y"}, {"perm", "plain"},
	{"write", "link", "via"}, {"readfile", "plain"}, {"perm", "link"}, {"write", "dangling", "made"}, {"readfile", "newfile"}, {"write", "loop1", "x"},
	{"mkdir", "d", "755"}, {"mkdir", "d", "755"}, {"mkdir", "missing/x", "755"}, {"mkdir", "plain/x", "755"}, {"perm", "d"},
	{"write", "d", "x"}, {"write", "dirlink", "x"}, {"write", "missing/x", "x"}, {"write", "", "x"}, {"write", "a\x00b", "x"},
	{"append", "log", "a"}, {"append", "log", "b"}, {"readfile", "log"}, {"perm", "log"}, {"append", "d", "x"}, {"chmod", "missing", "700"},
	{"rename", "plain", "d"}, {"rename", "plain", "p2"}, {"rename", "missing", "p3"}, {"rename", "p2", "d/p2"}, {"readdir", "d"},
	{"mkdir", "d/e", "755"}, {"rename", "d/p2", "d/e"}, {"rename", "d/e", "d/e"}, {"rename", "d", "d/e/f"},
	{"mkdir", "ro", "500"}, {"write", "ro/f", "x"}, {"mkdir", "ro/g", "755"}, {"chmod", "ro", "700"}, {"write", "ro/f", "x"},
	{"remove", "d"}, {"remove", "d/e"}, {"remove", "d/p2"}, {"remove", "d"}, {"remove", "missing"}, {"remove", "link"}, {"remove", "plain/x"},
	{"readdir", "."}, {"readdir", "ro"},
}

// seedWriteTree makes the writes subtest's tree at root: an empty folder
// but for links (to a file the script makes, to nothing, a loop, and to a
// folder it makes).
func seedWriteTree(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"link": "plain", "dangling": "newfile", "loop1": "loop2", "loop2": "loop1", "dirlink": "d"} {
		if err := os.Symlink(to, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// seedHostTree makes the law's tree at root and gives the paths it asks
// about, relative to root (the driver runs there) and absolute.
func seedHostTree(t *testing.T, root string, seed uint64) []string {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	text := func(n int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(r.IntN(256))
		}
		return b
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"", "sub", "sub/inner", "with space", "big dir", "denied dir"} {
		must(os.MkdirAll(filepath.Join(root, d), 0o755))
	}
	files := map[string][]byte{"plain": text(4096), "big": text(1 << 20), "empty": nil, "with space/f g": text(10), "\xff\xfe": text(3), "sub/inner/deep": text(1), "denied": text(5)}
	for name, b := range files {
		must(os.WriteFile(filepath.Join(root, name), b, 0o644))
	}
	for i := 0; i < 10000; i++ {
		must(os.WriteFile(filepath.Join(root, "big dir", fmt.Sprintf("e%05d-%d", r.IntN(100000), i)), nil, 0o644))
	}
	links := map[string]string{"link": "plain", "dangling": "missing", "loop1": "loop2", "loop2": "loop1", "dirlink": "sub", "esc": "/", "uplink": "..", "abslink": filepath.Join(root, "sub")}
	for name, to := range links {
		must(os.Symlink(to, filepath.Join(root, name)))
	}
	must(os.Chmod(filepath.Join(root, "denied"), 0))
	must(os.Chmod(filepath.Join(root, "denied dir"), 0))
	t.Cleanup(func() {
		_ = os.Chmod(filepath.Join(root, "denied dir"), 0o755)
	})
	paths := []string{"", ".", "..", "plain", "big", "empty", "with space", "with space/f g", "\xff\xfe", "sub", "sub/", "sub/inner/deep", "sub/../plain", "big dir", "denied", "denied dir", "denied dir/x", "missing", "plain/x", "a\x00b", "link", "dangling", "loop1", "dirlink", "dirlink/inner", "esc", "uplink", "abslink/inner", strings.Repeat("n", 256), strings.Repeat("d/", 2100), "/proc/self/root/" + root[1:] + "/plain"}
	var all []string
	for _, p := range paths {
		all = append(all, p)
		if p != "" && !strings.HasPrefix(p, "/") {
			all = append(all, filepath.Join(root, p))
		}
	}
	return all
}

// runHostDriver runs bin with args in dir (env, when given, its whole
// environment), stdin in, under the kernel memory bound, and gives its
// output's lines.
func runHostDriver(t *testing.T, ctx context.Context, bin, dir string, env []string, in string, args ...string) []string {
	t.Helper()
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	cmd.Stdin = strings.NewReader(in)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := proclimit.Run(cmd, limit); err != nil {
		t.Fatalf("%s %q: %v\n%s", filepath.Base(bin), args, err, errb.String())
	}
	return splitHostAnswers(out.String())
}

// splitHostAnswers splits the driver's output into answers: a text is
// its length, ':' and its bytes, so a line feed inside one is no break.
func splitHostAnswers(s string) []string {
	var out []string
	var cur strings.Builder
	for len(s) > 0 {
		i := strings.IndexAny(s, ":\n")
		if i < 0 {
			cur.WriteString(s)
			break
		}
		if s[i] == '\n' {
			cur.WriteString(s[:i])
			out = append(out, cur.String())
			cur.Reset()
			s = s[i+1:]
			continue
		}
		start := strings.LastIndexByte(s[:i], ' ') + 1
		n, err := strconv.Atoi(s[start:i])
		if err != nil || i+1+n > len(s) {
			cur.WriteString(s[:i+1])
			s = s[i+1:]
			continue
		}
		cur.WriteString(s[:i+1+n])
		s = s[i+1+n:]
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func compareHostAnswers(t *testing.T, got, want []string) {
	t.Helper()
	var flat []string
	for _, w := range want {
		flat = append(flat, splitHostAnswers(w+"\n")...)
	}
	if len(got) != len(flat) {
		t.Fatalf("%d answers, want %d\ngot  %.2000q\nwant %.2000q", len(got), len(flat), got, flat)
	}
	for i := range got {
		if got[i] != flat[i] {
			t.Fatalf("answer %d: native %.500q, go route %.500q", i, got[i], flat[i])
		}
	}
}
