package compiler

import (
	"strings"
	"testing"
)

// Row parameters on service operations and implementation methods. Rows are
// erased, so an operation may be row-polymorphic where it cannot be
// type-polymorphic (Go struct fields cannot be generic).

const operationRowPrelude = `record Req {
    path: string,
}
service Server {
    effect fn listen<E: raises, R: uses>(handler: effect fn(Req) -> string raises { E } uses { R }) -> void raises { E } uses { R }
}
`

const operationRowsRunnable = operationRowPrelude + `impl Fake for Server {
    effect fn listen<A: raises, B: uses>(handler: effect fn(Req) -> string raises { A } uses { B }) -> void raises { A } uses { B } {
        let out = run handler(Req { path: "/x" })
        void
    }
}
effect fn route(r: Req) -> string uses { Console } {
    run Console.log(r.path)
    r.path
}
effect fn main() -> void {
    run Server.listen(route).provide<Server>(Fake).provide<Console>(Stdout)
}
`

func TestOperationRowParametersCheckAcrossTargets(t *testing.T) {
	for _, target := range []string{"go", "js"} {
		r := CompileFor(operationRowsRunnable, target)
		if !r.Checked {
			t.Fatalf("%s: operation row parameters refused: %+v", target, r.Diagnostics)
		}
		for _, d := range r.Diagnostics {
			t.Fatalf("%s: unexpected diagnostic %+v", target, d)
		}
	}
}

// cb2: a service operation whose signature is the general callback form with
// row parameters on both the callback and the operation's own `uses`.
func TestOperationRowParametersAdmitTheGeneralCallbackForm(t *testing.T) {
	source := `record Req {
    path: string,
}
service Server {
    effect fn listen<E: raises, R: uses>(handler: effect fn(Req) -> string raises { E } uses { R }) -> void uses { R }
}
effect fn main() -> void {
    void
}
`
	for _, target := range []string{"go", "js"} {
		if r := CompileFor(source, target); !r.Checked {
			t.Fatalf("%s: %+v", target, r.Diagnostics)
		}
	}
}

// cb3: a callback with a service row passes to an operation with a closed
// provider; the caller's row is the operation service plus the callback row.
func TestOperationRowsInstantiateFromTheCallback(t *testing.T) {
	source := operationRowsRunnable
	r := Compile(source)
	if !r.Checked {
		t.Fatal(r.Diagnostics)
	}
	info, err := r.TypeAt(strings.Index(source, `listen(route)`))
	if err != nil {
		t.Fatal(err)
	}
	if info.Type.Application == nil || len(info.Type.Application.RowArguments) != 2 {
		t.Fatalf("operation row arguments missing: %+v", info.Type.Application)
	}
	for _, argument := range info.Type.Application.RowArguments {
		if argument.Parameter.Declaration == "" || argument.Parameter.Kind == "" {
			t.Fatalf("row argument lost its parameter: %+v", argument)
		}
	}
	if !contains(info.Type.Services, "Server") || !contains(info.Type.Services, "Console") {
		t.Fatalf("operation call lost the service or callback row: %+v", info.Type)
	}
	if len(info.ExecutedFailures) > 0 || len(info.ExecutedRequirements) > 0 {
		t.Fatal("constructing an operation recipe executed it")
	}
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func TestOperationRowParametersDeclareGenericTypeScript(t *testing.T) {
	r := CompileFor(operationRowsRunnable, "js")
	if !r.Checked {
		t.Fatal(r.Diagnostics)
	}
	_, declaration, err := r.Emit(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`export type ServerProvider = { readonly "listen": <__ef_row_0_E extends { readonly _tag: string }, __ef_row_0_R>(arg_handler: (arg0: Req) => Effect.Effect<string, __ef_row_0_E, __ef_row_0_R>) => Effect.Effect<void, __ef_row_0_E, __ef_row_0_R>; };`,
		// The impl keeps the operation's rows; only construction services are hidden.
		`declare const __ef_provider_Fake: { readonly "listen": <__ef_row_0_A extends { readonly _tag: string }, __ef_row_0_B>(arg_handler: (arg0: Req) => Effect.Effect<string, __ef_row_0_A, __ef_row_0_B>) => Effect.Effect<void, __ef_row_0_A, __ef_row_0_B>; };`,
	} {
		if !strings.Contains(declaration, want) {
			t.Fatalf("declaration lost the operation rows, want %s in:\n%s", want, declaration)
		}
	}
	t.Run("strict TypeScript consumer", func(t *testing.T) {
		checkStrictTypeScript(t, declaration, `import { Fake, Server } from "./generated.mjs";
import type { Req } from "./generated.mjs";
import type { Effect } from "effect";
declare const provider: typeof Fake;
declare const route: (r: Req) => Effect.Effect<string, { readonly _tag: "Boom" }, never>;
const run: Effect.Effect<void, { readonly _tag: "Boom" }, never> = provider.listen(route);
void run; void Server;`)
	})
}

func TestOperationRowParametersFormatterRoundTrip(t *testing.T) {
	formatted, err := FormatSource(operationRowsRunnable)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`effect fn listen<E: raises, R: uses>(handler: effect fn(Req) -> string raises { E } uses { R }) -> void raises { E } uses { R }`,
		`effect fn listen<A: raises, B: uses>(handler: effect fn(Req) -> string raises { A } uses { B }) -> void raises { A } uses { B } {`,
	} {
		if !strings.Contains(formatted.Text, line) {
			t.Fatalf("formatter changed an operation signature: %q\n%s", line, formatted.Text)
		}
	}
	again, err := FormatSource(formatted.Text)
	if err != nil || again.Text != formatted.Text {
		t.Fatalf("formatter is not idempotent: %v\n%s\n----\n%s", err, formatted.Text, again.Text)
	}
	if r := Compile(formatted.Text); !r.Checked {
		t.Fatalf("formatting changed admission: %+v", r.Diagnostics)
	}
}

func diagnosticCodes(r *Result) []string {
	codes := []string{}
	for _, d := range r.Diagnostics {
		codes = append(codes, d.Code)
	}
	return codes
}

func TestOperationRowParameterNegativeControls(t *testing.T) {
	impl := func(header, body string) string {
		return operationRowPrelude + `impl Fake for Server {
    ` + header + ` {
` + body + `
    }
}
effect fn main() -> void {
    void
}
`
	}
	const run = `        let out = run handler(Req { path: "/x" })
        void`
	good := `effect fn listen<A: raises, B: uses>(handler: effect fn(Req) -> string raises { A } uses { B }) -> void raises { A } uses { B }`
	for _, test := range []struct {
		name   string
		source string
		want   string
	}{
		// cb3 as the spike wrote it: a closed-row operation must not accept a
		// callback that uses a service. Row parameters are the opt-in.
		{"closed operation rejects a callback with rows", `record Req {
    path: string,
}
service Server {
    effect fn listen(handler: effect fn(Req) -> string) -> void
}
effect fn route(r: Req) -> string uses { Console } {
    run Console.log(r.path)
    r.path
}
effect fn main() -> void {
    run Server.listen(route)
}
`, "EF106"},
		{"type parameter on an operation", `service S {
    effect fn put<T: type>(value: T) -> void
}
effect fn main() -> void {
    void
}
`, "EF125"},
		{"type parameter on an implementation method", `service S {
    effect fn put(value: string) -> void
}
impl Memory for S {
    effect fn put<T: type>(value: string) -> void {
        void
    }
}
effect fn main() -> void {
    void
}
`, "EF125"},
		{"fixed label in an operation uses", `service S {
    effect fn put() -> void uses { Console }
}
effect fn main() -> void {
    void
}
`, "EF103"},
		{"fixed label beside a row parameter", `service S {
    effect fn put<R: uses>(cb: effect fn() -> void uses { R }) -> void uses { R, Console }
}
effect fn main() -> void {
    void
}
`, "EF103"},
		{"implementation row arity", impl(`effect fn listen<A: raises>(handler: effect fn(Req) -> string raises { A }) -> void raises { A }`, run), "EF104"},
		{"implementation without row parameters", impl(`effect fn listen(handler: effect fn(Req) -> string) -> void`, run), "EF104"},
		{"implementation row kind order", impl(`effect fn listen<B: uses, A: raises>(handler: effect fn(Req) -> string raises { A } uses { B }) -> void raises { A } uses { B }`, run), "EF104"},
		{"implementation widens failures", impl(`effect fn listen<A: raises, B: uses>(handler: effect fn(Req) -> string raises { A } uses { B }) -> void raises { A, Missing } uses { B }`, `        fail Missing`), "EF104"},
		{"implementation catches an abstract row", impl(good, `        let out = run handler(Req { path: "/x" }).catch<A>("fallback")
        void`), "EF125"},
		{"implementation runs the handler without raising its row", impl(`effect fn listen<A: raises, B: uses>(handler: effect fn(Req) -> string raises { A } uses { B }) -> void uses { B }`, run), "EF107"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := test.source
			if strings.Contains(source, "Missing") && !strings.Contains(source, "error Missing") {
				source = "error Missing\n" + source
			}
			r := Compile(source)
			if r.Checked || !contains(diagnosticCodes(r), test.want) {
				t.Fatalf("want %s, got checked=%v %+v", test.want, r.Checked, r.Diagnostics)
			}
		})
	}
	t.Run("renaming is accepted", func(t *testing.T) {
		if r := Compile(impl(good, run)); !r.Checked {
			t.Fatalf("conformance up to renaming refused: %+v", r.Diagnostics)
		}
	})
}
