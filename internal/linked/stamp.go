package linked

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// StampFile is the stamp `go run ./scripts/linked` writes after the
// generation, by path from the repository root: the generator's digest
// (GeneratorDigest) on its first line, then one line "<sha256> <path>" per
// file the generation wrote. It makes the check of the generated files
// cheap (Fresh): while the generator's digest still holds, the checked-in
// files are a generation of this generator, fresh when their bytes hash as
// listed, and nothing regenerates.
const StampFile = "internal/linked/generated.sum"

// GeneratorDigest is the digest of the generation's inputs but the Ergo
// sources it pins (Lags): the Go version, go.mod, the source files (Go,
// assembly and embedded files) of every module package the generator's
// import closure holds, which includes the stage0 checker and lowering, and
// every file under each linked module kept in internal/linked
// (internal/linked/<name>/ergo). The checked-in generation is the pinned
// stage0 (docs/specs/stage0-bump.md): an edit of compiler/** or std/**
// Ergo leaves it valid and the digest unchanged; a stage0 bump regenerates
// it from the tree. Any other input change changes the digest, so a
// generator edit without a regeneration is a miss, never a wrong verdict.
func GeneratorDigest(root string) (string, error) {
	files, err := generatorInputs(root)
	if err != nil {
		return "", err
	}
	return digestOf(root, files, os.ReadFile)
}

// generatorInputs are the generation's inputs, Lags or not, by absolute
// path, sorted.
func generatorInputs(root string) ([]string, error) {
	cmd := exec.Command("go", "list", "-deps", "-f",
		`{{if not .Standard}}{{.Dir}}{{range .GoFiles}} {{.}}{{end}}{{range .CgoFiles}} {{.}}{{end}}{{range .SFiles}} {{.}}{{end}}{{range .EmbedFiles}} {{.}}{{end}}{{end}}`,
		Module+"/internal/linked")
	cmd.Dir = root
	// The closure of the one target, on every host: a host's own GOOS
	// would select its own platform files, so a stamp written on linux
	// would never vouch on darwin. Cgo stays on as it is for a native
	// linux build (a cross GOOS turns it off by default).
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list the generator's closure: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	var files []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		for _, f := range fields[1:] {
			files = append(files, filepath.Join(fields[0], f))
		}
	}
	files = append(files, filepath.Join(root, "go.mod"))
	for _, p := range Packages {
		// Its Ergo module: internal/linked/<name>/ergo, or its Source
		// (the self-hosted compiler's module, compiler/, which Lags).
		dir := filepath.Join(root, filepath.FromSlash(p.ModuleDir()))
		err := filepath.WalkDir(dir, func(f string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type().IsRegular() {
				files = append(files, f)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(files)
	return files, nil
}

// GeneratorInputs is generatorInputs for callers outside the package: the
// lander's mode gate asks the generator what it reads rather than keeping a
// second list of the .ergo and C sources it walks.
func GeneratorInputs(root string) ([]string, error) { return generatorInputs(root) }

// digestOf is the digest of files (absolute paths, sorted) but those that
// Lags, their bytes read by read.
func digestOf(root string, files []string, read func(string) ([]byte, error)) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "%s\n", runtime.Version())
	for _, f := range files {
		rel, err := filepath.Rel(root, f)
		if err != nil {
			return "", err
		}
		rel = filepath.ToSlash(rel)
		if Lags(rel) {
			continue
		}
		data, err := read(f)
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(h, "%s %s\n", hex.EncodeToString(sum[:]), rel)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Lags says whether rel, a path from the repository root, is an input the
// checked-in generation may lag: the compiler's module (every file under
// compiler/, which no Go package of the generator holds), std's Ergo
// sources (any file under std/ but its Go and assembly source, which the
// generator compiles), or the std snapshot derived from std
// (internal/stage0front's std.snap and the digest stdsnap_gen.go records
// of it). The generation read them at the pinned commit; a stage0 bump
// reads them at the tree's.
func Lags(rel string) bool {
	switch {
	case rel == "internal/stage0front/stdsnap/std.snap", rel == "internal/stage0front/stdsnap_gen.go":
		return true
	case strings.HasPrefix(rel, "compiler/"):
		return true
	case strings.HasPrefix(rel, "std/"):
		return !strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, ".s")
	}
	return false
}

// Stamp is StampFile's content for a generation with the generator's
// digest inputs that wrote files.
func Stamp(inputs string, files map[string][]byte) []byte {
	var b bytes.Buffer
	b.WriteString(inputs + "\n")
	for _, rel := range Sorted(files) {
		sum := sha256.Sum256(files[rel])
		fmt.Fprintf(&b, "%s %s\n", hex.EncodeToString(sum[:]), rel)
	}
	return b.Bytes()
}

// Fresh says whether the stamp vouches for the checked-in generated files:
// its inputs digest is inputs, and each file it lists reads (read, by path
// from the repository root) with the bytes it hashed. On false the caller
// regenerates and compares (TestLinkedGoIsFresh): a false is a miss, not
// a stale verdict.
func Fresh(stamp []byte, inputs string, read func(rel string) ([]byte, error)) bool {
	lines := strings.Split(strings.TrimSuffix(string(stamp), "\n"), "\n")
	if len(lines) < 2 || lines[0] != inputs {
		return false
	}
	for _, line := range lines[1:] {
		want, rel, ok := strings.Cut(line, " ")
		if !ok || path.Clean(rel) != rel {
			return false
		}
		data, err := read(rel)
		if err != nil {
			return false
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != want {
			return false
		}
	}
	return true
}
