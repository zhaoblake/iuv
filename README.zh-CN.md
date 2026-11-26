# iuv

[English](README.md) · 简体中文

iuv 是一个 Go 库和命令行工具，用于检查大模型 API 对 OpenAI Chat Completions、OpenAI Responses 和 Anthropic Messages 三种协议的兼容性。它区分**接口接受了参数**和**实际行为得到验证**，可检查流式输出、工具调用和结构化输出等能力。结果仅针对本次测试的接口和模型。

## 快速开始

使用 Go 1.26 或更高版本，在项目根目录构建命令行工具，并列出 Chat Completions 的可用检查项。列出检查项不会发送 API 请求。

```sh
go build -o bin/iuv ./cmd/iuv
./bin/iuv list --protocol chat-completions
```

要验证流式输出，先将 `BASE_URL`、`MODEL` 和 `API_KEY` 分别设为服务商的 API 地址、模型 ID 和密钥，然后运行：

```sh
./bin/iuv probe --base-url "$BASE_URL" --model "$MODEL" --api-key "$API_KEY" \
  --include chat-completions.stream
```

`probe` 会发送真实请求，可能产生费用。上例只运行流式输出检查及其必需的基线检查。在交互终端中，默认只显示实时面板。探测完成后面板会保持打开：按 `↑` / `↓`（或 `k` / `j`）选择检查项，`PgUp` / `PgDn` 翻看详情，`q` 退出。运行中按 `Ctrl+C` 可取消探测。

默认运行基础检查。添加 `--deep` 可对支持的检查项进行深度验证，可能会发送更多请求。

重定向输出、指定 `--output` 或选择 JSON / Markdown 时，CLI 会直接写出报告，不等待按键。例如，`--format json --output report.json` 可将结果保存为 JSON 文件。

## 许可证

[MIT](LICENSE)
