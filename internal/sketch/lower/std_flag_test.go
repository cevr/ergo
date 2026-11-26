package lower

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/lawledger"
)

// std flag (std-align S1d; docs/spec/stdlib.md, flag). The reference model
// is Go's flag package, with the owner's two changes (2026-11-06, Q7): a
// flag may follow a positional argument until a bare "--", and help is
// printed to standard output with status 0. flagModel is Go's
// FlagSet.parseOne written out, with a switch for the first change; with
// the switch off it must agree with Go's flag on every generated list, and
// with it on, Ergo's flag.Parse must agree with it.

// flagAlphabet is the tokens of the generated argument lists: each flag
// form, values of each kind, the separators and the bad syntax of Go's
// flag, help, an undeclared flag, and a multi-byte word.
var flagAlphabet = []string{
	"-s", "--s", "-s=", "-s=x", "-n", "-n=0x10", "-n=1_0", "-n=x", "-n=-5", "-n=99999999999999999999",
	"-b", "-b=false", "-b=maybe", "--b=T", "false", "x", "7", "-", "--", "---s", "-=x", "-h", "-help",
	"--help", "-h=1", "-zz", "=", "", "héllo", "-verbose=false", "--count", "-o",
}

// flagLists is n seeded argument lists of 0 to 8 tokens of flagAlphabet.
func flagLists(n int) [][]string {
	r := rand.New(rand.NewPCG(7, 11))
	out := [][]string{{}, {"--", "-s"}, {"x", "-s", "y"}, {"x", "-h"}, {"-s", "--", "z"}}
	for len(out) < n {
		list := make([]string, r.IntN(9))
		for i := range list {
			list[i] = flagAlphabet[r.IntN(len(flagAlphabet))]
		}
		out = append(out, list)
	}
	// Help with a failure before or after it (owner Q7, @effect/cli: help
	// wins): a random list with a help token put in at a random place.
	helps := []string{"-h", "-help", "--help", "-h=1"}
	for range n / 6 {
		list := make([]string, 1+r.IntN(7))
		for i := range list {
			list[i] = flagAlphabet[r.IntN(len(flagAlphabet))]
		}
		at := r.IntN(len(list) + 1)
		list = append(list[:at], append([]string{helps[r.IntN(len(helps))]}, list[at:]...)...)
		out = append(out, list)
	}
	return out
}

// flagKinds is the probe set's flags by name: 's' text, 'n' int, 'b' switch.
var flagKinds = map[string]byte{"s": 's', "n": 'n', "b": 'b', "o": 's', "verbose": 'b', "count": 'n'}

// flagOutcome is the canonical line of a parse, as the probe prints it.
func flagOutcome(s string, n int64, b bool, rest []string) string {
	var out strings.Builder
	out.WriteString("ok s=" + strconv.Quote(s) + " n=" + strconv.FormatInt(n, 10) + " b=" + strconv.FormatBool(b) + " rest=")
	for _, r := range rest {
		out.WriteString(" " + strconv.Quote(r))
	}
	return out.String()
}

// goFlagSet is the probe's set in Go's flag package.
func goFlagSet() (*flag.FlagSet, *string, *int, *bool) {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	s := fs.String("s", "def", "a `text` value")
	n := fs.Int("n", 3, "a number")
	b := fs.Bool("b", false, "a switch")
	fs.String("o", "", "output\nfile")
	fs.Bool("verbose", true, "be loud")
	fs.Int("count", 0, "how many")
	return fs, s, n, b
}

var goFlagError = regexp.MustCompile(`^(?:flag provided but not defined: -(.*)|flag needs an argument: -(.*)|invalid value ".*" for flag -([^:]*): .*|invalid boolean value ".*" for -([^:]*): .*|(bad flag syntax): .*)$`)

// goFlagOutcome is what Go's flag package gives for args.
func goFlagOutcome(args []string) string {
	fs, s, n, b := goFlagSet()
	err := fs.Parse(args)
	if err == nil {
		return flagOutcome(*s, int64(*n), *b, fs.Args())
	}
	if errors.Is(err, flag.ErrHelp) {
		return "help"
	}
	m := goFlagError.FindStringSubmatch(err.Error())
	switch {
	case m == nil:
		return "unmapped " + err.Error()
	case m[1] != "":
		return "fail unknown " + strconv.Quote(m[1])
	case m[2] != "":
		return "fail needs " + strconv.Quote(m[2])
	case m[3] != "":
		return "fail invalid " + strconv.Quote(m[3])
	case m[4] != "":
		return "fail invalid " + strconv.Quote(m[4])
	default:
		return "fail invalid " + strconv.Quote("")
	}
}

// modelHelp is @effect/cli's help rule over the probe set: an undeclared
// -h or -help (also --help, -h=x) anywhere before "--", and not the value
// of a flag that takes one, asks for help, whatever else the list holds
// (Command.runWith takes its global --help from every argument before it
// reports a parse error).
func modelHelp(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return false
		}
		if len(a) < 2 || a[0] != '-' {
			continue
		}
		name := strings.TrimPrefix(a[1:], "-")
		if a[1] != '-' {
			name = a[1:]
		}
		eq := strings.IndexByte(name, '=')
		if eq > 0 {
			name = name[:eq]
		}
		kind, ok := flagKinds[name]
		switch {
		case !ok && (name == "h" || name == "help"):
			return true
		case ok && kind != 'b' && eq <= 0:
			i++
		}
	}
	return false
}

// flagModel is Go's FlagSet.parseOne loop over the probe set. With
// interleave, it is the owner's Q7 model (@effect/cli): a positional
// argument does not end the flags, only "--" does, and a request for help
// wins over every other failure (modelHelp).
func flagModel(args []string, interleave bool) string {
	if interleave && modelHelp(args) {
		return "help"
	}
	return flagLoop(args, interleave)
}

// flagLoop is Go's parseOne loop: a failure ends it at once, help too.
func flagLoop(args []string, interleave bool) string {
	s, n, b := "def", int64(3), false
	var rest []string
	open := true
	for i := 0; i < len(args); {
		a := args[i]
		i++
		if !open || len(a) < 2 || a[0] != '-' {
			if open && !interleave {
				return flagOutcome(s, n, b, append(rest, args[i-1:]...))
			}
			rest = append(rest, a)
			continue
		}
		if a == "--" {
			open = false
			continue
		}
		name := a[1:]
		if name[0] == '-' {
			name = name[1:]
		}
		if name == "" || name[0] == '-' || name[0] == '=' {
			return "fail invalid " + strconv.Quote("")
		}
		value, hasValue := "", false
		if eq := strings.IndexByte(name, '='); eq > 0 {
			name, value, hasValue = name[:eq], name[eq+1:], true
		}
		kind, ok := flagKinds[name]
		if !ok {
			if name == "h" || name == "help" {
				return "help"
			}
			return "fail unknown " + strconv.Quote(name)
		}
		if kind == 'b' {
			v := true
			if hasValue {
				var err error
				if v, err = strconv.ParseBool(value); err != nil {
					return "fail invalid " + strconv.Quote(name)
				}
			}
			if name == "b" {
				b = v
			}
			continue
		}
		if !hasValue {
			if i >= len(args) {
				return "fail needs " + strconv.Quote(name)
			}
			value = args[i]
			i++
		}
		switch {
		case kind == 'n':
			v, err := strconv.ParseInt(value, 0, 64)
			if err != nil {
				return "fail invalid " + strconv.Quote(name)
			}
			if name == "n" {
				n = v
			}
		case name == "s":
			s = value
		}
	}
	return flagOutcome(s, n, b, rest)
}

// flagProbe builds testdata/flagprobe, runs it on lists, and returns its
// help text and one outcome per list.
//
// It builds Go because the laws run in the built test binary (ergo test),
// the only place a law runs.
func flagProbe(t *testing.T, lists [][]string) (string, []string) {
	t.Helper()
	src, err := os.ReadFile("testdata/flagprobe/main.ergo")
	if err != nil {
		t.Fatal(err)
	}
	exes := buildAll(t, []*lowered{mustLower(t, "flagprobe", string(src))}, true)
	if exes == nil {
		t.FailNow()
	}
	var in strings.Builder
	for _, l := range lists {
		in.WriteString(strconv.Itoa(len(l)))
		for _, a := range l {
			in.WriteString("\x1f" + a)
		}
		in.WriteString("\n")
	}
	stdout, stderr, code := runExeInput(t, exes["flagprobe"], in.String())
	help, cases, ok := strings.Cut(stdout, "--cases--\n")
	if code != 0 || !ok {
		t.Fatalf("probe: exit %d\n%s\n%s", code, firstLines(stdout, 20), firstLines(stderr, 20))
	}
	lines := strings.Split(strings.TrimSuffix(cases, "\n"), "\n")
	if len(lines) != len(lists) {
		t.Fatalf("probe: %d outcomes for %d lists", len(lines), len(lists))
	}
	return help, lines
}

// TestFlagMatchesGo (std-align S1d; stdlib.md, flag): on 3,000 seeded
// argument lists, flagModel without interleaving is Go's flag; Ergo's
// flag.Parse is flagModel with interleaving (owner, Q7); so on every list
// whose flags all come before its first positional argument, Ergo's
// flag.Parse is Go's flag. The flags block of flag.Usage is Go's
// PrintDefaults byte for byte.
func TestFlagMatchesGo(t *testing.T) {
	needsBuild(t)
	lists := flagLists(3000)
	// The upstream case effect.cli.options-interleaved-with-operands
	// (conformance/effect-cases.json; Command.test.ts:1823): flags among
	// the positional arguments, a switch repeated; the positional
	// arguments keep their order. They run in the same probe build.
	upstream := [][]string{{"a", "-b", "b", "-b", "c"}, {"x", "-s", "v", "y", "-n", "5", "z"}, {"-b", "one", "-b=false", "two", "-b"}}
	help, all := flagProbe(t, append(slices.Clone(lists), upstream...))
	got, gotInterleaved := all[:len(lists)], all[len(lists):]
	t.Run("effect.cli.options-interleaved-with-operands", func(t *testing.T) {
		want := []string{
			flagOutcome("def", 3, true, []string{"a", "b", "c"}),
			flagOutcome("v", 5, false, []string{"x", "y", "z"}),
			flagOutcome("def", 3, true, []string{"one", "two"}),
		}
		for i, l := range upstream {
			if gotInterleaved[i] != want[i] {
				t.Errorf("flag.Parse(%q) = %s, want %s", l, gotInterleaved[i], want[i])
			}
		}
	})
	same, helps, interleaved, helpOverFailure := 0, 0, 0, 0
	for i, l := range lists {
		goSays, stop, model := goFlagOutcome(l), flagModel(l, false), flagModel(l, true)
		if stop != goSays {
			t.Errorf("the model is not Go's flag on %q: model %s, Go %s", l, stop, goSays)
		}
		if got[i] != model {
			t.Errorf("flag.Parse(%q) = %s; the model says %s", l, got[i], model)
		}
		if stop == model {
			same++
			if got[i] != goSays {
				t.Errorf("flag.Parse(%q) = %s; Go's flag says %s", l, got[i], goSays)
			}
		} else {
			interleaved++
		}
		if model == "help" {
			helps++
			if strings.HasPrefix(flagLoop(l, true), "fail") {
				helpOverFailure++
			}
		}
	}
	t.Logf("%d lists: %d where Go's flag and the owner's rule agree, %d where they differ (a flag after a positional, or help over a failure), %d help, %d of them help over a failure", len(lists), same, interleaved, helps, helpOverFailure)
	if same < 1000 || interleaved < 300 || helps < 100 || helpOverFailure < 100 {
		t.Errorf("the generator misses the domain: %d same, %d differ, %d help, %d help over a failure", same, interleaved, helps, helpOverFailure)
	}
	fs, _, _, _ := goFlagSet()
	var defaults strings.Builder
	fs.SetOutput(&defaults)
	fs.PrintDefaults()
	want := "Usage of probe:\n" + defaults.String() + "Arguments:\n  rest...\n    \tthe rest\n"
	if help != want {
		t.Errorf("flag.Usage:\n%s\nwant (Go's PrintDefaults, then the arguments):\n%s", help, want)
	}
}

// TestFlagForeignHandle (S1d round 2, M3; spec: "A handle that is not in
// the parsed Set fails NotInSet"): reading Values with a handle of another
// set, or with a handle of another kind or another default under the name
// of one of the set's flags, fails NotInSet naming it, whether or not the
// flag was given. A Set declaring a spelling twice fails Ambiguous before
// help. The set's own handle reads its value.
//
// It builds Go because it checks what the built program prints and what
// mutant flagfloor-doubled-not-checked does to it.
func TestFlagForeignHandle(t *testing.T) {
	needsBuild(t)
	const program = `import flag
import os

let Json = flag.Bool("json", false, "print JSON")

func main() needs Console | Ambient {
	let args = with context { os.Process: os.NewHost() } { os.Process.Args() }
	if args[0] == "doubled" {
		let _ = flag.Parse(flag.Set{Name: "p", Usage: "", Flags: []flag.Flag{Json, flag.String("json", "", "")}, Args: []flag.ArgSpec{}}, []string{"-h"}) catch {
		case flag.Ambiguous as a:
			Console.Println("ambiguous=\(a.Spelling)")
			return
		case _:
			Console.Println("refused")
			return
		}
		Console.Println("parsed")
		return
	}
	let given = if args[1] == "given" { []string{"-json"} } else { []string{} }
	let v = flag.Parse(flag.Set{Name: "p", Usage: "", Flags: []flag.Flag{Json}, Args: []flag.ArgSpec{}}, given) catch {
	case _:
		return
	}
	if args[0] == "own" {
		let b = Json.Get(v) catch {
		case flag.NotInSet as e:
			Console.Println("notinset=\(e.Name)")
			return
		}
		Console.Println("json=\(b)")
	} else if args[0] == "kind" {
		let n = flag.Int("json", 7, "").Get(v) catch {
		case flag.NotInSet as e:
			Console.Println("notinset=\(e.Name)")
			return
		}
		Console.Println("wrongkind=\(n)")
	} else if args[0] == "default" {
		let b = flag.Bool("json", true, "print JSON").Get(v) catch {
		case flag.NotInSet as e:
			Console.Println("notinset=\(e.Name)")
			return
		}
		Console.Println("wrongdefault=\(b)")
	} else if args[0] == "set" {
		let s = flag.String("other", "x", "").Get(v) catch {
		case flag.NotInSet as e:
			Console.Println("notinset=\(e.Name)")
			return
		}
		Console.Println("other=\(s)")
	}
}
`
	exes := buildAll(t, []*lowered{mustLower(t, "flagforeign", program)}, true)
	if exes == nil {
		return
	}
	for _, given := range []string{"absent", "given"} {
		want := map[string]string{"absent": "json=false\n", "given": "json=true\n"}[given]
		if stdout, stderr, code := runExeInput(t, exes["flagforeign"], "", "own", given); code != 0 || stdout != want || stderr != "" {
			t.Errorf("own handle, flag %s: exit %d, stdout %q, stderr %q", given, code, stdout, stderr)
		}
		for _, tc := range []struct {
			kind string
			want string
		}{
			{"kind", "notinset=json\n"},
			{"default", "notinset=json\n"},
			{"set", "notinset=other\n"},
		} {
			stdout, stderr, code := runExeInput(t, exes["flagforeign"], "", tc.kind, given)
			if code != 0 || stdout != tc.want || stderr != "" {
				t.Errorf("%s handle, flag %s: exit %d (want 0), stdout %q (want %q), stderr %q", tc.kind, given, code, stdout, tc.want, firstLines(stderr, 5))
			}
		}
	}
	// A set that declares a spelling twice fails Ambiguous before help
	// (validateFlags; mutant flagfloor-doubled-not-checked).
	if stdout, stderr, code := runExeInput(t, exes["flagforeign"], "", "doubled", "absent"); code != 0 || stdout != "ambiguous=json\n" || stderr != "" {
		t.Errorf("doubled spelling: exit %d (want 0), stdout %q, stderr %q", code, stdout, firstLines(stderr, 5))
	}
}

// flagLawTests restate the laws of std flag (stdlib.md, Std laws; runner
// TestFlagLaws) as property tests over the public API, each named Flag and
// the law's name. The flag arguments are drawn from an alphabet by the
// generated picks, so that the generated lists hold flags.
const flagLawTests = `import flag
import strconv
import strings

let S = flag.String("s", "d", "a text")
let N = flag.Int("n", 0, "a number")
let B = flag.Bool("b", false, "a switch")
let R = flag.RequiredString("r", "a required text")

type Cmd = Listed{} | Shown{}

func set() flag.Set {
	flag.Set{Name: "law", Usage: "", Flags: []flag.Flag{S, N, B}, Args: []flag.ArgSpec{flag.Remaining("rest", "the rest")}}
}

func pick(picks []int, words []string) []string {
	let alphabet = []string{"-s", "--s", "-s=x", "-n", "-n=0x10", "-n=x", "-b", "-b=false", "x", "-", "--", "---s", "-h", "-zz", "=", "", "7"}
	let mut out = []string{}
	for i, p in picks {
		let k = if p < 0 { -(p + 1) } else { p }
		out = out.Append(alphabet[k % len(alphabet)])
		if i < len(words) && k % 3 == 0 {
			out = out.Append(words[i])
		}
	}
	out
}

func listed(v flag.Values) Cmd { Listed }

func shown(v flag.Values) Cmd { Shown }

func commands() []flag.Command[Cmd] {
	[]flag.Command[Cmd]{flag.Command[Cmd]{Name: "list", Usage: "list", Set: set(), Build: listed, Commands: []flag.Command[Cmd]{}}, flag.Command[Cmd]{Name: "show", Usage: "show", Set: set(), Build: shown, Commands: []flag.Command[Cmd]{}}}
}

func nameOf(c Cmd) string {
	match c {
	case Listed:
		"list"
	case Shown:
		"show"
	}
}

let First = flag.Arg("first", "the first")
let Second = flag.OptionalArg("second", "the second")

func argsSet() flag.Set {
	flag.Set{Name: "law", Usage: "", Flags: []flag.Flag{S, N, B}, Args: []flag.ArgSpec{First, Second, flag.Remaining("rest", "the rest")}}
}

func text(o Option[string]) string {
	match o {
	case Some[string] as s:
		"some " + s.Value
	case None:
		"none"
	}
}

// reads is every read of a Values of argsSet, through the handles: the
// round trip's oracle, independent of Render and Equal.
func reads(v flag.Values) []string fails flag.NotInSet {
	[]string{try S.Get(v), strconv.Itoa(try N.Get(v)), strconv.FormatBool(try B.Get(v)), text(First.Get(v)), text(Second.Get(v)), strings.Join(flag.Rest(v), "\x00"), strconv.Itoa(len(flag.Rest(v)))}
}

// roundTrips holds the law for one parsed v: every read of the re-parse
// of Render(v) is the read of v.
func roundTrips(v flag.Values) bool {
	let again = flag.Parse(argsSet(), flag.Render(v)) catch {
	case _:
		return false
	}
	let want = reads(v) catch { case flag.NotInSet: return false }
	let got = reads(again) catch { case flag.NotInSet: return false }
	for i, w in want {
		if got[i] != w {
			return false
		}
	}
	flag.Equal(again, v) && flag.Equal(v, again)
}

test FlagRenderParseRoundTrip(picks []int, words []string, s string, n int, b bool, first string, rest []string) {
	// Generated values in a command line that parses, so every case
	// reaches the law: the reads are the values given.
	let mut args = []string{"-s=" + s, "-n=" + strconv.Itoa(n), "-b=" + strconv.FormatBool(b), "--", first}
	for r in rest {
		args = args.Append(r)
	}
	let v = try flag.Parse(argsSet(), args)
	assert try S.Get(v) == s && try N.Get(v) == n && try B.Get(v) == b && text(First.Get(v)) == "some " + first
	assert roundTrips(v)
	// Lists drawn from the flag alphabet: those that parse.
	let picked = flag.Parse(argsSet(), pick(picks, words)) catch {
	case _:
		return
	}
	assert roundTrips(picked)
}

// EqualSeesEachRead: two results that differ in one flag, one argument or
// the rest are not Equal.
test EqualSeesEachRead(a string, n int) {
	let base = try flag.Parse(argsSet(), []string{"-s=" + a, "-n=" + strconv.Itoa(n), "p", "q", "r"})
	assert flag.Equal(base, try flag.Parse(argsSet(), []string{"-s=" + a, "-n=" + strconv.Itoa(n), "p", "q", "r"}))
	assert !flag.Equal(base, try flag.Parse(argsSet(), []string{"-s=" + a + "x", "-n=" + strconv.Itoa(n), "p", "q", "r"}))
	assert !flag.Equal(base, try flag.Parse(argsSet(), []string{"-s=" + a, "-n=" + strconv.Itoa(n + 1), "p", "q", "r"}))
	assert !flag.Equal(base, try flag.Parse(argsSet(), []string{"-s=" + a, "-n=" + strconv.Itoa(n), "-b", "p", "q", "r"}))
	assert !flag.Equal(base, try flag.Parse(argsSet(), []string{"-s=" + a, "-n=" + strconv.Itoa(n), "p2", "q", "r"}))
	assert !flag.Equal(base, try flag.Parse(argsSet(), []string{"-s=" + a, "-n=" + strconv.Itoa(n), "p", "q2", "r"}))
	assert !flag.Equal(base, try flag.Parse(argsSet(), []string{"-s=" + a, "-n=" + strconv.Itoa(n), "p", "q", "r", "t"}))
	assert !flag.Equal(base, try flag.Parse(argsSet(), []string{"-s=" + a, "-n=" + strconv.Itoa(n), "p"}))
}

test FlagIndependentFlagsCommute(a string, n int) {
	let first = try flag.Parse(set(), []string{"-s=" + a, "-n=" + strconv.Itoa(n)})
	assert flag.Equal(first, try flag.Parse(set(), []string{"-n=" + strconv.Itoa(n), "-s=" + a}))
	assert try S.Get(first) == a && try N.Get(first) == n
}

test FlagLastWins(a string, b string) {
	let v = try flag.Parse(set(), []string{"-s", a, "-s", b})
	assert try S.Get(v) == b
}

test FlagDoubleDashEndsFlags(x string) {
	let rest = flag.Rest(try flag.Parse(set(), []string{"--", "-" + x}))
	assert len(rest) == 1 && rest[0] == "-" + x
}

test FlagShortAndLongAgree(v string) {
	assert flag.Equal(try flag.Parse(set(), []string{"-s=" + v}), try flag.Parse(set(), []string{"--s=" + v}))
}

test FlagDefaultWhenAbsent {
	let v = try flag.Parse(set(), []string{})
	assert try S.Get(v) == "d" && try N.Get(v) == 0 && !(try B.Get(v))
	let required = flag.Set{Name: "law", Usage: "", Flags: []flag.Flag{S, R}, Args: []flag.ArgSpec{}}
	let mut name = ""
	flag.Parse(required, []string{"-s=x"}) catch {
	case flag.Missing as m:
		name = m.Name
	case _:
		name = "other"
	}
	assert name == "r"
}

test FlagHelpWinsInEveryForm(k int, x string) {
	let forms = []string{"-h", "--h", "-help", "--help", "-h=" + x, "--help=" + x}
	let form = forms[((k%6)+6)%6]
	assert asksHelp([]string{"-s", x, form, "-q"}) && asksHelp([]string{"-s", "--", form, "-q"})
}

func asksHelp(args []string) bool {
	flag.Parse(set(), args) catch {
	case flag.Help:
		return true
	case _:
		return false
	}
	false
}

test FlagUnknownNamesTheFlag(name string) {
	if name == "" || name == "h" || name == "help" || name == "s" || name == "n" || name == "b" || strings.Contains(name, "=") || strings.HasPrefix(name, "-") {
		return
	}
	let mut got = ""
	flag.Parse(set(), []string{"-" + name}) catch {
	case flag.Unknown as u:
		got = u.Name
	case _:
		got = "other"
	}
	assert got == name
}

test FlagHelpNamesEveryFlag(names []string) {
	let mut flags = []flag.Flag{}
	let mut seen Map[string, bool]
	for name in names {
		match seen.Get(name) {
		case Some[bool]:
		case None:
			seen[name] = true
			flags = flags.Append(flag.String(name, "", "u"))
		}
	}
	let help = flag.UsageText(flag.Set{Name: "law", Usage: "", Flags: flags, Args: []flag.ArgSpec{}})
	for name in names {
		assert strings.Contains(help, "\n  -" + name + " string\n")
	}
}

test FlagEachCommandReaches(i int) {
	let all = commands()
	let k = if i < 0 { -(i + 1) % len(all) } else { i % len(all) }
	assert nameOf(try flag.ParseCommand("law", "", all, []string{all[k].Name})) == all[k].Name
}

type Refused { Text string }

func refuse(v flag.Values) Cmd fails Refused | flag.NotInSet {
	return Refused{Text: try S.Get(v)}
}

test FlagBuildFailureReaches(text string) {
	let all = []flag.Command[Cmd, Refused]{flag.Command[Cmd, Refused]{Name: "refuse", Usage: "refuse", Set: set(), Build: refuse, Commands: []flag.Command[Cmd, Refused]{}}}
	let mut got = ""
	flag.ParseCommand("law", "", all, []string{"refuse", "-s=" + text}) catch {
	case Refused as r:
		got = "refused " + r.Text
	case _:
		got = "other"
	}
	assert got == "refused " + text
}

// DeclaredHelpIsAFlag: a set that declares h or help reads -h and -help
// as its flags, as Go's flag does; only an undeclared one is Help.
test DeclaredHelpIsAFlag(v string) {
	let h = flag.String("h", "", "a host")
	let help = flag.Bool("help", false, "a switch")
	let s = flag.Set{Name: "h", Usage: "", Flags: []flag.Flag{h, help}, Args: []flag.ArgSpec{}}
	let got = try flag.Parse(s, []string{"-h", v, "--help"})
	let hv = try h.Get(got)
	let bv = try help.Get(got)
	assert hv == v && bv
}

test FlagFlagCrossesPositional(p string, a string) {
	let before = try flag.Parse(set(), []string{"p" + p, "-s=" + a})
	assert flag.Equal(before, try flag.Parse(set(), []string{"-s=" + a, "p" + p}))
}

test FlagForeignHandleFailsNotInSet(given bool) {
	let args = if given { []string{"-s=hi"} } else { []string{} }
	let v = try flag.Parse(set(), args)
	let kindBad = flag.Int("s", 7, "").Get(v) catch {
	case flag.NotInSet as e:
		assert e.Name == "s"
		-1
	}
	assert kindBad == -1
	let setBad = flag.String("other", "x", "").Get(v) catch {
	case flag.NotInSet as e:
		assert e.Name == "other"
		"ok"
	}
	assert setBad == "ok"
	let defaultBad = flag.Bool("b", true, "a switch").Get(v) catch {
	case flag.NotInSet as e:
		assert e.Name == "b"
		return
	}
	let _ = defaultBad
	assert false
}

test FlagAmbiguousSetFailsBeforeHelp(spelling string) {
	let name = if spelling == "" { "dup" } else { spelling }
	let s = flag.Set{Name: "dup", Usage: "", Flags: []flag.Flag{flag.String(name, "", "a"), flag.Int(name, 0, "b")}, Args: []flag.ArgSpec{}}
	let _ = flag.Parse(s, []string{"-h"}) catch {
	case flag.Ambiguous as a:
		assert a.Spelling == name
		return
	case _:
		assert false
		return
	}
	assert false
}
`

// flagLawStatements is the statement of each law flagLawTests restates, the
// law's source text as the ledger writes it, by ledger key. lawledger.Run
// holds it equal to the ledger, so a law changed in source fails here
// until its restatement is changed with it.
var flagLawStatements = map[string]string{
	"flag AmbiguousSetFailsBeforeHelp": `AmbiguousSetFailsBeforeHelp(spelling string) { let name = if spelling == "" { "dup" } else { spelling } let s = Set{Name: "dup", Usage: "", Flags: []Flag{String(name, "", "a"), Int(name, 0, "b")}, Args: []ArgSpec{}} Parse(s, []string{"-h"}) catch { case Ambiguous as a: return a.Spelling == name case _: return false } false }`,
	"flag BuildFailureReaches":         `BuildFailureReaches(text string) { let commands = []Command[lawCommand, lawRefused]{Command[lawCommand, lawRefused]{Name: "refuse", Usage: "refuse", Set: lawSet(), Build: buildRefuse, Commands: []Command[lawCommand, lawRefused]{}}} ParseCommand("law", "", commands, []string{"refuse", "-s=" + text}) catch { case lawRefused as r: return r.Text == text case _: return false } false }`,
	"flag DefaultWhenAbsent":           `DefaultWhenAbsent() { let v = try Parse(lawSet(), []string{}) let tv = try lawText.Get(v) let nv = try lawNumber.Get(v) let bv = try lawSwitch.Get(v) let required = Set{Name: "law", Usage: "", Flags: []Flag{lawText, lawRequired}, Args: []ArgSpec{}} Parse(required, []string{}) catch { case Missing as m: return m.Name == "r" && tv == "d" && nv == 0 && !bv case _: return false } false }`,
	"flag DoubleDashEndsFlags":         `DoubleDashEndsFlags(x string) { let rest = Rest(try Parse(lawSet(), []string{"--", "-" + x})) rest.Len() == 1 && rest[0] == "-"+x }`,
	"flag EachCommandReaches":          `EachCommandReaches(i int) { let commands = lawCommands() if i < 0 || i >= commands.Len() { return true } commandName(try ParseCommand("law", "", commands, []string{commands[i].Name})) == commands[i].Name }`,
	"flag FlagCrossesPositional":       `FlagCrossesPositional(p string, a string) { let before = try Parse(lawSet(), []string{"p" + p, "-s=" + a}) Equal(before, try Parse(lawSet(), []string{"-s=" + a, "p" + p})) }`,
	"flag ForeignHandleFailsNotInSet":  `ForeignHandleFailsNotInSet(given bool) { let args = if given { []string{"-s=hi"} } else { []string{} } let v = try Parse(lawSet(), args) let kindBad = Int("s", 7, "").Get(v) catch { case NotInSet as e: if e.Name != "s" { return false } -1 } if kindBad != -1 { return false } let setBad = String("other", "x", "").Get(v) catch { case NotInSet as e: if e.Name != "other" { return false } "ok" } if setBad != "ok" { return false } let defaultBad = Bool("b", true, "a switch").Get(v) catch { case NotInSet as e: return e.Name == "b" } let _ = defaultBad false }`,
	"flag HelpNamesEveryFlag":          `HelpNamesEveryFlag(names []string) { let mut flags = []Flag{} let mut seen Map[string, bool] for name in names { match seen.Get(name) { case option.Some[bool]: case option.None: seen[name] = true flags = flags.Append(String(name, "", "u")) } } let help = UsageText(Set{Name: "law", Usage: "", Flags: flags, Args: []ArgSpec{}}) for name in names { if !strings.Contains(help, "\n  -"+name+" string\n") { return false } } true }`,
	"flag HelpWinsInEveryForm":         `HelpWinsInEveryForm(k int, x string) { let forms = []string{"-h", "--h", "-help", "--help", "-h=" + x, "--help=" + x} let form = forms[((k%6)+6)%6] asksHelp([]string{"-s", x, form, "-q"}) && asksHelp([]string{"-s", "--", form, "-q"}) }`,
	"flag IndependentFlagsCommute":     `IndependentFlagsCommute(a string, n int) { let first = try Parse(lawSet(), []string{"-s=" + a, "-n=" + strconv.Itoa(n)}) Equal(first, try Parse(lawSet(), []string{"-n=" + strconv.Itoa(n), "-s=" + a})) }`,
	"flag LastWins":                    `LastWins(a string, b string) { let v = try Parse(lawSet(), []string{"-s", a, "-s", b}) try lawText.Get(v) == b }`,
	"flag RenderParseRoundTrip":        `RenderParseRoundTrip(args []string) { let v = Parse(lawArgsSet(), args) catch { case _: return true } sameReads(try Parse(lawArgsSet(), Render(v)), v) }`,
	"flag ShortAndLongAgree":           `ShortAndLongAgree(v string) { Equal(try Parse(lawSet(), []string{"-s=" + v}), try Parse(lawSet(), []string{"--s=" + v})) }`,
	"flag UnknownNamesTheFlag":         `UnknownNamesTheFlag(name string) { if name == "" || name == "h" || name == "help" || name == "s" || name == "n" || name == "b" || strings.Contains(name, "=") || strings.HasPrefix(name, "-") { return true } Parse(lawSet(), []string{"-" + name}) catch { case Unknown as u: return u.Name == name case _: return false } false }`,
}

// TestFlagLaws runs each law of std flag as an Ergo property test with
// --seed 1; lawledger.Run holds that it restates exactly the ledger rows
// whose runner is this test, each with the row's statement, and that each
// passed.
//
// It builds Go because the laws run in the built test binary (ergo test),
// the only place a law runs.
func TestFlagLaws(t *testing.T) {
	needsBuild(t)
	exes := tableExes(t, "flaglaws")
	if exes == nil {
		return
	}
	stdout, stderr, code := runExeArgs(t, exes["flaglaws"], "--seed", "1")
	t.Logf("ergo test --seed 1:\n%s", stdout)
	if code != 0 {
		t.Errorf("exit %d\n%s\n%s", code, stdout, firstLines(stderr, 10))
	}
	extra := []string{"DeclaredHelpIsAFlag", "EqualSeesEachRead"}
	for _, name := range extra {
		if !strings.Contains(stdout, "ok "+name) {
			t.Errorf("%s did not pass:\n%s", name, stdout)
		}
	}
	lawledger.Run(t, lawsPassed(t, flagLawStatements, func(key string) string {
		return "Flag" + strings.TrimPrefix(key, "flag ")
	}, flagLawTests, stdout, extra...))
}

// flagBenchArgs is BenchmarkFlagParse's command line: 20 arguments over a
// set of 10 flags (4 text, 3 int, 3 switches).
var flagBenchArgs = []string{"-a", "alpha", "-b=beta", "--c", "gamma", "-d=delta", "-i", "1", "-j=0x20", "--k", "-3",
	"-x", "-y=false", "--z", "-a", "again", "-i=7", "-d", "last", "-x=true"}

// BenchmarkFlagParse: Ergo's flag.Parse against Go's flag (NewFlagSet, the
// 10 definitions and Parse), on the same 20 arguments. Both run in one
// test binary of the emitted package (emittedBench), so each side reports
// ns/op, B/op and allocs/op of its own parses, in process.
func BenchmarkFlagParse(b *testing.B) {
	const program = `import flag

func set() flag.Set {
	flag.Set{Name: "bench", Usage: "", Flags: []flag.Flag{
		flag.String("a", "", "text"), flag.String("b", "", "text"), flag.String("c", "", "text"), flag.String("d", "", "text"),
		flag.Int("i", 0, "int"), flag.Int("j", 0, "int"), flag.Int("k", 0, "int"),
		flag.Bool("x", false, "switch"), flag.Bool("y", false, "switch"), flag.Bool("z", false, "switch"),
	}, Args: []flag.ArgSpec{}}
}

func ParseOnce(args []string) bool {
	let s = set()
	flag.Parse(s, args) catch {
	case _:
		return false
	}
	true
}

func main() needs Console {
	Console.Println("\(ParseOnce([]string{"-a", "x"}))")
}
`
	emittedBench(b, "flagbench", program, func(mainGo string) string {
		return `package main

import (
	"flag"
	"testing"
)

var benchArgs = ` + fmt.Sprintf("%#v", flagBenchArgs) + `

func BenchmarkErgo(b *testing.B) {
	for range b.N {
		if !` + emittedCall(mainGo, "ParseOnce", "benchArgs") + ` {
			b.Fatal("the parse failed")
		}
	}
}

func BenchmarkGo(b *testing.B) {
	for range b.N {
		fs := flag.NewFlagSet("bench", flag.ContinueOnError)
		for _, n := range []string{"a", "b", "c", "d"} {
			fs.String(n, "", "text")
		}
		for _, n := range []string{"i", "j", "k"} {
			fs.Int(n, 0, "int")
		}
		for _, n := range []string{"x", "y", "z"} {
			fs.Bool(n, false, "switch")
		}
		if err := fs.Parse(benchArgs); err != nil {
			b.Fatal(err)
		}
	}
}
`
	}, "Ergo", "Go")
}
