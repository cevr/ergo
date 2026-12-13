// Command nativert-prebuilt compiles compiler/nativert's freestanding C
// units to deterministic ELF64 .o objects and writes them as generated hex
// byte tables, one per target in targets:
// compiler/nativert/prebuilt_linux_amd64.ergo and
// compiler/nativert/prebuilt_linux_arm64.ergo. The header list, freestanding
// unit list, and compiler flags are read directly from
// compiler/nativert/nativert.ergo (Headers(), Freestanding(),
// FreestandingFlags()) so the tool and nativert share one source of truth.
// Each table is built by its own target's C compiler (cc for linux/amd64,
// the aarch64-linux-gnu-gcc cross compiler for linux/arm64), so a user's
// build needs no C compiler at all. Run from the repository root:
//
//	go run ./scripts/nativert-prebuilt                      # write both tables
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
	Name      string   // "linux/amd64": the platform the table is built for
	CC        string   // the C compiler that builds it, on toolPATH
	OutPath   string   // the generated file, from the repository root
	Machine   uint16   // the ELF e_machine every object in the table carries
	ObjsFunc  string   // the table's objects, in link order
	NamesFunc string   // the freestanding C unit names, in link order
	ObjPrefix string   // the hex function each unit's object is stored in
	Flags     []string // the compiler flags only this target needs
	Shared    bool     // the table that also declares the shared decode helpers and pinned flags
}

// targets are the prebuilt tables, linux/amd64 first: its file also
// declares decodePrebuiltHex and the pinned flags the other tables read.
var targets = []prebuiltTarget{
	{
		Name:      "linux/amd64",
		CC:        "cc",
		OutPath:   "compiler/nativert/prebuilt_linux_amd64.ergo",
		Machine:   62, // EM_X86_64
		ObjsFunc:  "PrebuiltLinuxAmd64",
		NamesFunc: "PrebuiltLinuxAmd64Names",
		ObjPrefix: "prebuiltObj",
		Shared:    true,
	},
	{
		Name:      "linux/arm64",
		CC:        "aarch64-linux-gnu-gcc",
		OutPath:   "compiler/nativert/prebuilt_linux_arm64.ergo",
		Machine:   183, // EM_AARCH64
		ObjsFunc:  "PrebuiltLinuxArm64",
		NamesFunc: "prebuiltLinuxArm64Names", // unexported: no reader outside compiler/nativert yet
		ObjPrefix: "prebuiltArm64Obj",
		// The Makefile's ARM64_FLAGS adds it: outlined atomics call libgcc's
		// __aarch64_* helpers, which a freestanding link has no libgcc to
		// resolve, so the unit's atomics inline.
		Flags: []string{"-mno-outline-atomics"},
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
	return freestandingSpec{
		Headers: headers,
		Units:   units,
		Flags:   flags,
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

func sourcesSHA256(nativertDir string, spec freestandingSpec) (string, error) {
	h := sha256.New()
	all := make([]string, 0, len(spec.Headers)+len(spec.Units))
	all = append(all, spec.Headers...)
	all = append(all, spec.Units...)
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
	objs := make([][]byte, 0, len(spec.Units))
	for _, name := range spec.Units {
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
		if len(obj) < 64 || !bytes.Equal(obj[:4], []byte{0x7f, 'E', 'L', 'F'}) {
			return nil, fmt.Errorf("%s: output is not an ELF object", name)
		}
		if machine := binary.LittleEndian.Uint16(obj[18:20]); machine != t.Machine {
			return nil, fmt.Errorf("%s: e_machine is %d, but %s objects are %d", name, machine, t.Name, t.Machine)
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

// renderTarget reads nativert.ergo's spec and renders target t's table.
func renderTarget(nativertDir string, t prebuiltTarget) ([]byte, error) {
	spec, err := loadSpec(nativertDir)
	if err != nil {
		return nil, err
	}
	return renderWithSpec(nativertDir, spec, t)
}

func renderWithSpec(nativertDir string, spec freestandingSpec, t prebuiltTarget) ([]byte, error) {
	srcHash, err := sourcesSHA256(nativertDir, spec)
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
	fmt.Fprintf(&b, "// Precompiled deterministic %s ELF64 freestanding runtime objects\n", t.Name)
	b.WriteString("// stored as hex string literals (lowered directly to .rodata OStr in nb2\n")
	b.WriteString("// without requiring embed.File lowering). Regenerate with:\n")
	b.WriteString("//\n")
	fmt.Fprintf(&b, "//\t%s\n\n", regen)
	if t.Shared {
		fmt.Fprintf(&b, "// PrebuiltSourcesSHA256 is the SHA-256 of Headers() and Freestanding() C sources.\n")
		fmt.Fprintf(&b, "let PrebuiltSourcesSHA256 = %q\n\n", srcHash)
		fmt.Fprintf(&b, "// PrebuiltFlags is the pinned compiler flag line used to build each unit.\n")
		fmt.Fprintf(&b, "let PrebuiltFlags = %q\n\n", flagsLine(t, spec.Flags))
	}
	fmt.Fprintf(&b, "// %s are the freestanding C unit names in link order.\n", t.NamesFunc)
	fmt.Fprintf(&b, "func %s() []string {\n", t.NamesFunc)
	b.WriteString("\t[]string{\n")
	for _, name := range spec.Units {
		fmt.Fprintf(&b, "\t\t%q,\n", name)
	}
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// %s returns the deterministic precompiled %s ELF64\n", t.ObjsFunc, t.Name)
	b.WriteString("// objects for Freestanding(), one relocatable .o unit per C file so objfmt's\n")
	b.WriteString("// archive rule drops unreached units.\n")
	fmt.Fprintf(&b, "func %s() [][]byte {\n", t.ObjsFunc)
	b.WriteString("\t[][]byte{\n")
	for _, name := range spec.Units {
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
	for i, name := range spec.Units {
		sum := sha256.Sum256(objs[i])
		fmt.Fprintf(&b, "\n// %s (%d bytes, sha256 %s)\n", name, len(objs[i]), hex.EncodeToString(sum[:]))
		fmt.Fprintf(&b, "func %s() string { %q }\n", unitFuncName(t.ObjPrefix, name), hex.EncodeToString(objs[i]))
	}
	return b.Bytes(), nil
}

func checkPrebuilt(nativertDir, prebuiltPath string, t prebuiltTarget) error {
	spec, err := loadSpec(nativertDir)
	if err != nil {
		return err
	}
	have, err := os.ReadFile(filepath.FromSlash(prebuiltPath))
	if err != nil {
		return fmt.Errorf("%s is missing or unreadable (%v): run go run ./scripts/nativert-prebuilt", prebuiltPath, err)
	}
	haveNames, err := extractStringSlice(string(have), "func "+t.NamesFunc+"() []string")
	if err != nil {
		return fmt.Errorf("%s: %w: run go run ./scripts/nativert-prebuilt", prebuiltPath, err)
	}
	if strings.Join(haveNames, ",") != strings.Join(spec.Units, ",") {
		return fmt.Errorf("%s unit list differs from Freestanding() in nativert.ergo (prebuilt=%v, Freestanding()=%v): run go run ./scripts/nativert-prebuilt", prebuiltPath, haveNames, spec.Units)
	}
	if t.Shared {
		wantFlagsLine := fmt.Sprintf("let PrebuiltFlags = %q", flagsLine(t, spec.Flags))
		if !strings.Contains(string(have), wantFlagsLine) {
			return fmt.Errorf("%s flags differ from FreestandingFlags() in nativert.ergo: run go run ./scripts/nativert-prebuilt", prebuiltPath)
		}
		wantHash, err := sourcesSHA256(nativertDir, spec)
		if err != nil {
			return err
		}
		wantHashLine := fmt.Sprintf("let PrebuiltSourcesSHA256 = %q", wantHash)
		if !strings.Contains(string(have), wantHashLine) {
			return fmt.Errorf("%s sources SHA-256 differs from Headers()+Freestanding() on disk: run go run ./scripts/nativert-prebuilt", prebuiltPath)
		}
	}
	want, err := renderWithSpec(nativertDir, spec, t)
	if err != nil {
		return err
	}
	if !bytes.Equal(have, want) {
		return fmt.Errorf("%s is stale: run go run ./scripts/nativert-prebuilt", prebuiltPath)
	}
	return nil
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "nativert-prebuilt: %v\n", err)
	os.Exit(1)
}

func main() {
	check := flag.Bool("check", false, "exit 1 when a prebuilt table is stale or differs from Freestanding()")
	sel := flag.String("target", "", "the table to write or check: linux/amd64 or linux/arm64 (default: both)")
	flag.Parse()
	ts, err := selectTargets(*sel)
	if err != nil {
		fail(err)
	}
	if *check {
		for _, t := range ts {
			if err := checkPrebuilt(nativertDir, filepath.FromSlash(t.OutPath), t); err != nil {
				fail(err)
			}
		}
		return
	}
	for _, t := range ts {
		want, err := renderTarget(nativertDir, t)
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(filepath.FromSlash(t.OutPath), want, 0o644); err != nil {
			fail(fmt.Errorf("write %s: %v", t.OutPath, err))
		}
	}
}
