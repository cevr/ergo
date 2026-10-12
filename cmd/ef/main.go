package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"effra.local/prototype/internal/compiler"
	"effra.local/prototype/internal/lintpacks"
	"effra.local/prototype/internal/lsp"
	"effra.local/prototype/internal/mcp"
	"effra.local/prototype/internal/producer"
	"effra.local/prototype/internal/receipt"
	sourcefile "effra.local/prototype/internal/source"
)

func main() {
	if err := command(os.Args[1:]); err != nil {
		if exit, ok := err.(exitStatusError); ok {
			if !exit.handled && exit.message != "" {
				fmt.Fprintln(os.Stderr, exit.message)
			}
			os.Exit(exit.code)
		}
		fmt.Fprintln(os.Stderr, err)
		if _, usage := err.(usageError); usage {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

type usageError struct{ message string }

func (e usageError) Error() string { return e.message }

type exitStatusError struct {
	code    int
	message string
	handled bool
}

func (e exitStatusError) Error() string { return e.message }

func invalidInvocation(err error) error {
	if err == nil {
		return usageError{message: "invalid invocation"}
	}
	return usageError{message: err.Error()}
}

// lintSelection removes the lint configuration flags from args: at most one
// --lint-config FILE and any number of --rules MANIFEST. Every occurrence
// counts, and an empty path is refused rather than read as no selection.
func lintSelection(args []string) (lintpacks.Selection, []string, error) {
	var selection lintpacks.Selection
	var rest []string
	configured := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--lint-config", "--rules":
			if i+1 == len(args) {
				return selection, nil, fmt.Errorf("%s requires a value", args[i])
			}
			if args[i] == "--lint-config" {
				if configured {
					return selection, nil, fmt.Errorf("--lint-config may be given once")
				}
				configured = true
			}
			if args[i+1] == "" {
				return selection, nil, fmt.Errorf("%s requires a file path, not an empty value", args[i])
			}
			if args[i] == "--rules" {
				selection.Manifests = append(selection.Manifests, args[i+1])
			} else {
				selection.Config = args[i+1]
			}
			i++
		default:
			rest = append(rest, args[i])
		}
	}
	return selection, rest, nil
}

// loadLint loads the selected lint configuration. Every failure is an
// invalid invocation: no pack starts under a configuration that does not
// load and validate.
func loadLint(selection lintpacks.Selection) (*lintpacks.Session, error) {
	session, err := lintpacks.Load(selection)
	if err != nil {
		return nil, invalidInvocation(err)
	}
	return session, nil
}

func printJSON(v any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(v)
}

// graphError maps a graph refusal to its exit class: a malformed request is an
// invalid invocation (exit 2); a refusal about the checked source is exit 1.
// Both print the same CODE: message text MCP returns.
func graphError(err error) error {
	var refusal *compiler.GraphRefusal
	if errors.As(err, &refusal) && refusal.Invocation() {
		return usageError{message: refusal.Error()}
	}
	return err
}

// graphUsage lists the graph view options from the table MCP also advertises.
func graphUsage() string {
	var b strings.Builder
	b.WriteString("graph views: ef graph FILE [--target go|js]")
	for _, option := range compiler.GraphOptions() {
		value := strings.ToUpper(option.Field)
		if len(option.Values) > 0 {
			value = strings.Join(option.Values, "|")
		}
		fmt.Fprintf(&b, " [%s %s]", option.Flag, value)
		if option.Repeatable {
			b.WriteString("...")
		}
	}
	b.WriteString("\nWithout view options, ef graph prints the frozen legacy dependency graph JSON.")
	return b.String()
}

// printGraphView prints one selected GraphViewV1: compact JSON for json, or
// exactly the rendering text MCP returns for mermaid and dot.
func printGraphView(r *compiler.Result, request compiler.GraphRequest) error {
	view, err := r.GraphView(request)
	if err != nil {
		return graphError(err)
	}
	payload, rendering, err := compiler.GraphViewPayload(view, request.Format)
	if err != nil {
		return graphError(err)
	}
	if rendering == nil {
		return printProjectionJSON(payload)
	}
	_, err = io.WriteString(os.Stdout, rendering.Text)
	return err
}

// Canonical projection accounting describes compact JSON before terminal LF.
func printProjectionJSON(v any) error {
	return json.NewEncoder(os.Stdout).Encode(v)
}
func load(path, target string) (*compiler.Result, error) {
	source, err := locateSource(path)
	if err != nil {
		return nil, err
	}
	r, _, err := loadSource(source, target)
	return r, err
}

// locateSource admits a source path once. Every command loads, builds,
// tests and measures through the returned location, so no step reads,
// protects or records a different file by interpreting the spelling again.
func locateSource(path string) (receipt.Location, error) {
	if filepath.Ext(path) != ".ef" {
		return receipt.Location{}, fmt.Errorf("source file must have .ef extension")
	}
	return receipt.LocateSource(path)
}

// loadSource reads and checks the located source. Diagnostics name the
// admitted path and module imports resolve beside it; the bytes come from
// the file it reaches.
func loadSource(source receipt.Location, target string) (*compiler.Result, compiler.SourceSnapshot, error) {
	uri, err := compiler.FileURI(source.Admitted())
	if err != nil {
		return nil, compiler.SourceSnapshot{}, err
	}
	text, err := sourcefile.ReadRegularFile(source.Path(), 0)
	if err != nil {
		return nil, compiler.SourceSnapshot{}, err
	}
	snapshot := compiler.SourceSnapshot{URI: uri, Origin: "disk", Text: string(text)}
	return compiler.CompileAt(snapshot.Text, target, filepath.Dir(source.Admitted())), snapshot, nil
}

type options struct {
	target, output string
	entry          bool
	strict         bool
	json           bool
	timeoutMillis  int
	live           bool
	receipt        string
	positional     []string
	typeSelection  compiler.TypeSelection
	lint           lintpacks.Selection
	// graph holds graph view options exactly as the shared compiler admission
	// receives them from MCP: strings, an integer depth and repeated lists.
	graph map[string]any
}

func parseOptions(args []string) (options, error) {
	opts := options{target: "go"}
	var err error
	if opts.lint, args, err = lintSelection(args); err != nil {
		return opts, err
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--target", "-o", "--receipt", "--timeout-ms", "--symbol", "--offset", "--definition", "--revision":
			if i+1 == len(args) {
				return opts, fmt.Errorf("%s requires a value", args[i])
			}
			flag := args[i]
			i++
			if flag == "--target" {
				opts.target = args[i]
			} else if flag == "--symbol" {
				opts.typeSelection.Symbol = args[i]
			} else if flag == "--definition" {
				opts.typeSelection.Definition = args[i]
			} else if flag == "--revision" {
				opts.typeSelection.ExpectedRevision = args[i]
			} else if flag == "--receipt" {
				if args[i] == "" {
					return opts, fmt.Errorf("--receipt requires a non-empty path")
				}
				opts.receipt = args[i]
			} else if flag == "--offset" {
				n, err := strconv.Atoi(args[i])
				if err != nil || n < 0 {
					return opts, fmt.Errorf("--offset requires a non-negative byte offset")
				}
				opts.typeSelection.Offset = &n
			} else if flag == "--timeout-ms" {
				n, err := strconv.Atoi(args[i])
				if err != nil || n <= 0 || n > 3600000 {
					return opts, fmt.Errorf("--timeout-ms requires 1..3600000")
				}
				opts.timeoutMillis = n
			} else {
				opts.output = args[i]
			}
		case "--entry":
			opts.entry = true
		case "--live":
			opts.live = true
		case "--strict":
			opts.strict = true
		case "--json":
			opts.json = true
		default:
			if option, ok := compiler.GraphOptionField(args[i]); ok {
				if i+1 == len(args) {
					return opts, &compiler.GraphRefusal{Code: compiler.GraphRefusalInvocation, Message: args[i] + " requires a value"}
				}
				i++
				if opts.graph == nil {
					opts.graph = map[string]any{}
				}
				if option.Repeatable {
					values, _ := opts.graph[option.Field].([]any)
					opts.graph[option.Field] = append(values, args[i])
					continue
				}
				if _, repeated := opts.graph[option.Field]; repeated {
					return opts, &compiler.GraphRefusal{Code: compiler.GraphRefusalInvocation, Message: option.Flag + " may be given once"}
				}
				var value any = args[i]
				if option.Field == "depth" {
					// The flag text decodes as the JSON value MCP
					// carries, so both adapters admit the same depth.
					if decoded, err := compiler.DecodeGraphJSON([]byte(args[i])); err == nil {
						value = decoded
					}
				}
				opts.graph[option.Field] = value
				continue
			}
			if strings.HasPrefix(args[i], "-") {
				return opts, fmt.Errorf("unknown option %s", args[i])
			}
			opts.positional = append(opts.positional, args[i])
		}
	}
	if opts.target != "go" && opts.target != "js" && opts.target != "both" {
		return opts, fmt.Errorf("unsupported target %s; use go or js", opts.target)
	}
	return opts, nil
}
func command(args []string) error {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "--help" || args[0] == "help" || args[0] == "-h")) {
		fmt.Println("Effra prototype\nusage: ef check FILE [--target go|js] | diagnostics FILE [--strict] [--json] [--target go|js] [LINT] | lint FILE [--strict] [--target go|js] [LINT] | lint rules [LINT] | lint test PATH... [--update] [LINT] | lint receipt FILE [--runs N] [--target go|js] [LINT] | test FILE [--target go|js] [--timeout-ms 30000] [--live] | graph FILE [--target go|js] [GRAPH VIEW OPTIONS] | query FILE BYTE_OFFSET [--target go|js] | inspect FILE SYMBOL | explain FILE SYMBOL | build FILE [--target go|js] [-o PATH] [--entry] [--receipt PATH] | run FILE [--target go|js] | fmt FILE... [--check] [--json] | fmt --stdin | mcp [ROOT] [LINT] | lsp [--target go|js] [LINT]\nLINT: [--lint-config FILE] [--rules MANIFEST]... selects custom rule packs; a lint configuration error exits 2.")
		fmt.Println("type: ef type FILE (--symbol NAME | --offset BYTE | --definition TYPE_ID --revision REVISION) [--target go|js] [--json]")
		fmt.Println(graphUsage())
		return nil
	}
	if args[0] == "fmt" {
		return formatCommand(args[1:])
	}
	if args[0] == "lsp" {
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Println("usage: ef lsp [--target go|js] [--lint-config FILE] [--rules MANIFEST]...\nContent-Length framed JSON-RPC on stdio. Full-document synchronization and UTF-16 diagnostics only.\nThe lint configuration loads once at startup; a rule pack failure is published as an EFL000 error at the document start.")
			return nil
		}
		selection, rest, err := lintSelection(args[1:])
		if err != nil {
			return invalidInvocation(err)
		}
		target := "go"
		if len(rest) == 2 && rest[0] == "--target" {
			target = rest[1]
		} else if len(rest) != 0 {
			return invalidInvocation(fmt.Errorf("usage: ef lsp [--target go|js] [--lint-config FILE] [--rules MANIFEST]..."))
		}
		if target != "go" && target != "js" {
			return invalidInvocation(fmt.Errorf("LSP target must be go or js"))
		}
		session, err := loadLint(selection)
		if err != nil {
			return err
		}
		return lsp.Serve(target, session, os.Stdin, os.Stdout)
	}
	if len(args) >= 2 && args[0] == "lint" && args[1] == "test" {
		return lintTestCommand(args[2:])
	}
	if len(args) >= 2 && args[0] == "lint" && args[1] == "receipt" {
		return lintReceiptCommand(args[2:])
	}
	if len(args) >= 2 && args[0] == "lint" && args[1] == "rules" {
		selection, rest, err := lintSelection(args[2:])
		if err != nil || len(rest) != 0 {
			return invalidInvocation(fmt.Errorf("usage: ef lint rules [--lint-config FILE] [--rules MANIFEST]..."))
		}
		session, err := loadLint(selection)
		if err != nil {
			return err
		}
		return printJSON(session.Rules())
	}
	if args[0] == "mcp" {
		selection, rest, err := lintSelection(args[1:])
		if err != nil {
			return invalidInvocation(err)
		}
		root := "."
		if len(rest) > 1 {
			return fmt.Errorf("usage: ef mcp [ROOT] [--lint-config FILE] [--rules MANIFEST]...")
		}
		if len(rest) == 1 {
			root = rest[0]
		}
		session, err := loadLint(selection)
		if err != nil {
			return err
		}
		return mcp.Serve(root, session, os.Stdin, os.Stdout)
	}
	switch args[0] {
	case "check", "diagnostics", "lint", "query", "type", "graph", "inspect", "explain", "build", "run", "test":
	default:
		return fmt.Errorf("unknown command %s; use ef --help", args[0])
	}
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		if args[0] == "diagnostics" {
			fmt.Println("usage: ef diagnostics FILE [--strict] [--json] [--target go|js] [--lint-config FILE] [--rules MANIFEST]...\nLocations: one-based UTF-16 lines/columns in text; zero-based UTF-16 ranges and original UTF-8 byte spans in JSON.\nExit codes: 0 policy passed; 1 failed policy or source/operational failure; 2 invalid invocation.\nWith --json, source findings produce a report on stdout even when policy fails; operational failures produce no report and explain the error on stderr.")
			return nil
		}
		return command([]string{"--help"})
	}
	opts, err := parseOptions(args[1:])
	if err != nil {
		if args[0] == "diagnostics" || args[0] == "lint" {
			return invalidInvocation(err)
		}
		return graphError(err)
	}
	usage := func(err error) error {
		if args[0] == "diagnostics" || args[0] == "lint" {
			return invalidInvocation(err)
		}
		return err
	}
	if len(opts.positional) == 0 {
		return usage(fmt.Errorf("source file required"))
	}
	if opts.live && args[0] != "test" {
		return usage(fmt.Errorf("--live is only supported by test"))
	}
	if opts.timeoutMillis != 0 && args[0] != "test" {
		return usage(fmt.Errorf("--timeout-ms is only supported by test"))
	}
	if opts.strict && args[0] != "lint" {
		if args[0] != "diagnostics" {
			return usage(fmt.Errorf("--strict is only supported by lint"))
		}
	}
	if (opts.lint.Config != "" || len(opts.lint.Manifests) > 0) && args[0] != "lint" && args[0] != "diagnostics" {
		return usage(fmt.Errorf("--lint-config and --rules are only supported by lint and diagnostics"))
	}
	if opts.json && args[0] != "diagnostics" && args[0] != "type" {
		return usage(fmt.Errorf("--json is only supported by diagnostics"))
	}
	if args[0] != "type" && (opts.typeSelection.Symbol != "" || opts.typeSelection.Offset != nil || opts.typeSelection.Definition != "" || opts.typeSelection.ExpectedRevision != "") {
		return usage(fmt.Errorf("type selection flags are only supported by type"))
	}
	if len(opts.graph) > 0 && args[0] != "graph" {
		return usage(fmt.Errorf("graph view options are only supported by graph"))
	}
	var graphRequest *compiler.GraphRequest
	if len(opts.graph) > 0 {
		request, err := compiler.ParseGraphRequest(opts.graph)
		if err != nil {
			return graphError(err)
		}
		graphRequest = &request
	}
	if opts.output != "" && args[0] != "build" {
		return usage(fmt.Errorf("-o is only supported by build"))
	}
	if opts.receipt != "" && args[0] != "build" {
		return usage(fmt.Errorf("--receipt is only supported by build"))
	}
	if opts.entry && (args[0] != "build" || opts.target != "js") {
		return usage(fmt.Errorf("--entry is only needed for JavaScript builds"))
	}
	want := 1
	if args[0] == "inspect" || args[0] == "explain" || args[0] == "query" {
		want = 2
	}
	if len(opts.positional) != want {
		return usage(fmt.Errorf("incorrect arguments for %s", args[0]))
	}
	if (args[0] == "diagnostics" || args[0] == "lint") && filepath.Ext(opts.positional[0]) != ".ef" {
		return invalidInvocation(fmt.Errorf("source file must have .ef extension"))
	}
	var session *lintpacks.Session
	if args[0] == "lint" || args[0] == "diagnostics" {
		if session, err = loadLint(opts.lint); err != nil {
			return err
		}
	}
	source, err := locateSource(opts.positional[0])
	if err != nil {
		return err
	}
	if opts.target == "both" {
		if args[0] != "test" {
			return usage(fmt.Errorf("--target both is only supported by test"))
		}
		return runTestsBothTargets(source, opts)
	}
	r, snapshot, err := loadSource(source, opts.target)
	if err != nil {
		return err
	}
	// Executable production does not acquire inspection identity.
	if args[0] != "build" && args[0] != "run" && args[0] != "test" {
		if err := r.Qualify(producer.Current()); err != nil {
			return err
		}
	}
	switch args[0] {
	case "type":
		response, err := r.SelectType(opts.typeSelection)
		if err != nil {
			return err
		}
		return printProjectionJSON(response)
	case "diagnostics":
		report := r.DiagnosticReportWith(snapshot, opts.strict, session.Run(context.Background(), r, snapshot))
		if opts.json {
			if err := printJSON(report); err != nil {
				return err
			}
		} else {
			printDiagnosticText(report, source.String())
		}
		if !report.PolicyPassed {
			return fmt.Errorf("diagnostics failed policy")
		}
		return nil
	case "graph":
		if graphRequest != nil {
			return printGraphView(r, *graphRequest)
		}
		graph, err := r.Graph()
		if err != nil {
			return err
		}
		return printProjectionJSON(graph)
	case "lint":
		lint := r.LintWith(opts.strict, session.Run(context.Background(), r, snapshot))
		if err := printJSON(lint); err != nil {
			return err
		}
		if !lint.LintPassed {
			return fmt.Errorf("lint failed")
		}
		return nil
	case "query":
		offset, err := strconv.Atoi(opts.positional[1])
		if err != nil {
			return fmt.Errorf("byte offset must be an integer")
		}
		info, err := r.TypeAt(offset)
		if err != nil {
			return err
		}
		projection := r.ProjectExpression(info)
		if !projection.Complete {
			return fmt.Errorf("type projection unavailable: %s", projection.Error)
		}
		response := map[string]any{"schemaVersion": r.SchemaVersion, "revision": r.Revision, "target": r.Target, "checked": r.Checked, "expression": info, "types": projection.Types, "rows": projection.Rows, "declarations": r.ProjectionDeclarations(projection), "typeProjectionLimits": projection.Limits, "typeProjectionUsage": projection.Usage, "typeProjectionComplete": projection.Complete}
		r.AddSourceInputs(response)
		usage, err := r.ValidateProjectionResponse(projection, response)
		if err != nil {
			return err
		}
		response["typeProjectionUsage"] = usage
		return printProjectionJSON(response)
	case "check":
		if err := printProjectionJSON(r.CheckResponse()); err != nil {
			return err
		}
		if !r.Checked {
			return fmt.Errorf("check failed")
		}
		return nil
	case "inspect", "explain":
		if !r.Checked {
			return fmt.Errorf("inspection requires checked source")
		}
		symbol := r.Find(opts.positional[1])
		if symbol == nil {
			if r.FindLayer(opts.positional[1]) != nil {
				response, err := r.LayerInspection(opts.positional[1], source.String())
				if err != nil {
					return err
				}
				return printProjectionJSON(response)
			}
			if declaration := r.FindDeclaration(opts.positional[1]); declaration != nil {
				projection := r.ProjectDeclaration(declaration)
				if !projection.Complete {
					return fmt.Errorf("type projection unavailable: %s", projection.Error)
				}
				response := map[string]any{"schemaVersion": r.SchemaVersion, "revision": r.Revision, "target": r.Target, "checked": r.Checked, "declaration": declaration, "declarations": r.ProjectionDeclarations(projection), "types": projection.Types, "rows": projection.Rows, "typeProjectionBudget": r.TypeProjectionBudget, "typeProjectionLimits": projection.Limits, "typeProjectionUsage": projection.Usage, "typeProjectionComplete": projection.Complete}
				r.AddSourceInputs(response)
				usage, err := r.ValidateProjectionResponse(projection, response)
				if err != nil {
					return err
				}
				response["typeProjectionUsage"] = usage
				return printProjectionJSON(response)
			}
			if !r.Checked {
				_ = printJSON(r)
			}
			return fmt.Errorf("unknown symbol %s", opts.positional[1])
		}
		projection := r.ProjectSymbol(symbol)
		if !projection.Complete {
			return fmt.Errorf("type projection unavailable: %s", projection.Error)
		}
		bindings, err := r.SymbolBindings(symbol)
		if err != nil {
			return err
		}
		response := map[string]any{"schemaVersion": r.SchemaVersion, "revision": r.Revision, "target": r.Target, "checked": r.Checked, "symbol": symbol, "declarations": r.ProjectionDeclarations(projection), "types": projection.Types, "rows": projection.Rows, "typeProjectionBudget": r.TypeProjectionBudget, "typeProjectionLimits": projection.Limits, "typeProjectionUsage": projection.Usage, "typeProjectionComplete": projection.Complete, "bindings": bindings}
		r.AddSourceInputs(response)
		usage, err := r.ValidateProjectionResponse(projection, response)
		if err != nil {
			return err
		}
		response["typeProjectionUsage"] = usage
		return printProjectionJSON(response)
	case "test":
		if r.Checked && r.HasLaws() {
			if _, err := lawRootSeed(); err != nil {
				return err
			}
		}
		if err := r.TestMode(opts.live); err != nil {
			return err
		}
		return runTests(r, source, opts.timeoutMillis, opts.live, false)
	case "build", "run":
		paths, err := locateBuild(source, opts)
		if err != nil {
			return err
		}
		var measured *receipt.Application
		var destination *receipt.Destination
		if opts.receipt != "" {
			if destination, err = receipt.Admit(opts.receipt, paths.protected(), paths.managed); err != nil {
				return err
			}
			defer destination.Close()
		}
		if r.Checked && r.HasLaws() {
			// The ledger is read before the receipt, and an unreadable
			// ledger or receipt refuses the build (EF191).
			ledger, err := readLawRefutations(source, compiler.CanonicalLawSeed)
			if err != nil {
				return err
			}
			receipts, err := readLawReceipts(source, r.Target)
			if err != nil {
				return err
			}
			refusal, notes := r.LawBuildVerdict(receipts, ledger)
			for _, note := range notes {
				fmt.Fprintln(os.Stderr, note)
			}
			if refusal != nil {
				return refusal
			}
		}
		if opts.target == "go" {
			measured, err = buildGo(r, paths.source, paths.output, opts.receipt != "")
		} else {
			measured, err = buildJS(r, paths.source, paths.output, paths.declaration, opts.entry || args[0] == "run", opts.receipt != "")
		}
		if err != nil {
			if !r.Checked {
				_ = printJSON(r)
			}
			return err
		}
		if args[0] == "build" {
			if measured != nil {
				if err := destination.Publish(measured); err != nil {
					return err
				}
			}
			fmt.Println(paths.output)
			return nil
		}
		absolute := paths.output.Path()
		runtime := absolute
		arguments := []string{}
		if opts.target == "js" {
			runtime, err = exec.LookPath("bun")
			if err != nil {
				runtime, err = exec.LookPath("node")
			}
			if err != nil {
				return fmt.Errorf("JavaScript run requires Bun or Node")
			}
			arguments = []string{absolute}
		}
		child := exec.Command(runtime, arguments...)
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		child.Stdin = os.Stdin
		return runEntryProcess(child)
	default:
		return fmt.Errorf("unknown command %s", args[0])
	}
}

// runEntryProcess runs a built program as `ef run`'s child. SIGINT and SIGTERM
// are forwarded so the program's entry interrupts main and reports, and the
// program's exit status passes through without an extra message: the entry
// failure report is the program's own output.
func runEntryProcess(child *exec.Cmd) error {
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	if err := child.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	for {
		select {
		case received := <-signals:
			_ = child.Process.Signal(received)
		case err := <-done:
			var exited *exec.ExitError
			if errors.As(err, &exited) && exited.ExitCode() > 0 {
				return exitStatusError{code: exited.ExitCode(), handled: true}
			}
			return err
		}
	}
}

func printDiagnosticText(report compiler.DiagnosticReport, source string) {
	if len(report.Diagnostics) == 0 {
		fmt.Printf("%s: no diagnostics\n", source)
		return
	}
	for _, diagnostic := range report.Diagnostics {
		location := "?:?"
		if diagnostic.LSP != nil {
			location = fmt.Sprintf("%d:%d", diagnostic.LSP.Range.Start.Line+1, diagnostic.LSP.Range.Start.Character+1)
		}
		fmt.Printf("%s:%s: %s %s: %s\n", source, location, diagnostic.Severity, diagnostic.Code, diagnostic.Message)
		if diagnostic.Help != "" {
			fmt.Printf("  help: %s\n", diagnostic.Help)
		}
		for _, suggestion := range diagnostic.Suggestions {
			fmt.Printf("  suggestion: %s\n", suggestion.Message)
		}
	}
}
func sourceBase(source string) string {
	return strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
}

// goOutputPath is the executable a native build writes.
func goOutputPath(source, output string) string {
	if output == "" {
		return filepath.Join("dist", sourceBase(source))
	}
	return output
}

// jsOutputPaths are the module and declaration file a JavaScript build writes.
func jsOutputPaths(source, output string) (string, string) {
	if output == "" {
		output = filepath.Join("dist", sourceBase(source)+".mjs")
	}
	return output, strings.TrimSuffix(output, ".mjs") + ".d.mts"
}

// buildPaths are a build's source and artifact locations. Each is
// resolved once, and the same value is handed to receipt admission, to the
// build that writes it and to measurement.
type buildPaths struct {
	source      receipt.Location
	output      receipt.Location
	declaration receipt.Location
	managed     []receipt.Location
}

func locateBuild(source receipt.Location, opts options) (buildPaths, error) {
	paths := buildPaths{source: source}
	var err error
	if opts.target == "go" {
		if paths.output, err = locateArtifact(goOutputPath(source.String(), opts.output)); err != nil {
			return paths, err
		}
		root, err := receipt.Locate(goApplicationsRoot)
		if err != nil {
			return paths, err
		}
		paths.managed = []receipt.Location{root}
		return paths, nil
	}
	module, declaration := jsOutputPaths(source.String(), opts.output)
	if filepath.Ext(module) != ".mjs" {
		return paths, fmt.Errorf("JavaScript output must have .mjs extension")
	}
	if paths.output, err = locateArtifact(module); err != nil {
		return paths, err
	}
	paths.declaration, err = locateArtifact(declaration)
	return paths, err
}

// locateArtifact locates a file the build writes. A directory is refused
// before anything is built: the go command would write a child executable
// named after the package into it, a file no other step addresses, so the
// spelling must name the file itself.
func locateArtifact(path string) (receipt.Location, error) {
	if strings.HasSuffix(path, string(filepath.Separator)) {
		return receipt.Location{}, fmt.Errorf("output %s names a directory; name the file to write", path)
	}
	location, err := receipt.Locate(path)
	if err != nil {
		return receipt.Location{}, err
	}
	if info, err := os.Stat(location.Path()); err == nil && info.IsDir() {
		return receipt.Location{}, fmt.Errorf("output %s is a directory; name the file to write", path)
	}
	return location, nil
}

// protected are the paths a receipt must never replace: the source and
// every artifact the build writes.
func (p buildPaths) protected() []receipt.Location {
	protected := []receipt.Location{p.source, p.output}
	if p.declaration.Path() != "" {
		protected = append(protected, p.declaration)
	}
	return protected
}

// buildGo builds the ordinary native application at output. With measure,
// it also returns the application receipt of the published generation and
// executable.
func buildGo(r *compiler.Result, source, output receipt.Location, measure bool) (*receipt.Application, error) {
	application, err := goApplication(r, source, compiler.GoGenerationBuild)
	if err != nil {
		return nil, err
	}
	generation, err := buildGoApplication(r, source, output, application)
	if err != nil || !measure {
		return nil, err
	}
	measured, err := receipt.Native(r, source, application, generation, output)
	if err != nil {
		return nil, fmt.Errorf("receipt: %w", err)
	}
	return measured, nil
}

// goApplication plans and lowers one native entry mode of source, whose
// generated main names the source's admitted file in //line directives. A
// plan refusal is a compiler diagnostic: it is reported as JSON on stdout
// like a failed check.
func goApplication(r *compiler.Result, source receipt.Location, mode compiler.GoGenerationMode) (*compiler.GoApplication, error) {
	application, err := r.GoApplicationFrom(mode, source.Admitted())
	var refusal *compiler.ApplicationPlanError
	if errors.As(err, &refusal) {
		_ = printJSON(map[string]any{"schemaVersion": r.SchemaVersion, "revision": r.Revision, "target": r.Target, "checked": r.Checked, "mode": mode, "diagnostics": []compiler.Diagnostic{refusal.Diagnostic()}})
	}
	return application, err
}

func buildGoApplication(r *compiler.Result, source receipt.Location, output receipt.Location, application *compiler.GoApplication) (compiler.GoGeneration, error) {
	snapshot, err := r.GoSourceSnapshot(source.Path(), application)
	if err != nil {
		return compiler.GoGeneration{}, err
	}
	generation, err := compiler.PublishGoSourceSnapshot(goApplicationsRoot, snapshot)
	if err != nil {
		return compiler.GoGeneration{}, err
	}
	if err = os.MkdirAll(filepath.Dir(output.Path()), 0755); err != nil {
		return compiler.GoGeneration{}, err
	}
	// Imported packages use the resolved module graph; the executable is standalone.
	child := receipt.GoBuildCommand(generation.Directory, output.Path(), ".")
	child.Stdout = os.Stderr
	child.Stderr = os.Stderr
	if err = child.Run(); err != nil {
		return compiler.GoGeneration{}, fmt.Errorf("Go build failed: %w", err)
	}
	return generation, nil
}

// goApplicationsRoot is the managed tree of published generated modules.
var goApplicationsRoot = filepath.Join("dist", "go", "apps")

// buildJS writes the JavaScript module and its declarations. With measure, it
// also returns the application receipt of the written module.
func buildJS(r *compiler.Result, source, output, declaration receipt.Location, entry, measure bool) (*receipt.Application, error) {
	module, err := r.EmitModule(entry)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(output.Path()), 0755); err != nil {
		return nil, err
	}
	if err = writeChanged(output.Path(), []byte(module.Source)); err != nil {
		return nil, err
	}
	if err = writeChanged(declaration.Path(), []byte(module.Declaration)); err != nil {
		return nil, err
	}
	if !measure {
		return nil, nil
	}
	mode := "library"
	if entry {
		mode = "entry"
	}
	measured, err := receipt.JavaScript(r, source, mode, module, output, declaration)
	if err != nil {
		return nil, fmt.Errorf("receipt: %w", err)
	}
	return measured, nil
}
func writeChanged(path string, content []byte) error {
	old, err := os.ReadFile(path)
	if err == nil && string(old) == string(content) {
		return nil
	}
	return os.WriteFile(path, content, 0644)
}

func replaceEnv(environment []string, key, value string) []string {
	prefix := key + "="
	result := make([]string, 0, len(environment)+1)
	found := false
	for _, entry := range environment {
		if strings.HasPrefix(entry, prefix) {
			if !found {
				result = append(result, prefix+value)
				found = true
			}
			continue
		}
		result = append(result, entry)
	}
	if !found {
		result = append(result, prefix+value)
	}
	return result
}

func runTests(r *compiler.Result, source receipt.Location, timeoutMillis int, live, comparing bool) error {
	var path string
	if timeoutMillis == 0 {
		timeoutMillis = 30000
	}
	if r.Target == "go" {
		application, err := goApplication(r, source, compiler.GoGenerationTest)
		if err != nil {
			return err
		}
		output, err := receipt.Locate(filepath.Join("dist", sourceBase(source.String())+".tests"))
		if err != nil {
			return err
		}
		if _, err = buildGoApplication(r, source, output, application); err != nil {
			return err
		}
		path = output.Path()
	} else {
		js, decl, err := r.EmitJSTests()
		if err != nil {
			return err
		}
		module, err := receipt.Locate(filepath.Join("dist", sourceBase(source.String())+".tests.mjs"))
		if err != nil {
			return err
		}
		path = module.Path()
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err = writeChanged(path, []byte(js)); err != nil {
			return err
		}
		if err = writeChanged(strings.TrimSuffix(path, ".mjs")+".d.mts", []byte(decl)); err != nil {
			return err
		}
	}
	runtime, args := path, []string{}
	var err error
	if r.Target == "js" {
		runtime, err = exec.LookPath("bun")
		if err != nil {
			runtime, err = exec.LookPath("node")
		}
		if err != nil {
			return fmt.Errorf("JavaScript tests require Bun or Node")
		}
		args = []string{path}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMillis)*time.Millisecond)
	defer cancel()
	child := exec.CommandContext(ctx, runtime, args...)
	var stdout, stderr testOutput
	child.Stdout = &stdout
	child.Stderr = &stderr
	child.WaitDelay = time.Second
	runErr := child.Run()
	if ctx.Err() != nil {
		_ = printJSON(map[string]any{"schemaVersion": 1, "revision": r.Revision, "target": r.Target, "passed": false, "watchdogExpired": true, "cleanupCompleted": false, "output": stdout.String(), "stderr": stderr.String(), "outputTruncated": stdout.truncated || stderr.truncated})
		return fmt.Errorf("test process exceeded real-time watchdog; managed cleanup is not confirmed")
	}
	output := strings.TrimSuffix(stdout.String(), "\n")
	last := strings.LastIndex(output, "\n")
	report := map[string]any{}
	if err = json.Unmarshal([]byte(output[last+1:]), &report); err != nil {
		_ = printJSON(map[string]any{"schemaVersion": 1, "revision": r.Revision, "target": r.Target, "passed": false, "watchdogExpired": false, "cleanupCompleted": false, "reportMissing": true, "output": stdout.String(), "stderr": stderr.String(), "outputTruncated": stdout.truncated || stderr.truncated})
		return fmt.Errorf("test process did not produce a report: %v", runErr)
	}
	report["revision"] = r.Revision
	report["target"] = r.Target
	var kept []string
	if raw, ok := report["laws"]; ok {
		if kept, err = writeLawReceipts(source, r, raw, live, comparing); err != nil {
			return err
		}
		if len(kept) > 0 {
			report["lawRefutationsStanding"] = kept
		}
	}
	report["watchdogExpired"] = false
	report["outputTruncated"] = stdout.truncated || stderr.truncated
	if last >= 0 {
		report["output"] = output[:last+1]
	}
	if stderr.Len() > 0 {
		report["stderr"] = stderr.String()
	}
	if err = printJSON(report); err != nil {
		return err
	}
	if runErr != nil {
		return fmt.Errorf("tests failed")
	}
	if len(kept) > 0 {
		return standingRefutationError(r.Target, kept)
	}
	return nil
}

// Retain the tail (including the terminal JSON report) without allowing test
// logging to grow the runner's memory without bound.
type testOutput struct {
	bytes.Buffer
	truncated bool
}

func (b *testOutput) Write(p []byte) (int, error) {
	const limit = 1024 * 1024
	n := len(p)
	if n >= limit {
		b.Reset()
		p = p[n-limit:]
		b.truncated = true
	} else if b.Len()+n > limit {
		remaining := append([]byte(nil), b.Bytes()[b.Len()+n-limit:]...)
		b.Reset()
		_, _ = b.Buffer.Write(remaining)
		b.truncated = true
	}
	_, err := b.Buffer.Write(p)
	return n, err
}
