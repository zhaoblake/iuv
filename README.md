# iuv

English · [简体中文](README.zh-CN.md)

iuv is a Go library and CLI for checking how an LLM endpoint handles OpenAI Chat Completions, OpenAI Responses, and Anthropic Messages requests. It distinguishes parameters the endpoint **accepts** from behavior the probes can **verify**, such as streaming, tool calls, and structured output. Results apply to the endpoint and model you test.

## Quick start

With Go 1.26 or later, build the CLI from the repository root and list the available Chat Completions checks. Listing checks does not send API requests.

```sh
go build -o bin/iuv ./cmd/iuv
./bin/iuv list --protocol chat-completions
```

To check streaming, set `BASE_URL`, `MODEL`, and `API_KEY` for your provider, then run:

```sh
./bin/iuv probe --base-url "$BASE_URL" --model "$MODEL" --api-key "$API_KEY" \
  --include chat-completions.stream
```

`probe` sends real requests and may incur charges. The example runs only the streaming check and its required baseline. In an interactive terminal, the default view is a single live dashboard. It stays open after the probe finishes: use `↑` / `↓` (or `k` / `j`) to select a check, `PgUp` / `PgDn` to page through its details, and `q` to quit. During a probe, `Ctrl+C` cancels the run.

Checks run in basic mode by default. Add `--deep` for more thorough verification on checks that support it; this can send additional requests.

Redirecting output, specifying `--output`, or selecting JSON or Markdown writes a report without waiting for a key. For example, `--format json --output report.json` saves the results as JSON.

## License

[MIT](LICENSE)
