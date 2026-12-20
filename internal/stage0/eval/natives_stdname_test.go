package eval

import (
	"reflect"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// TestCutStdFunctionsAreNativeByStdName holds that every std function whose
// import go binding moved to an Ergo body between main 584 and HEAD, and
// whose Go native remains in goLib, is registered under its std name in
// nativeTables.std and dispatched by caller package:
//   - Callers outside the function's own package take the native (p.outside)
//     at the native's step cost, under both compiled forms and the tree walk,
//     and through direct calls, function values and operations.
//   - Callers inside the function's own package (its laws and tests) step
//     through its Ergo body at the body's step cost and never hit Go.
//   - Callees with no std-name native build no outside plan (p.outside == nil)
//     and run identical step counts.
//
// An Ergo test cannot verify this because an Ergo test runs inside a single
// package and cannot read the evaluator's internal step counters, funcPlan
// cache or walk/compiled toggle across own-package and cross-package calls.
//
// Mutants only it kills (testdata/mutants.json):
//   - eval-cut-std-function-loses-its-std-name-native
//   - eval-std-name-native-answers-the-own-package
func TestCutStdFunctionsAreNativeByStdName(t *testing.T) {
	type stdCase struct {
		pkgPath string
		name    string
		args    []Value
	}
	bytesOf := func(s string) Value {
		vs := make([]Value, len(s))
		for i := range len(s) {
			vs[i] = s[i]
		}
		return newSlice(vs)
	}
	cases := []stdCase{
		{"utf8", "RuneCount", []Value{"héllo"}},
		{"utf8", "ValidString", []Value{"héllo"}},
		{"utf8", "ValidRune", []Value{int32('世')}},
		{"utf8", "RuneLen", []Value{int32('世')}},
		{"utf8", "IsDigit", []Value{int32('٣')}},
		{"utf8", "IsLetter", []Value{int32('a')}},
		{"utf8", "IsUpper", []Value{int32('A')}},
		{"utf8", "IsSpace", []Value{int32(' ')}},
		{"utf8", "IsPunct", []Value{int32('!')}},
		{"utf8", "IsSymbol", []Value{int32('+')}},
		{"strconv", "Itoa", []Value{int64(12345)}},
		{"strconv", "FormatInt", []Value{int64(12345), int64(16)}},
		{"strconv", "FormatBool", []Value{true}},
		{"strconv", "Quote", []Value{"a\nb"}},
		{"strconv", "QuoteRune", []Value{int32('\n')}},
		{"filepath", "Base", []Value{"/a/b"}},
		{"filepath", "Dir", []Value{"/a/b"}},
		{"filepath", "Clean", []Value{"/a//b"}},
		{"filepath", "IsAbs", []Value{"/a"}},
		{"sha256", "Sum", []Value{"abc"}},
		{"crc32", "Checksum", []Value{"abc"}},
		{"crc32", "ChecksumBytes", []Value{bytesOf("abc")}},
		{"bits", "OnesCount", []Value{uint64(0x12345678)}},
		{"bits", "OnesCount64", []Value{uint64(0x123456789abcdef0)}},
		{"bits", "LeadingZeros", []Value{uint64(0x1234)}},
		{"bits", "LeadingZeros64", []Value{uint64(0x1234)}},
		{"bits", "TrailingZeros", []Value{uint64(0x1200)}},
		{"bits", "TrailingZeros64", []Value{uint64(0x1200)}},
		{"bits", "Len", []Value{uint64(0x1234)}},
		{"bits", "Len64", []Value{uint64(0x1234)}},
		{"bits", "RotateLeft32", []Value{uint32(0x12345678), int64(5)}},
		{"bits", "RotateLeft64", []Value{uint64(0x123456789abcdef0), int64(5)}},
	}

	outPkg := checked(t, `import utf8
import strconv
import filepath
import sha256
import crc32
import bits
import strings
import math

type Formatter {
	Fmt(n int) string,
}

type StdItoa {} implements Formatter

func Fmt(_ StdItoa, n int) string { strconv.Itoa(n) }

func callFormatter[F Formatter](f F, n int) string { f.Fmt(n) }

func directCalls() int64 {
	let _ = utf8.RuneCount("héllo")
	let _ = utf8.ValidString("héllo")
	let _ = utf8.ValidRune('世')
	let _ = utf8.RuneLen('世')
	let _ = utf8.IsDigit('٣')
	let _ = utf8.IsLetter('a')
	let _ = utf8.IsUpper('A')
	let _ = utf8.IsSpace(' ')
	let _ = utf8.IsPunct('!')
	let _ = utf8.IsSymbol('+')
	let _ = strconv.Itoa(12345)
	let _ = strconv.FormatInt(12345, 16)
	let _ = strconv.FormatBool(true)
	let _ = strconv.Quote("a\nb")
	let _ = strconv.QuoteRune('\n')
	let _ = filepath.Base("/a/b")
	let _ = filepath.Dir("/a/b")
	let _ = filepath.Clean("/a//b")
	let _ = filepath.IsAbs("/a")
	let _ = sha256.Sum("abc")
	let _ = crc32.Checksum("abc")
	let _ = crc32.ChecksumBytes("abc".Bytes())
	let _ = bits.OnesCount(uint(0x12345678))
	let _ = bits.OnesCount64(uint64(0x123456789abcdef0))
	let _ = bits.LeadingZeros(uint(0x1234))
	let _ = bits.LeadingZeros64(uint64(0x1234))
	let _ = bits.TrailingZeros(uint(0x1200))
	let _ = bits.TrailingZeros64(uint64(0x1200))
	let _ = bits.Len(uint(0x1234))
	let _ = bits.Len64(uint64(0x1234))
	let _ = bits.RotateLeft32(uint32(0x12345678), 5)
	let _ = bits.RotateLeft64(uint64(0x123456789abcdef0), 5)
	int64(1)
}

func nonCutCalls(s string, x float64) int {
	let parts = strings.Split(s, ",")
	let _ = math.Abs(x)
	parts.Len()
}

test DirectOutsideCallsRunNatively {
	let mut acc = int64(0)
	for _ in 0..3 {
		acc = acc + directCalls()
	}
	assert acc == 3
}

test NonCutCallsBuildNoOutsidePlan {
	assert nonCutCalls("a,b,c", -2.5) == 3
}

test OperationOutsideCallsRunNatively {
	assert callFormatter(StdItoa, 12345) == "12345"
	let fn = strconv.Itoa
	assert fn(12345) == "12345"
}
`)

	// Verify compiled and walked runs of outPkg agree and pass.
	for _, walk := range []bool{false, true} {
		prev := walkOnly.Swap(walk)
		rep, err := Run(outPkg, DefaultBudget())
		walkOnly.Swap(prev)
		if err != nil {
			t.Fatalf("Run(walk=%v): %v", walk, err)
		}
		for _, res := range rep.Results {
			if res.Status != Passed {
				t.Fatalf("Run(walk=%v) %s: %s (%s)", walk, res.Name, res.Status, res.Reason)
			}
		}
	}

	// Build a single interp with all imports initialized to compare exact
	// outside-native steps vs own-package Ergo-body steps for every case.
	in := &interp{budget: DefaultBudget(), root: outPkg, files: map[syntax.Decl]*syntax.File{}, initials: map[*check.TypeName]Value{}}
	if fail := in.initialize(outPkg); fail != nil {
		t.Fatalf("initialize: %s", fail.reason)
	}
	in.begin()
	outFr := in.newFrame(outPkg, outPkg.Tests[0].Decl)

	imported := map[string]*check.Package{}
	for _, imp := range imports(outPkg) {
		imported[imp.Path] = imp
	}

	for _, c := range cases {
		pkg := imported[c.pkgPath]
		if pkg == nil {
			t.Fatalf("missing imported std package %q", c.pkgPath)
		}
		var fn *check.Func
		for _, f := range pkg.Funcs {
			if f.Name == c.name {
				fn = f
				break
			}
		}
		if fn == nil {
			t.Fatalf("missing function %s.%s", c.pkgPath, c.name)
		}
		if nativeOf(fn) == nil {
			t.Fatalf("%s.%s has no std-name native in nativeTables.std", c.pkgPath, c.name)
		}
		p := in.planOf(fn)
		if !p.ergo || p.outside == nil || p.outside.ergo || p.outside.nat == nil {
			t.Fatalf("%s.%s plan: ergo=%v outside=%v (want ergo=true with outside native plan)", c.pkgPath, c.name, p.ergo, p.outside)
		}
		if got := in.callerPlan(outFr, p); got != p.outside {
			t.Fatalf("%s.%s callerPlan(outside) did not select p.outside", c.pkgPath, c.name)
		}

		ownFr := in.newFrame(pkg, fn.Decl)
		if got := in.callerPlan(ownFr, p); got != p {
			t.Fatalf("%s.%s callerPlan(own) did not select Ergo-body plan", c.pkgPath, c.name)
		}

		// Outside call (direct + *funcRef): runs native.
		in.steps = 0
		outVal, ab := in.callResolved(outFr, nil, fn, nil, c.args)
		if ab != nil {
			t.Fatalf("%s.%s outside call abrupt: %s", c.pkgPath, c.name, ab.msg)
		}
		outSteps := in.steps

		// Outside call via *funcRef (function value).
		in.steps = 0
		refVal, ab := in.callValue(outFr, nil, &funcRef{fn: fn}, c.args)
		if ab != nil {
			t.Fatalf("%s.%s outside funcRef abrupt: %s", c.pkgPath, c.name, ab.msg)
		}
		refSteps := in.steps
		if refSteps != outSteps {
			t.Fatalf("%s.%s outside funcRef steps %d != direct outside steps %d", c.pkgPath, c.name, refSteps, outSteps)
		}
		if !reflect.DeepEqual(refVal, outVal) {
			t.Fatalf("%s.%s outside funcRef value %v != direct %v", c.pkgPath, c.name, refVal, outVal)
		}

		// Own-package call (direct + *funcRef): runs Ergo body.
		in.steps = 0
		ownVal, ab := in.callResolved(ownFr, nil, fn, nil, c.args)
		if ab != nil {
			t.Fatalf("%s.%s own-package call abrupt: %s", c.pkgPath, c.name, ab.msg)
		}
		ownSteps := in.steps

		if !reflect.DeepEqual(outVal, ownVal) {
			t.Fatalf("%s.%s native value %#v != Ergo body value %#v", c.pkgPath, c.name, outVal, ownVal)
		}
		if ownSteps <= outSteps {
			t.Fatalf("%s.%s own-package steps %d <= outside native steps %d (own package ran native or body is not stepped)", c.pkgPath, c.name, ownSteps, outSteps)
		}
	}

	// Verify own-package vs outside-package via *funcRef inside std/strconv
	// and via operation dispatch (interface method calling strconv.Itoa).
	strconvPkg := imported["strconv"]
	var itoaFn *check.Func
	for _, f := range strconvPkg.Funcs {
		if f.Name == "Itoa" {
			itoaFn = f
			break
		}
	}
	ownStrconvFr := in.newFrame(strconvPkg, itoaFn.Decl)
	in.steps = 0
	if _, ab := in.callValue(ownStrconvFr, nil, &funcRef{fn: itoaFn}, []Value{int64(12345)}); ab != nil {
		t.Fatalf("strconv own funcRef abrupt: %s", ab.msg)
	}
	ownRefSteps := in.steps
	in.steps = 0
	if _, ab := in.callValue(outFr, nil, &funcRef{fn: itoaFn}, []Value{int64(12345)}); ab != nil {
		t.Fatalf("strconv outside funcRef abrupt: %s", ab.msg)
	}
	outRefSteps := in.steps
	if ownRefSteps <= outRefSteps {
		t.Fatalf("strconv.Itoa own funcRef steps %d <= outside funcRef steps %d", ownRefSteps, outRefSteps)
	}

	// Verify non-cut callees build no outside plan (zero plan overhead).
	nonCutPkg := checked(t, `import strings
import math

func helper(s string, x float64) int {
	let parts = strings.Split(s, ",")
	let _ = math.Abs(x)
	parts.Len()
}

test T {
	assert helper("a,b,c", -2.5) == 3
}
`)
	nonCutIn := &interp{budget: DefaultBudget(), root: nonCutPkg, files: map[syntax.Decl]*syntax.File{}, initials: map[*check.TypeName]Value{}}
	if fail := nonCutIn.initialize(nonCutPkg); fail != nil {
		t.Fatalf("nonCut initialize: %s", fail.reason)
	}
	nonCutIn.begin()
	nonCutRes := nonCutIn.runTest(nonCutPkg, nonCutPkg.Tests[0])
	if nonCutRes.Status != Passed {
		t.Fatalf("nonCut test: %s (%s)", nonCutRes.Status, nonCutRes.Reason)
	}
	for fn, p := range nonCutIn.plans {
		if p.outside != nil {
			t.Fatalf("non-cut callee %s.%s unexpectedly built p.outside", fn.Pkg.Path, fn.Name)
		}
	}
}
