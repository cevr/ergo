package irspike

import (
	"regexp"
	"strings"
	"sync"

	"github.com/cevr/ergo/internal/stage0/check"
)

// decisionVariant is one variant of the prelude's Decision[S, O], read
// from the checker's result: its name, its type arguments in Decision's
// parameters (`[S, O]`, or "") and its record's field names.
type decisionVariant struct {
	name, args string
	fields     []string
}

func (v decisionVariant) has(field string) bool {
	for _, f := range v.fields {
		if f == field {
			return true
		}
	}
	return false
}

// at is the variant's type at Decision[s, o]: `Emit[MS, E3]`.
func (v decisionVariant) at(s, o string) string {
	if v.args == "" {
		return v.name
	}
	return v.name + decisionParam().ReplaceAllStringFunc(v.args, func(p string) string {
		if p == "S" {
			return s
		}
		return o
	})
}

// decisionLit is v's literal at Decision[MS, E3]: next for its Next and
// out for its Output.
func decisionLit(v decisionVariant, next, out string) string {
	if len(v.fields) == 0 {
		return v.at("MS", "E3")
	}
	var fs []string
	for _, f := range v.fields {
		switch f {
		case "Next":
			fs = append(fs, "Next: "+next)
		case "Output":
			fs = append(fs, "Output: "+out)
		default:
			panic("irspike: Decision variant " + v.name + " has a field the generator does not draw: " + f)
		}
	}
	return v.at("MS", "E3") + "{" + strings.Join(fs, ", ") + "}"
}

var decisionParam = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`\b[SO]\b`) })

// decisionVariants are Decision's variants in the union's order, so the
// generator's literals and its match arms follow the prelude: a variant
// the prelude adds is drawn and matched without a generator change (the
// Tell arm GenerateGeneric once lacked). They are read as any tool reads a
// type: from the checker's result for a program that names Decision at
// two types written S and O, so a variant's type arguments spell
// Decision's parameters.
var decisionVariants = sync.OnceValue(func() []decisionVariant {
	pkg, diags := check.CheckSource(decisionProbe)
	if len(diags) > 0 {
		panic("irspike: the Decision probe does not check: " + diags[0].Message)
	}
	var u *check.Union
	if n, ok := pkg.Funcs[0].Sig.Params[0].Type.(*check.Named); ok {
		u, _ = n.Underlying().(*check.Union)
	}
	if u == nil {
		panic("irspike: the prelude's Decision is no union")
	}
	var out []decisionVariant
	for _, t := range u.Variants {
		n, ok := t.(*check.Named)
		if !ok {
			panic("irspike: a Decision variant is no declared type")
		}
		v := decisionVariant{name: n.Obj.Name}
		if len(n.TArgs) > 0 {
			var args []string
			for _, a := range n.TArgs {
				args = append(args, a.(*check.Named).Obj.Name)
			}
			v.args = "[" + strings.Join(args, ", ") + "]"
		}
		if s, ok := n.Underlying().(*check.Struct); ok {
			for _, f := range s.Fields {
				v.fields = append(v.fields, f.Name)
			}
		}
		out = append(out, v)
	}
	return out
})

// decisionProbe names Decision at S and O, two types of its own.
const decisionProbe = `type S {}

type O {}

func probe(d Decision[S, O]) int {
	0
}
`
