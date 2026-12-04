// Command iuv probes LLM API compatibility.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/zhaoblake/iuv"
)

// version is set by -ldflags for release binaries.
var version string

func cliVersion(injected string, info *debug.BuildInfo) string {
	if injected != "" {
		return injected
	}
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stdout)
		return 0
	}
	switch args[0] {
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	case "version", "--version":
		info, _ := debug.ReadBuildInfo()
		fmt.Fprintln(stdout, "iuv "+cliVersion(version, info))
		return 0
	case "list":
		return list(args[1:], stdout, stderr)
	case "probe":
		return probe(args[1:], stdout, stderr)
	default:
		return fail(stderr, "Unknown command", fmt.Sprintf("%q is not an iuv command.", args[0]), "iuv --help")
	}
}

func flags(name string) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	// Format errors and explicit help separately instead of printing a full
	// help screen after every typo.
	f.SetOutput(io.Discard)
	f.Usage = func() {}
	return f
}

// flag errors are unstructured and may contain arbitrary argument text. Keep
// only registered flag names and their advertised value types. If the error's
// format isn't recognized, fall back to a diagnostic made entirely by us.
func flagErrorMessage(f *flag.FlagSet, err error) string {
	message := err.Error()
	if name, ok := strings.CutPrefix(message, "flag needs an argument: -"); ok {
		if option := f.Lookup(name); option != nil {
			metavar, _ := flag.UnquoteUsage(option)
			return fmt.Sprintf("--%s requires an argument: %s.", option.Name, metavar)
		}
	}
	for _, form := range [...]struct{ prefix, suffix string }{
		{"invalid value ", " for flag -"},
		{"invalid boolean value ", " for -"},
	} {
		value, ok := strings.CutPrefix(message, form.prefix)
		if !ok {
			continue
		}
		quoted, err := strconv.QuotedPrefix(value)
		if err != nil {
			break
		}
		tail, ok := strings.CutPrefix(value[len(quoted):], form.suffix)
		name, _, delimited := strings.Cut(tail, ": ")
		if option := f.Lookup(name); ok && delimited && option != nil {
			metavar, _ := flag.UnquoteUsage(option)
			if metavar == "" {
				metavar = "true or false"
			}
			return fmt.Sprintf("Invalid value for --%s: expected %s.", option.Name, metavar)
		}
	}
	switch {
	case strings.HasPrefix(message, "flag provided but not defined:"):
		return "Unknown option."
	case strings.HasPrefix(message, "bad flag syntax:"):
		return "Invalid option syntax."
	default:
		return "Invalid option or value."
	}
}

func parseProtocol(value string) (iuv.Protocol, error) {
	p := iuv.Protocol(strings.TrimSpace(value))
	switch p {
	case iuv.ChatCompletions, iuv.Responses, iuv.Messages:
		return p, nil
	default:
		return "", errors.New("unknown protocol; expected chat-completions, responses, or messages")
	}
}
