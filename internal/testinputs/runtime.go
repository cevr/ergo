package testinputs

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A bun or node command line is declared only as far as testinputs models
// it. The file the runtime executes, and every module it preloads, has its
// module graph declared (see script); arguments after the script are the
// script's own and are declared as paths. A flag outside the model, such as
// --conditions, --eval or --loader, fails the declaration instead of keying
// less than the runtime loads: each changes which code runs in a way the
// graph would not see. So does a bun subcommand other than run.

// runtimeValueFlags preload the module named by their value: the next
// argument unless written --flag=value.
var runtimeValueFlags = map[string][]string{
	"bun":  {"-r", "--preload", "--require", "--import"},
	"node": {"-r", "--require", "--import"},
}

// runtimeBoolFlags change nothing a script loads, or change resolution in a
// way the declared trees already cover; the latter are kept in the graph's
// memo key. --preserve-symlinks keeps a linked path for resolution, and every
// node_modules tree a link can reach in the repository is declared whole.
var runtimeBoolFlags = map[string][]string{
	"bun":  {"--silent", "--smol", "--no-orphans", "--no-install"},
	"node": {"--preserve-symlinks", "--preserve-symlinks-main"},
}

// keyedRuntimeFlags are the modelled flags that can change the graph.
var keyedRuntimeFlags = []string{"--preserve-symlinks", "--preserve-symlinks-main"}

// bunSubcommands are bun's commands other than run; bun treats a first
// argument naming one as the command, not as a script.
var bunSubcommands = []string{"a", "add", "audit", "build", "c", "check", "create", "dedupe", "exec", "i", "info", "init", "install", "link", "outdated", "patch", "pm", "prune", "publish", "remove", "repl", "rm", "test", "unlink", "update", "upgrade", "why", "x"}

// runtimeCommand is a bun or node command line as testinputs models it.
type runtimeCommand struct {
	// options are the modelled flags that can change the graph.
	options []string
	// preloads are the modules loaded before the script, as written.
	preloads []string
	// script is the file executed, as written.
	script string
	// rest are the arguments after the script, passed to it.
	rest []string
}

// parseRuntime reads a bun or node command line.
func parseRuntime(target string, args []string) (runtimeCommand, error) {
	var command runtimeCommand
	sawRun := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" && target == "node" {
			if i+1 >= len(args) {
				return command, fmt.Errorf("node -- names no script")
			}
			command.script, command.rest = args[i+1], args[i+2:]
			return command, nil
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			if target == "bun" && !sawRun {
				if arg == "run" {
					sawRun = true
					continue
				}
				if slices.Contains(bunSubcommands, arg) {
					return command, fmt.Errorf("bun %s is not modelled by testinputs, so what it loads cannot be declared", arg)
				}
			}
			if arg == "-" {
				return command, fmt.Errorf("%s reading a script from stdin cannot be declared; write the script to a file", target)
			}
			command.script, command.rest = arg, args[i+1:]
			return command, nil
		}
		name, value, hasValue := strings.Cut(arg, "=")
		switch {
		case slices.Contains(runtimeValueFlags[target], name):
			if !hasValue {
				if i+1 >= len(args) {
					return command, fmt.Errorf("%s flag %s has no value", target, arg)
				}
				i++
				value = args[i]
			}
			command.preloads = append(command.preloads, value)
		case slices.Contains(runtimeBoolFlags[target], name) && !hasValue:
			if slices.Contains(keyedRuntimeFlags, name) {
				command.options = append(command.options, name)
			}
		default:
			return command, fmt.Errorf("%s flag %s is not modelled by testinputs; it can change what the script loads, so declaring it would key less than the run reads (model it in runtimeValueFlags or runtimeBoolFlags, or write the code to a file)", target, arg)
		}
	}
	return command, fmt.Errorf("%s command names no script file, so what it runs cannot be declared", target)
}

// runtime declares a bun or node command: the script and preloads with their
// module graphs, bun's configuration and the preloads it names, and the
// script's own arguments as paths.
func (d *declarer) runtime(target string, args []string) error {
	command, err := parseRuntime(target, args)
	if err != nil {
		return err
	}
	d.target, d.options = target, command.options
	var errs []error
	if target == "bun" {
		d.bunConfiguration()
		preloads, err := d.bunfigPreloads()
		if err != nil {
			errs = append(errs, err)
		}
		for _, preload := range preloads {
			errs = append(errs, d.executed(preload, "bunfig preload"))
		}
	}
	for _, preload := range command.preloads {
		errs = append(errs, d.executed(preload, "preload"))
	}
	errs = append(errs, d.executed(command.script, "script"))
	for _, arg := range command.rest {
		errs = append(errs, d.argument(arg))
	}
	return joinErrors(errs)
}

// executed declares a module the runtime executes, given as a path or a
// file: URL, with its module graph. A module outside the repository is not
// graphed: it reaches repository files only through the root node_modules
// link, which Run declares whole. A bare package specifier is refused.
func (d *declarer) executed(spec, role string) error {
	name := spec
	if strings.HasPrefix(spec, "file:") {
		parsed, err := url.Parse(spec)
		if err != nil {
			return fmt.Errorf("%s %s: %v", role, spec, err)
		}
		name = parsed.Path
	} else if !filepath.IsAbs(spec) && !strings.HasPrefix(spec, ".") && !strings.ContainsRune(spec, filepath.Separator) {
		if _, err := os.Stat(filepath.Join(d.base, spec)); err != nil {
			return fmt.Errorf("%s %q names no file; a package specifier is not modelled by testinputs", role, spec)
		}
	}
	path, ok := d.inside(name)
	if !ok {
		return nil
	}
	if err := d.path(path, true); err != nil {
		return err
	}
	if !slices.Contains(scriptExtensions, filepath.Ext(path)) {
		return fmt.Errorf("%s %s has no JavaScript or TypeScript extension, so its module graph cannot be declared", role, spec)
	}
	return d.script(path)
}

// joinErrors joins the non-nil errors.
func joinErrors(errs []error) error {
	var messages []string
	for _, err := range errs {
		if err != nil {
			messages = append(messages, err.Error())
		}
	}
	if len(messages) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(messages, "; "))
}
