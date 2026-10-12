package compiler

// Law plan and target runners (spike #125 prototype).
//
// The law plan is one target-neutral description of every runnable law: its
// identity, case budget and the generator/render node of each quantified
// parameter. Each target interprets the same plan with the same PRNG
// (mulberry32), the same choice-buffer draw rules and the same shrinker, so
// a seed yields the same cases, the same case digest and the same shrunk
// counterexample on Go and JavaScript. The entry report plan is the
// precedent: one compiler plan, one interpreter per target.

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

type lawPlan struct {
	nodes []lawNode
	laws  []lawPlanEntry
}

type lawNode struct {
	kind     string // i64, string, bool, record, enum
	name     string
	goType   string
	fields   []lawField
	variants []lawVariant
}

type lawField struct {
	name   string
	node   int
	goType string
	// source is the field's declared type, for diagnostics.
	source string
}

type lawVariant struct {
	name   string
	tag    string
	goType string
	fields []lawField
}

type lawPlanEntry struct {
	instance *LawInstance
	params   []int
	names    []string
	goTypes  []string
}

// checkLawGenerators refuses a runnable law whose quantified parameter has
// no derivable generator. Functions, handles, generic applications and
// recursive data have none in the prototype; the diagnostic names the way
// out (a fixture, or an explicit unresolved mark with its justifier).
func (c *checker) checkLawGenerators() {
	for _, instance := range c.program.LawInstances {
		if instance.Status != "run" {
			continue
		}
		for _, param := range instance.Function.Params {
			if reason := c.lawGeneratorRefusal(param.typeID, map[TypeID]bool{}); reason != "" {
				c.diagnostic("EF171", "law "+instance.ID()+" quantifies "+param.Name+": "+param.Type+", which has no derivable generator ("+reason+"); bind a fixture generator or mark the law unresolved with a justifier", param.Span)
			}
		}
	}
}

func (c *checker) lawGeneratorRefusal(id TypeID, visiting map[TypeID]bool) string {
	n := c.node(id)
	if n == nil {
		return "unknown type"
	}
	if visiting[id] {
		return "recursive data needs a size-bounded generator, which the prototype does not derive"
	}
	visiting[id] = true
	defer delete(visiting, id)
	switch n.Kind {
	case "primitive":
		switch n.Name {
		case "string", "i64", "bool":
			return ""
		}
		return n.Name + " values are not generated"
	case "record":
		r := c.records[n.Name]
		if r == nil || len(r.Parameters) != 0 {
			return "generic record"
		}
		for _, field := range r.Fields {
			if reason := c.lawGeneratorRefusal(field.typeID, visiting); reason != "" {
				return "field " + field.Name + ": " + reason
			}
		}
		return ""
	case "enum":
		e := c.enums[n.Name]
		if e == nil || len(e.Parameters) != 0 || len(e.Variants) == 0 {
			return "generic or empty enum"
		}
		for _, variant := range e.Variants {
			for _, field := range variant.Fields {
				if reason := c.lawGeneratorRefusal(field.typeID, visiting); reason != "" {
					return variant.Name + "." + field.Name + ": " + reason
				}
			}
		}
		return ""
	case "callable", "callable-shape":
		return "a function value cannot be generated: it has no observable equality and no construction authority"
	}
	return n.Kind + " " + n.Name + " is a handle or host value without a construction path"
}

// lawNodeBuilder interns the data type nodes that generators, renderers
// and boundary snapshots interpret.
func lawNodeBuilder(c *checker, plan *lawPlan) func(TypeID) int {
	indices := map[TypeID]int{}
	var node func(TypeID) int
	fields := func(declared []Field) []lawField {
		out := []lawField{}
		for _, field := range declared {
			out = append(out, lawField{name: field.Name, node: node(field.typeID), goType: canonicalGoType(c, field.typeID, map[TypeID]bool{}), source: field.Type})
		}
		slices.SortFunc(out, func(a, b lawField) int { return strings.Compare(a.name, b.name) })
		return out
	}
	node = func(id TypeID) int {
		if index, ok := indices[id]; ok {
			return index
		}
		index := len(plan.nodes)
		indices[id] = index
		plan.nodes = append(plan.nodes, lawNode{})
		n := c.node(id)
		out := lawNode{kind: "opaque", name: "opaque"}
		if n != nil {
			out = lawNode{kind: n.Name, name: n.Name, goType: canonicalGoType(c, id, map[TypeID]bool{})}
			switch n.Kind {
			case "primitive":
			case "record":
				if r := c.records[n.Name]; r != nil && len(r.Parameters) == 0 {
					out.kind = "record"
					out.fields = fields(r.Fields)
				} else {
					out.kind = "opaque"
				}
			case "enum":
				if e := c.enums[n.Name]; e != nil && len(e.Parameters) == 0 {
					out.kind = "enum"
					for _, variant := range e.Variants {
						out.variants = append(out.variants, lawVariant{name: variant.Name, tag: e.Name + "." + variant.Name, goType: goVariantType(e.Name, variant.Name), fields: fields(variant.Fields)})
					}
				} else {
					out.kind = "opaque"
				}
			default:
				out.kind = "opaque"
			}
		}
		plan.nodes[index] = out
		return index
	}
	return node
}

func (r *Result) lawPlan() *lawPlan {
	plan := &lawPlan{}
	if r.Program == nil || r.Program.semantic == nil {
		return plan
	}
	c := r.Program.semantic
	node := lawNodeBuilder(c, plan)
	for _, instance := range r.Program.LawInstances {
		if instance.Satisfaction.Target != "" && instance.Satisfaction.Target != r.Target {
			// A target-bound provider (GoRuntime) is discharged on its own
			// target only; its receipt pairs with the other target's provider
			// by logical law identity.
			continue
		}
		entry := lawPlanEntry{instance: instance}
		if instance.Status == "run" {
			for _, param := range instance.Function.Params {
				entry.params = append(entry.params, node(param.typeID))
				entry.names = append(entry.names, param.Name)
				entry.goTypes = append(entry.goTypes, canonicalGoType(c, param.typeID, map[TypeID]bool{}))
			}
		}
		plan.laws = append(plan.laws, entry)
	}
	return plan
}

// runnableLaws reports whether ef test has laws to run.
func (r *Result) runnableLaws() bool {
	return r.Program != nil && len(r.Program.LawInstances) > 0
}

// goLawHarness returns the law table and the runner call for the Go test
// main. fixtures and bindings are the harness providers every case binds.
func (r *Result) goLawHarness(fixtures, bindings string) string {
	plan := r.lawPlan()
	if len(plan.laws) == 0 {
		return "lawResults:=[]efLawReceipt{};"
	}
	var out strings.Builder
	goFields := func(owner string, fields []lawField) string {
		parts := []string{}
		for _, field := range fields {
			parts = append(parts, "{Name:"+strconv.Quote(field.name)+",Node:"+strconv.Itoa(field.node)+",Get:func(v any)any{return v.("+owner+")."+goFieldName(field.name)+"}}")
		}
		return "[]efLawField{" + strings.Join(parts, ",") + "}"
	}
	goMake := func(owner string, fields []lawField) string {
		parts := []string{}
		for i, field := range fields {
			parts = append(parts, goFieldName(field.name)+":f["+strconv.Itoa(i)+"].("+field.goType+")")
		}
		return "func(f []any)any{return " + owner + "{" + strings.Join(parts, ",") + "}}"
	}
	out.WriteString("lawNodes:=[]efLawNode{")
	for _, node := range plan.nodes {
		out.WriteString("{Kind:" + strconv.Quote(node.kind) + ",Name:" + strconv.Quote(node.name))
		switch node.kind {
		case "record":
			out.WriteString(",Fields:" + goFields(node.goType, node.fields) + ",Make:" + goMake(node.goType, node.fields))
		case "enum":
			out.WriteString(",Variants:[]efLawVariant{")
			for _, variant := range node.variants {
				out.WriteString("{Tag:" + strconv.Quote(variant.tag) + ",Fields:" + goFields(variant.goType, variant.fields) + ",Make:" + goMake(variant.goType, variant.fields) + ",Match:func(v any)bool{_,ok:=v.(" + variant.goType + ");return ok}},")
			}
			out.WriteString("}")
		}
		out.WriteString("},")
	}
	out.WriteString("};lawSpecs:=[]efLawSpec{")
	for _, law := range plan.laws {
		instance := law.instance
		out.WriteString("{ID:" + strconv.Quote(instance.ID()) + ",Law:" + strconv.Quote(instance.LogicalID()) + ",Provider:" + strconv.Quote(instance.Provider()) + ",Bound:" + strconv.Quote(instance.Satisfaction.Target) + ",Status:" + strconv.Quote(instance.Status) + ",Justifier:" + strconv.Quote(instance.Justifier) + ",Cases:" + strconv.Itoa(instance.Satisfaction.Cases))
		if instance.Status == "run" {
			params := []string{}
			for i, index := range law.params {
				params = append(params, strconv.Itoa(index))
				_ = i
			}
			names := []string{}
			args := []string{}
			for i, name := range law.names {
				names = append(names, strconv.Quote(name))
				args = append(args, "args["+strconv.Itoa(i)+"].("+law.goTypes[i]+")")
			}
			call := instance.Function.goEmissionName() + "(" + strings.Join(args, ",") + ")"
			out.WriteString(",Params:[]int{" + strings.Join(params, ",") + "},Names:[]string{" + strings.Join(names, ",") + "},Check:func(args []any)(bool,string){")
			if instance.Function.Effect {
				out.WriteString("scheduler:=er.NewTestScheduler();" + fixtures + "exit:=er.RunContextWithScheduler(base,scheduler,func(fc *er.FiberContext)er.Exit[bool]{return " + call + "(efContext{Runtime:fc" + bindings + "})});if exit.IsFailure(){return false,efLawCause(exit.Cause())};if !exit.Value{return false,\"returned false\"};return true,\"\"")
			} else {
				out.WriteString("if !" + call + "{return false,\"returned false\"};return true,\"\"")
			}
			out.WriteString("}")
		}
		out.WriteString("},")
	}
	out.WriteString("};_=base;lawResults:=efRunLaws(lawNodes,lawSpecs);for _,law:=range lawResults{if law.Status==\"refuted\"{passed=false;fmt.Fprintln(os.Stderr,efLawDiagnostic(law))}};")
	return out.String()
}

// goLawRunner is the native law runner. It must stay draw-for-draw and
// shrink-step-for-shrink-step identical to jsLawRunner.
const goLawRunner = `
type efLawField struct{Name string;Node int;Get func(any)any}
type efLawVariant struct{Tag string;Fields []efLawField;Make func([]any)any;Match func(any)bool}
type efLawNode struct{Kind string;Name string;Fields []efLawField;Variants []efLawVariant;Make func([]any)any}
type efLawSpec struct{ID string;Law string;Provider string;Bound string;Status string;Justifier string;Cases int;Params []int;Names []string;Check func([]any)(bool,string)}
type efLawReceipt struct{ID string ` + "`json:\"id\"`" + `;Law string ` + "`json:\"law\"`" + `;Provider string ` + "`json:\"provider\"`" + `;Bound string ` + "`json:\"boundTarget,omitempty\"`" + `;Status string ` + "`json:\"status\"`" + `;Justifier string ` + "`json:\"justifier,omitempty\"`" + `;Seed uint32 ` + "`json:\"seed\"`" + `;Cases int ` + "`json:\"cases\"`" + `;Digest string ` + "`json:\"digest\"`" + `;Original string ` + "`json:\"original,omitempty\"`" + `;Counterexample string ` + "`json:\"counterexample,omitempty\"`" + `;Failure string ` + "`json:\"failure,omitempty\"`" + `;ShrinkEvaluations int ` + "`json:\"shrinkEvaluations\"`" + `}
type efLawSource struct{buf []uint32;at int;random bool;state uint32;hint uint32;size uint64;pool []int64}
func efLawNext(state *uint32)uint32{*state+=0x6D2B79F5;t:=*state;t=(t^(t>>15))*(t|1);t^=t+(t^(t>>7))*(t|61);return t^(t>>14)}
func (s *efLawSource) draw(n uint64)uint64{var v uint64;if s.random&&s.at==0{v=uint64(s.hint)%n;s.buf=append(s.buf,uint32(v))}else if s.random{v=uint64(efLawNext(&s.state))%n;s.buf=append(s.buf,uint32(v))}else if s.at<len(s.buf){v=uint64(s.buf[s.at])%n};s.at++;return v}
func efLawFNV(text string)uint32{h:=uint32(2166136261);for i:=0;i<len(text);i++{h^=uint32(text[i]);h*=16777619};return h}
var efLawAlphabet=[]string{"a","b","c","z","A"," ","0","\"","\\","\n","é","€","😀"}
var efLawBoundaries=[]int64{0,1,-1,2,-2,9223372036854775807,-9223372036854775808,9223372036854775806,-9223372036854775807,2147483647,-2147483648,4294967296,9007199254740992,-9007199254740992,9007199254740993}
func efLawZigzag(z uint64)int64{if z%2==0{return int64(z/2)};return -int64((z+1)/2)}
func efLawI64(s *efLawSource)int64{
if s.size<16{return efLawZigzag(s.draw(2*s.size+1))}
switch s.draw(4){
case 0:return efLawZigzag(s.draw(17))
case 1:return efLawZigzag(s.draw(65537))
case 2:return efLawBoundaries[s.draw(uint64(len(efLawBoundaries)))]
default:hi:=s.draw(4294967296);lo:=s.draw(4294967296);return int64(hi<<32|lo)}
}
func efLawGen(nodes []efLawNode,index int,s *efLawSource)any{
node:=nodes[index]
switch node.Kind{
case "i64":
if len(s.pool)>0&&s.draw(4)==3{v:=s.pool[s.draw(uint64(len(s.pool)))]+efLawZigzag(s.draw(5));s.pool=append(s.pool,v);return v}
v:=efLawI64(s);s.pool=append(s.pool,v);return v

case "bool":return s.draw(2)==1
case "string":n:=s.draw(min(s.size,8)+1);out:="";for i:=uint64(0);i<n;i++{out+=efLawAlphabet[s.draw(uint64(len(efLawAlphabet)))]};return out
case "record":values:=make([]any,len(node.Fields));for i,f:=range node.Fields{values[i]=efLawGen(nodes,f.Node,s)};return node.Make(values)
default:v:=node.Variants[s.draw(uint64(len(node.Variants)))];values:=make([]any,len(v.Fields));for i,f:=range v.Fields{values[i]=efLawGen(nodes,f.Node,s)};return v.Make(values)}
}
func efLawRenderFields(nodes []efLawNode,fields []efLawField,v any)string{if len(fields)==0{return ""};parts:="";for i,f:=range fields{if i>0{parts+=", "};parts+=f.Name+": "+efLawRender(nodes,f.Node,f.Get(v))};return " { "+parts+" }"}
func efLawRender(nodes []efLawNode,index int,v any)string{
node:=nodes[index]
switch node.Kind{
case "i64":return fmt.Sprint(v.(int64))
case "bool":return fmt.Sprint(v.(bool))
case "string":return er.QuoteText(v.(string))
case "record":return node.Name+efLawRenderFields(nodes,node.Fields,v)
default:for _,variant:=range node.Variants{if variant.Match(v){return variant.Tag+efLawRenderFields(nodes,variant.Fields,v)}};return "<opaque>"}
}
func efLawCause(cause er.Cause)string{for _,reason:=range cause{if reason.Failure!=nil{return "raised "+reason.Failure.Tag};if reason.Kind=="interrupt"{return "interrupted"}};return "defect"}
func efLawCase(nodes []efLawNode,spec efLawSpec,s *efLawSource)(ok bool,failure string,rendered string){
s.size=s.draw(65);args:=make([]any,len(spec.Params));for i,p:=range spec.Params{args[i]=efLawGen(nodes,p,s)}
for i,p:=range spec.Params{if i>0{rendered+=", "};rendered+=spec.Names[i]+" = "+efLawRender(nodes,p,args[i])}
defer func(){if recover()!=nil{ok,failure=false,"defect"}}()
ok,failure=spec.Check(args);return
}
func efLawShrink(nodes []efLawNode,spec efLawSpec,buf []uint32,failure string,limit int)([]uint32,string,string,int){
best:=append([]uint32(nil),buf...);evals:=0;rendered:=""
try:=func(c []uint32)bool{if evals>=limit{return false};evals++;s:=&efLawSource{buf:c};ok,f,r:=efLawCase(nodes,spec,s);if ok{return false};used:=s.at;if used>len(c){used=len(c)};best=append([]uint32(nil),c[:used]...);failure=f;rendered=r;return true}
s:=&efLawSource{buf:best};_,_,rendered=efLawCase(nodes,spec,s)
for improved:=true;improved&&evals<limit;{
improved=false
for _,k:=range []int{8,4,2,1}{for i:=0;i+k<=len(best);{c:=append(append([]uint32(nil),best[:i]...),best[i+k:]...);if try(c){improved=true}else{i++}}}
for i:=0;i<len(best);i++{if best[i]==0{continue};c:=append([]uint32(nil),best...);c[i]=0;if try(c){improved=true;continue};lo,hi:=uint32(0),best[i];for lo+1<hi{mid:=lo+(hi-lo)/2;c:=append([]uint32(nil),best...);if i>=len(c){break};c[i]=mid;if try(c){improved=true;hi=mid}else{lo=mid}}}
for i:=0;i<len(best);i++{if best[i]==0{continue};for k:=1;k<=8&&i+1+k<=len(best);k++{c:=append(append([]uint32(nil),best[:i]...),best[i]-1);c=append(c,best[i+1+k:]...);if try(c){improved=true;break}}}
}
return best,failure,rendered,evals
}
func efRunLaws(nodes []efLawNode,specs []efLawSpec)[]efLawReceipt{
root:=efLawRootSeed(os.Getenv("EFFRA_LAW_SEED"))
out:=[]efLawReceipt{}
for _,spec:=range specs{
seed:=efLawFNV(fmt.Sprint(root)+"/"+spec.Law);receipt:=efLawReceipt{ID:spec.ID,Law:spec.Law,Provider:spec.Provider,Bound:spec.Bound,Status:spec.Status,Justifier:spec.Justifier,Seed:seed}
if spec.Status!="run"{receipt.Digest="-";out=append(out,receipt);continue}
digest:=uint32(2166136261);receipt.Status="tested"
for i:=0;i<spec.Cases;i++{
s:=&efLawSource{random:true,state:seed^uint32(i)*0x9E3779B9,hint:uint32(i%65)}
ok,failure,rendered:=efLawCase(nodes,spec,s)
for j:=0;j<len(rendered);j++{digest^=uint32(rendered[j]);digest*=16777619};digest^=10;digest*=16777619
receipt.Cases=i+1
if !ok{receipt.Status="refuted";receipt.Original=rendered;_,f,r,evals:=efLawShrink(nodes,spec,s.buf[:s.at],failure,2000);receipt.Counterexample=r;receipt.Failure=f;receipt.ShrinkEvaluations=evals;break}
}
receipt.Digest=fmt.Sprintf("%08x",digest);out=append(out,receipt)}
return out
}
// efLawRootSeed accepts only the canonical decimal uint32 the driver passes:
// no sign, no leading zero, at most 4294967295. Anything else is a defect,
// never a silent fallback to another seed.
func efLawRootSeed(text string)uint32{if text==""{return 0};bad:=func(){panic("EF176 EFFRA_LAW_SEED is not a canonical decimal uint32: "+text)};if len(text)>10||(len(text)>1&&text[0]=='0'){bad()};var v uint64;for i:=0;i<len(text);i++{if text[i]<'0'||text[i]>'9'{bad()};v=v*10+uint64(text[i]-'0')};if v>4294967295{bad()};return uint32(v)}
func efLawDiagnostic(r efLawReceipt)string{return "EF170 law "+r.ID+" refuted after "+fmt.Sprint(r.Cases)+" cases (seed "+fmt.Sprint(r.Seed)+"): "+r.Failure+" at "+r.Counterexample}
`

// jsLawHarness returns the law table and runner call for the JavaScript
// test module. It runs after the ordinary test cases.
func (r *Result) jsLawHarness() string {
	plan := r.lawPlan()
	type jsField struct {
		Name string `json:"name"`
		Node int    `json:"node"`
	}
	type jsVariant struct {
		Tag    string    `json:"tag"`
		Fields []jsField `json:"fields"`
	}
	type jsNode struct {
		Kind     string      `json:"kind"`
		Name     string      `json:"name"`
		Fields   []jsField   `json:"fields,omitempty"`
		Variants []jsVariant `json:"variants,omitempty"`
	}
	fields := func(in []lawField) []jsField {
		out := []jsField{}
		for _, f := range in {
			out = append(out, jsField{f.name, f.node})
		}
		return out
	}
	nodes := []jsNode{}
	for _, node := range plan.nodes {
		n := jsNode{Kind: node.kind, Name: node.name}
		if node.kind == "record" {
			n.Fields = fields(node.fields)
		}
		for _, v := range node.variants {
			n.Variants = append(n.Variants, jsVariant{v.tag, fields(v.fields)})
		}
		nodes = append(nodes, n)
	}
	data, err := json.Marshal(nodes)
	if err != nil {
		panic(err)
	}
	var out strings.Builder
	out.WriteString(jsLawRunner)
	out.WriteString("const __ef_lawNodes=" + string(data) + ";\nconst __ef_lawSpecs=[")
	for _, law := range plan.laws {
		instance := law.instance
		out.WriteString("{id:" + quoted(instance.ID()) + ",law:" + quoted(instance.LogicalID()) + ",provider:" + quoted(instance.Provider()) + ",bound:" + quoted(instance.Satisfaction.Target) + ",status:" + quoted(instance.Status) + ",justifier:" + quoted(instance.Justifier) + ",cases:" + strconv.Itoa(instance.Satisfaction.Cases))
		if instance.Status == "run" {
			params, names := []string{}, []string{}
			for i, index := range law.params {
				params = append(params, strconv.Itoa(index))
				names = append(names, quoted(law.names[i]))
			}
			out.WriteString(",params:[" + strings.Join(params, ",") + "],names:[" + strings.Join(names, ",") + "],check:")
			fn := "__ef_function_" + instance.Function.Name
			if instance.Function.Effect {
				out.WriteString("async(args)=>{const exit=await __ef_lawRunEffect(" + fn + "(...args));if(!Exit.isSuccess(exit))return [false,__ef_lawCause(exit.cause)];return exit.value?[true,'']:[false,'returned false'];}")
			} else {
				out.WriteString("async(args)=>" + fn + "(...args)?[true,'']:[false,'returned false']")
			}
		}
		out.WriteString("},")
	}
	out.WriteString("];\n")
	return out.String()
}

// jsLawRunner is the JavaScript law runner; see goLawRunner.
const jsLawRunner = `
const __ef_lawNext=s=>{s.state=(s.state+0x6D2B79F5)>>>0;let t=s.state;t=Math.imul(t^(t>>>15),t|1);t^=t+Math.imul(t^(t>>>7),t|61);return (t^(t>>>14))>>>0;};
const __ef_lawDraw=(s,n)=>{let v=0;if(s.random&&s.at===0){v=s.hint%n;s.buf.push(v);}else if(s.random){v=__ef_lawNext(s)%n;s.buf.push(v);}else if(s.at<s.buf.length){v=s.buf[s.at]%n;}s.at++;return v;};
const __ef_lawFNV=text=>{let h=2166136261;for(const b of new TextEncoder().encode(text)){h^=b;h=Math.imul(h,16777619)>>>0;}return h>>>0;};
const __ef_lawAlphabet=["a","b","c","z","A"," ","0","\"","\\","\n","é","€","😀"];
const __ef_lawBoundaries=[0n,1n,-1n,2n,-2n,9223372036854775807n,-9223372036854775808n,9223372036854775806n,-9223372036854775807n,2147483647n,-2147483648n,4294967296n,9007199254740992n,-9007199254740992n,9007199254740993n];
const __ef_lawZigzag=z=>z%2===0?BigInt(z/2):-BigInt((z+1)/2);
const __ef_lawI64=s=>{if(s.size<16)return __ef_lawZigzag(__ef_lawDraw(s,2*s.size+1));switch(__ef_lawDraw(s,4)){case 0:return __ef_lawZigzag(__ef_lawDraw(s,17));case 1:return __ef_lawZigzag(__ef_lawDraw(s,65537));case 2:return __ef_lawBoundaries[__ef_lawDraw(s,__ef_lawBoundaries.length)];default:{const hi=__ef_lawDraw(s,4294967296);const lo=__ef_lawDraw(s,4294967296);return BigInt.asIntN(64,(BigInt(hi)<<32n)|BigInt(lo));}}};
const __ef_lawGen=(nodes,index,s)=>{const node=nodes[index];switch(node.kind){
case "i64":{if(s.pool.length>0&&__ef_lawDraw(s,4)===3){const v=BigInt.asIntN(64,s.pool[__ef_lawDraw(s,s.pool.length)]+__ef_lawZigzag(__ef_lawDraw(s,5)));s.pool.push(v);return v;}const v=__ef_lawI64(s);s.pool.push(v);return v;}
case "bool":return __ef_lawDraw(s,2)===1;
case "string":{const n=__ef_lawDraw(s,Math.min(s.size,8)+1);let out="";for(let i=0;i<n;i++)out+=__ef_lawAlphabet[__ef_lawDraw(s,__ef_lawAlphabet.length)];return out;}
case "record":{const out={};for(const f of node.fields)out[f.name]=__ef_lawGen(nodes,f.node,s);return out;}
default:{const v=node.variants[__ef_lawDraw(s,node.variants.length)];const out={_tag:v.tag};for(const f of v.fields)out[f.name]=__ef_lawGen(nodes,f.node,s);return out;}}};
const __ef_lawRenderFields=(nodes,fields,v)=>fields.length===0?"":" { "+fields.map(f=>f.name+": "+__ef_lawRender(nodes,f.node,v[f.name])).join(", ")+" }";
const __ef_lawRender=(nodes,index,v)=>{const node=nodes[index];switch(node.kind){case "i64":return v.toString();case "bool":return String(v);case "string":return __ef_quoteText(v);case "record":return node.name+__ef_lawRenderFields(nodes,node.fields,v);default:{const variant=node.variants.find(x=>x.tag===v._tag);return variant?variant.tag+__ef_lawRenderFields(nodes,variant.fields,v):"<opaque>";}}};
const __ef_lawCause=cause=>{for(const reason of cause.reasons){if(reason._tag==="Fail")return "raised "+(reason.error?._tag??"Unknown");if(reason._tag==="Interrupt")return "interrupted";}return "defect";};
const __ef_lawCase=async(nodes,spec,s)=>{s.pool=[];s.size=__ef_lawDraw(s,65);const args=spec.params.map(p=>__ef_lawGen(nodes,p,s));const rendered=spec.params.map((p,i)=>spec.names[i]+" = "+__ef_lawRender(nodes,p,args[i])).join(", ");try{const [ok,failure]=await spec.check(args);return [ok,failure,rendered];}catch(e){return [false,"defect",rendered];}};
const __ef_lawShrink=async(nodes,spec,buf,failure,limit)=>{let best=buf.slice();let evals=0;let rendered="";
const attempt=async c=>{if(evals>=limit)return false;evals++;const s={buf:c,at:0,random:false};const [ok,f,r]=await __ef_lawCase(nodes,spec,s);if(ok)return false;const used=Math.min(s.at,c.length);best=c.slice(0,used);failure=f;rendered=r;return true;};
{const s={buf:best,at:0,random:false};rendered=(await __ef_lawCase(nodes,spec,s))[2];}
for(let improved=true;improved&&evals<limit;){improved=false;
for(const k of [8,4,2,1]){for(let i=0;i+k<=best.length;){const c=best.slice(0,i).concat(best.slice(i+k));if(await attempt(c))improved=true;else i++;}}
for(let i=0;i<best.length;i++){if(best[i]===0)continue;{const c=best.slice();c[i]=0;if(await attempt(c)){improved=true;continue;}}let lo=0,hi=best[i];while(lo+1<hi){const mid=lo+Math.floor((hi-lo)/2);const c=best.slice();if(i>=c.length)break;c[i]=mid;if(await attempt(c)){improved=true;hi=mid;}else lo=mid;}}
for(let i=0;i<best.length;i++){if(best[i]===0)continue;for(let k=1;k<=8&&i+1+k<=best.length;k++){const c=best.slice(0,i).concat([best[i]-1],best.slice(i+1+k));if(await attempt(c)){improved=true;break;}}}}
return [best,failure,rendered,evals];};
const __ef_lawRootSeed=text=>{if(!text)return 0;if(!/^(0|[1-9][0-9]{0,9})$/.test(text)||Number(text)>4294967295)throw new Error("EF176 EFFRA_LAW_SEED is not a canonical decimal uint32: "+text);return Number(text);};
const __ef_runLaws=async(nodes,specs)=>{const root=__ef_lawRootSeed(globalThis.process?.env?.EFFRA_LAW_SEED);const out=[];
for(const spec of specs){const seed=__ef_lawFNV(String(root)+"/"+spec.law);const receipt={id:spec.id,law:spec.law,provider:spec.provider};if(spec.bound)receipt.boundTarget=spec.bound;receipt.status=spec.status;if(spec.justifier)receipt.justifier=spec.justifier;receipt.seed=seed;receipt.cases=0;
if(spec.status!=="run"){receipt.digest="-";receipt.shrinkEvaluations=0;out.push(receipt);continue;}
let digest=2166136261;receipt.status="tested";
for(let i=0;i<spec.cases;i++){const s={random:true,state:(seed^Math.imul(i,0x9E3779B9))>>>0,buf:[],at:0,hint:i%65};const [ok,failure,rendered]=await __ef_lawCase(nodes,spec,s);
for(const b of new TextEncoder().encode(rendered)){digest^=b;digest=Math.imul(digest,16777619)>>>0;}digest^=10;digest=Math.imul(digest,16777619)>>>0;receipt.cases=i+1;
if(!ok){receipt.status="refuted";receipt.original=rendered;const [,f,r,evals]=await __ef_lawShrink(nodes,spec,s.buf.slice(0,s.at),failure,2000);receipt.counterexample=r;receipt.failure=f;receipt.shrinkEvaluations=evals;break;}}
receipt.digest=(digest>>>0).toString(16).padStart(8,"0");if(receipt.shrinkEvaluations===undefined)receipt.shrinkEvaluations=0;out.push(receipt);}
return out;};
`
