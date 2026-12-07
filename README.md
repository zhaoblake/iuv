# iuv

English · [简体中文](README.zh-CN.md)

iuv is a CLI and Go library for checking LLM API compatibility. It distinguishes **accepting a parameter** from **honoring it**: if `stream=true` gets HTTP 200 but returns ordinary JSON instead of SSE, iuv reports `ineffective`. Results apply only to the endpoint, model, and settings tested.

## Installation

### macOS

- **Homebrew** (Apple Silicon and Intel):

  ```sh
  brew tap zhaoblake/iuv https://github.com/zhaoblake/iuv.git
  brew install zhaoblake/iuv/iuv
  ```

  If Homebrew requires explicit trust, run `brew trust --formula zhaoblake/iuv/iuv` before installing.
- **Precompiled binaries:** Download the `darwin_arm64.tar.gz` (Apple Silicon) or `darwin_amd64.tar.gz` (Intel) archive from [GitHub Releases](https://github.com/zhaoblake/iuv/releases).

### Windows

- **WinGet:** [Submission pending](https://github.com/microsoft/winget-pkgs/pull/495773). Use the release ZIP below until iuv is available in the WinGet community repository.
- **Precompiled binaries:** Download the `windows_amd64.zip` (x64) or `windows_arm64.zip` (ARM64) archive from [GitHub Releases](https://github.com/zhaoblake/iuv/releases).

### Linux

- **Precompiled binaries:** Download the `linux_amd64.tar.gz` or `linux_arm64.tar.gz` archive from [GitHub Releases](https://github.com/zhaoblake/iuv/releases).

For a manual install, verify the archive against `checksums.txt`, extract it, and put `iuv` (`iuv.exe` on Windows) in a directory on your `PATH`. No Go installation is needed.

### Build from source

With Go 1.26 or later:

```sh
go install github.com/zhaoblake/iuv/cmd/iuv@latest
```

To build from a local checkout instead, run `go install ./cmd/iuv` from the repository root. Add `GOBIN` to your `PATH` (`$GOPATH/bin` if unset, typically `$HOME/go/bin`).

For any installation method, run `iuv version` to verify the install.

## Quick start

Set `BASE_URL` (for example, `https://provider.example/v1`), `MODEL`, and `API_KEY` for your provider, then run:

```sh
iuv list --protocol chat-completions
iuv probe --base-url "$BASE_URL" --model "$MODEL" --api-key "$API_KEY" \
  --protocol chat-completions --include chat-completions.stream \
  --format json --output report.json
```

`list` sends no requests. `probe` sends real requests and may incur charges. Each run requires exactly one `--protocol`: `chat-completions`, `responses`, or `messages`. To check multiple protocols, run `probe` separately for each. Without `--include`, the CLI runs every check for that protocol (equivalent to `Checks: iuv.AllChecks(protocol)` in the SDK). Use `--include` with one or more check IDs to narrow the selection; an explicitly empty `--include` is an error. The example checks only streaming and its required baseline. If the baseline fails, the remaining checks are skipped; see the baseline result for the evidence.

Run `iuv --help` for a quick start or `iuv probe --help` for the required flags and defaults. In a terminal, omit `--format` and `--output` to see the report fill in as checks finish. If it doesn't fit, use `↑` / `↓` or `PgUp` / `PgDn` to scroll, and `f` to return to the top. Press `Ctrl+C` to cancel a running probe. When the probe finishes, it prints the full report to your terminal scrollback without waiting for input. Set `NO_COLOR=1` to keep the same layout without colors.

## Read the report

The default report (`--format text`, replacing `--format table`) starts with the run state and result counts. The `resolved` count includes checks that were skipped, not just checks that sent requests. **ATTENTION** lists `unsupported`, `ineffective`, and `inconclusive` checks in that order with their reasons. **OTHER RESULTS** retains the remaining checks, including `accepted` and `skipped`. If nothing needs attention, the report shows a single **RESULTS** section. Use `--format json` to read results programmatically instead of parsing the text layout.

In JSON, `protocol` is a report-level field and each `check` is local to that protocol. Here is an excerpt from a run where the endpoint returned ordinary JSON instead of streaming:

```json
{
  "protocol": "chat-completions",
  "results": [
    {
      "check": "stream",
      "requested": true,
      "status": "ineffective",
      "reason": "Requested stream=true, but received a valid non-streaming JSON response"
    }
  ],
  "http_attempts": 2
}
```

| Status | Meaning |
| --- | --- |
| `supported` | Expected behavior was observed. |
| `accepted` | Request accepted; the parameter's effect was not verified. |
| `ineffective` | Observed behavior violated the requested constraint. |
| `unsupported` | Endpoint unavailable or tested parameter/value rejected. |
| `inconclusive` | Not enough evidence to decide. |
| `skipped` | Check did not run. |

Exit code `0` means the run completed, not that checks passed. In CI, inspect the statuses of the checks you require. Exit code `1` indicates a configuration or execution error.

## Check coverage

| Protocol (`--protocol`) | Example checks |
| --- | --- |
| OpenAI Chat Completions (`chat-completions`) | Streaming, tool calls, JSON Schema, log probabilities |
| OpenAI Responses (`responses`) | Streaming, tool calls, JSON Schema, `store`, `metadata` |
| Anthropic Messages (`messages`) | Streaming, tool calls, `stop_sequences`, `thinking` |

`iuv list` groups checks by protocol and shows each full description alongside the fully qualified check ID you can pass to `--include` (e.g. `responses.stream`). In the SDK the protocol is separate, so use the protocol-local check name `iuv.Stream`. In a narrow terminal, the description starts on an indented line below the ID.

Run `iuv probe --help` for probe options. Basic mode is the default. The baseline uses a minimal non-streaming request and leaves reasoning settings at provider defaults. Deep statistical checks (`temperature`, `top_p`, and `seed`, where available) request reasoning off for their own preflight and samples. If a provider rejects that request template during preflight, only that experiment is inconclusive.

`--deep` may send more requests; deep checks for Responses `store` and `metadata` can create resources and attempt to delete them afterward.

## Go library

Import `github.com/zhaoblake/iuv` to run the same checks in Go:

```go
client, err := iuv.NewClient(iuv.Config{BaseURL: baseURL, APIKey: apiKey})
if err != nil { return err }
report, err := client.Probe(ctx, iuv.ProbeRequest{
	Model: model, Protocol: iuv.Responses, Checks: []iuv.Check{iuv.Stream, iuv.Tools},
})
if err != nil { return err } // A canceled run can return a partial report.
if !report.AllSupported() {
	for _, r := range report.Unverified() { log.Printf("%s: %s (%s)", r.Check, r.Status, r.Reason) }
}
```

Reuse a client across models. `Config.AttemptTimeout` bounds one HTTP attempt; use a context deadline for the whole probe. Leave `Checks` nil or pass `[]iuv.Check{iuv.Baseline}` to probe only the baseline. An explicitly empty slice is rejected. Use `iuv.AllChecks(protocol)` for a full run or `iuv.Catalog()` to inspect check descriptions across protocols without sending requests. Checks run serially by default. Set `Concurrency` to opt into parallel checks, `Deep: true` for additional experiments, or `Observer` for progress events. `report.Find(iuv.Stream)` looks up one result. `report.HTTPAttempts` includes all HTTP attempts started, including retries and cleanup.
