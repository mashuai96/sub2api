# 风控拦截与模型拒答返回格式说明

本文说明请求被本站风控拦截、被模型拒答，或被识别为测活请求时，本站返回什么内容，方便您的中转识别并正确处理。

## 一、怎么识别：看 `error.reason`

本站风控拦下的请求，响应的 `error` 对象里都带一个 `reason` 字段，说明拦截原因。`/v1/messages`、`/v1/chat/completions`、`/v1/responses` 三种接口格式的字段名和取值都一样，**只需要一套解析逻辑**。

| `reason` | HTTP | 含义 | 是否计入该终端用户违规 | 影响范围 | 能否重试 |
|---|---|---|---|---|---|
| `content_blocked` | 403 | 本次输入命中风控规则 | **是** | 本次请求 | 不能，需要修改输入 |
| `content_blacklisted` | 403 | 与之前被拦截或被模型拒答过的内容相同或高度相似 | 否（可能是其他用户被拒过的内容） | 本次请求 | 不能，需要修改输入 |
| `audit_unavailable` | 503 | 本站审核服务暂时繁忙 | 否 | 本次请求 | **可以**，稍后重试（响应头带 `Retry-After: 30`） |
| `conversation_blocked` | 400 | 这段对话被模型多次拒答，暂时屏蔽 | 否（之前的拒答已各自计入） | 这段对话 | 不能，需要修改被拒内容或开新对话 |
| `conversation_context_error` | 400 | 这段对话连续出现上下文错误（超长、工具调用未配对、媒体损坏等），暂停重试 | 否，不是违规 | 这段对话 | 不能，需要清理上下文或开新对话 |
| `probe_blocked` | 403 | 测活/探针请求（只出现在 `/v1/messages/count_tokens`，其他接口见第三节） | 否 | 本次请求 | 不能 |
| `cc_attribution_missing` | 400 | Claude Code 专用分组：请求缺少 Claude Code 的归因块 | 否，通常是转发或配置问题 | 本次请求 | 修复后可以 |
| `cc_request_modified` | 400 | Claude Code 专用分组：请求来自真实 Claude Code，但请求头或元数据被改动 | 否，**是转发改写了请求** | 本次请求 | 修复后可以 |
| `cc_not_claude_code` | 400 | Claude Code 专用分组：请求本身不像 Claude Code | 视情况（见第五节） | 本次请求 | 不能 |
| `cc_only_endpoint` | 403 | Claude Code 专用分组只开放 `/v1/messages`，访问了其他接口 | 否，配置问题 | — | 不能，换接口或换分组 |

注意：

- **按 `reason` 判断，不要按 `message` 判断**。`message` 是给人看的，文案可能调整，也可能带附加信息（例如 `hash`）。
- 以后可能新增 `reason` 取值。遇到不认识的取值，按 HTTP 状态码兜底：403 当作内容拦截，400 当作请求错误，503 稍后重试。
- 没有 `reason` 字段的错误不是风控拦截，例如请求格式错误、余额不足、Key 停用、线路临时故障（见第六节）。
- 本站风控拦截的 400/403 通常带响应头 `x-should-retry: false`，但请不要依赖它，以 `reason` 为准。
- Gemini 格式接口（`/v1beta/...`）暂不带 `reason`。

## 二、内容拦截（403）

请求内容命中风控规则时返回。这一检查在排队和转发之前完成，正常情况下是一个普通的 JSON 响应。

### `/v1/messages`（Anthropic 格式，Claude Code 走这个）

```json
{
  "type": "error",
  "error": {
    "type": "permission_error",
    "code": "content_policy_violation",
    "reason": "content_blocked",
    "message": "本次请求内容不符合使用规范，已拦截，请修改后重试。 This request was blocked by the usage policy. Please revise it and try again."
  }
}
```

### `/v1/chat/completions`（OpenAI 聊天补全格式）

```json
{
  "error": {
    "type": "permission_error",
    "code": "content_policy_violation",
    "reason": "content_blocked",
    "message": "本次请求内容不符合使用规范，已拦截，请修改后重试。 This request was blocked by the usage policy. Please revise it and try again."
  }
}
```

### `/v1/responses`（OpenAI Responses 格式）

```json
{
  "error": {
    "type": "api_error",
    "code": "content_policy_violation",
    "reason": "content_blocked",
    "message": "本次请求内容不符合使用规范，已拦截，请修改后重试。 This request was blocked by the usage policy. Please revise it and try again."
  }
}
```

三种格式的 `error.type` 不完全一样，**请以 `error.reason` 为准**，其次看 `error.code` 是否为 `content_policy_violation`。

### 各 `reason` 对应的 `message`（仅供展示，不要据此判断）

| `reason` | `message` 示例 |
|---|---|
| `content_blocked` | `本次请求内容不符合使用规范，已拦截，请修改后重试。 This request was blocked by the usage policy. …` |
| `content_blacklisted` | `这段内容与此前被拦截的内容相同或高度相似，请修改内容。 This content matches previously blocked content. …`，部分情况下末尾带 `（hash: <64 位十六进制>）` 或 `（near hash: <hash>, similarity: 0.xx）`，可用于和我们核对是哪条内容 |
| `audit_unavailable` | `审核服务暂时繁忙，请稍后重试。 The review service is temporarily busy. …`（此时 `error.code` 为 `service_unavailable`） |

### 流式请求的特殊情况

如果流式请求（`"stream": true`）在排队时已经收到心跳（HTTP 200 已经发出），拦截会改为在流里以 SSE 错误事件返回，同样带 `reason`：

```
data: {"type":"error","error":{"type":"invalid_request_error","reason":"conversation_blocked","message":"……"}}
```

## 三、测活/探针请求：返回固定提示（HTTP 200）

本站不允许测活和探针。被识别为测活的请求**不会发送给模型，也不扣费**，本站直接返回一条**正常格式**的回复（HTTP 200），内容固定为：

> 本渠道禁止测活/探针请求，本条未发送给模型，也不扣费。请直接发送正常业务内容。 / Probe and health-check requests are not allowed on this channel. This request was not sent to the model and was not billed. Please send your actual request.

- 三种接口格式都按各自的正常回复格式返回，流式和非流式都支持；`/v1/messages` 的 `stop_reason` 为 `end_turn`，`usage` 为 0。
- 响应头带 `X-Sub2-Probe-Guard` 和 `X-Sub2-Probe-Rule`（命中的规则名），可以用来识别。流式响应如果已经先发出了心跳，这两个值会放在 trailer 里。
- 会被识别为测活的典型情况：测活工具的固定 User-Agent；只发一句 `hi`、`ping`、`test`、`测试` 之类且没有上下文的请求；`max_tokens` 为 1 的连通性检查；要求原样回显随机串、算简单算术、报出模型身份之类的验货请求。
- `/v1/messages/count_tokens` 不是模型调用，测活时仍按第一节返回 403 + `probe_blocked`。

**建议**：请关闭对本站的定时测活。需要判断线路是否可用时，看正常业务请求的成功率即可。

## 四、模型拒答（不是本站拦截）

请求已经发给模型、由模型自己拒答时，本站**不改写成 4xx**，按原样返回 **HTTP 200**，结束原因是拒答。

### `/v1/messages`

与 Anthropic 官方一致，原样返回 `stop_reason` 和 `stop_details`。

非流式：

```json
{
  "id": "msg_…",
  "type": "message",
  "role": "assistant",
  "content": [],
  "stop_reason": "refusal",
  "stop_details": {"type": "refusal", "category": "cyber"},
  "usage": {"input_tokens": 20, "output_tokens": 7}
}
```

流式：拒答在最后的 `message_delta` 里，之后照常有 `message_stop`：

```
event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"refusal","stop_sequence":null,"stop_details":{"type":"refusal","category":"cyber"}},"usage":{"output_tokens":7}}

event: message_stop
data: {"type":"message_stop"}
```

`stop_details.category` 是拒答类别（例如 `cyber`、`reasoning_extraction`），可能为空。

### `/v1/chat/completions`

`finish_reason` 为 `content_filter`，流式时在最后一个 chunk 里。

### `/v1/responses`

`status` 为 `incomplete`，`incomplete_details.reason` 为 `content_filter`；流式的终止事件是 `response.incomplete`（不是 `response.completed`）。

### 回答到一半被打断

返回方式和一开始就拒答相同，都是 HTTP 200 + 拒答结束原因，只是前面已经输出的内容会保留。**判断是否拒答，请看结束原因，不要看有没有内容。**

### 拒答之后会发生什么

- **相同或相似内容再发会被拦截**：被拒答或被拦截的用户输入会进入本站的拦截库，之后相同或高度相似的内容（换会话、换 Key 也一样；较长文本只改少量字词也能认出来）会在转发前直接返回第二节的 403（`reason` 为 `content_blacklisted`）。只拦这一次请求，不计入违规。
- **同一把 Key 被反复拒答会被停用**：同一把 Key 在 1 小时内被模型拒答 2 次，可能被停用。停用后这把 Key 的所有请求返回 `401 API_KEY_DISABLED`。这类停用需要人工复核，确认是误判会恢复，请联系客服。
- 官方要求拒答之后必须改写或删掉被拒的那一轮再继续，原样继续只会一直被拒。**请不要把拒答当成临时故障自动重试。**

## 五、Claude Code 专用分组的校验失败（400 / 403）

只给 Claude Code 用的分组会校验请求是否来自真实的 Claude Code 客户端，不符合时返回 400。**这一类和内容违规无关**，多数情况下问题出在转发链路上，请先排查自己的转发，不要直接处罚终端用户。

```json
{
  "type": "error",
  "error": {
    "type": "invalid_request_error",
    "reason": "cc_not_claude_code",
    "message": "该分组只允许 Claude Code 客户端，请使用官方 Claude Code / This group only allows Claude Code clients. Use the official Claude Code CLI."
  }
}
```

| `reason` | 常见原因 | 建议处理 |
|---|---|---|
| `cc_request_modified` | 请求体来自真实 Claude Code，但转发时丢了或改了请求头、User-Agent 或 `metadata.user_id`；`message` 里的“未通过”会点名具体是哪一项 | **修自己的转发**：原样转发 `User-Agent`、`X-App`、`anthropic-beta`、`anthropic-version` 请求头和请求体 |
| `cc_attribution_missing` | 请求缺少 Claude Code 在 system 数组第一块里的归因块；可能是转发改写或裁剪了 system 数组，也可能是终端用户设置了 `CLAUDE_CODE_ATTRIBUTION_HEADER=0` | 先确认转发原样保留 system 数组（特别是第一块），再让终端用户检查这个环境变量 |
| `cc_not_claude_code` | 请求本身不像 Claude Code：其他客户端、脚本模拟或测活请求 | 如果您的转发会整体重写请求体（例如协议转换），先排除这一点；排除后说明终端用户没有在用真实的 Claude Code |
| `cc_only_endpoint`（403） | 该分组只开放 `/v1/messages`，访问了 `/v1/chat/completions` 或 `/v1/responses` | 改用 `/v1/messages`，或换一个非 Claude Code 专用的分组 |

## 六、不是风控拦截的常见错误（没有 `reason`）

| 情况 | HTTP | 说明 |
|---|---|---|
| Key 被停用 | 401 | `{"code":"API_KEY_DISABLED","message":"API key is disabled"}`。包括人工停用和第四节的拒答停用，请联系客服 |
| 余额不足 | 403 | 例如 `该分组要求账户余额不低于 200.00，当前余额 192.31，请充值后使用或切换到其他分组` |
| 线路临时故障 | 5xx / 429 | 本站会先自动换线路重试；仍失败才返回给您，可以稍后重试 |
| 请求格式错误 | 400 | 按 `message` 修正请求 |

## 七、建议的处理方式

1. **按 `reason` 分流**，参照第一节总表：
   - `content_blocked`：记到该终端用户名下，按您的规则处理。
   - `content_blacklisted`、`probe_blocked`：只拦截，不计违规。
   - `audit_unavailable`：本站这边临时繁忙，可以稍后重试。
   - `conversation_*`：让用户改写内容或开新对话；`conversation_context_error` 不是违规。
   - `cc_*`：先修自己的转发，见第五节。
2. **除了 `audit_unavailable`，都不要自动重试**，也不要换模型或换 Key 重发同样的内容。这些错误不是临时故障，重发只会再被拦或再被拒；被拒答的内容反复重发，还可能导致 Key 被停用。
3. **把 `message` 原样展示给终端用户**，让用户知道需要修改输入或开新对话。
4. **关闭定时测活**。测活请求只会收到第三节的固定提示，不会到达模型，对判断线路状态没有帮助。
5. **建议把 `content_blocked` 和被模型拒答的输入加进您自己的黑名单**，以后同样的内容在您那一侧就直接拦下，不再转发过来。
