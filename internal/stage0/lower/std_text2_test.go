package lower

import (
	"strings"
	"testing"
)

// TestStdTextRuns2 is kept only as conformance evidence: its subtests
// effect.string.replace-all, effect.string.lines-with-separators and
// effect.number.parse are named in conformance/effect-cases.json, so the
// test and its registry lines stay until that evidence moves (ruling (d)
// of OFF-GO-STD-STRINGS-STD-TEXT2, under Left). The laws it once restated
// (Cut, Lines, BuilderConcatenates, WriteFromRepeats, BytesRoundTrip,
// TrimLeftRightKeepEnds, IndexAnyFinds, LinesStops) now run in place as
// Ergo laws in std/strings, which kill those rows alone.
// It builds Go because it checks what the built program prints and how it exits: the conformance subtests read its output sections.
func TestStdTextRuns2(t *testing.T) {
	needsBuild(t)
	const program = `import strings
import strconv
import utf8

func parse(s string) string {
	let n = strconv.ParseInt(s, 0, 64) catch {
	case strconv.Malformed as m:
		return "malformed \(m.Text)"
	case strconv.OutOfRange as o:
		return "too big \(o.Text)"
	}
	"int \(n)"
}

func float(s string) string {
	let f = strconv.ParseFloat(s) catch {
	case strconv.Malformed:
		return "malformed"
	case strconv.OutOfRange:
		return "too big"
	}
	strconv.FormatFloat(f, 'g', -1)
}

func boolean(s string) string {
	let b = strconv.ParseBool(s) catch {
	case strconv.Malformed:
		return "malformed"
	}
	strconv.FormatBool(b)
}

func unquote(s string) string {
	let u = strconv.Unquote(s) catch {
	case strconv.Malformed:
		return "malformed"
	}
	"[\(u)]"
}

func atoi(s string) string {
	let n = strconv.Atoi(s) catch {
	case strconv.Malformed:
		return "malformed"
	case strconv.OutOfRange:
		return "out of range"
	}
	"\(n)"
}

func main() needs Console {
	Console.Println(strings.ReplaceAll("a-b-c", "-", "+"))
	Console.Println("\(strings.LastIndex("go gopher", "go")) \(strings.LastIndex("go", "x"))")
	Console.Println("\(strings.Count("cheese", "e")) \(strings.Count("five", ""))")
	Console.Println(strings.Join(strings.SplitN("a,b,c,d", ",", 2), "|"))
	Console.Println("\(len(strings.SplitN("a,b", ",", 0)))")
	Console.Println("\(strings.EqualFold("Go", "GO")) \(strings.EqualFold("Go", "Gx"))")
	Console.Println("\(strings.ContainsRune("abc", 'b')) \(strings.ContainsRune("abc", 'é'))")
	for line in strings.Lines("one\ntwo\nthree") {
		Console.Println("<\(strings.TrimSuffix(line, "\n"))>\(strings.HasSuffix(line, "\n"))")
	}
	Console.Println("\(utf8.RuneCount("héllo")) \(utf8.RuneCount("\xff"))")
	Console.Println(parse("0x10"))
	Console.Println(parse("1_000"))
	Console.Println(parse("x"))
	Console.Println(parse("99999999999999999999"))
	Console.Println(float("2.5"))
	Console.Println(float("1e400"))
	Console.Println(float("x"))
	Console.Println(boolean("T"))
	Console.Println(boolean("maybe"))
	Console.Println(unquote("\"a\\tb\""))
	Console.Println(unquote("\"a"))
	Console.Println(atoi("12"))
	Console.Println(atoi("x"))
	Console.Println(atoi("99999999999999999999"))
	Console.Println(strconv.FormatFloat(1.5, 'e', 2))
	// The upstream cases of conformance/effect-cases.json at 460272d3,
	// each after a line "== <case id>": String.test.ts:454 replaceAll,
	// :554 linesWithSeparators, and Number.test.ts:430 parse (Ergo
	// differs: no trimming, a typed failure).
	Console.Println("== effect.string.replace-all")
	Console.Println(strings.ReplaceAll("ababb", "b", "c"))
	Console.Println("== effect.string.lines-with-separators")
	for text in []string{"hello\nworld\n", "a\r\nb\r\n", "hello", ""} {
		let mut parts = []string{}
		for line in strings.Lines(text) {
			parts = parts.Append(strconv.Quote(line))
		}
		Console.Println("[\(strings.Join(parts, " "))]")
	}
	Console.Println("== effect.number.parse")
	for text in []string{"42", "3.14", " 42 ", "NaN", "Infinity", "-Infinity", "", "   ", "not a number"} {
		Console.Println(float(text))
	}
}
`
	const want = "a+b+c\n3 -1\n3 5\na|b,c,d\n0\ntrue false\ntrue false\n<one>true\n<two>true\n<three>false\n5 1\nint 16\nint 1000\nmalformed x\ntoo big 99999999999999999999\n2.5\ntoo big\nmalformed\ntrue\nmalformed\n[a\tb]\nmalformed\n12\nmalformed\nout of range\n1.50e+00\n"

	run := mustLower(t, "text2", program)
	exes := buildAll(t, []*lowered{run}, true)
	if exes == nil {
		return
	}
	stdout, stderr, code := runExe(t, exes["text2"])
	head, sections, _ := strings.Cut(stdout, "== ")
	if code != 0 || head != want {
		t.Errorf("exit %d\nstdout %q\nwant   %q\nstderr %s", code, head, want, firstLines(stderr, 10))
	}
	// The conformance cases, each a subtest named after its case id in
	// conformance/effect-cases.json (compiler/conformance: a row's evidence
	// test runs the subtest of its case).
	t.Run("effect.string.replace-all", func(t *testing.T) {
		caseOutput(t, sections, "acacc\n")
	})
	t.Run("effect.string.lines-with-separators", func(t *testing.T) {
		caseOutput(t, sections, `["hello\n" "world\n"]`+"\n"+`["a\r\n" "b\r\n"]`+"\n"+`["hello"]`+"\n[]\n")
	})
	t.Run("effect.number.parse", func(t *testing.T) {
		caseOutput(t, sections, "42\n3.14\nmalformed\nNaN\n+Inf\n-Inf\nmalformed\nmalformed\nmalformed\n")
	})
}

// caseOutput checks the output section of the subtest's conformance case:
// in sections, the lines after "== <case id>\n" up to the next "== ".
func caseOutput(t *testing.T, sections, want string) {
	t.Helper()
	id := t.Name()[strings.LastIndexByte(t.Name(), '/')+1:]
	for section := range strings.SplitSeq("== "+sections, "== ") {
		if name, got, ok := strings.Cut(section, "\n"); ok && name == id {
			if got != want {
				t.Errorf("case %s: output %q, want %q", id, got, want)
			}
			return
		}
	}
	t.Errorf("case %s: no output section in %q", id, sections)
}
