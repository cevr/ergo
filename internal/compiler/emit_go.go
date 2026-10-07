package compiler

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type goEmitter struct {
	next     int
	bindings map[string]Binding
	program  *Program
	plan     *ApplicationPlan
}

func goType(t string) string {
	if strings.HasPrefix(t, "GoResult:") {
		return "er.GoResult[" + goType(strings.TrimPrefix(t, "GoResult:")) + "]"
	}
	switch t {
	case "string":
		return "string"
	case "Handler":
		return "func(string) efEffect[string]"
	case "bool":
		return "bool"
	case "i64":
		return "int64"
	case "bytes":
		return "[]byte"
	case "File":
		return "*er.File"
	case "Latch":
		return "*er.Latch"
	default:
		if strings.HasPrefix(t, "provider:") {
			return "efService_" + goIdent(strings.TrimPrefix(t, "provider:"))
		}
		if strings.HasPrefix(t, "Fiber:") {
			return "*er.Fiber[" + goType(strings.TrimPrefix(t, "Fiber:")) + "]"
		}
		if strings.HasPrefix(t, "GoResult:") {
			return "er.GoResult[" + goType(strings.TrimPrefix(t, "GoResult:")) + "]"
		}
		if t == "void" || t == "never" || t == "invalid" || t == "" {
			return "struct{}"
		}
		return "efType_" + goIdent(t)
	}
}

// canonicalGoType renders the actual emitted Go value represented by one
// checked semantic node. It is deliberately separate from goType: goType
// accepts legacy source/display names, while this renderer consumes the
// checker's canonical node and never feeds an already-rendered type back
// through the legacy grammar.
func canonicalGoType(c *checker, id TypeID, visiting map[TypeID]bool) string {
	if c == nil || id == invalidTypeID {
		return "struct{}"
	}
	if visiting[id] {
		// Recursive nominal data is represented by its declaration name and does
		// not recurse here. This guard is for malformed or future wrapper cycles.
		return "struct{}{}"
	}
	node := c.node(id)
	if node == nil {
		return "struct{}"
	}
	visiting[id] = true
	defer delete(visiting, id)
	switch node.Kind {
	case "primitive":
		switch node.Name {
		case "string":
			return "string"
		case "bool":
			return "bool"
		case "i64":
			return "int64"
		case "bytes":
			return "[]byte"
		case "void", "never", "invalid":
			return "struct{}"
		}
	case "opaque":
		switch node.Name {
		case "Handler":
			return "func(string) efEffect[string]"
		case "File":
			return "*er.File"
		case "Latch":
			return "*er.Latch"
		}
	case "record", "enum", "error":
		return "efType_" + goIdent(node.Name)
	case "type-variable":
		return emittedTypeVariable(node)
	case "application":
		r := c.templates[node.Declaration]
		if r == nil {
			return "struct{}"
		}
		args := []string{}
		for _, id := range node.Args {
			args = append(args, canonicalGoType(c, id, visiting))
		}
		return "efTemplate_" + r.EmissionName + "[" + strings.Join(args, ",") + "]"
	case "fiber":
		if len(node.Args) == 1 {
			return "*er.Fiber[" + canonicalGoType(c, node.Args[0], visiting) + "]"
		}
	case "goResult":
		if len(node.Args) == 1 {
			return "er.GoResult[" + canonicalGoType(c, node.Args[0], visiting) + "]"
		}
	case "provider":
		return "efService_" + goIdent(node.Name)
	case "callable", "callable-shape":
		return canonicalGoCallableType(c, node, visiting)
	case "recipe", "providerRecipe":
		return "efEffect[" + canonicalGoType(c, node.Result, visiting) + "]"
	case "never", "invalid":
		return "struct{}"
	}
	return "struct{}"
}

func canonicalGoCallableType(c *checker, node *semanticTypeNode, visiting map[TypeID]bool) string {
	return canonicalGoCallableTypeWithVoidCarrier(c, node, visiting, false)
}

func canonicalGoCallableTypeWithVoidCarrier(c *checker, node *semanticTypeNode, visiting map[TypeID]bool, forceVoidCarrier bool) string {
	if node == nil {
		return "func() struct{}"
	}
	parameters := make([]string, 0, len(node.Args))
	for _, parameter := range node.Args {
		parameters = append(parameters, canonicalGoType(c, parameter, visiting))
	}
	result := canonicalGoType(c, node.Result, visiting)
	if node.Mode == "effect" {
		result = "efEffect[" + result + "]"
	} else if !forceVoidCarrier && canonicalVoidType(c, node.Result) {
		return "func(" + strings.Join(parameters, ", ") + ")"
	}
	return "func(" + strings.Join(parameters, ", ") + ") " + result
}

func canonicalVoidType(c *checker, id TypeID) bool {
	node := c.node(id)
	return node != nil && node.Kind == "primitive" && node.Name == voidTypeName
}

func containsCanonicalTypeVariable(c *checker, id TypeID, visiting map[TypeID]bool) bool {
	if c == nil || id == invalidTypeID || visiting[id] {
		return false
	}
	node := c.node(id)
	if node == nil {
		return false
	}
	if node.Kind == "type-variable" {
		return true
	}
	visiting[id] = true
	defer delete(visiting, id)
	if containsCanonicalTypeVariable(c, node.Result, visiting) {
		return true
	}
	for _, argument := range node.Args {
		if containsCanonicalTypeVariable(c, argument, visiting) {
			return true
		}
	}
	return false
}

// canonicalValueType renders the value held by an expression. A callable is
// therefore rendered as a function value, a recipe as an efEffect, and a
// Fiber as a Fiber handle. Its resultType counterpart is used only at an
// explicit elimination boundary such as run, join, or a foreign invocation.
func (g *goEmitter) canonicalValueType(e checkedExpression) string {
	if e.value.arena == nil {
		return "struct{}"
	}
	return canonicalGoType(e.value.arena.checker, e.value.valueID(), map[TypeID]bool{})
}

func (g *goEmitter) canonicalResultType(e checkedExpression) string {
	if e.value.arena == nil {
		return "struct{}"
	}
	return canonicalGoType(e.value.arena.checker, e.resultID(), map[TypeID]bool{})
}

func (g *goEmitter) valueType(e *Expr) string {
	return g.canonicalValueType(e.checked)
}

func (g *goEmitter) resultType(e *Expr) string {
	return g.canonicalResultType(e.checked)
}
func goIdent(name string) string {
	name = strings.ReplaceAll(strings.ReplaceAll(name, ".", "_"), ":", "_")
	if name == "" {
		return "Anonymous"
	}
	return name
}
func goFieldName(name string) string {
	// Prefix every source field with its byte length and a generated namespace.
	// Initial-capital lowering alone maps names such as `id` and `Id` to the
	// same Go selector, and `_` would become Go's blank field. Source names are
	// ASCII lexer identifiers, so the length prefix plus goIdent is injective.
	return "EfField_" + strconv.Itoa(len(name)) + "_" + goIdent(name)
}
func goVariantType(typeName, variantName string) string {
	// Encode both qualified components with their source lengths. A plain
	// concatenation makes enum AB.C collide with enum A.BC (and names that
	// contain underscores), which would make otherwise checked programs fail
	// during Go compilation.
	return "efTypeV_" + strconv.Itoa(len(typeName)) + "_" + goIdent(typeName) + "_" + strconv.Itoa(len(variantName)) + "_" + goIdent(variantName)
}
func goParams(f *Function) string {
	return goParamsList(f.Params)
}
func goParamsList(params []Param) string {
	parts := []string{}
	for _, p := range params {
		parts = append(parts, "efLocal_"+p.Name+" "+goSourceType(p.sourceType, p.Type))
	}
	return strings.Join(parts, ", ")
}
func goArgs(f *Function) string {
	parts := []string{}
	for _, p := range f.Params {
		parts = append(parts, "efLocal_"+p.Name)
	}
	return strings.Join(parts, ", ")
}
func goMethodType(f *Function) string {
	types := []string{}
	for _, p := range f.Params {
		types = append(types, goSourceType(p.sourceType, p.Type))
	}
	return "func(" + strings.Join(types, ", ") + ") efEffect[" + goSourceType(f.returnType, f.Return) + "]"
}
func (g *goEmitter) temp() string { g.next++; return fmt.Sprintf("efTemp%d", g.next) }

// GoApplication is one concrete native entry mode lowered against its
// application plan. The generated main and the runtime source selection come
// from the same plan, so every emitted declaration resolves within the
// selected runtime and nothing outside the plan is emitted.
type GoApplication struct {
	Plan   *ApplicationPlan
	Main   []byte
	result *Result
}

// GoApplication plans and lowers one native entry mode. Plan refusals,
// including EF136 exhaustion, are returned unchanged and nothing is emitted.
func (r *Result) GoApplication(mode GoGenerationMode) (*GoApplication, error) {
	return r.goApplication(mode)
}

func (r *Result) goApplication(mode GoGenerationMode, hostRoots ...applicationHostRoot) (*GoApplication, error) {
	plan, err := r.applicationPlan(mode, maxApplicationPlanWork, hostRoots...)
	if err != nil {
		return nil, err
	}
	main, err := r.emitGo(plan)
	if err != nil {
		return nil, err
	}
	return &GoApplication{Plan: plan, Main: []byte(main), result: r}, nil
}

// RuntimeSources returns a fresh copy of the runtime sources the plan selects.
func (a *GoApplication) RuntimeSources() (map[string][]byte, error) {
	if a == nil || a.Plan == nil {
		return nil, fmt.Errorf("Go application has no plan")
	}
	return a.Plan.RuntimeSources()
}

// EmitGo lowers checked IR to a standalone Go program using the managed runtime.
// Error and requirement rows are checked in the frontend; success values stay typed in Go.
func (r *Result) EmitGo() (string, error) {
	application, err := r.GoApplication(GoGenerationBuild)
	if err != nil {
		return "", err
	}
	return string(application.Main), nil
}

// goEmissionHelpers are the lowering helpers emitted only when the plan
// retains the expression kind that calls them.
var goEmissionHelpers = []struct{ name, source string }{
	{"catch", "func efCatch[A any](program efEffect[A],tag string,fallback func()A)efEffect[A]{return func(ctx efContext)efExit[A]{return er.Invoke(ctx.Runtime,er.Catch(efToRuntime(ctx,program),tag,fallback))}}\n"},
	{"scope", "func efScoped[A any](program efEffect[A])efEffect[A]{return func(ctx efContext)efExit[A]{return er.Invoke(ctx.Runtime,er.Scoped(efToRuntime(ctx,program)))}}\n"},
	{"timeout", "func efTimeout[A any](program efEffect[A],duration int64)efEffect[A]{return func(ctx efContext)efExit[A]{if ctx.s_Scheduler==nil||ctx.s_Scheduler.m_sleep==nil{return er.Die[A](fmt.Errorf(\"missing provider Scheduler.sleep\"))};deadline:=ctx.s_Scheduler.m_sleep(duration);return er.Invoke(ctx.Runtime,er.TimeoutWithEffect(efToRuntime(ctx,program),efToRuntime(ctx,deadline)))}}\n"},
	{"fork", "func efFork[A any](program efEffect[A])efEffect[*er.Fiber[A]]{return func(ctx efContext)efExit[*er.Fiber[A]]{return er.Invoke(ctx.Runtime,er.Fork(efToRuntime(ctx,program)))}}\n"},
	{"fiber.join", "func efJoin[A any](fiber *er.Fiber[A])efEffect[A]{return efFromRuntime(fiber.Join())}\n"},
	{"fiber.interrupt", "func efInterrupt[A any](fiber *er.Fiber[A])efEffect[struct{}]{return efFromRuntime(fiber.Interrupt())}\n"},
	{"fiber.cancel", "func efCancel[A any](fiber *er.Fiber[A])efEffect[struct{}]{return efFromRuntime(func(*er.FiberContext)er.Exit[struct{}]{fiber.Cancel();return er.Succeed(struct{}{})})}\n"},
}

// builtinGoProviders are the native implementations of builtin providers.
// Each is emitted only when the plan retains that provider, and each names
// the runtime modules it references in builtinProviders.
var builtinGoProviders = map[string]string{
	"Assertions":    "func efProvider_Assertions()efService_Assert{return efService_Assert{m_check:func(condition bool,message string)efEffect[struct{}]{return efFromRuntime(func(*er.FiberContext)er.Exit[struct{}]{if !condition{return er.Fail[struct{}](\"AssertionFailed\",message)};return er.Succeed(struct{}{})})},m_equalText:func(actual,expected string)efEffect[struct{}]{return efFromRuntime(func(*er.FiberContext)er.Exit[struct{}]{if actual!=expected{return er.Fail[struct{}](\"AssertionFailed\",fmt.Sprintf(\"expected %q; received %q\",expected,actual))};return er.Succeed(struct{}{})})}}}\n",
	"Stdout":        "func efProvider_Stdout()efService_Console{return efService_Console{m_log:func(message string)efEffect[struct{}]{return efFromRuntime(er.Println(message))}}}\n",
	"LiveClock":     "func efProvider_LiveClock()efService_Clock{return efService_Clock{m_sleep:func(ms int64)efEffect[struct{}]{return efFromRuntime(er.SleepWithDriver(nil,ms))}}}\n",
	"TestClock":     "func efProvider_TestClock(scheduler *er.TestScheduler)efService_Clock{return efService_Clock{driver:scheduler,m_sleep:func(ms int64)efEffect[struct{}]{return efFromRuntime(func(fc *er.FiberContext)er.Exit[struct{}]{if scheduler==nil{return er.Die[struct{}](fmt.Errorf(\"test clock requires an active test scheduler\"))};return er.Invoke(fc,er.SleepWithDriver(scheduler,ms))})}}}\n",
	"LiveScheduler": "func efProvider_LiveScheduler()efService_Scheduler{return efService_Scheduler{m_sleep:func(ms int64)efEffect[struct{}]{return efFromRuntime(er.SleepWithDriver(nil,ms))},m_advance:func(int64)efEffect[struct{}]{return efFromRuntime(func(*er.FiberContext)er.Exit[struct{}]{return er.Die[struct{}](fmt.Errorf(\"live scheduler cannot advance\"))})},m_awaitRegistration:func()efEffect[struct{}]{return efFromRuntime(func(*er.FiberContext)er.Exit[struct{}]{return er.Die[struct{}](fmt.Errorf(\"live scheduler has no registration barrier\"))})}}}\n",
	"TestScheduler": "func efProvider_TestScheduler(scheduler *er.TestScheduler)efService_Scheduler{return efService_Scheduler{driver:scheduler,m_sleep:func(ms int64)efEffect[struct{}]{return efFromRuntime(func(fc *er.FiberContext)er.Exit[struct{}]{if scheduler==nil{return er.Die[struct{}](fmt.Errorf(\"test scheduler requires an active test scheduler\"))};return er.Invoke(fc,er.SleepWithDriver(scheduler,ms))})},m_advance:func(ms int64)efEffect[struct{}]{return efFromRuntime(func(fc *er.FiberContext)er.Exit[struct{}]{return er.AdjustTestScheduler(fc,scheduler,ms)})},m_awaitRegistration:func()efEffect[struct{}]{return efFromRuntime(func(fc *er.FiberContext)er.Exit[struct{}]{return er.AwaitTestSchedulerRegistration(fc,scheduler)})}}}\n",
	"TestSync":      "func efProvider_TestSync()efService_Sync{return efService_Sync{m_latch:func()efEffect[*er.Latch]{return efFromRuntime(func(*er.FiberContext)er.Exit[*er.Latch]{return er.Succeed(er.NewLatch())})},m_await:func(latch *er.Latch)efEffect[struct{}]{return efFromRuntime(er.AwaitLatch(latch))},m_signal:func(latch *er.Latch)efEffect[struct{}]{return efFromRuntime(er.SignalLatch(latch))}}}\n",
	"LiveFiles":     "func efProvider_LiveFiles()efService_Files{return efService_Files{m_openRead:func(path string)efEffect[*er.File]{return efFromRuntime(er.OpenRead(path))},m_readText:func(file *er.File)efEffect[string]{return efFromRuntime(er.ReadText(file))},m_readFile:func(path string)efEffect[string]{return efFromRuntime(er.ReadFile(path))}}}\n",
	"LiveEnv":       "func efProvider_LiveEnv()efService_Env{return efService_Env{m_get:func(name string)efEffect[string]{return efFromRuntime(er.Env(name))}}}\n",
	"RuntimeLive":   "func efProvider_RuntimeLive()efService_Runtime{return efService_Runtime{m_inspect:func()efEffect[string]{return efFromRuntime(er.InspectScope())}}}\n",
	"Host":          "func efProvider_Host()efService_Foreign{return efService_Foreign{}}\n",
	"GoHttp":        "func efProvider_GoHttp()efService_Http{return efService_Http{m_serve:func(address string,handler func(string)efEffect[string])efEffect[struct{}]{return func(ctx efContext)efExit[struct{}]{return er.Invoke(ctx.Runtime,er.ServeHTTP(address,func(path string)er.Effect[string]{return efToRuntime(ctx,handler(path))},func(bound string){fmt.Println(\"listening http://\"+bound)}))}}}}\n",
}

// schedulerDrivenProvider reports whether a builtin provider is constructed
// from the active test scheduler rather than with no arguments.
func schedulerDrivenProvider(name string) bool {
	return name == "TestClock" || name == "TestScheduler"
}

// goServiceDeclaration emits one service's struct, provision wrapper and
// operation call wrappers.
func goServiceDeclaration(s *Service) string {
	var out strings.Builder
	out.WriteString("type efService_" + s.Name + " struct {\n")
	if s.Name == "Clock" || s.Name == "Scheduler" {
		out.WriteString("driver *er.TestScheduler\n")
	}
	for _, m := range s.Methods {
		out.WriteString("m_" + m.Name + " " + goMethodType(m) + "\n")
	}
	out.WriteString("}\n")
	out.WriteString("func efProvide_" + s.Name + "[A any](program efEffect[A], provider efService_" + s.Name + ") efEffect[A] { return func(ctx efContext) efExit[A] {")
	out.WriteString("ctx.s_" + s.Name + " = &provider; return program(ctx) } }\n")
	for _, m := range s.Methods {
		result := goSourceType(m.returnType, m.Return)
		out.WriteString("func efCall_" + s.Name + "_" + m.Name + "(" + goParams(m) + ") efEffect[" + result + "] { return func(ctx efContext) efExit[" + result + "] {\n")
		out.WriteString("if ctx.s_" + s.Name + " == nil || ctx.s_" + s.Name + ".m_" + m.Name + " == nil { return efExit[" + result + "]{Defect:fmt.Errorf(" + strconv.Quote("missing provider "+s.Name+"."+m.Name) + ")} }\n")
		out.WriteString("return ctx.s_" + s.Name + ".m_" + m.Name + "(" + goArgs(m) + ")(ctx)\n} }\n")
	}
	return out.String()
}

// emitGo lowers exactly the declarations plan retains. Selection is by
// checked identity: the emitter never decides reachability itself.
func (r *Result) emitGo(plan *ApplicationPlan) (string, error) {
	if plan == nil || plan.Revision != r.Revision || plan.Target != r.Target {
		return "", fmt.Errorf("Go emission requires this result's application plan")
	}
	var tests []*Symbol
	if plan.Mode == GoGenerationTest {
		var err error
		if tests, err = r.Tests(); err != nil {
			return "", err
		}
	}
	g := &goEmitter{program: r.Program, plan: plan}
	var out strings.Builder
	out.WriteString("// Generated by the Effra prototype. Source revision: " + r.Revision + "\npackage main\nimport (\"fmt\"; \"os\"; \"context\"; \"os/signal\"; \"syscall\"; er \"effra.generated/runtime\"\n")
	if tests != nil {
		out.WriteString("\"encoding/json\"\n")
	}
	for _, imp := range r.Program.Imports {
		if plan.includesGoImport(imp.Alias) {
			out.WriteString("efGo_" + imp.Alias + " " + strconv.Quote(imp.Path) + "\n")
		}
	}
	out.WriteString(")\n")
	g.bindings = r.Program.Bindings
	out.WriteString(`
type efExit[A any] = er.Exit[A]
type efEffect[A any] func(efContext) efExit[A]
func efToRuntime[A any](ctx efContext,program efEffect[A]) er.Effect[A] {return func(fc *er.FiberContext) er.Exit[A] {ctx.Runtime=fc;return program(ctx)}}
func efFromRuntime[A any](program er.Effect[A]) efEffect[A] {return func(ctx efContext)efExit[A]{return er.Invoke(ctx.Runtime,program)}}
`)
	for _, helper := range goEmissionHelpers {
		if plan.Requires(RequiresHelper, helper.name) {
			out.WriteString(helper.source)
		}
	}
	g.dataTypes(&out)
	services := []*Service{}
	for _, s := range append(builtins(), r.Program.Services...) {
		if plan.Requires(RequiresService, serviceIdentity(s.Name)) {
			services = append(services, s)
		}
	}
	out.WriteString("type efContext struct {\nRuntime *er.FiberContext\n")
	for _, s := range services {
		out.WriteString("s_" + s.Name + " *efService_" + s.Name + "\n")
	}
	out.WriteString("}\n")
	for _, s := range services {
		out.WriteString(goServiceDeclaration(s))
	}
	for _, p := range builtinProviders() {
		if plan.Requires(RequiresProvider, providerTypeRef(p).Declaration) {
			out.WriteString(builtinGoProviders[p.Name])
		}
	}
	for _, p := range r.Program.Providers {
		if !plan.Requires(RequiresProvider, providerTypeRef(p).Declaration) {
			continue
		}
		if providerConstructed(p) {
			out.WriteString(g.providerConstructor(p))
			continue
		}
		out.WriteString("func efProvider_" + p.Name + "() efService_" + p.Service + " { return efService_" + p.Service + "{\n")
		for _, m := range p.Methods {
			out.WriteString("m_" + m.Name + ": " + strings.TrimSpace(g.function(m)) + ",\n")
		}
		out.WriteString("} }\n")
	}
	for _, layer := range r.Layers {
		if plan.Requires(RequiresLayer, layer.ID) {
			out.WriteString(g.layer(layer))
		}
	}
	for _, f := range r.Program.checkedFunctions() {
		if plan.Requires(RequiresFunction, f.Identity) {
			out.WriteString(g.functionDeclaration(f))
		}
	}
	if tests == nil {
		mainReturn := voidTypeName
		for _, function := range r.Program.Functions {
			if function.Name == "main" {
				mainReturn = function.Return
				break
			}
		}
		out.WriteString("func main() { base,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop();exit:=er.RunContext(base,func(fc *er.FiberContext) er.Exit[" + goSourceType(r.Program.typeExpressions[mainReturn], mainReturn) + "]{return efFunction_main()(efContext{Runtime:fc})});if exit.IsFailure(){fmt.Fprintln(os.Stderr,exit.Cause());os.Exit(1)}\n")
		if mainReturn != voidTypeName {
			out.WriteString("fmt.Println(exit.Value)\n")
		}
		out.WriteString("}\n")
	} else {
		out.WriteString(r.goTestHarness(tests))
	}
	formatted, err := format.Source([]byte(out.String()))
	if err != nil {
		return "", fmt.Errorf("Go lowering generated invalid syntax: %w", err)
	}
	return string(formatted), nil
}

// goTestHarness binds every testHarnessProviders fixture into each case's
// context: the same fixtures the test plan roots. Each case gets a fresh
// test scheduler, and scheduler-driven fixtures are constructed from it.
func (r *Result) goTestHarness(tests []*Symbol) string {
	var fixtures, bindings strings.Builder
	for index, name := range testHarnessProviders {
		provider := r.checkedProviders[name]
		local := "efFixture" + strconv.Itoa(index)
		argument := ""
		if schedulerDrivenProvider(name) {
			argument = "scheduler"
		}
		fixtures.WriteString(local + ":=efProvider_" + name + "(" + argument + ");")
		bindings.WriteString(",s_" + provider.Service + ":&" + local)
	}
	var out strings.Builder
	out.WriteString("func main(){base,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop();type testResult struct{Name string " + "`json:\"name\"`" + ";Passed bool " + "`json:\"passed\"`" + ";Cause string " + "`json:\"cause,omitempty\"`" + ";Reasons []map[string]string " + "`json:\"reasons,omitempty\"`" + "};results:=[]testResult{};passed:=true;")
	for _, test := range tests {
		out.WriteString("{scheduler:=er.NewTestScheduler();" + fixtures.String() + "exit:=er.RunContextWithScheduler(base,scheduler,func(fc *er.FiberContext)er.Exit[struct{}]{return efFunction_" + test.Name + "()(efContext{Runtime:fc" + bindings.String() + "})});item:=testResult{Name:" + strconv.Quote(test.Name) + ",Passed:!exit.IsFailure()};if exit.IsFailure(){item.Cause=fmt.Sprint(exit.Cause());for _,reason:=range exit.Cause(){detail:=map[string]string{\"kind\":reason.Kind};if reason.Failure!=nil{detail[\"tag\"]=reason.Failure.Tag;if reason.Failure.Payload!=nil{detail[\"message\"]=fmt.Sprint(reason.Failure.Payload)}}else if reason.Err!=nil{detail[\"message\"]=reason.Err.Error()};item.Reasons=append(item.Reasons,detail)};passed=false};results=append(results,item)}\n")
	}
	out.WriteString(`json.NewEncoder(os.Stdout).Encode(map[string]any{"schemaVersion":1,"passed":passed,"tests":results});if !passed{os.Exit(1)}}`)
	return out.String()
}
func (g *goEmitter) function(f *Function) string {
	bodyRet, noResult := g.functionReturn(f)
	ret := bodyRet
	if f.Effect {
		ret = "efEffect[" + ret + "]"
		noResult = false
	}
	open := "func(" + goParams(f) + ")"
	if !noResult {
		open += " " + ret
	}
	open += " {\n"
	close := "}\n"
	if f.Effect {
		open += "return func(ctx efContext) efExit[" + goSourceType(f.returnType, f.Return) + "] {\nif err:=ctx.Runtime.Checkpoint();err!=nil{return er.Interrupt[" + goSourceType(f.returnType, f.Return) + "](err)}\n"
		close = "}\n}\n"
	}
	return open + g.blockType(f.Body, f.Effect, bodyRet, f.Effect == false && noResult) + close
}

func (g *goEmitter) functionDeclaration(f *Function) string {
	c := g.program.semantic
	ret, noResult := g.functionReturn(f)
	canonical := len(f.TypeParameters) > 0 || (f.returnType != nil && f.returnType.Application != "")
	if canonical {
		ret = canonicalGoType(c, f.returnID, map[TypeID]bool{})
		noResult = !f.Effect && canonicalVoidType(c, f.returnID)
	}
	params := []string{}
	for _, p := range f.Params {
		typ := goSourceType(p.sourceType, p.Type)
		if len(f.TypeParameters) > 0 || (p.sourceType != nil && p.sourceType.Application != "") {
			typ = canonicalGoType(c, p.typeID, map[TypeID]bool{})
		}
		params = append(params, "efLocal_"+p.Name+" "+typ)
	}
	variables := []string{}
	for _, p := range f.TypeParameters {
		variables = append(variables, goIdent(p.Name)+" any")
	}
	generic := ""
	if len(variables) > 0 {
		generic = "[" + strings.Join(variables, ",") + "]"
	}
	valueRet := ret
	if f.Effect {
		valueRet = "efEffect[" + ret + "]"
	}
	open := "func " + f.goEmissionName() + generic + "(" + strings.Join(params, ",") + ")"
	if f.Effect || !noResult {
		open += " " + valueRet
	}
	open += " {\n"
	close := "}\n"
	if f.Effect {
		open += "return func(ctx efContext) efExit[" + ret + "] {\nif err:=ctx.Runtime.Checkpoint();err!=nil{return er.Interrupt[" + ret + "](err)}\n"
		close = "}\n" + close
	}
	return open + g.blockType(f.Body, f.Effect, ret, noResult) + close
}

func (g *goEmitter) functionReturn(f *Function) (string, bool) {
	ret, noResult := goSourceTypeMode(f.returnType, f.Return)
	if f.returnID != invalidTypeID && g.program.semantic != nil {
		noResult = !f.Effect && canonicalVoidType(g.program.semantic, f.returnID)
	}
	return ret, noResult
}

// providerConstructed distinguishes an ordinary reusable provider value from
// a constructor recipe. A configured or dependent provider is always built at
// effect execution so its service values are captured at that boundary.
func providerConstructed(p *Provider) bool {
	return len(p.Params) > 0 || len(p.Services) > 0
}

func (g *goEmitter) providerConstructor(p *Provider) string {
	ret := goType("provider:" + p.Service)
	var out strings.Builder
	out.WriteString("func efProvider_" + p.Name + "(" + goParamsList(p.Params) + ") efEffect[" + ret + "] {\n")
	out.WriteString("return func(ctx efContext) efExit[" + ret + "] {\n")
	out.WriteString("if err:=ctx.Runtime.Checkpoint();err!=nil{return er.Interrupt[" + ret + "](err)}\n")
	for _, service := range normalized(p.Services) {
		out.WriteString("if ctx.s_" + service + " == nil { return efExit[" + ret + "]{Defect:fmt.Errorf(" + strconv.Quote("missing provider "+service+" for constructor "+p.Name) + ")} }\n")
		out.WriteString("efCaptured_" + service + " := ctx.s_" + service + "\n")
	}
	out.WriteString("return efExit[" + ret + "]{Value:efService_" + p.Service + "{\n")
	for _, method := range p.Methods {
		implementation := g.function(method)
		if len(p.Services) > 0 {
			implementation = g.providerMethod(method, p.Services)
		}
		out.WriteString("m_" + method.Name + ":" + strings.TrimSpace(implementation) + ",\n")
	}
	out.WriteString("}}\n}\n}\n")
	return out.String()
}

// providerMethod overlays only the captured dependency pointers onto the
// invocation context. The Runtime pointer (and therefore cancellation,
// scope, owner and fiber state) is copied from the current invocation.
func (g *goEmitter) providerMethod(f *Function, captures []string) string {
	ret := goSourceType(f.returnType, f.Return)
	var out strings.Builder
	out.WriteString("func(" + goParams(f) + ") efEffect[" + ret + "] {\nreturn func(ctx efContext) efExit[" + ret + "] {\n")
	for _, service := range normalized(captures) {
		out.WriteString("ctx.s_" + service + " = efCaptured_" + service + "\n")
	}
	out.WriteString("if err:=ctx.Runtime.Checkpoint();err!=nil{return er.Interrupt[" + ret + "](err)}\n")
	out.WriteString(g.block(f.Body, true, f.Return))
	out.WriteString("}\n}")
	return out.String()
}
func (g *goEmitter) failed(name, ret string) string {
	return g.failedType(name, ret)
}
func (g *goEmitter) failedType(name, ret string) string {
	return "if " + name + ".IsFailure(){return er.Propagate[" + ret + "](" + name + ")}\n"
}
func (g *goEmitter) block(b *Block, effect bool, ret string) string {
	return g.blockType(b, effect, goSourceType(g.program.typeExpressions[ret], ret), false)
}
func (g *goEmitter) blockType(b *Block, effect bool, ret string, noResult bool) string {
	var out strings.Builder
	finish := func(expr string) {
		if noResult {
			if expr != "" {
				out.WriteString(expr + "\n")
			}
			return
		}
		if effect {
			out.WriteString("return efExit[" + ret + "]{Value:" + expr + "}\n")
		} else {
			out.WriteString("return " + expr + "\n")
		}
	}
	if len(b.Statements) == 0 {
		finish("struct{}{}")
		return out.String()
	}
	for i, s := range b.Statements {
		if s.Kind == "fail" {
			payload := g.failurePayload(s.Name, s.Payload, effect, ret, &out)
			out.WriteString("return efExit[" + ret + "]{Failure:&er.Failure{Tag:" + strconv.Quote(s.Name) + ",Payload:" + payload + "}}\n")
			continue
		}
		voidStatement := s.Kind != "let" && !effect && g.isPureVoidExpression(s.Value)
		expr := ""
		if voidStatement {
			expr = g.exprStatement(s.Value, effect, ret, &out)
		} else {
			expr = g.expr(s.Value, effect, ret, &out)
		}
		if s.Kind == "let" {
			out.WriteString("efLocal_" + s.Name + " := " + expr + "\n_ = efLocal_" + s.Name + "\n")
			if i == len(b.Statements)-1 {
				finish("struct{}{}")
			}
		} else if i == len(b.Statements)-1 {
			isNever := s.Value != nil && s.Value.checked.node() != nil && s.Value.checked.node().Kind == "never"
			if isNever {
				if effect {
					out.WriteString("_ = " + expr + "\nreturn efExit[" + ret + "]{Defect:fmt.Errorf(\"bottom expression unexpectedly succeeded\")}\n")
				} else {
					out.WriteString("_ = " + expr + "\npanic(\"bottom expression unexpectedly succeeded\")\n")
				}
			} else {
				finish(expr)
			}
		} else {
			if voidStatement {
				if expr != "" {
					out.WriteString(expr + "\n")
				}
			} else {
				out.WriteString("_ = " + expr + "\n")
			}
		}
	}
	return out.String()
}
func (g *goEmitter) expr(e *Expr, effect bool, ret string, out *strings.Builder) string {
	return g.exprWithValue(e, effect, ret, out, true)
}

func (g *goEmitter) exprStatement(e *Expr, effect bool, ret string, out *strings.Builder) string {
	return g.exprWithValue(e, effect, ret, out, false)
}

func (g *goEmitter) isPureVoidExpression(e *Expr) bool {
	if e == nil || e.checked.value.arena == nil || e.checked.isEffect() {
		return false
	}
	node := e.checked.node()
	return node != nil && node.Kind == "primitive" && node.Name == voidTypeName
}

func (g *goEmitter) callValue(e *Expr, call string, wantValue bool) string {
	if !g.isPureVoidExpression(e) || !wantValue {
		return call
	}
	result := g.resultType(e)
	return "func() " + result + " {\n" + call + "\nreturn struct{}{}\n}()"
}

func (g *goEmitter) inferredTypeBindings(f *Function, arguments []*Expr) map[TypeID]TypeID {
	if f == nil || len(f.TypeParameters) == 0 || g.program.semantic == nil {
		return nil
	}
	variables := map[TypeID]bool{}
	for _, parameter := range f.TypeParameters {
		variables[parameter.typeID] = true
	}
	bindings := map[TypeID]TypeID{}
	for index, parameter := range f.Params {
		if index >= len(arguments) {
			continue
		}
		g.program.semantic.unifyTemplateTypes(parameter.typeID, arguments[index].checked.valueID(), variables, bindings, true)
	}
	return bindings
}

func (g *goEmitter) bridgeCallableArgument(argument *Expr, expression string, formal TypeID, bindings map[TypeID]TypeID, out *strings.Builder) string {
	c := g.program.semantic
	if c == nil || formal == invalidTypeID || argument == nil || argument.checked.value.arena == nil {
		return expression
	}
	formalNode := c.node(formal)
	if formalNode == nil || formalNode.Kind != "callable" || formalNode.Mode != "pure" {
		return expression
	}
	bound := formal
	if len(bindings) > 0 {
		bound = c.substituteCanonical(formal, bindings, nil)
	}
	boundNode := c.node(bound)
	actualNode := c.node(argument.checked.valueID())
	if boundNode == nil || actualNode == nil || boundNode.Kind != "callable" || actualNode.Kind != "callable" || actualNode.Mode != "pure" || !canonicalVoidType(c, boundNode.Result) || !canonicalVoidType(c, actualNode.Result) || !containsCanonicalTypeVariable(c, formalNode.Result, map[TypeID]bool{}) {
		return expression
	}
	captured := g.temp()
	out.WriteString(captured + " := " + expression + "\n")
	parameters := make([]string, len(boundNode.Args))
	arguments := make([]string, len(boundNode.Args))
	for index, parameter := range boundNode.Args {
		name := "efBridge" + strconv.Itoa(index)
		parameters[index] = name + " " + canonicalGoType(c, parameter, map[TypeID]bool{})
		arguments[index] = name
	}
	result := canonicalGoType(c, boundNode.Result, map[TypeID]bool{})
	return "func(" + strings.Join(parameters, ", ") + ") " + result + " {\n" + captured + "(" + strings.Join(arguments, ", ") + ")\nreturn struct{}{}\n}"
}

func (g *goEmitter) exprWithValue(e *Expr, effect bool, ret string, out *strings.Builder, wantValue bool) string {
	switch e.Kind {
	case "member":
		if e.ResolvedFunction != nil {
			return e.ResolvedFunction.goEmissionName()
		}
		left := g.expr(e.Left, effect, ret, out)
		if e.Text == "field" {
			return left + "." + goFieldName(e.Name)
		}
		if e.Name == "hasError" {
			return "(" + left + ".Err != nil)"
		}
		return left + ".Value"
	case "orFail":
		left := g.expr(e.Left, effect, ret, out)
		resultType := g.resultType(e)
		return "func(ctx efContext)efExit[" + resultType + "]{return er.Invoke(ctx.Runtime,er.OrFail(efToRuntime(ctx," + left + ")))}"
	case "integer":
		return "int64(" + e.Text + ")"
	case "string":
		return strconv.Quote(e.Text)
	case "bool":
		return e.Text
	case "void":
		if !wantValue {
			return ""
		}
		return "struct{}{}"
	case "construct":
		return g.construct(e, effect, ret, out)
	case "name":
		if e.Text == "function" {
			return e.ResolvedFunction.goEmissionName()
		}
		if e.Text == "provider" {
			if e.Name == "TestClock" {
				return "efProvider_TestClock(er.CurrentTestScheduler(ctx.Runtime))"
			}
			if e.Name == "TestScheduler" {
				return "efProvider_TestScheduler(er.CurrentTestScheduler(ctx.Runtime))"
			}
			return "efProvider_" + e.Name + "()"
		}
		return "efLocal_" + e.Name
	case "scope":
		name := g.temp()
		valueType := g.valueType(e)
		out.WriteString(name + " := efScoped(func(ctx efContext)efExit[" + valueType + "]{\n" + g.blockType(e.Then, true, valueType, false) + "})(ctx)\n" + g.failed(name, ret))
		return name + ".Value"
	case "fork":
		expr := g.expr(e.Left, effect, ret, out)
		name := g.temp()
		out.WriteString(name + " := efFork(" + expr + ")(ctx)\n" + g.failed(name, ret))
		return name + ".Value"
	case "timeout":
		left := g.expr(e.Left, effect, ret, out)
		name := g.temp()
		out.WriteString(name + " := " + left + "\n")
		right := g.expr(e.Right, effect, ret, out)
		return "efTimeout(" + name + ", " + right + ")"
	case "call":
		if e.Text == "callable" {
			callee := g.expr(e.Left, effect, ret, out)
			name := g.temp()
			out.WriteString(name + " := " + callee + "\n")
			args := []string{}
			callableNode := e.Left.checked.node()
			for index, arg := range e.Args {
				value := g.expr(arg, effect, ret, out)
				if callableNode != nil && index < len(callableNode.Args) {
					value = g.bridgeCallableArgument(arg, value, callableNode.Args[index], nil, out)
				}
				local := g.temp()
				out.WriteString(local + " := " + value + "\n")
				args = append(args, local)
			}
			return g.callValue(e, name+"("+strings.Join(args, ", ")+")", wantValue)
		}
		if e.Text == "data" {
			return g.constructCall(e, effect, ret, out)
		}
		if e.Text == "foreign" {
			return g.foreign(e, effect, ret, out)
		}
		if e.Text == "fiber" {
			method := map[string]string{"join": "efJoin", "interrupt": "efInterrupt", "cancel": "efCancel"}[e.Left.Name]
			return method + "(efLocal_" + e.Left.Left.Name + ")"
		}
		if e.Text == "provider-constructor" {
			args := []string{}
			for _, a := range e.Args {
				expr := g.expr(a, effect, ret, out)
				name := g.temp()
				out.WriteString(name + " := " + expr + "\n")
				args = append(args, name)
			}
			return "efProvider_" + e.Left.Name + "(" + strings.Join(args, ", ") + ")"
		}
		args := []string{}
		bindings := g.inferredTypeBindings(e.ResolvedFunction, e.Args)
		for index, a := range e.Args {
			expr := g.expr(a, effect, ret, out)
			if e.ResolvedFunction != nil && index < len(e.ResolvedFunction.Params) {
				expr = g.bridgeCallableArgument(a, expr, e.ResolvedFunction.Params[index].typeID, bindings, out)
			}
			name := g.temp()
			out.WriteString(name + " := " + expr + "\n")
			args = append(args, name)
		}
		if e.ResolvedFunction != nil && e.ResolvedFunction.Owner == "module" {
			return g.callValue(e, e.ResolvedFunction.goEmissionName()+"("+strings.Join(args, ", ")+")", wantValue)
		}
		if e.Left.Kind == "name" {
			return g.callValue(e, "efFunction_"+e.Left.Name+"("+strings.Join(args, ", ")+")", wantValue)
		}
		return g.callValue(e, "efCall_"+e.Left.Left.Name+"_"+e.Left.Name+"("+strings.Join(args, ", ")+")", wantValue)
	case "run":
		expr := g.expr(e.Left, effect, ret, out)
		name := g.temp()
		out.WriteString(name + " := " + expr + "(ctx)\n" + g.failed(name, ret))
		return name + ".Value"
	case "provide":
		left := g.expr(e.Left, effect, ret, out)
		name := g.temp()
		out.WriteString(name + " := " + left + "\n")
		right := g.expr(e.Right, effect, ret, out)
		return "efProvide_" + e.Name + "(" + name + ", " + right + ")"
	case "provideLayer":
		left := g.expr(e.Left, effect, ret, out)
		return "efLayer_" + e.Name + "(" + left + ")"
	case "catch":
		left := g.expr(e.Left, effect, ret, out)
		var fallback strings.Builder
		valueType := g.resultType(e)
		right := g.expr(e.Right, false, ret, &fallback)
		return "efCatch(" + left + ", " + strconv.Quote(e.Name) + ", func() " + valueType + " {\n" + fallback.String() + "return " + right + "\n})"
	case "binary":
		left := g.expr(e.Left, effect, ret, out)
		name := g.temp()
		out.WriteString(name + " := " + left + "\n")
		right := g.expr(e.Right, effect, ret, out)
		return "(" + name + " " + e.Name + " " + right + ")"
	case "if":
		var body strings.Builder
		valueType := g.valueType(e)
		condition := g.expr(e.Left, effect, valueType, &body)
		body.WriteString("if " + condition + " {\n" + g.blockType(e.Then, effect, valueType, false) + "} else {\n" + g.blockType(e.Else, effect, valueType, false) + "}\n")
		if effect {
			name := g.temp()
			out.WriteString(name + " := func() efExit[" + valueType + "] {\n" + body.String() + "}()\n" + g.failed(name, ret))
			return name + ".Value"
		}
		return "func() " + valueType + " {\n" + body.String() + "}()"
	case "match":
		return g.match(e, effect, ret, out)
	}
	panic("unchecked expression reached Go emitter")
}

func goTemplateDeclaration(r *Record) string {
	var out strings.Builder
	parameters := []string{}
	arguments := []string{}
	for _, p := range r.Parameters {
		name := emittedTypeVariable(r.owner.node(p.typeID))
		parameters = append(parameters, name+" any")
		arguments = append(arguments, name)
	}
	params, args := "["+strings.Join(parameters, ",")+"]", "["+strings.Join(arguments, ",")+"]"
	fields := func(fields []Field) {
		for _, field := range fields {
			out.WriteString(goFieldName(field.Name) + " " + canonicalGoType(r.owner, field.typeID, map[TypeID]bool{}) + "\n")
		}
	}
	if r.Kind == "enum" {
		marker := "efVariantTemplate_" + r.EmissionName
		out.WriteString("type efTemplate_" + r.EmissionName + params + " interface { " + marker + "(" + strings.Join(arguments, ",") + ") }\n")
		for _, variant := range r.Variants {
			name := goVariantType("template_"+r.EmissionName, variant.Name)
			out.WriteString("type " + name + params + " struct {\n")
			fields(variant.Fields)
			out.WriteString("}\nfunc (" + name + args + ") " + marker + "(" + strings.Join(arguments, ",") + ") {}\n")
		}
		return out.String()
	}
	out.WriteString("type efTemplate_" + r.EmissionName + params + " struct {\n")
	fields(r.Fields)
	out.WriteString("}\n")
	return out.String()
}

// dataTypes emits the data, error and template declarations the plan
// retains through canonical type nodes or reachable fail statements.
func (g *goEmitter) dataTypes(out *strings.Builder) {
	for _, r := range g.program.BundledTemplates {
		if g.plan.Requires(RequiresDeclaration, r.Identity) {
			out.WriteString(goTemplateDeclaration(r))
		}
	}
	for _, r := range append(append([]*DataDeclaration{}, g.program.Records...), g.program.Enums...) {
		if len(r.Parameters) > 0 && g.plan.Requires(RequiresDeclaration, r.Identity) {
			out.WriteString(goTemplateDeclaration(r))
		}
	}
	for _, declaration := range g.programDeclarations() {
		if !g.plan.Requires(RequiresDeclaration, g.program.semantic.declarationIdentity(declaration.Kind, "module", declaration.Name)) {
			continue
		}
		switch declaration.Kind {
		case "record", "error":
			out.WriteString("type efType_" + goIdent(declaration.Name) + " struct {\n")
			for _, field := range declaration.Fields {
				out.WriteString(goFieldName(field.Name) + " " + goSourceType(field.sourceType, field.Type) + "\n")
			}
			out.WriteString("}\n")
		case "enum":
			out.WriteString("type efType_" + goIdent(declaration.Name) + " interface { efVariant_" + goIdent(declaration.Name) + "() }\n")
			for _, variant := range declaration.Variants {
				out.WriteString("type " + goVariantType(declaration.Name, variant.Name) + " struct {\n")
				for _, field := range variant.Fields {
					out.WriteString(goFieldName(field.Name) + " " + goSourceType(field.sourceType, field.Type) + "\n")
				}
				out.WriteString("}\nfunc (" + goVariantType(declaration.Name, variant.Name) + ") efVariant_" + goIdent(declaration.Name) + "() {}\n")
			}
		}
	}
}
func (g *goEmitter) programDeclarations() []Declaration {
	if g.program == nil {
		return nil
	}
	return g.programDeclarationProjection()
}
func (g *goEmitter) programDeclarationProjection() []Declaration {
	result := []Declaration{}
	for _, decl := range g.program.ErrorDecls {
		result = append(result, Declaration{Kind: "error", Name: decl.Name, Fields: decl.Fields, Span: decl.Span})
	}
	for _, record := range g.program.Records {
		if len(record.Parameters) > 0 {
			continue
		}
		result = append(result, Declaration{Kind: "record", Name: record.Name, Fields: record.Fields, Span: record.Span})
	}
	for _, enum := range g.program.Enums {
		if len(enum.Parameters) > 0 {
			continue
		}
		result = append(result, Declaration{Kind: "enum", Name: enum.Name, Variants: enum.Variants, Span: enum.Span})
	}
	return result
}
func (g *goEmitter) declaration(kind, name string) *Declaration {
	for _, declaration := range g.programDeclarations() {
		if declaration.Kind == kind && declaration.Name == name {
			return &declaration
		}
	}
	return nil
}
func (g *goEmitter) failurePayload(name string, payload *Expr, effect bool, ret string, out *strings.Builder) string {
	if payload == nil {
		return "nil"
	}
	decl := g.declaration("error", name)
	if payload.Kind != "payload" {
		expr := g.expr(payload, false, ret, out)
		if decl != nil && len(decl.Fields) == 1 {
			return "efType_" + goIdent(name) + "{" + goFieldName(decl.Fields[0].Name) + ":" + expr + "}"
		}
		return expr
	}
	parts := []string{}
	for _, field := range payload.Fields {
		parts = append(parts, goFieldName(field.Name)+":"+g.expr(field.Value, false, ret, out))
	}
	return "efType_" + goIdent(name) + "{" + strings.Join(parts, ",") + "}"
}
func (g *goEmitter) construct(e *Expr, effect bool, ret string, out *strings.Builder) string {
	typeName, variantName := "", ""
	if e.Left != nil && e.Left.Kind == "name" {
		typeName = e.Left.Name
	} else if e.Left != nil && e.Left.Kind == "member" && e.Left.Left.Kind == "name" {
		typeName, variantName = e.Left.Left.Name, e.Left.Name
	}
	parts := []string{}
	bindings := map[TypeID]TypeID{}
	if e.ResolvedTemplate != nil && g.program.semantic != nil {
		if application := g.program.semantic.node(e.checked.resultID()); application != nil && application.Kind == "application" {
			for index, parameter := range e.ResolvedTemplate.Parameters {
				if index < len(application.Args) {
					bindings[parameter.typeID] = application.Args[index]
				}
			}
		}
	}
	for _, field := range e.Fields {
		value := g.expr(field.Value, false, ret, out)
		if e.ResolvedTemplate != nil {
			for _, declared := range e.ResolvedTemplate.Fields {
				if declared.Name == field.Name {
					value = g.bridgeCallableArgument(field.Value, value, declared.typeID, bindings, out)
					break
				}
			}
		}
		parts = append(parts, goFieldName(field.Name)+":"+value)
	}
	if e.ResolvedTemplate != nil {
		if e.ResolvedTemplate.Kind == "enum" {
			return canonicalGoType(g.program.semantic, e.checked.resultID(), map[TypeID]bool{}) + "(" + g.variantType(e.checked.resultID(), e.ResolvedTemplate, e.Left.Name) + "{" + strings.Join(parts, ",") + "})"
		}
		return canonicalGoType(g.program.semantic, e.checked.resultID(), map[TypeID]bool{}) + "{" + strings.Join(parts, ",") + "}"
	}
	if variantName != "" {
		variant := goVariantType(typeName, variantName) + "{" + strings.Join(parts, ",") + "}"
		return "efType_" + goIdent(typeName) + "(" + variant + ")"
	}
	return "efType_" + goIdent(typeName) + "{" + strings.Join(parts, ",") + "}"
}
func (g *goEmitter) constructCall(e *Expr, effect bool, ret string, out *strings.Builder) string {
	return g.construct(e, effect, ret, out)
}

func (g *goEmitter) variantType(id TypeID, owner *Enum, variant string) string {
	if len(owner.Parameters) == 0 {
		return goVariantType(owner.Name, variant)
	}
	args := []string{}
	for _, argument := range g.program.semantic.node(id).Args {
		args = append(args, canonicalGoType(g.program.semantic, argument, map[TypeID]bool{}))
	}
	return goVariantType("template_"+owner.EmissionName, variant) + "[" + strings.Join(args, ",") + "]"
}
func (g *goEmitter) match(e *Expr, effect bool, ret string, out *strings.Builder) string {
	value := g.expr(e.Left, effect, ret, out)
	resultType := g.valueType(e)
	variant := g.temp()
	var body strings.Builder
	body.WriteString(variant + " := " + value + "\n")
	if effect {
		body.WriteString("switch efMatch := " + variant + ".(type) {\n")
		for _, arm := range e.Arms {
			body.WriteString("case " + g.variantType(e.Left.checked.valueID(), arm.Pattern.ResolvedEnum, arm.Pattern.VariantName) + ":\n")
			body.WriteString("_ = efMatch\n")
			for _, field := range sortedBindingNames(arm.Pattern.Bindings) {
				binding := arm.Pattern.Bindings[field]
				if binding != "_" {
					body.WriteString("efLocal_" + binding + " := efMatch." + goFieldName(field) + "\n_ = efLocal_" + binding + "\n")
				}
			}
			body.WriteString(g.blockType(arm.Body, true, resultType, false))
		}
		if len(e.Arms) == 0 {
			body.WriteString("default: _ = efMatch; return efExit[" + resultType + "]{Defect:fmt.Errorf(\"unreachable empty match\")}\n}\n")
		} else {
			body.WriteString("default: return efExit[" + resultType + "]{Defect:fmt.Errorf(\"unreachable non-exhaustive match\")}\n}\n")
		}
		name := g.temp()
		out.WriteString(name + " := func() efExit[" + resultType + "] {\n" + body.String() + "}()\n" + g.failed(name, ret))
		return name + ".Value"
	}
	body.WriteString("switch efMatch := " + variant + ".(type) {\n")
	for _, arm := range e.Arms {
		body.WriteString("case " + g.variantType(e.Left.checked.valueID(), arm.Pattern.ResolvedEnum, arm.Pattern.VariantName) + ":\n")
		body.WriteString("_ = efMatch\n")
		for _, field := range sortedBindingNames(arm.Pattern.Bindings) {
			binding := arm.Pattern.Bindings[field]
			if binding != "_" {
				body.WriteString("efLocal_" + binding + " := efMatch." + goFieldName(field) + "\n_ = efLocal_" + binding + "\n")
			}
		}
		body.WriteString(g.blockType(arm.Body, false, resultType, false))
	}
	if len(e.Arms) == 0 {
		body.WriteString("default: _ = efMatch; panic(\"unreachable empty match\")\n}\n")
	} else {
		body.WriteString("default: panic(\"unreachable non-exhaustive match\")\n}\n")
	}
	return "func() " + resultType + " {\n" + body.String() + "}()"
}

// WriteRuntime writes the application's selected runtime sources below
// directory/runtime, rewriting only changed bytes so Go's own build cache
// remains useful. It never deletes files: a runtime directory holding a file
// outside the selection is refused, because a stale source would reintroduce
// a module the application no longer selects. Published builds use the
// immutable GoSourceSnapshot boundary instead.
func (a *GoApplication) WriteRuntime(directory string) error {
	sources, err := a.RuntimeSources()
	if err != nil {
		return err
	}
	path := filepath.Join(directory, "runtime")
	if err := os.MkdirAll(path, 0755); err != nil {
		return err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if _, selected := sources[entry.Name()]; !selected {
			return fmt.Errorf("runtime directory %s contains unselected %s; write into a fresh directory", path, entry.Name())
		}
	}
	for name, data := range sources {
		file := filepath.Join(path, name)
		old, _ := os.ReadFile(file)
		if string(old) == string(data) {
			continue
		}
		if err := os.WriteFile(file, data, 0644); err != nil {
			return err
		}
	}
	return nil
}

func (g *goEmitter) foreign(e *Expr, effect bool, ret string, out *strings.Builder) string {
	b := g.bindings[e.Name]
	args := []string{}
	if b.Context {
		args = append(args, "fc.Context()")
	}
	for _, arg := range e.Args {
		expr := g.expr(arg, effect, ret, out)
		temp := g.temp()
		out.WriteString(temp + " := " + expr + "\n")
		args = append(args, temp)
	}
	call := "efGo_" + e.Name + "(" + strings.Join(args, ",") + ")"
	result := g.resultType(e)
	body := "return er.Succeed(" + call + ")"
	if b.Return == voidTypeName {
		body = call + ";return er.Succeed(struct{}{})"
	}
	if b.HasError {
		if b.Return == voidTypeName {
			body = "nativeErr := " + call + ";return er.Succeed(er.GoResult[struct{}]{Value:struct{}{},Err:nativeErr})"
		} else {
			body = "nativeValue,nativeErr := " + call + ";return er.Succeed(er.GoResult[" + goType(b.Return) + "]{Value:nativeValue,Err:nativeErr})"
		}
	}
	return "func(ctx efContext)efExit[" + result + "]{if ctx.s_Foreign==nil{return er.Die[" + result + "](fmt.Errorf(\"missing Foreign provider\"))};return er.Invoke(ctx.Runtime,func(fc *er.FiberContext)er.Exit[" + result + "]{" + body + "})}"
}
