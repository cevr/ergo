// hub.go writes the hub of an operation type (`ergo gen api`;
// docs/spec/api.md, ergo gen api): the Ergo package <pkg>api beside the
// contract's package, in one file, api.ergo, that holds the operation type
// as data and its one dispatch. Every transport (`ergo gen rpc`, `cli`,
// `mcp`) is written over it, so a call is one type on every surface:
//
//   - Request, a union with a variant per operation whose fields are the
//     operation's parameters (what every transport carries: `ergo gen rpc` sends it as it is);
//   - Op, a variant per operation with no fields, what a policy matches on;
//   - Reply, a variant per operation holding its value;
//   - Failure, a variant per failure type of any row, named like the type
//     (its JSON tag), so two failure types of one name are refused;
//   - Outcome, Done{Reply} or Rejected{Failure}: what a call ends in;
//   - OpOf, Name (the kebab name every transport uses), Doc (the doc
//     comment, else the signature) and Schema (the JSON schema of the
//     arguments);
//   - Call(r) Outcome needs P: the one dispatch, total, its row empty;
//   - Client, a provider of P over any send(Request) Outcome; an Outcome
//     that is not the operation's is a defect;
//   - ReplySchema(op) and FailureSchema(f), the JSON schema of an
//     operation's reply and of a failure's tagged wire form;
//   - the laws CallIsTheOperation, ClientIsCall and ReplyFitsItsSchema,
//     which run at check time with no provider of P: a Client whose send
//     keeps each Request and answers a given Outcome stands in for one.
//
// The file carries the contract's digest, and `ergo gen api --check`
// regenerates and compares, as the other generators do.
package rpcgen

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// APIDir is the hub's folder name for the contract package named pkgName.
func APIDir(pkgName string) string { return pkgName + "api" }

// GenerateAPI writes the hub of the operation type opName of pkg, whose import
// path is path. It admits the contracts `ergo gen rpc` admits.
func GenerateAPI(pkg *check.Package, path, opName string) (Files, error) {
	ops, digest, err := Contract(pkg, path, opName)
	if err != nil {
		return Files{}, err
	}
	pkgName := lastElem(path)
	imp := NewImports()
	imp.AddFixedMap(map[string]string{"json": "json", "rpc": "rpc", "scope": "scope", "sync": "sync"})
	imp.AddFixed("jsonschema", "jsonschema")
	imp.SetContractPkg(pkg)
	imp.SetContract(path, pkgName)
	g := &hubGen{pkg: pkg, path: path, op: opName, imp: imp}
	for _, op := range ops {
		for _, p := range op.Params {
			CollectType(p.Type, g.importOf)
		}
		CollectType(op.Result, g.importOf)
		for _, f := range op.Fails {
			CollectType(f, g.importOf)
		}
	}
	imp.Resolve()
	g.failures(ops)
	docs := Docs(pkg, opName)
	if g.err == nil {
		g.checkNames(ops)
	}
	if g.err != nil {
		return Files{}, g.err
	}
	var body string
	for pass := 0; pass < 2; pass++ {
		body = g.file(ops, docs)
		if g.err != nil {
			return Files{}, g.err
		}
		if nextImp, retry := g.imp.RestrictUsed(body, true); retry {
			g.imp = nextImp
			continue
		}
		break
	}
	src := ImportBlock(g.imp.Map(), body, true, true) + "\n" + body
	out, err := Source(src)
	if err != nil {
		return Files{}, fmt.Errorf("apigen: api.ergo does not format: %v\n%s", err, src)
	}
	return Files{Dir: APIDir(pkgName), Files: map[string]string{"api.ergo": out}, Marker: Marker("api", path+"."+opName, digest)}, nil
}

// Docs are the doc comments of opName's operations, by name, each joined
// into one line.
func Docs(pkg *check.Package, opName string) map[string]string {
	out := map[string]string{}
	for _, t := range pkg.Types {
		if t.Name != opName || t.Decl == nil {
			continue
		}
		it, ok := t.Decl.Spec.(*syntax.InterfaceType)
		if !ok {
			continue
		}
		for _, m := range it.Methods {
			if m.Doc == nil || len(m.Names) == 0 {
				continue
			}
			if doc := docText(m.Doc); doc != "" {
				out[m.Names[0].Name] = doc
			}
		}
	}
	return out
}

func isDirectiveText(text string) bool {
	return strings.HasPrefix(text, "// ergo:") ||
		strings.HasPrefix(text, "// ergo-lint-disable-next-line") ||
		strings.HasPrefix(text, "// Code generated ")
}

func docText(g *syntax.CommentGroup) string {
	if g == nil {
		return ""
	}
	var lines []string
	for _, c := range g.List {
		for _, l := range strings.Split(c.Text, "\n") {
			t := strings.TrimSpace(l)
			if isDirectiveText(t) {
				continue
			}
			marker := "//"
			if strings.HasPrefix(t, "///") && !strings.HasPrefix(t, "////") {
				marker = "///"
			}
			lines = append(lines, strings.TrimSpace(strings.TrimPrefix(t, marker)))
		}
	}
	return strings.TrimSpace(strings.Join(lines, " "))
}

// Kebab is a name as every transport writes it: lower case, with a "-"
// where a word starts (RunOf run-of, userID user-id, ID id).
func Kebab(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		upper := c >= 'A' && c <= 'Z'
		if upper && i > 0 {
			prev := s[i-1]
			prevLower := prev >= 'a' && prev <= 'z' || prev >= '0' && prev <= '9'
			nextLower := i+1 < len(s) && s[i+1] >= 'a' && s[i+1] <= 'z'
			prevUpper := prev >= 'A' && prev <= 'Z'
			if prevLower || prevUpper && nextLower {
				b.WriteByte('-')
			}
		}
		if upper {
			c += 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// StdAPIName is the name a generated transport package imports std api
// by: api, or ergoapi when a package it imports (by path, with its name)
// is named api already, such as a contract package named api.
func StdAPIName(imports map[string]string) string {
	for path, name := range imports {
		if name == "api" && path != "api" {
			return "ergoapi"
		}
	}
	return "api"
}

// RequestName, ReplyName and OpName are the hub's variants of operation op.
func RequestName(op string) string { return op + "Request" }
func ReplyName(op string) string   { return op + "Reply" }
func OpName(op string) string      { return op + "Op" }

// failureTag is the name of the failure type t, which is its JSON tag.
func failureTag(t check.Type) string {
	if n, ok := unalias(t).(*check.Named); ok {
		return n.Obj.Name
	}
	return ""
}

// Failures are the failure types of any row of ops, each once, in the
// order they first appear.
func Failures(ops []Op) []check.Type {
	var out []check.Type
	seen := map[string]bool{}
	for _, op := range ops {
		for _, f := range op.Fails {
			if k := unalias(f).String(); !seen[k] {
				seen[k] = true
				out = append(out, f)
			}
		}
	}
	return out
}

// FailureVariant is the Failure variant of the failure type t among the
// failures of ops: its name, which is its JSON tag, or, when the
// hub declares that name or derives it from an operation (a failure named
// Rejected, or SubmitReply), the name and "Failure".
func FailureVariant(ops []Op, t check.Type) string {
	name := failureTag(t)
	if hubTaken(ops, name) {
		return name + "Failure"
	}
	return name
}

// hubTaken reports a name the hub declares or derives from an operation.
func hubTaken(ops []Op, name string) bool {
	for _, n := range hubFixed {
		if n == name {
			return true
		}
	}
	for _, op := range ops {
		if name == op.Name || name == RequestName(op.Name) || name == ReplyName(op.Name) || name == OpName(op.Name) {
			return true
		}
	}
	return false
}

// NoFailure is the one variant of Failure when no operation fails.
const NoFailure = "NoFailure"

type hubGen struct {
	pkg  *check.Package
	path string
	op   string
	// imp records every package the file may name and resolves name clashes.
	imp   *Imports
	fails []check.Type
	ops   []Op
	err   error
	// defs is the "$defs" of the schema being written: each recursive
	// type's `"key":schema`, in the order its walk ended; defined holds
	// their keys and recur the keys of the types reached again while
	// their walk ran (docs/spec/api.md, ergo gen schema).
	defs    []string
	defined map[string]bool
	recur   map[string]bool
	// pendingFieldDoc and suppressNamed coordinate field-over-type description
	// precedence without duplicating "description" or mutating "$defs" docs.
	pendingFieldDoc string
	suppressNamed   bool
	fieldDocs       map[*check.Package]map[*check.Field]string
	fieldPos        map[*check.Package]map[fieldPosKey]string
}

type fieldPosKey struct {
	pos  syntax.Pos
	name string
}

func (g *hubGen) fail(format string, args ...any) {
	if g.err == nil {
		g.err = fmt.Errorf(format, args...)
	}
}

// failures collects the Failure variants and refuses two failure types
// of one name: their variants, and their JSON tags, would be one.
func (g *hubGen) failures(ops []Op) {
	g.ops = ops
	g.fails = Failures(ops)
	byName := map[string]check.Type{}
	for _, f := range g.fails {
		name := failureTag(f)
		if other, ok := byName[name]; ok {
			g.fail("%s: the failures %s and %s have one name, %s, which is a failure's variant in the hub and its JSON tag; rename one", g.op, other, f, name)
			return
		}
		byName[name] = f
	}
}

// hubFixed are the hub's own declarations.
var hubFixed = []string{"Request", "Op", "Reply", "Failure", "Outcome", "Done", "Rejected", "Values", "Given", "OutcomeOf", "Client", "NewClient", "ClientInForce", "CheckedClient", "NewCheckedClient", "OpOf", "Name", "Doc", "Schema", "ReplySchema", "FailureSchema", "ReplyFitsItsSchema", "tagObject", "fitsJSON", "Call", "CallIsTheOperation", "ClientIsCall", "inRow", "scripted", "callChecked", "valueOf", NoFailure}

// hubLocals are the names a Client function uses beside the operation's
// parameters (the only place they are in scope): a parameter of one of
// these names would shadow it.
var hubLocals = sync.OnceValue(func() map[string]bool {
	return map[string]bool{"client": true, "done": true, "rejected": true, "reply": true, "failure": true}
})

// checkNames refuses a contract whose names the hub cannot declare: an
// operation, a variant or a failure that is one of the hub's declarations
// or another's, and a parameter that shadows a local or an import.
func (g *hubGen) checkNames(ops []Op) {
	owner := map[string]string{}
	claim := func(name, what string) {
		if other, ok := owner[name]; ok {
			g.fail("%s: %s and %s are both named %s in the hub; rename one", g.op, other, what, name)
			return
		}
		owner[name] = what
	}
	for _, name := range hubFixed {
		claim(name, "the hub's own "+name)
	}
	for _, op := range ops {
		claim(op.Name, "the operation "+op.Name)
		claim(op.Name+"Checked", "the checked operation "+op.Name)
		claim(RequestName(op.Name), "the Request of "+op.Name)
		claim(ReplyName(op.Name), "the Reply of "+op.Name)
		claim(OpName(op.Name), "the Op of "+op.Name)
		for _, p := range op.Params {
			if hubLocals()[p.Name] {
				g.fail("%s.%s: the parameter name %s is one the hub uses for a local; rename it", g.op, op.Name, p.Name)
			}
			for _, name := range g.imp.Map() {
				if p.Name == name {
					g.fail("%s.%s: the parameter name %s is the package %s the hub imports; rename it", g.op, op.Name, p.Name, name)
				}
			}
		}
	}
	for _, f := range g.fails {
		claim(g.variant(f), "the failure "+f.String())
	}
}

// variant is the Failure variant of the failure type f.
func (g *hubGen) variant(f check.Type) string { return FailureVariant(g.ops, f) }

// importOf records p's import and is the name source uses for it.
func (g *hubGen) importOf(p *check.Package) string { return importName(g.imp, g.pkg, g.path, p) }

// expr is t written in source of the generated package.
func (g *hubGen) expr(t check.Type) string {
	switch u := t.(type) {
	case *check.Basic:
		return u.Name
	case *check.Named:
		if a := u.Alias(); a != nil {
			return g.expr(a)
		}
		name := u.Obj.Name
		if q := g.importOf(u.Obj.Pkg); q != "" {
			name = q + "." + name
		}
		if len(u.TArgs) > 0 {
			var args []string
			for _, a := range u.TArgs {
				args = append(args, g.expr(a))
			}
			name += "[" + strings.Join(args, ", ") + "]"
		}
		return name
	case *check.Slice:
		return "[]" + g.expr(u.Elem)
	case *check.Map:
		return "Map[" + g.expr(u.Key) + ", " + g.expr(u.Elem) + "]"
	case *check.Tuple:
		var parts []string
		for _, e := range u.Types {
			parts = append(parts, g.expr(e))
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	g.fail("the type %s has no form the hub can write", t)
	return "?"
}

func unalias(t check.Type) check.Type {
	for {
		n, ok := t.(*check.Named)
		if !ok || n.Alias() == nil {
			return t
		}
		t = n.Alias()
	}
}

// signature is op's signature as the hub writes its types.
func (g *hubGen) signature(op Op) string {
	var params []string
	for _, p := range op.Params {
		params = append(params, p.Name+" "+g.expr(p.Type))
	}
	s := op.Name + "(" + strings.Join(params, ", ") + ")"
	if op.Result != nil {
		s += " " + g.expr(op.Result)
	}
	if len(op.Fails) > 0 {
		var fs []string
		for _, f := range op.Fails {
			fs = append(fs, g.expr(f))
		}
		s += " fails " + strings.Join(fs, " | ")
	}
	return s
}

// lit is s as an Ergo string literal: `\`, `"` and control characters
// escaped, and no `\(`, which would interpolate.
func lit(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 {
				b.WriteByte(' ')
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// covers reports whether the failures of op are every Failure variant.
func (g *hubGen) covers(op Op) bool {
	if len(g.fails) == 0 {
		return false
	}
	own := map[string]bool{}
	for _, f := range op.Fails {
		own[g.variant(f)] = true
	}
	for _, f := range g.fails {
		if !own[g.variant(f)] {
			return false
		}
	}
	return true
}

// file is api.ergo's declarations.
func (g *hubGen) file(ops []Op, docs map[string]string) string {
	capName := g.importOf(g.pkg) + "." + g.op
	var b strings.Builder

	var requests, opVariants, replies, failures []string
	for _, op := range ops {
		var fields []string
		for _, p := range op.Params {
			fields = append(fields, FieldName(p.Name)+" "+g.expr(p.Type))
		}
		requests = append(requests, RequestName(op.Name)+"{"+strings.Join(fields, ", ")+"}")
		opVariants = append(opVariants, OpName(op.Name)+"{}")
		if op.Result != nil {
			replies = append(replies, ReplyName(op.Name)+"{Value "+g.expr(op.Result)+"}")
		} else {
			replies = append(replies, ReplyName(op.Name)+"{}")
		}
	}
	for _, f := range g.fails {
		failures = append(failures, g.variant(f)+"{E "+g.expr(f)+"}")
	}
	if len(failures) == 0 {
		failures = []string{NoFailure + "{}"}
	}
	fmt.Fprintf(&b, "// Request is one call of %s: a variant per operation, whose fields\n// are the operation's parameters. It is the request every transport carries.\n", capName)
	fmt.Fprintf(&b, "type Request = %s\n\n", strings.Join(requests, " | "))
	fmt.Fprintf(&b, "// Op is an operation of %s: what a policy matches on.\n", capName)
	fmt.Fprintf(&b, "type Op = %s\n\n", strings.Join(opVariants, " | "))
	b.WriteString("// Reply is the value of an operation: a variant per operation.\n")
	fmt.Fprintf(&b, "type Reply = %s\n\n", strings.Join(replies, " | "))
	if len(g.fails) == 0 {
		b.WriteString("// Failure is a failure of an operation. No operation fails, so its one\n// variant is NoFailure, which no Call answers.\n")
	} else {
		b.WriteString("// Failure is a failure of an operation: a variant per failure type of\n// any row, named like the type (its JSON tag).\n")
	}
	fmt.Fprintf(&b, "type Failure = %s\n\n", strings.Join(failures, " | "))
	b.WriteString("// Outcome is what one call ends in: its operation's value or one of\n// its failures.\ntype Outcome = Done{Reply Reply} | Rejected{Failure Failure}\n\n")

	b.WriteString("// OpOf is the operation r calls.\nfunc OpOf(r Request) Op {\nmatch r {\n")
	for _, op := range ops {
		fmt.Fprintf(&b, "case %s:\n%s\n", RequestName(op.Name), OpName(op.Name))
	}
	b.WriteString("}\n}\n\n")

	b.WriteString("// Name is op's name on every transport: the operation's, in kebab case.\nfunc Name(op Op) string {\nmatch op {\n")
	for _, op := range ops {
		fmt.Fprintf(&b, "case %s:\n%s\n", OpName(op.Name), lit(Kebab(op.Name)))
	}
	b.WriteString("}\n}\n\n")

	b.WriteString("// Doc is what op does: its doc comment, or its signature.\nfunc Doc(op Op) string {\nmatch op {\n")
	for _, op := range ops {
		d := docs[op.Name]
		if d == "" {
			d = g.signature(op)
		}
		fmt.Fprintf(&b, "case %s:\n%s\n", OpName(op.Name), lit(d))
	}
	b.WriteString("}\n}\n\n")

	b.WriteString("")
	b.WriteString("// Schema is the JSON schema of op's arguments: an object whose keys are\n// its parameters' JSON keys, or the fields of its one record parameter.\nfunc Schema(op Op) json.Value {\nmatch op {\n")
	for _, op := range ops {
		fmt.Fprintf(&b, "case %s:\njson.Literal(%s)\n", OpName(op.Name), lit(g.arguments(op)))
	}
	b.WriteString("}\n}\n\n")

	b.WriteString("// ReplySchema is the JSON schema of op's reply: the value of its done\n// Outcome, null for an operation with no value.\nfunc ReplySchema(op Op) json.Value {\nmatch op {\n")
	for _, op := range ops {
		fmt.Fprintf(&b, "case %s:\njson.Literal(%s)\n", OpName(op.Name), lit(g.replySchema(op)))
	}
	b.WriteString("}\n}\n\n")

	b.WriteString("// FailureSchema is the JSON schema of f's wire JSON form: the tagged\n// object every transport writes a record failure as, or the union value\n// its variants write. NoFailure conforms to nothing.\nfunc FailureSchema(f Failure) json.Value {\nmatch f {\n")
	if len(g.fails) == 0 {
		fmt.Fprintf(&b, "case %s:\njson.Literal(%s)\n", NoFailure, lit("false"))
	} else {
		for _, f := range g.sortedFails() {
			fmt.Fprintf(&b, "case %s:\njson.Literal(%s)\n", g.variant(f), lit(g.failureSchema(f)))
		}
	}
	b.WriteString("}\n}\n\n")

	g.callFunc(&b, capName, ops)
	g.client(&b, capName, ops)
	g.laws(&b, capName, ops)
	return b.String()
}

// callFunc writes Call, the one dispatch.
func (g *hubGen) callFunc(b *strings.Builder, capName string, ops []Op) {
	fmt.Fprintf(b, "// Call answers r on the bound %s: the operation's value as its\n// Reply, or its typed failure as its Failure. It fails nothing.\n", capName)
	fmt.Fprintf(b, "func Call(r Request) Outcome needs %s {\nmatch r {\n", capName)
	for _, op := range ops {
		if len(op.Params) == 0 {
			fmt.Fprintf(b, "case %s:\n", RequestName(op.Name))
		} else {
			fmt.Fprintf(b, "case %s as x:\n", RequestName(op.Name))
		}
		var args []string
		for _, p := range op.Params {
			args = append(args, "x."+FieldName(p.Name))
		}
		call := fmt.Sprintf("%s.%s(%s)", capName, op.Name, strings.Join(args, ", "))
		if op.Result != nil {
			call = "let v = " + call
		}
		b.WriteString(call)
		if len(op.Fails) > 0 {
			b.WriteString(" catch {\n")
			for _, f := range op.Fails {
				fmt.Fprintf(b, "case %s as e:\nreturn Rejected{Failure: %s{E: e}}\n", g.expr(f), g.variant(f))
			}
			b.WriteString("}")
		}
		b.WriteString("\n")
		if op.Result != nil {
			fmt.Fprintf(b, "Done{Reply: %s{Value: v}}\n", ReplyName(op.Name))
		} else {
			fmt.Fprintf(b, "Done{Reply: %s}\n", ReplyName(op.Name))
		}
	}
	b.WriteString("}\n}\n\n")
}

// hasTransport reports whether op's failure row already contains rpc.Transport.
func (g *hubGen) hasTransport(op Op) bool {
	for _, f := range op.Fails {
		if g.expr(f) == "rpc.Transport" {
			return true
		}
	}
	return false
}

// freshName returns base unless it clashes with a parameter name in ops or an
// imported package name, in which case it appends a small integer suffix.
func (g *hubGen) freshName(base string, ops []Op) string {
	used := map[string]bool{}
	for _, name := range g.imp.Map() {
		used[name] = true
	}
	for _, op := range ops {
		for _, p := range op.Params {
			used[p.Name] = true
		}
	}
	if !used[base] {
		return base
	}
	for i := 0; ; i++ {
		cand := fmt.Sprintf("%s%d", base, i)
		if !used[cand] {
			return cand
		}
	}
}

// opFuncSig formats the parameter list, return type, and failure row of op
// (everything after "func" or "func Name").
func (g *hubGen) opFuncSig(op Op, named bool) string {
	var params []string
	for _, p := range op.Params {
		if named {
			params = append(params, p.Name+" "+g.expr(p.Type))
		} else {
			params = append(params, g.expr(p.Type))
		}
	}
	sig := "(" + strings.Join(params, ", ") + ")"
	if op.Result != nil {
		sig += " " + g.expr(op.Result)
	}
	if len(op.Fails) > 0 {
		var fs []string
		for _, f := range op.Fails {
			fs = append(fs, g.expr(f))
		}
		sig += " fails " + strings.Join(fs, " | ")
	}
	return sig
}

// client writes Client (zero-overhead typed per-operation invokes implementing
// the contract, built from a concrete provider or the Context in force) and
// CheckedClient (erased Request -> Outcome calls returning rpc.Transport on a
// mismatched reply or an outside-row failure).
func (g *hubGen) client(b *strings.Builder, capName string, ops []Op) {
	pkgName := APIDir(lastElem(g.path))
	var fields []string
	for _, op := range ops {
		fields = append(fields, "op"+op.Name+" func"+g.opFuncSig(op, false))
	}
	fmt.Fprintf(b, "// Client provides %s by invoking typed per-operation handlers directly:\n// a direct call returns its exact value or declared failure row with no Outcome boxing.\n", capName)
	fmt.Fprintf(b, "type Client { %s } implements %s\n\n", strings.Join(fields, ", "), capName)

	innerVar := g.freshName("inner", ops)
	fmt.Fprintf(b, "// NewClient is the %s that invokes %s directly per operation.\nfunc NewClient(%s %s) Client {\nClient{\n", capName, innerVar, innerVar, capName)
	for _, op := range ops {
		var args []string
		for _, p := range op.Params {
			args = append(args, p.Name)
		}
		prefix := ""
		if len(op.Fails) > 0 {
			prefix = "try "
		}
		fmt.Fprintf(b, "op%s: func%s { %s%s.%s(%s) },\n", op.Name, g.opFuncSig(op, true), prefix, innerVar, op.Name, strings.Join(args, ", "))
	}
	b.WriteString("}\n}\n\n")

	heldVar := g.freshName("held", ops)
	fmt.Fprintf(b, "// ClientInForce is the %s that invokes the provider currently in force.\nfunc ClientInForce() Client needs %s {\nlet %s = scope.InForce[%s]()\nClient{\n", capName, capName, heldVar, capName)
	for _, op := range ops {
		var args []string
		for _, p := range op.Params {
			args = append(args, p.Name)
		}
		prefix := ""
		if len(op.Fails) > 0 {
			prefix = "try "
		}
		fmt.Fprintf(b, "op%s: func%s { with %s { %s%s.%s(%s) } },\n", op.Name, g.opFuncSig(op, true), heldVar, prefix, capName, op.Name, strings.Join(args, ", "))
	}
	b.WriteString("}\n}\n")

	for _, op := range ops {
		var params, args []string
		for _, p := range op.Params {
			params = append(params, p.Name+" "+g.expr(p.Type))
			args = append(args, p.Name)
		}
		sig := fmt.Sprintf("func %s(%s)", op.Name, strings.Join(append([]string{"client Client"}, params...), ", "))
		if op.Result != nil {
			sig += " " + g.expr(op.Result)
		}
		if len(op.Fails) > 0 {
			var fs []string
			for _, f := range op.Fails {
				fs = append(fs, g.expr(f))
			}
			sig += " fails " + strings.Join(fs, " | ")
		}
		prefix := ""
		if len(op.Fails) > 0 {
			prefix = "try "
		}
		fmt.Fprintf(b, "\n// %s invokes %s's %s directly.\n%s {\n%sclient.op%s(%s)\n}\n", op.Name, capName, op.Name, sig, prefix, op.Name, strings.Join(args, ", "))
	}

	fmt.Fprintf(b, "\n// CheckedClient carries erased %s requests over send and validates each\n// Outcome against the requested operation, failing rpc.Transport on a\n// sibling reply or a failure outside the operation's row.\n", capName)
	b.WriteString("type CheckedClient { send func(r Request) Outcome fails rpc.Transport }\n\n")
	b.WriteString("// NewCheckedClient is the CheckedClient that send answers.\nfunc NewCheckedClient(send own func(r Request) Outcome fails rpc.Transport) CheckedClient { CheckedClient{send: send} }\n")

	for _, op := range ops {
		var params, fields []string
		for _, p := range op.Params {
			params = append(params, p.Name+" "+g.expr(p.Type))
			fields = append(fields, FieldName(p.Name)+": "+p.Name)
		}
		sig := fmt.Sprintf("func %sChecked(%s)", op.Name, strings.Join(append([]string{"client CheckedClient"}, params...), ", "))
		if op.Result != nil {
			sig += " " + g.expr(op.Result)
		}
		var fs []string
		for _, f := range op.Fails {
			fs = append(fs, g.expr(f))
		}
		if !g.hasTransport(op) {
			fs = append(fs, "rpc.Transport")
		}
		sig += " fails " + strings.Join(fs, " | ")
		req := RequestName(op.Name)
		if len(fields) > 0 {
			req += "{" + strings.Join(fields, ", ") + "}"
		}
		fmt.Fprintf(b, "\n// %sChecked sends %s's %s over send and validates its Outcome.\n%s {\n", op.Name, capName, op.Name, sig)
		fmt.Fprintf(b, "match try client.send(%s) {\ncase Done as done:\nmatch done.Reply {\n", req)
		if op.Result != nil {
			fmt.Fprintf(b, "case %s as reply:\nreply.Value\n", ReplyName(op.Name))
		} else {
			fmt.Fprintf(b, "case %s:\n", ReplyName(op.Name))
		}
		if len(ops) > 1 {
			fmt.Fprintf(b, "case _:\nreturn rpc.Transport{Reason: %s}\n", lit(pkgName+": "+op.Name+" was answered with the value of another operation"))
		}
		b.WriteString("}\n")
		outside := lit(pkgName + ": " + op.Name + " was answered with a failure outside its row")
		if len(op.Fails) == 0 {
			fmt.Fprintf(b, "case Rejected:\nreturn rpc.Transport{Reason: %s}\n}\n}\n", outside)
			continue
		}
		b.WriteString("case Rejected as rejected:\nmatch rejected.Failure {\n")
		for _, f := range op.Fails {
			fmt.Fprintf(b, "case %s as failure:\nreturn failure.E\n", g.variant(f))
		}
		if !g.covers(op) {
			fmt.Fprintf(b, "case _:\nreturn rpc.Transport{Reason: %s}\n", outside)
		}
		b.WriteString("}\n}\n}\n")
	}
	b.WriteString("\n")
}

// laws writes Values, the helpers and the two laws.
func (g *hubGen) laws(b *strings.Builder, capName string, ops []Op) {
	var values []string
	for _, op := range ops {
		if op.Result != nil {
			values = append(values, op.Name+" "+g.expr(op.Result))
		}
	}
	b.WriteString("// Values holds a value of each operation's value type, so a law can\n// answer any operation.\n")
	if len(values) == 0 {
		b.WriteString("type Values {}\n\n")
	} else {
		fmt.Fprintf(b, "type Values { %s }\n\n", strings.Join(values, ", "))
	}

	b.WriteString("// inRow reports whether f is a failure of op's row.\nfunc inRow(op Op, f Failure) bool {\nmatch op {\n")
	var none []string
	for _, op := range ops {
		if len(op.Fails) == 0 {
			none = append(none, OpName(op.Name))
			continue
		}
		var names []string
		for _, f := range op.Fails {
			names = append(names, g.variant(f))
		}
		fmt.Fprintf(b, "case %s:\nmatch f {\ncase %s:\ntrue\n", OpName(op.Name), strings.Join(names, ", "))
		if !g.covers(op) {
			b.WriteString("case _:\nfalse\n")
		}
		b.WriteString("}\n")
	}
	if len(none) > 0 {
		fmt.Fprintf(b, "case %s:\nfalse\n", strings.Join(none, ", "))
	}
	b.WriteString("}\n}\n\n")

	b.WriteString("// Given is what a law gives a call: a value of each operation's value\n// type, a failure, and whether the call fails with it.\ntype Given { Values Values, Failure Failure, Failing bool }\n\n")
	b.WriteString("// OutcomeOf is the Outcome g gives r: its failure when g fails and the\n// failure is in the row of r's operation, else the operation's value\n// from g. It is always an Outcome r's operation can have.\nfunc OutcomeOf(r Request, g Given) Outcome {\nif g.Failing && inRow(OpOf(r), g.Failure) {\nreturn Rejected{Failure: g.Failure}\n}\nmatch r {\n")
	for _, op := range ops {
		fmt.Fprintf(b, "case %s:\n", RequestName(op.Name))
		if op.Result != nil {
			fmt.Fprintf(b, "Done{Reply: %s{Value: g.Values.%s}}\n", ReplyName(op.Name), op.Name)
		} else {
			fmt.Fprintf(b, "Done{Reply: %s}\n", ReplyName(op.Name))
		}
	}
	b.WriteString("}\n}\n\n")

	gVar := g.freshName("g", ops)
	sentVar := g.freshName("sent", ops)
	fmt.Fprintf(b, "// scripted is a Client that keeps each Request it is sent and answers %s.\nfunc scripted(%s Given, %s sync.Ref[[]Request]) Client {\nClient{\n", gVar, gVar, sentVar)
	for _, op := range ops {
		var fields []string
		for _, p := range op.Params {
			fields = append(fields, FieldName(p.Name)+": "+p.Name)
		}
		req := RequestName(op.Name)
		if len(fields) > 0 {
			req += "{" + strings.Join(fields, ", ") + "}"
		}
		rsVar := g.freshName("rs", []Op{op})
		errVar := g.freshName("err", []Op{op})
		fmt.Fprintf(b, "op%s: func%s {\n%s.Update(func(%s []Request) []Request { %s.Append(%s) })\n", op.Name, g.opFuncSig(op, true), sentVar, rsVar, rsVar, req)
		if len(op.Fails) > 0 {
			fmt.Fprintf(b, "if %s.Failing {\nmatch %s.Failure {\n", gVar, gVar)
			for _, f := range op.Fails {
				fmt.Fprintf(b, "case %s as %s:\nreturn %s.E\n", g.variant(f), errVar, errVar)
			}
			if !g.covers(op) {
				b.WriteString("case _:\n")
			}
			b.WriteString("}\n}\n")
		}
		if op.Result != nil {
			fmt.Fprintf(b, "%s.Values.%s\n", gVar, op.Name)
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n}\n\n")

	b.WriteString("// callChecked dispatches r through client and encodes its typed outcome.\nfunc callChecked(client CheckedClient, r Request) Outcome fails rpc.Transport {\nmatch r {\n")
	for _, op := range ops {
		if len(op.Params) == 0 {
			fmt.Fprintf(b, "case %s:\n", RequestName(op.Name))
		} else {
			fmt.Fprintf(b, "case %s as x:\n", RequestName(op.Name))
		}
		args := []string{"client"}
		for _, p := range op.Params {
			args = append(args, "x."+FieldName(p.Name))
		}
		call := fmt.Sprintf("%sChecked(%s)", op.Name, strings.Join(args, ", "))
		if op.Result != nil {
			call = "let v = " + call
		}
		b.WriteString(call + " catch {\n")
		for _, f := range op.Fails {
			b.WriteString("case " + g.expr(f) + " as e:\nreturn Rejected{Failure: " + g.variant(f) + "{E: e}}\n")
		}
		if !g.hasTransport(op) {
			b.WriteString("case rpc.Transport as t:\nreturn t\n")
		}
		b.WriteString("}\n")
		if op.Result != nil {
			b.WriteString("Done{Reply: " + ReplyName(op.Name) + "{Value: v}}\n")
		} else {
			b.WriteString("Done{Reply: " + ReplyName(op.Name) + "}\n")
		}
	}
	b.WriteString("}\n}\n\n")

	fmt.Fprintf(b, "// CallIsTheOperation: Call(r) calls r's operation once, with r's\n// arguments, and answers its value or failure as r's own Outcome.\nlaw CallIsTheOperation(r Request, g Given) {\nlet want = OutcomeOf(r, g)\nlet sent = sync.NewRef[[]Request]([]Request{})\nlet got = with context { %s: scripted(g, sent) } { Call(r) }\ngot == want && sent.Get() == []Request{r}\n}\n\n", capName)
	fmt.Fprintf(b, "// ClientIsCall: a direct Client and a CheckedClient over Call both\n// answer each call as the provider Call is bound to does.\nlaw ClientIsCall(r Request, g Given) {\nlet want = OutcomeOf(r, g)\nlet sent = sync.NewRef[[]Request]([]Request{})\nlet inner = scripted(g, sent)\nlet outer = NewClient(inner)\nlet got = with context { %s: outer } { Call(r) }\nlet sentChecked = sync.NewRef[[]Request]([]Request{})\nlet innerChecked = scripted(g, sentChecked)\nlet checked = NewCheckedClient(func(q Request) Outcome fails rpc.Transport {\nwith context { %s: innerChecked } { Call(q) }\n})\nlet gotChecked = callChecked(checked, r) catch {\ncase rpc.Transport:\nreturn false\n}\ngot == want && sent.Get() == []Request{r} && gotChecked == want && sentChecked.Get() == []Request{r}\n}\n", capName, capName)

	b.WriteString("// tagObject is v with \"_tag\": tag as its first member when v is an\n// object, else v. A record failure's wire form carries its tag, which is\n// the type's name, not the hub variant's.\nfunc tagObject(tag string, v json.Value) json.Value {\nmatch v {\ncase json.Object as o:\nlet mut members = []json.Member{json.Member{Key: \"_tag\", Value: json.Str{Value: tag}}}\nfor m in o.Members {\nmembers = members.Append(m)\n}\njson.Object{Members: members}\ncase json.Null, json.Boolean, json.Num, json.Str, json.Array:\nv\n}\n}\n\n")
	b.WriteString("// fitsJSON reports whether v conforms to raw, a JSON schema; false\n// when raw is no schema.\nfunc fitsJSON(raw json.Value, v json.Value) bool {\nlet s = jsonschema.Of(raw) catch {\ncase _:\nreturn false\n}\njsonschema.Conforms(s, v)\n}\n\n")

	b.WriteString("// ReplyFitsItsSchema: the outcome of r under g conforms to the JSON\n// schema of its operation's reply when done, and to that of its failure\n// when rejected.\nlaw ReplyFitsItsSchema(r Request, g Given) {\nlet o = OutcomeOf(r, g)\nmatch o {\ncase Done as done:\nmatch done.Reply {\n")
	for _, op := range ops {
		if op.Result != nil {
			fmt.Fprintf(b, "case %s as reply:\nfitsJSON(ReplySchema(%s), json.Literal(rpc.Encode(reply.Value)))\n", ReplyName(op.Name), OpName(op.Name))
		} else {
			fmt.Fprintf(b, "case %s:\nfitsJSON(ReplySchema(%s), json.Null)\n", ReplyName(op.Name), OpName(op.Name))
		}
	}
	b.WriteString("}\ncase Rejected as rejected:\nmatch rejected.Failure {\n")
	if len(g.fails) == 0 {
		fmt.Fprintf(b, "case %s:\ntrue\n", NoFailure)
	}
	for _, f := range g.sortedFails() {
		fmt.Fprintf(b, "case %s as failure:\n", g.variant(f))
		if tag := failureTag(f); tag != "" {
			fmt.Fprintf(b, "fitsJSON(FailureSchema(rejected.Failure), tagObject(%s, json.Literal(rpc.Encode(failure.E))))\n", lit(tag))
		} else {
			b.WriteString("fitsJSON(FailureSchema(rejected.Failure), json.Literal(rpc.Encode(failure.E)))\n")
		}
	}
	b.WriteString("}\n}\n}\n")
}

// The JSON schema of an operation's arguments (moved here from mcpgen).

// Flat is the JSON key of op's only parameter when it is a record whose
// fields are the arguments; "" otherwise.
func Flat(op Op) string {
	if len(op.Params) == 1 {
		if _, ok := recordOf(op.Params[0].Type); ok {
			return paramKey(op.Params[0].Name)
		}
	}
	return ""
}

// arguments is the JSON schema text of op's arguments.
func (g *hubGen) arguments(op Op) string {
	g.defs, g.defined, g.recur = nil, nil, nil
	if Flat(op) != "" {
		return g.document(g.schema(op.Params[0].Type, map[*check.Named]bool{}, op.Name+" "+op.Params[0].Name))
	}
	var props, required []string
	for _, p := range op.Params {
		key := paramKey(p.Name)
		props = append(props, jsonQuote(key)+":"+g.schema(p.Type, map[*check.Named]bool{}, op.Name+" "+p.Name))
		required = append(required, jsonQuote(key))
	}
	return g.document(object(props, required))
}

// replySchema is the JSON schema text of op's reply: the value its done
// Outcome carries, null when the operation has none.
func (g *hubGen) replySchema(op Op) string {
	if op.Result == nil {
		return `{"type":"null"}`
	}
	g.defs, g.defined, g.recur = nil, nil, nil
	return g.document(g.schema(op.Result, map[*check.Named]bool{}, op.Name+" reply"))
}

// failureSchema is the JSON schema text of f's wire JSON form. A record
// failure is an object tagged with its type's name, which is its JSON tag
// (not its hub variant, which may be <Name>Failure); a union failure is
// its variants' tagged objects. No other failure reaches a hub.
func (g *hubGen) failureSchema(f check.Type) string {
	g.defs, g.defined, g.recur = nil, nil, nil
	n, ok := unalias(f).(*check.Named)
	if !ok {
		g.fail("%s: the failure %s is not a record or a union of records", g.op, f)
		return "{}"
	}
	where := n.Obj.Name + " failure"
	switch s := n.Underlying().(type) {
	case *check.Struct:
		rec := g.record(n, s, failureTag(f), map[*check.Named]bool{}, where)
		return g.document(withDescription(rec, g.typeDoc(n)))
	case *check.Union:
		return g.document(g.named(n, map[*check.Named]bool{}, where))
	}
	g.fail("%s: the failure %s is not a record or a union of records", g.op, f)
	return "{}"
}

// sortedFails is g.fails in the order FailureSchema and ReplyFitsItsSchema
// write their arms: by hub variant. The Failure union keeps the row order of
// the failures, which a fixture may declare in another order than its rows.
func (g *hubGen) sortedFails() []check.Type {
	fails := slices.Clone(g.fails)
	slices.SortFunc(fails, func(a, b check.Type) int { return strings.Compare(g.variant(a), g.variant(b)) })
	return fails
}

// document is the schema root s with the "$defs" of the recursive types
// its walk reached as its last member; s itself when it reached none.
func (g *hubGen) document(s string) string {
	if len(g.defs) == 0 {
		return s
	}
	return s[:len(s)-1] + `,"$defs":{` + strings.Join(g.defs, ",") + "}}"
}

// defKey is the "$defs" key of the named type n: its package's import path,
// a dot and its name with its type arguments, as in "app/scene.Node", so
// two packages' types of one name have two keys.
func (g *hubGen) defKey(n *check.Named) string {
	s := n.String()
	if p := n.Obj.Pkg; p != nil {
		path := p.Path
		if p == g.pkg {
			path = g.path
		}
		if path != "" {
			args := ""
			if i := strings.IndexByte(s, '['); i >= 0 {
				args = s[i:]
			}
			s = path + "." + n.Obj.Name + args
		}
	}
	return s
}

// defRef is the schema that refers to the "$defs" entry key: its key as a
// JSON pointer token (RFC 6901: ~ as ~0, / as ~1).
func defRef(key string) string {
	return `{"$ref":` + jsonQuote("#/$defs/"+strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")) + "}"
}

// paramKey is the JSON key of the Request field of the parameter name.
func paramKey(name string) string {
	return check.WireFieldName(&check.Field{Name: FieldName(name)})
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func withDescription(s, desc string) string {
	if desc == "" {
		return s
	}
	if s == "{}" {
		return `{"description":` + jsonQuote(desc) + "}"
	}
	return s[:len(s)-1] + `,"description":` + jsonQuote(desc) + "}"
}

func (g *hubGen) typeDoc(n *check.Named) string {
	if n == nil {
		return ""
	}
	if n.Obj != nil && n.Obj.Decl != nil && n.Obj.Decl.Doc != nil {
		return docText(n.Obj.Decl.Doc)
	}
	if n.Orig != nil && n.Orig.Obj != nil && n.Orig.Obj.Decl != nil && n.Orig.Obj.Decl.Doc != nil {
		return docText(n.Orig.Obj.Decl.Doc)
	}
	return ""
}

func (g *hubGen) pkgFieldDocs(pkg *check.Package) (map[*check.Field]string, map[fieldPosKey]string) {
	if pkg == nil {
		return nil, nil
	}
	if docs, ok := g.fieldDocs[pkg]; ok {
		return docs, g.fieldPos[pkg]
	}
	if g.fieldDocs == nil {
		g.fieldDocs = map[*check.Package]map[*check.Field]string{}
		g.fieldPos = map[*check.Package]map[fieldPosKey]string{}
	}
	docs := map[*check.Field]string{}
	posMap := map[fieldPosKey]string{}
	for _, t := range pkg.Types {
		if t.Decl == nil {
			continue
		}
		st, ok := t.Decl.Spec.(*syntax.StructType)
		if !ok || st.Fields == nil {
			continue
		}
		for _, fd := range st.Fields.List {
			if fd.Include || fd.Doc == nil {
				continue
			}
			d := docText(fd.Doc)
			if d == "" {
				continue
			}
			for _, name := range fd.Names {
				if pkg.Info != nil && pkg.Info.Defs != nil {
					if cf, ok := pkg.Info.Defs[name].(*check.Field); ok {
						docs[cf] = d
					}
				}
				posMap[fieldPosKey{pos: name.Pos(), name: name.Name}] = d
			}
		}
	}
	g.fieldDocs[pkg] = docs
	g.fieldPos[pkg] = posMap
	return docs, posMap
}

func (g *hubGen) fieldDocInPkg(pkg *check.Package, orig *check.Field) (string, bool) {
	if pkg == nil || orig == nil {
		return "", false
	}
	docs, posMap := g.pkgFieldDocs(pkg)
	if len(docs) > 0 {
		if d, ok := docs[orig]; ok {
			return d, true
		}
	}
	if pkg.Info == nil || pkg.Info.Defs == nil {
		if d, ok := posMap[fieldPosKey{pos: orig.Pos, name: orig.Name}]; ok {
			return d, true
		}
	}
	return "", false
}

func (g *hubGen) structFieldDoc(n *check.Named, f *check.Field) string {
	if n == nil || f == nil {
		return ""
	}
	orig := f.Origin()
	if n.Obj != nil {
		if d, ok := g.fieldDocInPkg(n.Obj.Pkg, orig); ok {
			return d
		}
	}
	if n.Orig != nil && n.Orig.Obj != nil {
		if d, ok := g.fieldDocInPkg(n.Orig.Obj.Pkg, orig); ok {
			return d
		}
	}
	for cur := n.Defined(); cur != nil; {
		dn, ok := unalias(cur).(*check.Named)
		if !ok {
			break
		}
		if dn.Obj != nil {
			if d, ok := g.fieldDocInPkg(dn.Obj.Pkg, orig); ok {
				return d
			}
		}
		if dn.Orig != nil && dn.Orig.Obj != nil {
			if d, ok := g.fieldDocInPkg(dn.Orig.Obj.Pkg, orig); ok {
				return d
			}
		}
		cur = dn.Defined()
	}
	return ""
}

// object is an object schema with the properties props (each `"key":schema`)
// and the required keys.
func object(props, required []string) string {
	s := `{"type":"object","properties":{` + strings.Join(props, ",") + `}`
	if len(required) > 0 {
		s += `,"required":[` + strings.Join(required, ",") + `]`
	}
	return s + "}"
}

// recordOf is t's struct when t is a declared record (not a union).
func recordOf(t check.Type) (*check.Struct, bool) {
	n, ok := unalias(t).(*check.Named)
	if !ok || check.PairOf(n) != nil || check.RefinementOf(n) != nil || check.WireFormOf(n) != check.WireDefault {
		return nil, false
	}
	s, ok := n.Underlying().(*check.Struct)
	return s, ok
}

// underOf is t's underlying type, through aliases and a declared name.
func underOf(t check.Type) check.Type {
	if n, ok := unalias(t).(*check.Named); ok {
		return n.Underlying()
	}
	return unalias(t)
}

// PayloadOf is the type of the one field of the single-field variant of a
// two-variant union t (the form WireOmittable and WireNullable require), or
// nil: with check.WireFormOf, the one reader of a declared JSON form, for
// the hub's schemas and tsproj's (no std membership by name).
func PayloadOf(t check.Type) check.Type {
	u, ok := underOf(t).(*check.Union)
	if !ok {
		return nil
	}
	for _, v := range u.Variants {
		if s, ok := underOf(v).(*check.Struct); ok && len(s.Fields) == 1 {
			return s.Fields[0].Type
		}
	}
	return nil
}

// formSchema is the JSON schema of a type that declares its JSON form
// (WireForm; docs/spec/types.md, Codecs), by the form and not by its name,
// so any module's type of that form has the same schema. ok is false for
// WireDefault and for WireOmittable, which is a record field's (record)
// and keeps its tagged form elsewhere.
func (g *hubGen) formSchema(n *check.Named, seen map[*check.Named]bool, where string) (string, bool) {
	switch check.WireFormOf(n) {
	case check.WireBare:
		// A bare union is any of its variants' values; std json's Value,
		// every JSON value, is the case that matters.
		return `{}`, true
	case check.WireNumberText:
		return `{"type":"number"}`, true
	case check.WireNullable:
		if p := PayloadOf(n); p != nil {
			return `{"anyOf":[` + g.schema(p, seen, where) + `,{"type":"null"}]}`, true
		}
	case check.WireMembers:
		if s, ok := n.Underlying().(*check.Struct); ok && len(s.Fields) == 1 {
			if list, ok := underOf(s.Fields[0].Type).(*check.Slice); ok {
				if entry, ok := underOf(list.Elem).(*check.Struct); ok && len(entry.Fields) == 2 {
					return `{"type":"object","additionalProperties":` + g.schema(entry.Fields[1].Type, seen, where) + `}`, true
				}
			}
		}
		return `{"type":"object"}`, true
	}
	return "", false
}

// schema is the JSON schema of t's JSON form (docs/spec/types.md, Codecs
// 2): where names the parameter for a refusal.
func (g *hubGen) schema(t check.Type, seen map[*check.Named]bool, where string) string {
	pendingDoc := g.pendingFieldDoc
	g.pendingFieldDoc = ""
	suppress := g.suppressNamed
	g.suppressNamed = false
	if pendingDoc != "" {
		suppress = true
	}
	return withDescription(g.schemaBody(t, seen, where, suppress), pendingDoc)
}

func (g *hubGen) schemaBody(t check.Type, seen map[*check.Named]bool, where string, suppressNamed bool) string {
	t = unalias(t)
	switch u := t.(type) {
	case *check.Basic:
		switch u.Kind {
		case check.Bool:
			return `{"type":"boolean"}`
		case check.String:
			return `{"type":"string"}`
		case check.Int, check.Int8, check.Int16, check.Int32, check.Int64, check.Uint, check.Uint8, check.Uint16, check.Uint32, check.Uint64:
			return `{"type":"integer"}`
		case check.Float32, check.Float64:
			return `{"type":"number"}`
		}
	case *check.Slice:
		return `{"type":"array","items":` + g.schema(u.Elem, seen, where) + `}`
	case *check.Array:
		return `{"type":"array","items":` + g.schema(u.Elem, seen, where) + fmt.Sprintf(`,"minItems":%d,"maxItems":%d}`, u.Len, u.Len)
	case *check.Tuple:
		var items []string
		for _, e := range u.Types {
			items = append(items, g.schema(e, seen, where))
		}
		return `{"type":"array","prefixItems":[` + strings.Join(items, ",") + `]}`
	case *check.Map:
		return `{"type":"object","additionalProperties":` + g.schema(u.Elem, seen, where) + `}`
	case *check.Named:
		g.suppressNamed = suppressNamed
		return g.named(u, seen, where)
	}
	g.fail("%s.%s: %s has the type %s, which has no JSON schema here", g.op, where, where, t)
	return "{}"
}

func (g *hubGen) named(n *check.Named, seen map[*check.Named]bool, where string) string {
	suppress := g.suppressNamed
	g.suppressNamed = false
	typeDoc := g.typeDoc(n)
	if s, ok := g.formSchema(n, seen, where); ok {
		if !suppress {
			return withDescription(s, typeDoc)
		}
		return s
	}
	if check.PairOf(n) != nil {
		if suppress {
			g.suppressNamed = true
		} else if typeDoc != "" {
			g.pendingFieldDoc = typeDoc
		}
	}
	if p := check.PairOf(n); p != nil {
		return g.schema(p.Base, seen, where)
	}
	if check.RefinementOf(n) != nil {
		g.suppressNamed = true
		s := g.schema(n.Underlying(), seen, where)
		if !suppress {
			return withDescription(s, typeDoc)
		}
		return s
	}
	if len(g.defined) > 0 {
		if key := g.defKey(n); g.defined[key] {
			return defRef(key)
		}
	}
	for s := range seen {
		if s.String() == n.String() {
			// A type reached again inside its own walk is written once, under
			// "$defs", and referred to: the walk of n that is running
			// writes the entry when it ends.
			key := g.defKey(n)
			if g.recur == nil {
				g.recur = map[string]bool{}
			}
			g.recur[key] = true
			return defRef(key)
		}
	}
	s := g.body(n, seen, where)
	if len(g.recur) > 0 {
		if key := g.defKey(n); g.recur[key] {
			if g.defined == nil {
				g.defined = map[string]bool{}
			}
			g.defined[key] = true
			s = withDescription(s, typeDoc)
			g.defs = append(g.defs, jsonQuote(key)+":"+s)
			return defRef(key)
		}
	}
	if !suppress {
		return withDescription(s, typeDoc)
	}
	return s
}

// body is the schema of the named type n written out, n on the walk.
func (g *hubGen) body(n *check.Named, seen map[*check.Named]bool, where string) string {
	seen[n] = true
	defer delete(seen, n)
	switch u := n.Underlying().(type) {
	case *check.Struct:
		return g.record(n, u, "", seen, where)
	case *check.Union:
		var vs []string
		for _, v := range u.Variants {
			vn, ok := unalias(v).(*check.Named)
			if !ok {
				g.fail("%s.%s: a variant of %s is not a record", g.op, where, n)
				return "{}"
			}
			s, ok := vn.Underlying().(*check.Struct)
			if !ok {
				g.fail("%s.%s: the variant %s of %s is not a record", g.op, where, vn, n)
				return "{}"
			}
			vs = append(vs, withDescription(g.record(vn, s, vn.Obj.Name, seen, where), g.typeDoc(vn)))
		}
		return `{"anyOf":[` + strings.Join(vs, ",") + `]}`
	case *check.Basic, *check.Slice, *check.Map, *check.Tuple, *check.Array:
		return g.schema(u, seen, where)
	}
	g.fail("%s.%s: %s has the type %s, which has no JSON schema here", g.op, where, where, n)
	return "{}"
}

// record is the object schema of s; tag, when set, is the union variant's
// "_tag". A json.Optional field is not required.
func (g *hubGen) record(owner *check.Named, s *check.Struct, tag string, seen map[*check.Named]bool, where string) string {
	var props, required []string
	if tag != "" {
		props = append(props, `"_tag":{"const":`+jsonQuote(tag)+`}`)
		required = append(required, `"_tag"`)
	}
	for _, f := range s.Fields {
		g.pendingFieldDoc = g.structFieldDoc(owner, f)
		key := check.WireFieldName(f)
		if check.WireFormOf(unalias(f.Type)) == check.WireOmittable {
			if p := PayloadOf(f.Type); p != nil {
				props = append(props, jsonQuote(key)+":"+g.schema(p, seen, where))
				continue
			}
		}
		props = append(props, jsonQuote(key)+":"+g.schema(f.Type, seen, where))
		required = append(required, jsonQuote(key))
	}
	g.pendingFieldDoc = ""
	return object(props, required)
}
