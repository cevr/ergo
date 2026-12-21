// Command nativert-prebuilt compiles compiler/nativert's freestanding C
// units to deterministic objects and writes them as generated hex byte
// tables, one per target in targets: compiler/nativert/prebuilt_linux_amd64.ergo
// and prebuilt_linux_arm64.ergo (ELF64), and prebuilt_darwin_arm64.ergo
// (Mach-O64 arm64, clang -target arm64-apple-macos14.4; macOS 14.4 is the
// deployment floor the sources state, for ergo_sys_darwin.c's
// os_sync_wait_on_address). The header list, freestanding unit list, and
// compiler flags are read directly from compiler/nativert/nativert.ergo
// (Headers(), Freestanding(), FreestandingFlags()) so the tool and
// nativert share one source of truth; darwin/arm64's unit list is declared
// below (darwinUnitList) instead. Each table is built by its own target's
// C compiler (cc for linux/amd64, the aarch64-linux-gnu-gcc cross compiler
// for linux/arm64, clang on a Mac for darwin/arm64), so a user's build
// needs no C compiler at all. The darwin/arm64 table can only be built on
// a darwin/arm64 Mac: off a Mac it is not built. Every host writes the
// LIVE digest of the declared darwin sources into
// prebuilt_darwin_arm64_live.ergo (pure hashing), whose
// PrebuiltDarwinArm64IsFresh() says whether the table was built from the
// sources on disk; a darwin/arm64 build refuses a stale table by name
// (ruling 44: the guarantee is at the place of use). -check is strict about
// the live file everywhere; off a Mac it prints a stale darwin table
// ("stale darwin/arm64: recorded <a>, live <b>") and does not fail for it,
// and on a Mac -check -target darwin/arm64 stays strict. A Linux table
// records the compiler that built it, pinned in nativert.ergo
// (nativertPinnedCompilers): under another compiler (or none) the table is
// not written (exit 1) and -check prints "not checked here" for it.
// Run from the repository root:
//
//	go run ./scripts/nativert-prebuilt                      # write every table this host can build
//	go run ./scripts/nativert-prebuilt -target linux/arm64  # write one table
//	go run ./scripts/nativert-prebuilt -check               # exit 1 if a table is stale or the unit list drifted
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const nativertDir = "compiler/nativert"

// toolPATH is the PATH every compiler runs with, and the one lookTool
// searches, so a build of a table runs one pinned tool rather than
// whatever a working tree's PATH happens to hold.
var toolPATH = "/usr/bin:/bin"

// prebuiltTarget is one platform's generated table: the C compiler that
// builds its objects, the file they are written to, and the Ergo names the
// file declares.
type prebuiltTarget struct {
	Name        string   // "linux/amd64": the platform the table is built for
	CC          string   // the C compiler that builds it, on toolPATH
	OutPath     string   // the generated file, from the repository root
	Machine     uint16   // the ELF e_machine every object in the table carries (ELF targets)
	MachO       bool     // objects are Mach-O 64 MH_OBJECT, not ELF64
	CPUType     uint32   // the Mach-O cputype every object in the table carries (Mach-O targets)
	MacOnly     bool     // built only on a darwin/arm64 host; off it, -check prints a stale table and does not fail
	DigestName  string   // the let recording this table's declared-sources SHA-256, when it is not the shared one
	LivePath    string   // the generated file every host writes with the live declared-sources SHA-256 (Mac-only tables)
	LiveName    string   // the let in LivePath holding that live digest
	CompilerLet string   // the let recording the compiler that built the table (Linux tables)
	FreshFunc   string   // the exported function in LivePath: the recorded digest equals the live one
	ObjsFunc    string   // the table's objects, in link order
	NamesFunc   string   // the freestanding C unit names, in link order
	ObjPrefix   string   // the hex function each unit's object is stored in
	Flags       []string // the compiler flags only this target needs
	Shared      bool     // the table that also declares the shared decode helpers and pinned flags
}

// format is the object format a target's table holds, for its comments and
// its compile-time validation.
func (t prebuiltTarget) format() string {
	if t.MachO {
		return "Mach-O64"
	}
	return "ELF64"
}

// macBuildHost reports whether this host builds the darwin/arm64 table: a
// darwin/arm64 Mac, whose clang has the macOS SDK the units include.
func macBuildHost() bool {
	return runtime.GOOS == "darwin" && runtime.GOARCH == "arm64"
}

// darwinAbsent names the Freestanding() units the darwin/arm64 table does
// not hold, each with the reason it has no darwin arm; beside the list,
// never derived from what happened to compile.
var darwinAbsent = map[string]string{
	"ergo_mem.c":          "by design: libSystem's memory routines serve on darwin (the Makefile's DARWIN_FREE_SRCS drops it the same way)",
	"ergo_exec_pipe.c":    "no darwin arm yet: its body is direct Linux system calls (brought by NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER-P4)",
	"ergo_exec_detach.c":  "no darwin arm yet: its body is direct Linux system calls (brought by NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER-P4)",
	"ergo_exec_waitfor.c": "no darwin arm yet: its body is direct Linux system calls (brought by NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER-P4)",
	"ergo_exec_ptyproc.c": "no darwin arm yet: its body is direct Linux system calls (brought by NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER-P4)",
	"actor_clo.c":         "no darwin arm yet: the closure form of an actor (AR-4b) waits on the darwin sitting, AR-12's",
}

// darwinArms maps each Freestanding() unit whose Linux body is direct
// system calls to its darwin arm over libSystem, which takes its place in
// the darwin/arm64 table: io_darwin_kqueue.c is the reactor sched.c links
// on darwin (the uring unit is an empty object there, so no empty object
// is stored), and the host units' Linux files hold no darwin body.
// ergo_fs.c stays itself: it compiles under __APPLE__ over
// ergo_sys_fs_darwin.c.
var darwinArms = []struct{ linux, darwin string }{
	{"io_linux_uring.c", "io_darwin_kqueue.c"},
	{"ergo_sys_fs.c", "ergo_sys_fs_darwin.c"},
	{"ergo_os.c", "ergo_os_darwin.c"},
	{"ergo_exec.c", "ergo_exec_darwin.c"},
	{"ergo_net.c", "ergo_net_darwin.c"},
}

// darwinArmOf is the darwin arm that takes unit name's place, if any.
func darwinArmOf(name string) (string, bool) {
	for _, a := range darwinArms {
		if a.linux == name {
			return a.darwin, true
		}
	}
	return "", false
}

// darwinUnitList is the darwin/arm64 table's declared unit list:
// Freestanding() with each unit of darwinArms in its arm's place, minus the
// units with no darwin arm (darwinAbsent).
func darwinUnitList(freestanding []string) []string {
	out := make([]string, 0, len(freestanding))
	for _, name := range freestanding {
		if _, absent := darwinAbsent[name]; absent {
			continue
		}
		if arm, ok := darwinArmOf(name); ok {
			out = append(out, arm)
			continue
		}
		out = append(out, name)
	}
	return out
}

// targetUnits is t's declared unit list in link order: Freestanding() for
// the Linux tables, darwinUnitList for darwin/arm64.
func targetUnits(t prebuiltTarget, spec freestandingSpec) []string {
	if t.MacOnly {
		return darwinUnitList(spec.Units)
	}
	return spec.Units
}

// targets are the prebuilt tables, linux/amd64 first: its file also
// declares decodePrebuiltHex and the pinned flags the other tables read.
var targets = []prebuiltTarget{
	{
		Name:        "linux/amd64",
		CC:          "cc",
		OutPath:     "compiler/nativert/prebuilt_linux_amd64.ergo",
		Machine:     62, // EM_X86_64
		ObjsFunc:    "PrebuiltLinuxAmd64",
		NamesFunc:   "PrebuiltLinuxAmd64Names",
		ObjPrefix:   "prebuiltObj",
		Shared:      true,
		CompilerLet: "prebuiltLinuxAmd64Compiler",
	},
	{
		Name:        "linux/arm64",
		CC:          "aarch64-linux-gnu-gcc",
		OutPath:     "compiler/nativert/prebuilt_linux_arm64.ergo",
		Machine:     183, // EM_AARCH64
		ObjsFunc:    "PrebuiltLinuxArm64",
		NamesFunc:   "prebuiltLinuxArm64Names", // unexported: no reader outside compiler/nativert yet
		ObjPrefix:   "prebuiltArm64Obj",
		CompilerLet: "prebuiltLinuxArm64Compiler",
		// The Makefile's ARM64_FLAGS adds it: outlined atomics call libgcc's
		// __aarch64_* helpers, which a freestanding link has no libgcc to
		// resolve, so the unit's atomics inline.
		Flags: []string{"-mno-outline-atomics"},
	},
	{
		Name:       "darwin/arm64",
		CC:         "clang",
		OutPath:    "compiler/nativert/prebuilt_darwin_arm64.ergo",
		MachO:      true,
		CPUType:    0x0100000c, // CPU_TYPE_ARM64
		MacOnly:    true,
		DigestName: "prebuiltDarwinArm64SourcesSHA256", // unexported: no reader outside compiler/nativert
		LivePath:   "compiler/nativert/prebuilt_darwin_arm64_live.ergo",
		LiveName:   "prebuiltDarwinArm64LiveSourcesSHA256", // unexported: FreshFunc is its reader
		FreshFunc:  "PrebuiltDarwinArm64IsFresh",
		ObjsFunc:   "PrebuiltDarwinArm64",
		NamesFunc:  "prebuiltDarwinArm64Names", // unexported: no reader outside compiler/nativert yet
		ObjPrefix:  "prebuiltDarwinArm64Obj",
		// macOS 14.4 is the deployment floor the sources state (the
		// Makefile's DARWIN_FREE_FLAGS builds with
		// -mmacosx-version-min=14.4 for ergo_sys_darwin.c's
		// os_sync_wait_on_address); -target spells the same floor.
		Flags: []string{"-target", "arm64-apple-macos14.4"},
	},
}

// selectTargets is what -target names: none (or "all") is every table, a
// target's platform is that one table.
func selectTargets(sel string) ([]prebuiltTarget, error) {
	if sel == "" || sel == "all" {
		return targets, nil
	}
	for _, t := range targets {
		if t.Name == sel {
			return []prebuiltTarget{t}, nil
		}
	}
	names := make([]string, len(targets))
	for i, t := range targets {
		names[i] = t.Name
	}
	return nil, fmt.Errorf("unknown -target %q (want %s, or none for every table)", sel, strings.Join(names, ", "))
}

// lookTool resolves name on toolPATH (or takes it as given when it holds a
// slash): a missing cross compiler is a named error, never a silent skip.
func lookTool(name string) (string, error) {
	if strings.Contains(name, "/") {
		return name, nil
	}
	for _, dir := range strings.Split(toolPATH, ":") {
		if dir == "" {
			dir = "."
		}
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s not on %s", name, toolPATH)
}

type freestandingSpec struct {
	Headers []string
	Units   []string
	Flags   []string
	// Compilers maps a Linux target to the first line of "--version" of
	// the compiler that builds its table (nativertPinnedCompilers).
	Compilers map[string]string
}

// pinnedCompilersSig is the declaration in nativert.ergo of each Linux
// table's compiler, as Target, Version string pairs.
const pinnedCompilersSig = "func nativertPinnedCompilers() []nativertPinnedCompiler"

// hostCompiler is the first line of "--version" of t's compiler on this
// host, or what stands in its place ("no <cc> on <PATH>"): an object's
// bytes depend on the compiler, so a table is written and checked only
// where this equals its pinned compiler. A variable so a test can name the
// pinned compiler on a host that has another.
var hostCompiler = func(t prebuiltTarget) string {
	cc, err := lookTool(t.CC)
	if err != nil {
		return "no " + t.CC + " on " + toolPATH
	}
	cmd := exec.Command(cc, "--version")
	cmd.Env = []string{"PATH=" + toolPATH, "LC_ALL=C"}
	out, err := cmd.Output()
	if err != nil {
		return "a " + t.CC + " whose --version fails"
	}
	first, _, _ := strings.Cut(string(out), "\n")
	return first
}

// compilerHere returns t's pinned compiler and this host's, and whether
// they are the same; a Mac-only table has no pin here (ruling 44 covers it).
func compilerHere(t prebuiltTarget, spec freestandingSpec) (pinned, found string, same bool, err error) {
	if t.MacOnly {
		return "", "", true, nil
	}
	pinned = spec.Compilers[t.Name]
	if pinned == "" {
		return "", "", false, fmt.Errorf("nativert.ergo pins no compiler for %s in nativertPinnedCompilers()", t.Name)
	}
	found = hostCompiler(t)
	return pinned, found, found == pinned, nil
}

var sourceNameRe = regexp.MustCompile(`Name:\s*"([^"]+)"`)
var quotedStringRe = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

// funcBody returns the brace-delimited body of the function whose signature
// prefix sig appears in src, ignoring strings and // line comments.
func funcBody(src, sig string) (string, error) {
	at := strings.Index(src, sig)
	if at < 0 {
		return "", fmt.Errorf("missing %q", sig)
	}
	open := strings.IndexByte(src[at+len(sig):], '{')
	if open < 0 {
		return "", fmt.Errorf("missing opening brace for %q", sig)
	}
	start := at + len(sig) + open + 1
	depth := 1
	inStr := false
	inLineComment := false
	for i := start; i < len(src); i++ {
		c := src[i]
		if inLineComment {
			if c == '\n' {
				inLineComment = false
			}
			continue
		}
		if inStr {
			if c == '\\' && i+1 < len(src) {
				i++
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			inLineComment = true
			i++
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start:i], nil
			}
		}
	}
	return "", fmt.Errorf("unterminated %q", sig)
}

func extractSourceNames(src, sig string) ([]string, error) {
	body, err := funcBody(src, sig)
	if err != nil {
		return nil, err
	}
	matches := sourceNameRe.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no Source{Name: ...} entries in %q", sig)
	}
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		name := m[1]
		if seen[name] {
			return nil, fmt.Errorf("duplicate name %q in %q", name, sig)
		}
		seen[name] = true
		out = append(out, name)
	}
	return out, nil
}

func extractStringSlice(src, sig string) ([]string, error) {
	body, err := funcBody(src, sig)
	if err != nil {
		return nil, err
	}
	matches := quotedStringRe.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no string literals in %q", sig)
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		s, err := strconv.Unquote(m[0])
		if err != nil {
			return nil, fmt.Errorf("unquote %s in %q: %w", m[0], sig, err)
		}
		out = append(out, s)
	}
	return out, nil
}

// loadSpec reads Headers(), Freestanding(), and FreestandingFlags() from
// compiler/nativert/nativert.ergo so the prebuilt generator has no separate
// copy of the runtime unit list or flags.
func loadSpec(nativertDir string) (freestandingSpec, error) {
	path := filepath.Join(nativertDir, "nativert.ergo")
	raw, err := os.ReadFile(path)
	if err != nil {
		return freestandingSpec{}, err
	}
	src := string(raw)
	headers, err := extractSourceNames(src, "func Headers() []Source")
	if err != nil {
		return freestandingSpec{}, fmt.Errorf("%s: %w", path, err)
	}
	units, err := extractSourceNames(src, "func Freestanding() []Source")
	if err != nil {
		return freestandingSpec{}, fmt.Errorf("%s: %w", path, err)
	}
	flags, err := extractStringSlice(src, "func FreestandingFlags() []string")
	if err != nil {
		return freestandingSpec{}, fmt.Errorf("%s: %w", path, err)
	}
	pins, err := extractStringSlice(src, pinnedCompilersSig)
	if err != nil {
		return freestandingSpec{}, fmt.Errorf("%s: %w", path, err)
	}
	if len(pins)%2 != 0 {
		return freestandingSpec{}, fmt.Errorf("%s: %q holds no Target, Version pairs", path, pinnedCompilersSig)
	}
	compilers := make(map[string]string, len(pins)/2)
	for i := 0; i < len(pins); i += 2 {
		compilers[pins[i]] = pins[i+1]
	}
	return freestandingSpec{
		Headers:   headers,
		Units:     units,
		Flags:     flags,
		Compilers: compilers,
	}, nil
}

func pinnedFlags(t prebuiltTarget, baseFlags []string, srcName, dirPrefix string) []string {
	flags := make([]string, 0, len(baseFlags)+len(t.Flags)+2)
	flags = append(flags, baseFlags...)
	flags = append(flags, t.Flags...)
	flags = append(flags, "-frandom-seed=nativert:"+srcName, "-ffile-prefix-map="+dirPrefix+"=.")
	return flags
}

// flagsLine is the flag line a table records for each of its units.
func flagsLine(t prebuiltTarget, baseFlags []string) string {
	all := make([]string, 0, len(baseFlags)+len(t.Flags))
	all = append(all, baseFlags...)
	all = append(all, t.Flags...)
	return strings.Join(all, " ") + " -frandom-seed=nativert:<name> -ffile-prefix-map=<dir>=."
}

func sourcesSHA256(nativertDir string, headers, units []string) (string, error) {
	h := sha256.New()
	all := make([]string, 0, len(headers)+len(units))
	all = append(all, headers...)
	all = append(all, units...)
	for _, name := range all {
		bs, err := os.ReadFile(filepath.Join(nativertDir, name))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(bs))
		h.Write(bs)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// compileUnits builds spec's freestanding units with the target's C
// compiler and returns one relocatable object per unit, in link order.
func compileUnits(nativertDir string, spec freestandingSpec, t prebuiltTarget) ([][]byte, error) {
	if t.MacOnly && !macBuildHost() {
		return nil, fmt.Errorf("%s can only be built on a darwin/arm64 Mac (this host is %s/%s)", t.Name, runtime.GOOS, runtime.GOARCH)
	}
	units := targetUnits(t, spec)
	cc, err := lookTool(t.CC)
	if err != nil {
		return nil, fmt.Errorf("%s needs %s on the PATH", t.Name, t.CC)
	}
	tmp, err := os.MkdirTemp("", "nativert-prebuilt-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for _, name := range spec.Headers {
		bs, err := os.ReadFile(filepath.Join(nativertDir, name))
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), bs, 0o600); err != nil {
			return nil, err
		}
	}
	objs := make([][]byte, 0, len(units))
	for _, name := range units {
		bs, err := os.ReadFile(filepath.Join(nativertDir, name))
		if err != nil {
			return nil, err
		}
		srcPath := filepath.Join(tmp, name)
		if err := os.WriteFile(srcPath, bs, 0o600); err != nil {
			return nil, err
		}
		objPath := filepath.Join(tmp, strings.TrimSuffix(name, ".c")+".o")
		args := append(pinnedFlags(t, spec.Flags, name, tmp), "-c", "-o", objPath, srcPath)
		cmd := exec.Command(cc, args...)
		cmd.Env = []string{"PATH=" + toolPATH, "LC_ALL=C"}
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("%s %s: %v\n%s", t.CC, name, err, out)
		}
		obj, err := os.ReadFile(objPath)
		if err != nil {
			return nil, err
		}
		if t.MachO {
			if len(obj) < 32 {
				return nil, fmt.Errorf("%s: output is shorter than a Mach-O 64 header", name)
			}
			if magic := binary.LittleEndian.Uint32(obj[0:4]); magic != 0xfeedfacf {
				return nil, fmt.Errorf("%s: output is not a Mach-O 64 object (magic %#x)", name, magic)
			}
			if cpu := binary.LittleEndian.Uint32(obj[4:8]); cpu != t.CPUType {
				return nil, fmt.Errorf("%s: cputype is %#x, but %s objects are %#x", name, cpu, t.Name, t.CPUType)
			}
			if ft := binary.LittleEndian.Uint32(obj[12:16]); ft != 1 {
				return nil, fmt.Errorf("%s: Mach-O filetype is %d, but %s objects are MH_OBJECT (1)", name, ft, t.Name)
			}
		} else {
			if len(obj) < 64 || !bytes.Equal(obj[:4], []byte{0x7f, 'E', 'L', 'F'}) {
				return nil, fmt.Errorf("%s: output is not an ELF object", name)
			}
			if machine := binary.LittleEndian.Uint16(obj[18:20]); machine != t.Machine {
				return nil, fmt.Errorf("%s: e_machine is %d, but %s objects are %d", name, machine, t.Name, t.Machine)
			}
		}
		objs = append(objs, obj)
	}
	return objs, nil
}

// unitFuncName is the Ergo function a unit's hex object is stored in:
// prebuiltObjErgoSys for the first table, prebuiltArm64ObjErgoSys for the
// second, so two tables in one package never declare the same function.
func unitFuncName(prefix, cFile string) string {
	base := strings.TrimSuffix(cFile, ".c")
	parts := strings.Split(base, "_")
	var b strings.Builder
	b.WriteString(prefix)
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

func renderWithSpec(nativertDir string, spec freestandingSpec, t prebuiltTarget) ([]byte, error) {
	units := targetUnits(t, spec)
	srcHash, err := sourcesSHA256(nativertDir, spec.Headers, units)
	if err != nil {
		return nil, err
	}
	objs, err := compileUnits(nativertDir, spec, t)
	if err != nil {
		return nil, err
	}
	regen := "go run ./scripts/nativert-prebuilt"
	if !t.Shared {
		regen += " -target " + t.Name
	}
	var b bytes.Buffer
	b.WriteString("// Code generated by scripts/nativert-prebuilt; DO NOT EDIT.\n")
	b.WriteString("//\n")
	fmt.Fprintf(&b, "// Precompiled deterministic %s %s freestanding runtime objects\n", t.Name, t.format())
	b.WriteString("// stored as hex string literals (lowered directly to .rodata OStr in nb2\n")
	b.WriteString("// without requiring embed.File lowering). Regenerate with:\n")
	b.WriteString("//\n")
	fmt.Fprintf(&b, "//\t%s\n\n", regen)
	if t.Shared {
		fmt.Fprintf(&b, "// PrebuiltSourcesSHA256 is the SHA-256 of Headers() and Freestanding() C sources.\n")
		fmt.Fprintf(&b, "let PrebuiltSourcesSHA256 = %q\n\n", srcHash)
		fmt.Fprintf(&b, "// PrebuiltFlags is the pinned compiler flag line used to build each unit.\n")
		fmt.Fprintf(&b, "let PrebuiltFlags = %q\n\n", flagsLine(t, spec.Flags))
	} else if t.DigestName != "" {
		fmt.Fprintf(&b, "// %s is the SHA-256 of the headers and the declared %s C sources this table was built from; -check on a host that cannot build it compares only this digest.\n", t.DigestName, t.Name)
		fmt.Fprintf(&b, "let %s = %q\n\n", t.DigestName, srcHash)
	}
	if t.CompilerLet != "" {
		fmt.Fprintf(&b, "// %s is the first line of --version of the compiler that built this table (nativertPinnedCompilers in nativert.ergo); no other compiler writes or checks it.\n", t.CompilerLet)
		fmt.Fprintf(&b, "let %s = %q\n\n", t.CompilerLet, spec.Compilers[t.Name])
	}
	fmt.Fprintf(&b, "// %s are the freestanding C unit names in link order.\n", t.NamesFunc)
	fmt.Fprintf(&b, "func %s() []string {\n", t.NamesFunc)
	b.WriteString("\t[]string{\n")
	for _, name := range units {
		fmt.Fprintf(&b, "\t\t%q,\n", name)
	}
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// %s returns the deterministic precompiled %s %s\n", t.ObjsFunc, t.Name, t.format())
	if t.MacOnly {
		b.WriteString("// objects for the declared darwin/arm64 units, one relocatable .o unit per C file so objfmt's\n")
	} else {
		b.WriteString("// objects for Freestanding(), one relocatable .o unit per C file so objfmt's\n")
	}
	b.WriteString("// archive rule drops unreached units.\n")
	fmt.Fprintf(&b, "func %s() [][]byte {\n", t.ObjsFunc)
	b.WriteString("\t[][]byte{\n")
	for _, name := range units {
		fmt.Fprintf(&b, "\t\tdecodePrebuiltHex(%s()),\n", unitFuncName(t.ObjPrefix, name))
	}
	b.WriteString("\t}\n")
	if t.Shared {
		b.WriteString("}\n\n")
		b.WriteString("func decodePrebuiltNibble(c byte) byte {\n")
		b.WriteString("\tif c >= byte(48) && c <= byte(57) {\n")
		b.WriteString("\t\treturn c - byte(48)\n")
		b.WriteString("\t}\n")
		b.WriteString("\tif c >= byte(97) && c <= byte(102) {\n")
		b.WriteString("\t\treturn c - byte(97) + byte(10)\n")
		b.WriteString("\t}\n")
		b.WriteString("\tif c >= byte(65) && c <= byte(70) {\n")
		b.WriteString("\t\treturn c - byte(65) + byte(10)\n")
		b.WriteString("\t}\n")
		b.WriteString("\tbyte(0)\n")
		b.WriteString("}\n\n")
		b.WriteString("func decodePrebuiltHex(s string) []byte {\n")
		b.WriteString("\tlet n = s.Len() / 2\n")
		b.WriteString("\tlet mut out = []byte{}\n")
		b.WriteString("\tlet mut i = 0\n")
		b.WriteString("\tfor i < n {\n")
		b.WriteString("\t\tlet hi = decodePrebuiltNibble(s[i*2])\n")
		b.WriteString("\t\tlet lo = decodePrebuiltNibble(s[i*2+1])\n")
		b.WriteString("\t\tout = out.Append(hi*byte(16) + lo)\n")
		b.WriteString("\t\ti = i + 1\n")
		b.WriteString("\t}\n")
		b.WriteString("\tout\n")
		b.WriteString("}\n")
	} else {
		b.WriteString("}\n")
	}
	for i, name := range units {
		sum := sha256.Sum256(objs[i])
		fmt.Fprintf(&b, "\n// %s (%d bytes, sha256 %s)\n", name, len(objs[i]), hex.EncodeToString(sum[:]))
		fmt.Fprintf(&b, "func %s() string { %q }\n", unitFuncName(t.ObjPrefix, name), hex.EncodeToString(objs[i]))
	}
	return b.Bytes(), nil
}

// renderLive is a Mac-only table's live file: the SHA-256 of the headers
// and the declared sources on disk now (the digest the table records when
// it is built), and FreshFunc comparing the two. Any host writes it.
func renderLive(nativertDir string, spec freestandingSpec, t prebuiltTarget) ([]byte, error) {
	liveHash, err := sourcesSHA256(nativertDir, spec.Headers, targetUnits(t, spec))
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("// Code generated by scripts/nativert-prebuilt; DO NOT EDIT.\n")
	b.WriteString("//\n")
	fmt.Fprintf(&b, "// The live SHA-256 of the headers and the declared %s C sources,\n", t.Name)
	b.WriteString("// written on every host (pure hashing). Regenerate with:\n")
	b.WriteString("//\n")
	b.WriteString("//\tgo run ./scripts/nativert-prebuilt\n\n")
	fmt.Fprintf(&b, "// %s is the SHA-256 of the headers and the declared %s C sources on disk.\n", t.LiveName, t.Name)
	fmt.Fprintf(&b, "let %s = %q\n\n", t.LiveName, liveHash)
	fmt.Fprintf(&b, "// %s reports whether the %s table was built from the sources on disk (its recorded digest equals the live one); a %s build refuses a stale table.\n", t.FreshFunc, t.Name, t.Name)
	fmt.Fprintf(&b, "func %s() bool { %s == %s }\n", t.FreshFunc, t.DigestName, t.LiveName)
	return b.Bytes(), nil
}

// recordedDigest is the declared-sources SHA-256 a Mac-only table records.
func recordedDigest(table []byte, t prebuiltTarget) (string, bool) {
	m := regexp.MustCompile("let " + regexp.QuoteMeta(t.DigestName) + " = \"([0-9a-f]{64})\"").FindSubmatch(table)
	if m == nil {
		return "", false
	}
	return string(m[1]), true
}

// checkPrebuilt is nil when the table at prebuiltPath is what this host
// would write. A Linux table is checked only under its pinned compiler:
// under another the result is a note naming both ("not checked here"),
// since another compiler writes other bytes (ruling 44's rule: a table only
// one host can rebuild is never a red on another). For a Mac-only table it
// also checks the live file beside it
// (strict on every host) and, off a Mac, returns a stale table as a note
// rather than an error: only a Mac can rebuild it, and a darwin build
// refuses it (ruling 44).
func checkPrebuilt(nativertDir, prebuiltPath string, t prebuiltTarget) (string, error) {
	spec, err := loadSpec(nativertDir)
	if err != nil {
		return "", err
	}
	pinned, found, same, err := compilerHere(t, spec)
	if err != nil {
		return "", err
	}
	if !same {
		return fmt.Sprintf("%s: built by %s; this host has %s: not checked here", t.Name, pinned, found), nil
	}
	have, err := os.ReadFile(filepath.FromSlash(prebuiltPath))
	if err != nil {
		return "", fmt.Errorf("%s is missing or unreadable (%v): run go run ./scripts/nativert-prebuilt", prebuiltPath, err)
	}
	haveNames, err := extractStringSlice(string(have), "func "+t.NamesFunc+"() []string")
	if err != nil {
		return "", fmt.Errorf("%s: %w: run go run ./scripts/nativert-prebuilt", prebuiltPath, err)
	}
	units := targetUnits(t, spec)
	if strings.Join(haveNames, ",") != strings.Join(units, ",") {
		want := "Freestanding() in nativert.ergo"
		if t.MacOnly {
			want = "the declared darwin/arm64 list in scripts/nativert-prebuilt"
		}
		return "", fmt.Errorf("%s unit list differs from %s (prebuilt=%v, want=%v): run go run ./scripts/nativert-prebuilt", prebuiltPath, want, haveNames, units)
	}
	if t.MacOnly {
		livePath := filepath.Join(filepath.Dir(prebuiltPath), filepath.Base(filepath.FromSlash(t.LivePath)))
		haveLive, err := os.ReadFile(livePath)
		if err != nil {
			return "", fmt.Errorf("%s is missing or unreadable (%v): run go run ./scripts/nativert-prebuilt", livePath, err)
		}
		wantLive, err := renderLive(nativertDir, spec, t)
		if err != nil {
			return "", err
		}
		if !bytes.Equal(haveLive, wantLive) {
			return "", fmt.Errorf("%s does not hold the live SHA-256 of the declared %s sources: run go run ./scripts/nativert-prebuilt", livePath, t.Name)
		}
		if !macBuildHost() {
			recorded, ok := recordedDigest(have, t)
			if !ok {
				return "", fmt.Errorf("%s records no well-formed %s: run go run ./scripts/nativert-prebuilt -target %s on a darwin/arm64 Mac", prebuiltPath, t.DigestName, t.Name)
			}
			liveHash, err := sourcesSHA256(nativertDir, spec.Headers, units)
			if err != nil {
				return "", err
			}
			if recorded != liveHash {
				return fmt.Sprintf("stale %s: recorded %s, live %s: %s builds are refused until a Mac rebuilds the table (go run ./scripts/nativert-prebuilt -target %s)", t.Name, recorded, liveHash, t.Name, t.Name), nil
			}
			return "", nil
		}
	}
	if t.Shared {
		wantFlagsLine := fmt.Sprintf("let PrebuiltFlags = %q", flagsLine(t, spec.Flags))
		if !strings.Contains(string(have), wantFlagsLine) {
			return "", fmt.Errorf("%s flags differ from FreestandingFlags() in nativert.ergo: run go run ./scripts/nativert-prebuilt", prebuiltPath)
		}
		wantHash, err := sourcesSHA256(nativertDir, spec.Headers, units)
		if err != nil {
			return "", err
		}
		wantHashLine := fmt.Sprintf("let PrebuiltSourcesSHA256 = %q", wantHash)
		if !strings.Contains(string(have), wantHashLine) {
			return "", fmt.Errorf("%s sources SHA-256 differs from Headers()+Freestanding() on disk: run go run ./scripts/nativert-prebuilt", prebuiltPath)
		}
	}
	want, err := renderWithSpec(nativertDir, spec, t)
	if err != nil {
		return "", err
	}
	if !bytes.Equal(have, want) {
		return "", fmt.Errorf("%s is stale: run go run ./scripts/nativert-prebuilt", prebuiltPath)
	}
	return "", nil
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "nativert-prebuilt: %v\n", err)
	os.Exit(1)
}

func main() {
	check := flag.Bool("check", false, "exit 1 when a prebuilt table is stale or differs from Freestanding()")
	sel := flag.String("target", "", "the table to write or check: linux/amd64, linux/arm64 or darwin/arm64 (default: every table this host can build)")
	flag.Parse()
	ts, err := selectTargets(*sel)
	if err != nil {
		fail(err)
	}
	if *check {
		for _, t := range ts {
			note, err := checkPrebuilt(nativertDir, filepath.FromSlash(t.OutPath), t)
			if err != nil {
				fail(err)
			}
			if note != "" {
				fmt.Printf("nativert-prebuilt: %s\n", note)
			}
		}
		return
	}
	for _, t := range ts {
		if t.MacOnly {
			if err := writeLive(t); err != nil {
				fail(err)
			}
		}
		if t.MacOnly && !macBuildHost() {
			if *sel == t.Name {
				fail(fmt.Errorf("%s can only be built on a darwin/arm64 Mac (this host is %s/%s)", t.Name, runtime.GOOS, runtime.GOARCH))
			}
			fmt.Fprintf(os.Stderr, "nativert-prebuilt: skipping %s: built only on a darwin/arm64 Mac\n", t.Name)
			continue
		}
		spec, err := loadSpec(nativertDir)
		if err != nil {
			fail(err)
		}
		pinned, found, same, err := compilerHere(t, spec)
		if err != nil {
			fail(err)
		}
		if !same {
			fail(fmt.Errorf("%s tables are built by %s; this host has %s: not written", t.Name, pinned, found))
		}
		want, err := renderWithSpec(nativertDir, spec, t)
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(filepath.FromSlash(t.OutPath), want, 0o644); err != nil {
			fail(fmt.Errorf("write %s: %v", t.OutPath, err))
		}
	}
}

// writeLive writes a Mac-only table's live file, on any host.
func writeLive(t prebuiltTarget) error {
	spec, err := loadSpec(nativertDir)
	if err != nil {
		return err
	}
	live, err := renderLive(nativertDir, spec, t)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.FromSlash(t.LivePath), live, 0o644); err != nil {
		return fmt.Errorf("write %s: %v", t.LivePath, err)
	}
	return nil
}
