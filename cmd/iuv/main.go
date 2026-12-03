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

const probeUsage = "iuv probe --base-url URL --model MODEL --api-key KEY --protocol PROTOCOL [options]"

func usage(w io.Writer) {
	fmt.Fprint(w, `iuv - LLM API protocol and parameter compatibility probes

Usage:
  iuv list [--protocol all|chat-completions|responses|messages]
  `+probeUsage+`
  iuv version

Examples:
  iuv probe --base-url https://provider.example/v1 --model MODEL --api-key KEY --protocol chat-completions
  iuv probe --base-url https://provider.example/v1 --model MODEL --api-key KEY --protocol responses --format json --output report.json
  iuv probe --base-url http://localhost:3000/v1 --model MODEL --api-key KEY --protocol chat-completions --include chat-completions.stream

For probe, specify exactly one protocol: chat-completions, responses, or messages.
Requests may incur API charges; use list to inspect probes and --include to select them.
Run iuv probe --help for all options.
`)
}

func flags(name string, stderr io.Writer) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(stderr)
	return f
}

func parseProtocols(value string) ([]iuv.Protocol, error) {
	var result []iuv.Protocol
	seen := map[iuv.Protocol]bool{}
	for part := range strings.SplitSeq(value, ",") {
		p, err := parseProtocol(part)
		if err != nil {
			return nil, err
		}
		if !seen[p] {
			result = append(result, p)
			seen[p] = true
		}
	}
	return result, nil
}

func parseProtocol(value string) (iuv.Protocol, error) {
	p := iuv.Protocol(strings.TrimSpace(value))
	switch p {
	case iuv.ChatCompletions, iuv.Responses, iuv.Messages:
		return p, nil
	default:
		return "", fmt.Errorf("unknown protocol %q", value)
	}
}
