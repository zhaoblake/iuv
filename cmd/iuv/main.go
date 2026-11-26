// Command iuv probes LLM API compatibility.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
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
		fmt.Fprintf(stderr, "Unknown command %q; run iuv help for usage.\n", args[0])
		return 1
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `iuv - LLM API protocol and parameter compatibility probes

Usage:
  iuv list [--protocol all|chat-completions|responses|messages] [--format table|json|markdown]
  iuv probe --base-url URL --model MODEL --api-key KEY [options]
  iuv version

Examples:
  iuv probe --base-url https://provider.example/v1 --model MODEL --api-key KEY --protocol chat-completions
  iuv probe --base-url https://provider.example/v1 --model MODEL --api-key KEY --format json --output report.json
  iuv probe --base-url http://localhost:3000/v1 --model MODEL --api-key KEY --include chat-completions.stream

The default --protocol all probes all three protocols.
Requests may incur API charges; use list to inspect probes and --include to select them.
Run iuv probe --help for all options.

Statuses: supported = behavior verified; unsupported = rejected;
          ineffective = constraint violation observed; accepted = effect unverified;
          inconclusive = insufficient evidence; skipped = not run.
Probe exit codes: 0 = report complete regardless of check results; 1 = configuration or execution error.
`)
}

func flags(name string, stderr io.Writer) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(stderr)
	return f
}

func parseProtocols(value string) ([]iuv.Protocol, error) {
	if value == "all" {
		return []iuv.Protocol{iuv.ChatCompletions, iuv.Responses, iuv.Messages}, nil
	}
	var result []iuv.Protocol
	seen := map[iuv.Protocol]bool{}
	for part := range strings.SplitSeq(value, ",") {
		p := iuv.Protocol(strings.TrimSpace(part))
		switch p {
		case iuv.ChatCompletions, iuv.Responses, iuv.Messages:
			if !seen[p] {
				result = append(result, p)
				seen[p] = true
			}
		default:
			return nil, fmt.Errorf("unknown protocol %q", part)
		}
	}
	return result, nil
}
