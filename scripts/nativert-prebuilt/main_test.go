package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testinputs"
)

// TestMain runs the tests under observation, so the files and variables
// any process they start reads are inputs of Go's test cache.
func TestMain(m *testing.M) { os.Exit(testinputs.Main(m)) }

func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..")
}

func targetNamed(t *testing.T, name string) prebuiltTarget {
	t.Helper()
	for _, tg := range targets {
		if tg.Name == name {
			return tg
		}
	}
	t.Fatalf("no target %q", name)
	return prebuiltTarget{}
}

// TestPrebuiltMatchesSourcesAndHeaders checks, for each generated table, that:
//  1. loadSpec reads Headers(), Freestanding(), and FreestandingFlags() from nativert.ergo,
//  2. the table's unit names match its declared list (live Freestanding()
//     for the Linux tables, darwinUnitList for darwin/arm64) and, for the
//     shared table, PrebuiltSourcesSHA256 matches the live C/header bytes
//     (for darwin/arm64, its own recorded digest matches its declared
//     sources),
//  3. every encoded unit decodes to a valid relocatable object of the
//     table's format (ELF64 e_machine, or Mach-O 64 arm64 MH_OBJECT), and
//  4. where this host builds the table, recompiling twice in distinct
//     temp directories is byte-for-byte deterministic and checkPrebuilt
//     succeeds on the checked-in file.
func TestPrebuiltMatchesSourcesAndHeaders(t *testing.T) {
	root := repoRoot(t)
	nvDir := filepath.Join(root, "compiler", "nativert")
	spec, err := loadSpec(nvDir)
	if err != nil {
		t.Fatal(err)
	}

	for _, tg := range targets {
		t.Run(tg.Name, func(t *testing.T) {
			haveBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(tg.OutPath)))
			if err != nil {
				t.Fatalf("read %s: %v", tg.OutPath, err)
			}
			have := string(haveBytes)

			haveNames, err := extractStringSlice(have, "func "+tg.NamesFunc+"() []string")
			if err != nil {
				t.Fatal(err)
			}
			units := targetUnits(tg, spec)
			if strings.Join(haveNames, ",") != strings.Join(units, ",") {
				t.Fatalf("%s mismatch: prebuilt=%v want=%v", tg.NamesFunc, haveNames, units)
			}

			if tg.DigestName != "" {
				liveHash, err := sourcesSHA256(nvDir, spec.Headers, units)
				if err != nil {
					t.Fatal(err)
				}
				hashRe := regexp.MustCompile("let " + regexp.QuoteMeta(tg.DigestName) + " = \"([0-9a-f]{64})\"")
				hm := hashRe.FindStringSubmatch(have)
				if hm == nil {
					t.Fatalf("missing %s in %s", tg.DigestName, tg.OutPath)
				}
				if hm[1] != liveHash {
					t.Fatalf("%s is stale: recorded sources sha256=%s, live=%s (run: go run ./scripts/nativert-prebuilt -target %s on a Mac)", tg.OutPath, hm[1], liveHash, tg.Name)
				}
			}

			if tg.Shared {
				liveHash, err := sourcesSHA256(nvDir, spec.Headers, units)
				if err != nil {
					t.Fatal(err)
				}
				hashRe := regexp.MustCompile(`let PrebuiltSourcesSHA256 = "([0-9a-f]{64})"`)
				hm := hashRe.FindStringSubmatch(have)
				if hm == nil {
					t.Fatalf("missing PrebuiltSourcesSHA256 in %s", tg.OutPath)
				}
				if hm[1] != liveHash {
					t.Fatalf("%s is stale: checked-in sources sha256=%s, live=%s (run: go run ./scripts/nativert-prebuilt)", tg.OutPath, hm[1], liveHash)
				}
			}

			// Verify every unit's hex decodes to a valid relocatable object
			// of the table's format (ELF64 ET_REL EM_X86_64 62 / EM_AARCH64
			// 183, or Mach-O 64 cputype arm64 MH_OBJECT 1).
			for _, name := range units {
				fn := unitFuncName(tg.ObjPrefix, name)
				re := regexp.MustCompile(`func ` + regexp.QuoteMeta(fn) + `\(\) string \{ "([0-9a-f]+)" \}`)
				m := re.FindStringSubmatch(have)
				if m == nil {
					t.Fatalf("missing %s for %s in %s", fn, name, tg.OutPath)
				}
				raw, err := hex.DecodeString(m[1])
				if err != nil {
					t.Fatalf("%s invalid hex: %v", name, err)
				}
				if tg.MachO {
					if len(raw) < 32 {
						t.Fatalf("%s: shorter than a Mach-O 64 header", name)
					}
					if magic := binary.LittleEndian.Uint32(raw[0:4]); magic != 0xfeedfacf {
						t.Fatalf("%s: Mach-O magic=%#x, want 0xfeedfacf", name, magic)
					}
					if cpu := binary.LittleEndian.Uint32(raw[4:8]); cpu != tg.CPUType {
						t.Fatalf("%s: cputype=%#x, want %#x (%s)", name, cpu, tg.CPUType, tg.Name)
					}
					if ft := binary.LittleEndian.Uint32(raw[12:16]); ft != 1 {
						t.Fatalf("%s: filetype=%d, want 1 (MH_OBJECT)", name, ft)
					}
					continue
				}
				if len(raw) < 64 || !bytes.Equal(raw[:7], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1}) {
					t.Fatalf("%s: not ELF64 little-endian v1", name)
				}
				if et := binary.LittleEndian.Uint16(raw[16:18]); et != 1 {
					t.Fatalf("%s: e_type=%d, want 1 (ET_REL)", name, et)
				}
				if em := binary.LittleEndian.Uint16(raw[18:20]); em != tg.Machine {
					t.Fatalf("%s: e_machine=%d, want %d (%s)", name, em, tg.Machine, tg.Name)
				}
			}
		})
	}

	for _, tg := range targets {
		tg := tg
		t.Run("deterministic/"+tg.Name, func(t *testing.T) {
			if tg.MacOnly {
				if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
					t.Skipf("%s builds only on a darwin/arm64 Mac", tg.Name)
				}
			} else {
				if runtime.GOOS != "linux" {
					t.Skipf("%s builds only on Linux", tg.Name)
				}
				if runtime.GOARCH != "amd64" && tg.CC == "cc" {
					t.Skipf("cc here builds %s, not %s", runtime.GOARCH, tg.Name)
				}
			}
			if _, err := lookTool(tg.CC); err != nil {
				t.Skipf("%s not found", tg.CC)
			}
			objsA, err := compileUnits(nvDir, spec, tg)
			if err != nil {
				t.Fatal(err)
			}
			objsB, err := compileUnits(nvDir, spec, tg)
			if err != nil {
				t.Fatal(err)
			}
			for i, name := range targetUnits(tg, spec) {
				if !bytes.Equal(objsA[i], objsB[i]) {
					t.Fatalf("non-deterministic compile for %s across two temp dirs", name)
				}
			}
			if err := checkPrebuilt(nvDir, filepath.Join(root, filepath.FromSlash(tg.OutPath)), tg); err != nil {
				t.Fatalf("checkPrebuilt failed on checked-in file: %v", err)
			}
		})
	}
}

// TestCheckPrebuiltFailsWhenFreestandingUnitListDrifts proves that -check
// rejects any divergence between nativert.ergo's Freestanding() and
// prebuilt_linux_amd64.ergo's PrebuiltLinuxAmd64Names() (added, removed,
// or reordered unit), and that a missing target compiler is a named error
// rather than a skipped table.
func TestCheckPrebuiltFailsWhenFreestandingUnitListDrifts(t *testing.T) {
	root := repoRoot(t)
	nvDir := filepath.Join(root, "compiler", "nativert")
	nvSrc, err := os.ReadFile(filepath.Join(nvDir, "nativert.ergo"))
	if err != nil {
		t.Fatal(err)
	}
	amd64 := targetNamed(t, "linux/amd64")
	prebuiltPath := filepath.Join(root, filepath.FromSlash(amd64.OutPath))

	cases := []struct {
		name   string
		mutate func(string) string
	}{
		{
			name: "added_unit_in_freestanding",
			mutate: func(s string) string {
				return strings.Replace(s, `Source{Name: "ergo_os.c", Bytes: osC},`, "Source{Name: \"ergo_os.c\", Bytes: osC},\n\t\tSource{Name: \"ergo_extra.c\", Bytes: osC},", 1)
			},
		},
		{
			name: "removed_unit_in_freestanding",
			mutate: func(s string) string {
				return strings.Replace(s, `Source{Name: "ergo_task.c", Bytes: taskC},`, "", 1)
			},
		},
		{
			name: "reordered_units_in_freestanding",
			mutate: func(s string) string {
				return strings.Replace(s,
					"Source{Name: \"ergo_fs.c\", Bytes: fsC},\n\t\tSource{Name: \"ergo_os.c\", Bytes: osC},",
					"Source{Name: \"ergo_os.c\", Bytes: osC},\n\t\tSource{Name: \"ergo_fs.c\", Bytes: fsC},",
					1)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			mutated := tc.mutate(string(nvSrc))
			if mutated == string(nvSrc) {
				t.Fatalf("mutation %s did not change nativert.ergo", tc.name)
			}
			if err := os.WriteFile(filepath.Join(tmp, "nativert.ergo"), []byte(mutated), 0o600); err != nil {
				t.Fatal(err)
			}
			err := checkPrebuilt(tmp, prebuiltPath, amd64)
			if err == nil {
				t.Fatalf("expected checkPrebuilt to fail for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), "unit list differs from Freestanding()") {
				t.Fatalf("unexpected error for %s: %v", tc.name, err)
			}
		})
	}

	t.Run("changed_freestanding_flags", func(t *testing.T) {
		tmp := t.TempDir()
		mutated := strings.Replace(string(nvSrc), `"-O2"`, `"-O3"`, 1)
		if mutated == string(nvSrc) {
			t.Fatal("mutation did not change FreestandingFlags()")
		}
		if err := os.WriteFile(filepath.Join(tmp, "nativert.ergo"), []byte(mutated), 0o600); err != nil {
			t.Fatal(err)
		}
		err := checkPrebuilt(tmp, prebuiltPath, amd64)
		if err == nil || !strings.Contains(err.Error(), "flags differ from FreestandingFlags()") {
			t.Fatalf("expected flags mismatch error, got %v", err)
		}
	})

	t.Run("missing_cross_compiler", func(t *testing.T) {
		spec, err := loadSpec(nvDir)
		if err != nil {
			t.Fatal(err)
		}
		saved := toolPATH
		toolPATH = t.TempDir()
		defer func() { toolPATH = saved }()
		_, err = compileUnits(nvDir, spec, targetNamed(t, "linux/arm64"))
		if err == nil || !strings.Contains(err.Error(), "linux/arm64 needs aarch64-linux-gnu-gcc on the PATH") {
			t.Fatalf("expected a named missing-compiler error, got %v", err)
		}
	})
}

// TestDarwinCheckOffMacIsDigestOnly proves the off-Mac -check contract: on
// a host that cannot build darwin/arm64, checkPrebuilt compares only the
// recorded digest of the declared darwin sources (exit 0 when it matches,
// STALE darwin/arm64 when a source moved), and compileUnits refuses with a
// named error instead of invoking a foreign clang.
func TestDarwinCheckOffMacIsDigestOnly(t *testing.T) {
	root := repoRoot(t)
	nvDir := filepath.Join(root, "compiler", "nativert")
	darwin := targetNamed(t, "darwin/arm64")
	prebuiltPath := filepath.Join(root, filepath.FromSlash(darwin.OutPath))
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		t.Skip("on a Mac the full render check runs (see TestPrebuiltMatchesSourcesAndHeaders/deterministic)")
	}

	if err := checkPrebuilt(nvDir, prebuiltPath, darwin); err != nil {
		t.Fatalf("checkPrebuilt off a Mac failed on the checked-in table: %v", err)
	}

	have, err := os.ReadFile(prebuiltPath)
	if err != nil {
		t.Fatal(err)
	}
	digestRe := regexp.MustCompile("let " + regexp.QuoteMeta(darwin.DigestName) + " = \"([0-9a-f])([0-9a-f]{63})\"")
	m := digestRe.FindSubmatchIndex(have)
	if m == nil {
		t.Fatalf("no %s digest in %s", darwin.DigestName, darwin.OutPath)
	}
	stale := append([]byte(nil), have...)
	flip := byte('0')
	if stale[m[2]] == '0' {
		flip = '1'
	}
	stale[m[2]] = flip
	tmp := t.TempDir()
	stalePath := filepath.Join(tmp, "prebuilt_darwin_arm64.ergo")
	if err := os.WriteFile(stalePath, stale, 0o600); err != nil {
		t.Fatal(err)
	}
	err = checkPrebuilt(nvDir, stalePath, darwin)
	if err == nil || !strings.Contains(err.Error(), "STALE darwin/arm64") {
		t.Fatalf("expected STALE darwin/arm64 for a moved digest, got %v", err)
	}

	spec, err := loadSpec(nvDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compileUnits(nvDir, spec, darwin); err == nil || !strings.Contains(err.Error(), "darwin/arm64 can only be built on a darwin/arm64 Mac") {
		t.Fatalf("expected a named Mac-only build refusal, got %v", err)
	}
}
