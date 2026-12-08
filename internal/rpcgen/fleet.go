// fleet.go writes the fleet client of an operation type (`ergo gen fleet`;
// docs/spec/api.md, ergo gen fleet; wf10 FLEET-REMOTE-CALL): the Ergo
// package <pkg>fleet beside the contract's package, over its hub and module
// fleet's package remote, in one file, fleet.ergo:
//
//   - Client, with Local(provider) and Remote(link, cell): one call site
//     calls the operation type in this process or at the owner of a cell;
//   - a function per operation, whose row is the operation's and exactly
//     remote.PeerUnreachable and remote.OutcomeUnknown;
//   - Serve, the owner's side: a call's text answered through the hub's
//     Call;
//   - wireNames, the table of the contract's tags and keys under which
//     module fleet's package wire writes the payload (FLEET-REMOTE-FRAMED
//     r2): a call's request and its outcome are binary, derived by the
//     compiler from the hub's types;
//   - the law WireAgrees: the payload reads back what the derived JSON
//     codec reads back, for every request and outcome;
//   - the law Agrees: a remote call over remote.Loopback answers what the
//     local call answers, but for the two failures the wire adds, each
//     with the provider's runs the model's laws allow.
package rpcgen

import (
	"fmt"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
)

// FleetRemote is the import path of module fleet's package remote.
const FleetRemote = "github.com/cevr/ergo/modules/fleet/remote"

// FleetOwner is the import path of module fleet's package owner.
const FleetOwner = "github.com/cevr/ergo/modules/fleet/owner"

// FleetWire is the import path of module fleet's package wire.
const FleetWire = "github.com/cevr/ergo/modules/fleet/wire"

// fleetFixed are the fleet package's own declarations.
var fleetFixed = []string{"Client", "Local", "Remote", "Serve", "Agrees", "WireAgrees", "wireNames", "scripted", "callAt"}

// fleetLocals are the names a generated function uses beside the
// operation's parameters.
var fleetLocals = map[string]bool{"client": true, "done": true, "rejected": true, "reply": true, "failure": true, "script": true, "given": true, "err": true}

// GenerateFleet writes the fleet client of the operation type opName of
// pkg, whose import path is path, over the hub at apiPath.
func GenerateFleet(pkg *check.Package, path, opName, apiPath string) (Files, error) {
	ops, digest, err := Contract(pkg, path, opName)
	if err != nil {
		return Files{}, err
	}
	api := lastElem(apiPath)
	imp := NewImports()
	imp.AddFixedMap(map[string]string{"json": "json", "sync": "sync", apiPath: api, FleetRemote: "remote", FleetOwner: "owner", FleetWire: "wire"})
	imp.SetContractPkg(pkg)
	imp.SetContract(path, lastElem(path))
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
	seen := map[string]bool{}
	for _, name := range fleetFixed {
		seen[name] = true
	}
	for _, op := range ops {
		if seen[op.Name] {
			g.fail("%s.%s: the fleet client declares %s itself; rename the operation", opName, op.Name, op.Name)
		}
		for _, p := range op.Params {
			if fleetLocals[p.Name] {
				g.fail("%s.%s: the parameter name %s is one the fleet client uses for a local; rename it", opName, op.Name, p.Name)
			}
			for _, name := range g.imp.Map() {
				if p.Name == name {
					g.fail("%s.%s: the parameter name %s is the package %s the fleet client imports; rename it", opName, op.Name, p.Name, name)
				}
			}
		}
		for _, f := range op.Fails {
			if e := g.expr(f); e == "remote.PeerUnreachable" || e == "remote.OutcomeUnknown" {
				g.fail("%s.%s: its row already names %s, which the fleet client adds", opName, op.Name, e)
			}
		}
	}
	if g.err != nil {
		return Files{}, g.err
	}
	var body string
	for pass := 0; pass < 2; pass++ {
		body = g.fleetFile(api, ops)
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
		return Files{}, fmt.Errorf("fleetgen: fleet.ergo does not format: %v\n%s", err, src)
	}
	return Files{Dir: lastElem(path) + "fleet", Files: map[string]string{"fleet.ergo": out}, Marker: Marker("fleet", path+"."+opName, digest)}, nil
}

// fleetFile is fleet.ergo's declarations; h is the hub's package name.
func (g *hubGen) fleetFile(h string, ops []Op) string {
	capName := g.importOf(g.pkg) + "." + g.op
	pkgName := lastElem(g.path) + "fleet"
	row := "remote.PeerUnreachable | remote.OutcomeUnknown"
	codec := func(t string) string { return "json.Codec[" + h + "." + t + "]{MaxBytes: 0, MaxDepth: 0}" }
	var b strings.Builder

	fmt.Fprintf(&b, "// wireNames are the tags and keys of %s's requests and outcomes, each\n// one byte of a call's payload (module fleet's package wire).\nlet wireNames = wire.NewNames([]string{%s})\n\n", capName, strings.Join(g.wireNames(ops), ", "))

	fmt.Fprintf(&b, "// Client calls %s where it lives: in this process (Local) or at the\n// owner of a cell over a remote.Link (Remote). One call site,\n// client.Op(args), serves both: each operation's row is its own and\n// %s, which a local call never fails.\n", capName, row)
	fmt.Fprintf(&b, "type Client { at string, send func(r %s.Request) %s.Outcome fails %s }\n\n", h, h, row)
	fmt.Fprintf(&b, "// Local is the Client of inner, in this process.\nfunc Local(inner %s) Client {\nClient{at: \"\", send: func(r %s.Request) %s.Outcome fails %s { with context { %s: inner } { %s.Call(r) } }}\n}\n\n", capName, h, h, row, capName, h)
	fmt.Fprintf(&b, "// Remote is the Client of the actor of cell, at its owner over link. A\n// call is the request's payload, consumed by its send (remote.Send).\nfunc Remote(link remote.Link, cell owner.Cell) Client {\nClient{at: string(cell), send: func(r %s.Request) %s.Outcome fails %s {\n", h, h, row)
	b.WriteString("let text = try remote.Send(remote.Prepare(cell, wire.Encode(wireNames, r)), link)\n")
	fmt.Fprintf(&b, "wire.Decode[%s.Outcome](wireNames, text) catch {\ncase wire.Malformed as m:\nreturn remote.OutcomeUnknown{Cell: string(cell), Reason: %s + m.Reason}\n}\n}}\n}\n\n", h, lit(pkgName+": the answer is no outcome of "+capName+": "))
	fmt.Fprintf(&b, "// Serve answers the text of a remote call on the bound %s, through\n// the hub's Call; a text that is no request of it fails remote.Malformed,\n// and nothing runs.\nfunc Serve(text string) string fails remote.Malformed needs %s {\n", capName, capName)
	fmt.Fprintf(&b, "let r = wire.Decode[%s.Request](wireNames, text) catch {\ncase wire.Malformed:\nreturn remote.Malformed{Text: text}\n}\nwire.Encode(wireNames, %s.Call(r))\n}\n", h, h)

	for _, op := range ops {
		var params, fields []string
		for _, p := range op.Params {
			params = append(params, p.Name+" "+g.expr(p.Type))
			fields = append(fields, FieldName(p.Name)+": "+p.Name)
		}
		sig := fmt.Sprintf("func %s(%s)", op.Name, strings.Join(append([]string{"client Client"}, params...), ", "))
		if op.Result != nil {
			sig += " " + g.expr(op.Result)
		}
		var fs []string
		for _, f := range op.Fails {
			fs = append(fs, g.expr(f))
		}
		sig += " fails " + strings.Join(append(fs, row), " | ")
		req := h + "." + RequestName(op.Name)
		if len(fields) > 0 {
			req += "{" + strings.Join(fields, ", ") + "}"
		}
		unknown := func(what string) string {
			return fmt.Sprintf("return remote.OutcomeUnknown{Cell: client.at, Reason: %s}\n", lit(pkgName+": "+op.Name+" was answered with "+what))
		}
		fmt.Fprintf(&b, "\n// %s calls %s's %s through client.\n%s {\n", op.Name, capName, op.Name, sig)
		fmt.Fprintf(&b, "match try client.send(%s) {\ncase %s.Done as done:\nmatch done.Reply {\n", req, h)
		if op.Result != nil {
			fmt.Fprintf(&b, "case %s.%s as reply:\nreply.Value\n", h, ReplyName(op.Name))
		} else {
			fmt.Fprintf(&b, "case %s.%s:\n", h, ReplyName(op.Name))
		}
		if len(ops) > 1 {
			b.WriteString("case _:\n" + unknown("the value of another operation"))
		}
		b.WriteString("}\n")
		if len(op.Fails) == 0 {
			fmt.Fprintf(&b, "case %s.Rejected:\n%s}\n}\n", h, unknown("a failure outside its row"))
			continue
		}
		fmt.Fprintf(&b, "case %s.Rejected as rejected:\nmatch rejected.Failure {\n", h)
		for _, f := range op.Fails {
			fmt.Fprintf(&b, "case %s.%s as failure:\nreturn failure.E\n", h, g.variant(f))
		}
		if !g.covers(op) {
			b.WriteString("case _:\n" + unknown("a failure outside its row"))
		}
		b.WriteString("}\n}\n}\n")
	}

	fmt.Fprintf(&b, "\n// scripted is a %s that counts its runs and answers what given gives:\n// a law's provider, which no law of the contract runs on its own.\ntype scripted { given func() %s.Given, runs sync.Ref[int] } implements %s\n", capName, h, capName)
	for _, op := range ops {
		fmt.Fprintf(&b, "\nfunc %s%s {\nscript.runs.Update(func(k int) int { k + 1 })\nlet given = script.given()\n", op.Name, strings.Replace(g.opFuncSig(op, true), "(", "(script scripted"+sep(op), 1))
		if len(op.Fails) > 0 {
			b.WriteString("if given.Failing {\nmatch given.Failure {\n")
			for _, f := range op.Fails {
				fmt.Fprintf(&b, "case %s.%s as err:\nreturn err.E\n", h, g.variant(f))
			}
			if !g.covers(op) {
				b.WriteString("case _:\n")
			}
			b.WriteString("}\n}\n")
		}
		if op.Result != nil {
			fmt.Fprintf(&b, "given.Values.%s\n", op.Name)
		}
		b.WriteString("}\n")
	}

	fmt.Fprintf(&b, "\n// callAt calls r's operation through client, and is its outcome.\nfunc callAt(client Client, r %s.Request) %s.Outcome fails %s {\nmatch r {\n", h, h, row)
	for _, op := range ops {
		if len(op.Params) == 0 {
			fmt.Fprintf(&b, "case %s.%s:\n", h, RequestName(op.Name))
		} else {
			fmt.Fprintf(&b, "case %s.%s as x:\n", h, RequestName(op.Name))
		}
		var args []string
		for _, p := range op.Params {
			args = append(args, "x."+FieldName(p.Name))
		}
		call := fmt.Sprintf("client.%s(%s)", op.Name, strings.Join(args, ", "))
		if op.Result != nil {
			call = "let v = " + call
		}
		b.WriteString(call + " catch {\n")
		for _, f := range op.Fails {
			fmt.Fprintf(&b, "case %s as e:\nreturn %s.Rejected{Failure: %s.%s{E: e}}\n", g.expr(f), h, h, g.variant(f))
		}
		b.WriteString("case remote.PeerUnreachable as e:\nreturn e\ncase remote.OutcomeUnknown as e:\nreturn e\n}\n")
		if op.Result != nil {
			fmt.Fprintf(&b, "%s.Done{Reply: %s.%s{Value: v}}\n", h, h, ReplyName(op.Name))
		} else {
			fmt.Fprintf(&b, "%s.Done{Reply: %s.%s}\n", h, h, ReplyName(op.Name))
		}
	}
	b.WriteString("}\n}\n\n")

	fmt.Fprintf(&b, "// Agrees: a call at a cell's owner, over a remote.Loopback under fault,\n// answers what the same call answers in this process, but for the two\n// failures the wire adds (models/fleet, CallDesign): PeerUnreachable only\n// when the owner's provider never ran it, and OutcomeUnknown only when it\n// ran it once and the answer was lost.\n")
	fmt.Fprintf(&b, "law Agrees(r %s.Request, g %s.Given, fault remote.Fault) {\n", h, h)
	fmt.Fprintf(&b, "let near = sync.NewRef[int](0)\nlet want = callAt(Local(scripted{given: func() %s.Given { g }, runs: near}), r) catch {\ncase remote.PeerUnreachable, remote.OutcomeUnknown:\nreturn false\n}\n", h)
	fmt.Fprintf(&b, "let far = sync.NewRef[int](0)\nlet at = scripted{given: func() %s.Given { g }, runs: far}\nlet link = remote.NewLoopback(fault, func(text string) string {\nwith context { %s: at } {\nServe(text) catch {\ncase remote.Malformed:\n\"\"\n}\n}\n})\n", h, capName)
	b.WriteString("let got = callAt(Remote(link, \"c\"), r) catch {\ncase remote.PeerUnreachable:\nreturn fault == remote.Unreachable && far.Get() == 0\ncase remote.OutcomeUnknown:\nreturn fault == remote.LostReply && far.Get() == 1\n}\n")
	fmt.Fprintf(&b, "fault == remote.Delivered && want == %s.OutcomeOf(r, g) && got == want && near.Get() == 1 && far.Get() == 1\n}\n", h)

	fmt.Fprintf(&b, "\n// WireAgrees: a request and an outcome read back from their payload\n// what they read back from the derived JSON codec's text.\n")
	fmt.Fprintf(&b, "law WireAgrees(r %s.Request, o %s.Outcome) {\n", h, h)
	fmt.Fprintf(&b, "let r2 = wire.Decode[%s.Request](wireNames, wire.Encode(wireNames, r)) catch {\ncase wire.Malformed:\nreturn false\n}\n", h)
	fmt.Fprintf(&b, "let o2 = wire.Decode[%s.Outcome](wireNames, wire.Encode(wireNames, o)) catch {\ncase wire.Malformed:\nreturn false\n}\n", h)
	fmt.Fprintf(&b, "let rj = json.Decode(%s, json.Encode(%s, r)) catch {\ncase _:\nreturn false\n}\n", codec("Request"), codec("Request"))
	fmt.Fprintf(&b, "let oj = json.Decode(%s, json.Encode(%s, o)) catch {\ncase _:\nreturn false\n}\n", codec("Outcome"), codec("Outcome"))
	b.WriteString("r2 == r && o2 == o && r2 == rj && o2 == oj\n}\n")
	return b.String()
}

// sep is what follows the scripted receiver in op's parameter list.
func sep(op Op) string {
	if len(op.Params) == 0 {
		return ""
	}
	return ", "
}

// wireNames are the quoted tags and keys of the hub's request, outcome,
// reply and failure types, in a fixed order, each once: the variant names
// and the wire keys of their fields (a field's name with its first letter
// lowered, as the derived codec writes it). A name the table misses is
// written out, so the table changes size, never meaning.
func (g *hubGen) wireNames(ops []Op) []string {
	var names []string
	seen := map[string]bool{}
	add := func(n string) {
		if !seen[n] {
			seen[n] = true
			names = append(names, lit(n))
		}
	}
	add("Done")
	add("Rejected")
	for _, op := range ops {
		add(RequestName(op.Name))
		add(ReplyName(op.Name))
		for _, f := range op.Fails {
			add(g.variant(f))
		}
	}
	add("reply")
	add("failure")
	add("value")
	add("e")
	for _, op := range ops {
		for _, p := range op.Params {
			add(wireKey(FieldName(p.Name)))
		}
	}
	return names
}

// wireKey is a field's wire key: its name with the first letter lowered.
func wireKey(field string) string {
	if field == "" {
		return field
	}
	return strings.ToLower(field[:1]) + field[1:]
}
