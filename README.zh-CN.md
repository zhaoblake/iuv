# iuv

[English](README.md) · 简体中文

iuv 是一个检查大模型 API 兼容性的命令行工具和 Go 库。它区分**接口接受参数**和**参数实际生效**：如果接口收到 `stream=true` 后返回 HTTP 200，但响应是普通 JSON 而非 SSE，iuv 会标记为 `ineffective`。结果仅适用于本次测试的接口、模型和配置。

## 安装

### macOS

- **Homebrew**（Apple 芯片和 Intel）：

  ```sh
  brew tap zhaoblake/iuv https://github.com/zhaoblake/iuv.git
  brew install zhaoblake/iuv/iuv
  ```

  如果 Homebrew 要求显式信任，请在安装前运行 `brew trust --formula zhaoblake/iuv/iuv`。
- **预编译包：** 从 [GitHub Releases](https://github.com/zhaoblake/iuv/releases) 下载以 `darwin_arm64.tar.gz`（Apple 芯片）或 `darwin_amd64.tar.gz`（Intel）结尾的压缩包。

### Windows

- **WinGet：** [已提交，待审核](https://github.com/microsoft/winget-pkgs/pull/495773)。iuv 上架 WinGet 社区源前，可使用下方的 ZIP 包安装。
- **预编译包：** 从 [GitHub Releases](https://github.com/zhaoblake/iuv/releases) 下载以 `windows_amd64.zip`（x64）或 `windows_arm64.zip`（ARM64）结尾的压缩包。

### Linux

- **预编译包：** 从 [GitHub Releases](https://github.com/zhaoblake/iuv/releases) 下载以 `linux_amd64.tar.gz` 或 `linux_arm64.tar.gz` 结尾的压缩包。

手动安装无需 Go。先用 `checksums.txt` 校验压缩包，再解压并将 `iuv`（Windows 上为 `iuv.exe`）放入 `PATH` 中的目录。

### 从源码构建

使用 Go 1.26 或更高版本：

```sh
go install github.com/zhaoblake/iuv/cmd/iuv@latest
```

如果使用本地检出的源码，在仓库根目录运行 `go install ./cmd/iuv`。将 `GOBIN` 对应的目录加入 `PATH`（未设置时使用 `$GOPATH/bin`，通常是 `$HOME/go/bin`）。

无论采用哪种方式，均可运行 `iuv version` 验证安装。

## 快速开始

将 `BASE_URL`（例如 `https://provider.example/v1`）、`MODEL` 和 `API_KEY` 分别设为服务商的 API 地址、模型 ID 和密钥，再运行：

```sh
iuv list --protocol chat-completions
iuv probe --base-url "$BASE_URL" --model "$MODEL" --api-key "$API_KEY" \
  --protocol chat-completions --include chat-completions.stream \
  --format json --output report.json
```

`list` 不发送请求。`probe` 会发送真实请求，可能产生费用。每次必须用 `--protocol` 指定一种协议：`chat-completions`、`responses` 或 `messages`。要检查多种协议，请分别运行 `probe`。CLI 不带 `--include` 时检查该协议的全部项目，等价于 SDK 中显式传入 `Checks: iuv.AllChecks(protocol)`。可用 `--include` 指定一个或多个检查 ID 来缩小范围，显式传空值会报错。示例只检查流式输出及其必需的基线。基线未通过时，会跳过其余检查；失败证据见基线结果。

运行 `iuv --help` 查看上手示例，或运行 `iuv probe --help` 查看必填参数和默认值。在交互终端中省略 `--format` 和 `--output`，就能看到报告随检查完成逐项更新。内容超出一屏时，用 `↑` / `↓` 或 `PgUp` / `PgDn` 滚动，按 `f` 回到顶部。运行中按 `Ctrl+C` 取消；探测完成后自动输出完整报告并保留在终端滚动记录中，无需按键。设置 `NO_COLOR=1` 可关闭配色，不改变布局。

## 解读报告

默认报告使用 `--format text`（替代 `--format table`），先列运行状态和结果计数；`resolved` 包含被跳过的检查，不代表实际发过请求。报告在 **ATTENTION** 中按 `unsupported`、`ineffective`、`inconclusive` 的顺序列出问题及原因。`accepted`、`skipped` 等其余结果保留在 **OTHER RESULTS** 中；没有问题时只显示 **RESULTS**。脚本和 CI 建议用 `--format json`，不要解析默认文本布局。

JSON 报告只在顶层记录 `protocol`，每项结果的 `check` 是协议内的检查名。接口返回普通 JSON 而非流式响应时，报告如下（节选）：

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

| 状态 | 含义 |
| --- | --- |
| `supported` | 观察到预期行为。 |
| `accepted` | 请求被接受，但未验证参数是否生效。 |
| `ineffective` | 观察到的行为不符合请求约束。 |
| `unsupported` | 接口不可用，或本次测试的参数与取值被拒绝。 |
| `inconclusive` | 证据不足，无法判断。 |
| `skipped` | 检查未执行。 |

退出码 `0` 表示探测完成，不代表检查通过。在 CI 中应读取所需检查项的状态。退出码 `1` 表示配置或执行错误。

## 检查范围

| 协议（`--protocol`） | 检查示例 |
| --- | --- |
| OpenAI Chat Completions (`chat-completions`) | 流式输出、工具调用、JSON Schema、对数概率 |
| OpenAI Responses (`responses`) | 流式输出、工具调用、JSON Schema、`store`、`metadata` |
| Anthropic Messages (`messages`) | 流式输出、工具调用、`stop_sequences`、`thinking` |

`iuv list` 按协议分组，显示每个检查项的完整描述和可传给 `--include` 的完整检查 ID（例如 `responses.stream`）。SDK 已单独指定协议，只需协议内的检查名 `iuv.Stream`。终端较窄时，描述会从 ID 下方的缩进行开始。

用 `iuv probe --help` 查看探测选项。默认使用基础模式。基线发送最小的非流式请求，推理设置使用服务端默认值。深度统计检查（协议支持的 `temperature`、`top_p` 和 `seed`）只在自己的预检和采样请求中显式要求关闭推理。如果服务端在预检中拒绝该请求模板，只有这项实验会标为 `inconclusive`。

`--deep` 可能发送更多请求；深度检查 Responses 的 `store` 和 `metadata` 时，可能创建资源并在结束后尝试删除。

## Go 库

导入 `github.com/zhaoblake/iuv`，即可在 Go 代码中运行同样的检查：

```go
client, err := iuv.NewClient(iuv.Config{BaseURL: baseURL, APIKey: apiKey})
if err != nil { return err }
report, err := client.Probe(ctx, iuv.ProbeRequest{
	Model: model, Protocol: iuv.Responses, Checks: []iuv.Check{iuv.Stream, iuv.Tools},
})
if err != nil { return err } // 取消时可能返回部分报告，不能用于开通路由。
if !report.AllSupported() {
	for _, r := range report.Unverified() { log.Printf("%s: %s (%s)", r.Check, r.Status, r.Reason) }
}
```

同一个 client 可探测不同模型。`Config.AttemptTimeout` 限制单次 HTTP 尝试，整次探测的超时用 context 设置。`Checks` 为 `nil` 或显式传入 `[]iuv.Check{iuv.Baseline}` 时只测基线；显式传入非 `nil` 的空切片会报错。全量探测请传 `iuv.AllChecks(protocol)`；只查看所有协议的检查项描述而不发请求，用 `iuv.Catalog()`。默认串行，`Concurrency` 可指定并发数；`Deep: true` 启用所选项的额外实验，`Observer` 接收进度事件。用 `report.Find(iuv.Stream)` 可查看单项结果。`report.HTTPAttempts` 统计实际开始的 HTTP 尝试，包含重试和清理。
