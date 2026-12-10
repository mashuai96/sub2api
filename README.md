<div align="center">

<img src="assets/logo-icon.png" alt="Sub2API" width="96" />

# Sub2API · sub_ms

**面向用量可观测性与 API Key Fast 计费的独立维护分支**

当前已发布源码基于 `ranxi2001/sub2api v2.22.0`，保留上游网关能力、安全修复与既有二开。

[变更日志](CHANGELOG.md) · [构建与验证](docs/SUB_MS_BUILD.md) · [行为差异](LOCAL_CHANGES.md) · [问题反馈](https://github.com/mashuai96/sub2api/issues)

</div>

## 版本与来源

| 项目 | 内容 |
| --- | --- |
| 本仓库 | `mashuai96/sub2api` |
| 默认分支 | `main` |
| 本次源码版本 | `2.22.0-riyue-ms.44`，对应已验收的 9009 发布 |
| 未发布开发 | 视频与渠道管家后续改动保留在本地工作区，不属于本次源码提交 |
| 上游基线 | [`ranxi2001/sub2api v2.22.0`](https://github.com/ranxi2001/sub2api/releases/tag/v2.22.0) |
| 基线提交 | `4ba33f8713cbf6c6406e0f2639ffcc2ef1e31c87` |
| 计时兼容参考 | `v2.19.4`，`7c57360065e6b181fbc0d5eb52cd037e7f437f1e` |

本仓库不是上游官方发布渠道。上游历史、许可证和第三方声明保留；具体差异以本仓库的代码、测试及版本说明为准。

## 本版改动

本次提交以 9009 已验证的源码快照为准，保留用量新旧版切换、API Key Fast 计费、
原始账号成本与客户缓存计费分离、缓存控制白名单、既有视频适配、Key 固定账号、
源分组多选和默认关闭的小输入请求换号。账号平台切换时的设置草稿隔离一并保留。

既有视频能力包含按秒/按次计费、参考视频附加倍率、模型广场、渠道状态和视频文档。
本地尚未发布的视频与渠道管家开发仍独立保留，不能用脏工作区冒充本次发布源码。
本次提交不会自动推送、发布镜像或更改生产配置；完整边界见
[ms.44 发布说明](docs/RELEASE_MS44_20261118.md)。

### 用量界面

用户 `/usage` 与管理员 `/admin/usage` 使用一致的表格组件：

- **延迟**：分别展示服务端首字与总耗时，配合两行状态条。
- **性能**：独立展示 TPS 与缓存命中率。
- 保留筛选、导出、分页、列显示偏好及用户可见性限制。
- 首字颜色阈值仍为 **10 / 30 / 60 秒**，总耗时仍为 **60 / 180 / 300 秒**。

经典版列表首字和总耗时分别取记录中的 `first_token_ms` 和 `duration_ms`，不以含转发前等待或 SSE 首事件字段替换。最新版保留新版时序观测；两版均独立展示 TPS、缓存率。系统设置决定默认版，管理员编辑用户可指定默认/经典/新版，个人设置优先。普通用户只查看自己记录已有的摘要，不获得管理员诊断权限。视频总耗时使用中性色，不套用文本请求的慢响应警示。

### v2.19.4 首字口径

恢复 HTTP 原生与透传 Responses 的 v2.19.4 用量首字判定，保留已配置的可见输出模式。首 SSE 事件、首语义和首文字的详细观测仍独立记录，**不会用首元数据事件冒充用量首字**。

旧口径包含特定空 delta、output item 和终止事件，因此不能解释为“每条记录都等于首个可见字符”。本次不回写历史用量，也不回退新版传输、重试与安全修复。

### API Key Fast 计费

对 OpenAI API Key 上游账号，当最终实际出站请求为 `priority` / `fast`、而兼容上游响应 `default` 时，按出站 Fast 档位结算，并记录请求档位、上游观测档位和结算档位。

**这是本分支的计费政策，不代表上游实际提供了加速。** 上游原始响应不会被改成 Fast；运营者应向使用者说明这一政策。

| 条件 | 结算行为 |
| --- | --- |
| 实际出站 Fast，响应 `default` | 保留出站 Fast 档位 |
| 显式开启 `openai_response_tier_billing_enabled` | 优先遵循原有响应档位计费规则 |
| 上游明确返回 `flex` | 保留原有降档行为 |
| 普通请求或已被策略过滤的 Fast | 不自动升为 Fast |
| Free Fast、自定义价格、OAuth | 沿用原有规则 |

仅影响新请求，不重算历史账单。完整边界与测试位置见 [行为差异](LOCAL_CHANGES.md)。

## 构建与运行

本版本以源码交付；不要把上游 `latest` 镜像当成本定制版，也不要假设已有本仓库的公共镜像。

以下命令在 Bash 中执行，构建需要 Docker BuildKit 与依赖下载网络：

```bash
# Run from a clean checkout of the ms.44 source commit.
docker build -f Dockerfile.sub-ms \
  --build-arg VERSION=2.22.0-riyue-ms.44 \
  --build-arg COMMIT="$(git rev-parse HEAD)" \
  --build-arg DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t sub2api:2.22.0-riyue-ms.44 .
```

`Dockerfile.sub-ms` 从当前源码构建前端和后端，运行时基于固定 digest 的上游镜像，保留其资源、入口脚本及非 root 用户行为。

新环境可参考 [部署文档](deploy/README.md) 配置 PostgreSQL、Redis、持久化目录与密钥，但必须把 Compose 的应用镜像替换为上面构建的定制镜像。上游安装脚本和默认镜像仍指向上游版本。不要直接用示例配置覆盖现有生产环境。

升级前确认数据库迁移、备份、混合版本兼容和可用回退镜像；回退应用二进制不会自动撤销数据库迁移。详见 [构建与验证](docs/SUB_MS_BUILD.md)。

## 文档导航

| 文档 | 内容 |
| --- | --- |
| [CHANGELOG.md](CHANGELOG.md) | 本分支版本、兼容性与行为变化 |
| [ms.44 发布说明](docs/RELEASE_MS44_20261118.md) | 源码范围、发布证据、未发布改动边界 |
| [LOCAL_CHANGES.md](LOCAL_CHANGES.md) | 计时与计费契约、验证范围及限制 |
| [构建与验证](docs/SUB_MS_BUILD.md) | 干净检出构建、本地测试、离线 UI 检查 |
| 视频接入文档 | 运行实例的 `/video-docs` 按已配置模型展示接口与能力 |
| [贡献指南](CONTRIBUTING.md) | 提交、复现、脱敏与审查要求 |
| [安全报告](SECURITY.md) | 漏洞与凭据处理边界 |
| [上游参考](README_UPSTREAM.md) | 上游功能与通用部署文档 |

英文与日文文档 [README_EN.md](README_EN.md)、[README_JA.md](README_JA.md) 保留为上游参考，尚未完整同步本分支差异。

## 协作与版本管理

- 功能修改从 `main` 创建独立分支，提交信息使用 `fix`、`feat`、`test`、`docs` 或 `build` 等明确类型。
- 引入上游更新时记录版本和提交，不覆盖本分支历史，不把未执行的验证写成通过。
- CI 用于代码检查，不连接生产服务器；本仓库不会自动执行上游的镜像发布与通知流程。
- 不提交 `.env`、Token、账号导出、生产配置、数据库备份、业务日志或本机构建产物。
| 环境变量 | 默认值 | 说明 |
|----------|--------|------|
| `GATEWAY_API_KEY_QUEUE_MAX_WAITING` | `5` | 每个受限 Key 允许额外等待的请求数；`0` 关闭 Key 排队。 |
| `GATEWAY_API_KEY_QUEUE_TIMEOUT_SECONDS` | `30` | 单个请求最长等待秒数，必须为正整数。 |

- 等待名额按 Key 独立计算，不保证 FIFO；`concurrency_limit: 0` 的 Key 不进入队列。
- 队列用于 HTTP/SSE、OpenAI Responses WebSocket 每轮请求和 Live 创建的 Key 准入，与用户级、账号级等待限制独立。
- 等待期间复核 Key、用户及当前请求的模型/能力权限。Key 换组、平台或计费模式变化返回可重试的 `503` / `API_KEY_GROUP_CHANGED`。WebSocket 鉴权/权限失败以 `1008` 关闭，容量或临时服务错误以 `1013` 关闭。
- 关闭排队时达到上限返回 `429` / `gateway_concurrency_limit`；队列满返回 `429` / `api_key_queue_full`；等待超时返回 `429` / `api_key_queue_timeout`。
- 两个配置值必须为整数；负数、小数、非法字符串或超出范围会阻止启动。即使关闭排队，超时也必须为正数。
- 修改 Compose `.env` 后需要重建容器以更新环境变量。调大等待时间时，需要确认客户端及反向代理的首字节超时。
- 升级自动应用 `237_add_api_key_concurrency_limit.sql`，旧 Key 默认为 `0`。回退二进制不会撤销数据库新增字段。

### 中转 API Key 的上游 429

- OpenAI 平台普通 API Key 收到上游 429 时，使用管理端已有的“429 兜底冷却”设置（默认启用、5 秒），不再把透传的 ChatGPT/Codex 周窗口、`resets_at` 或使用率快照写成整个 Key 的配额状态。关闭该设置时不新增本地兜底冷却，上游错误仍按原有响应与故障转移逻辑处理。
- OAuth / Setup Token 保留真实配额窗口；Ollama Cloud、国产供应商和 OpenCode Go 的已识别专用配额逻辑，以及池模式、自定义错误策略和显式临时停调规则，仍按原有优先级处理。
- 管理端测试 API Key 时，不再用透传的 ChatGPT 429 重置时间更新 Key 的调度状态。升级不会自动清理此前已写入的长冷却；核实状态后可使用管理端恢复功能处理。

## 技术栈

| 组件 | 技术 |
|------|------|
| 后端 | Go 1.27.4, Gin, Ent |
| 前端 | Vue 3.4+, Vite 5+, TailwindCSS |
| 数据库 | PostgreSQL 15+ |
| 缓存/队列 | Redis 6.0+ |
| API 协议 | OpenAI Responses / Chat Completions、Anthropic Messages、Gemini、SSE、WebSocket |
| 调度与可靠性 | 粘性会话、并发控制、限流、故障转移、模型隔离与冷却 |
| 观测与运维 | 结构化日志、请求分段耗时、健康检查、Mihomo 出口与 systemd |
| 交付与质量 | Docker Compose、GitHub Actions、Go 单元测试、前端类型检查与构建 |

## 贡献与协作

欢迎围绕协议兼容、账号调度、质量运维、支付计费、管理后台和运维观测提交改进。高质量贡献应尽量保持边界清晰，并在 PR 中说明请求路径、状态变化、兼容性影响和验证证据。

开始前请阅读 [贡献指南](CONTRIBUTING.md)：包含最小复现、日志脱敏、开发环境、验证命令和 PR 流程。[提交 Issue](https://github.com/ranxi2001/sub2api/issues/new/choose) 时可选择 Bug、功能建议、文档或使用问题表单；提交 PR 时按模板填写行为变化和实际验证结果。

建议按以下方式提交：

- **协议与网关**：补充请求/响应样例，覆盖流式终止、工具调用、重试和上游错误映射。
- **调度与账号**：说明候选筛选、粘性状态、并发占用、冷却窗口和故障转移行为，避免改变幂等语义。
- **后台与配置**：同步前后端类型、默认值、权限边界和迁移兼容性。
- **运维与部署**：提供离线或 mock 验证，不在 PR 中写入 Token、ticket、代理凭据或生产配置。
- **验证与审查**：列出实际运行的测试、构建或脚本检查；未运行的检查不要标记为通过。

感谢已合并 PR 的贡献者（按本仓库已合并 PR 数量降序排列，数量相同时按 GitHub 用户名排序）：

<p>
  <a href="https://github.com/ranxi2001"><img src="https://avatars.githubusercontent.com/u/77790009?v=4" width="56" height="56" alt="Onefly" title="Onefly" /></a>
  <a href="https://github.com/akihitohyh"><img src="https://avatars.githubusercontent.com/u/79531840?v=4" width="56" height="56" alt="akihitohyh" title="akihitohyh" /></a>
  <a href="https://github.com/blackdm666"><img src="https://avatars.githubusercontent.com/u/67053678?v=4" width="56" height="56" alt="老黑" title="老黑" /></a>
  <a href="https://github.com/psyche314"><img src="https://avatars.githubusercontent.com/u/180074435?v=4" width="56" height="56" alt="psyche314" title="psyche314" /></a>
  <a href="https://github.com/akayedi"><img src="https://avatars.githubusercontent.com/u/90334896?v=4" width="56" height="56" alt="akayedi" title="akayedi" /></a>
  <a href="https://github.com/loserzero-7"><img src="https://avatars.githubusercontent.com/u/177290228?v=4" width="56" height="56" alt="loserzero-7" title="loserzero-7" /></a>
  <a href="https://github.com/289989142"><img src="https://avatars.githubusercontent.com/u/63082228?v=4" width="56" height="56" alt="289989142" title="289989142" /></a>
  <a href="https://github.com/AI8888-SHOP"><img src="https://avatars.githubusercontent.com/u/297756662?v=4" width="56" height="56" alt="AI8888-SHOP" title="AI8888-SHOP" /></a>
  <a href="https://github.com/damian2848"><img src="https://avatars.githubusercontent.com/u/55676325?v=4" width="56" height="56" alt="damian2848" title="damian2848" /></a>
  <a href="https://github.com/Cd1s"><img src="https://avatars.githubusercontent.com/u/135119404?v=4" width="56" height="56" alt="Cd1s" title="Cd1s" /></a>
  <a href="https://github.com/danvilig"><img src="https://avatars.githubusercontent.com/u/230506945?v=4" width="56" height="56" alt="danvilig" title="danvilig" /></a>
  <a href="https://github.com/EdmundMad0309"><img src="https://avatars.githubusercontent.com/u/122854730?v=4" width="56" height="56" alt="EdmundMad0309" title="EdmundMad0309" /></a>
  <a href="https://github.com/LeeSssong"><img src="https://avatars.githubusercontent.com/u/37948462?v=4" width="56" height="56" alt="LeeSssong" title="LeeSssong" /></a>
  <a href="https://github.com/QQQHHHDDD"><img src="https://avatars.githubusercontent.com/u/51820811?v=4" width="56" height="56" alt="QQQHHHDDD" title="QQQHHHDDD" /></a>
  <a href="https://github.com/spake404"><img src="https://avatars.githubusercontent.com/u/123435269?v=4" width="56" height="56" alt="spake404" title="spake404" /></a>
  <a href="https://github.com/stl25"><img src="https://avatars.githubusercontent.com/u/317681732?v=4" width="56" height="56" alt="stl25" title="stl25" /></a>
  <a href="https://github.com/wuwu131452011"><img src="https://avatars.githubusercontent.com/u/165636850?v=4" width="56" height="56" alt="wuwu131452011" title="wuwu131452011" /></a>
  <a href="https://github.com/abcgoodwei"><img src="https://avatars.githubusercontent.com/u/35887090?v=4" width="56" height="56" alt="abcgoodwei" title="abcgoodwei" /></a>
  <a href="https://github.com/alanbulan"><img src="https://avatars.githubusercontent.com/u/140389107?v=4" width="56" height="56" alt="alanbulan" title="alanbulan" /></a>
  <a href="https://github.com/ambi-vip"><img src="https://avatars.githubusercontent.com/u/46626203?v=4" width="56" height="56" alt="ambi-vip" title="ambi-vip" /></a>
  <a href="https://github.com/ape-ming"><img src="https://avatars.githubusercontent.com/u/30568607?v=4" width="56" height="56" alt="ape-ming" title="ape-ming" /></a>
  <a href="https://github.com/BeterXie"><img src="https://avatars.githubusercontent.com/u/30471270?v=4" width="56" height="56" alt="BeterXie" title="BeterXie" /></a>
  <a href="https://github.com/buluw"><img src="https://avatars.githubusercontent.com/u/45087912?v=4" width="56" height="56" alt="buluw" title="buluw" /></a>
  <a href="https://github.com/Coke165"><img src="https://avatars.githubusercontent.com/u/259744923?v=4" width="56" height="56" alt="Coke165" title="Coke165" /></a>
  <a href="https://github.com/Even1997"><img src="https://avatars.githubusercontent.com/u/95899304?v=4" width="56" height="56" alt="Even1997" title="Even1997" /></a>
  <a href="https://github.com/InCerryGit"><img src="https://avatars.githubusercontent.com/u/36690780?v=4" width="56" height="56" alt="InCerryGit" title="InCerryGit" /></a>
  <a href="https://github.com/Lanyang1176"><img src="https://avatars.githubusercontent.com/u/187152708?v=4" width="56" height="56" alt="Lanyang1176" title="Lanyang1176" /></a>
  <a href="https://github.com/Mickey0811"><img src="https://avatars.githubusercontent.com/u/49522921?v=4" width="56" height="56" alt="Mickey0811" title="Mickey0811" /></a>
  <a href="https://github.com/mracry"><img src="https://avatars.githubusercontent.com/u/112537993?v=4" width="56" height="56" alt="mracry" title="mracry" /></a>
  <a href="https://github.com/sylarchen1389"><img src="https://avatars.githubusercontent.com/u/43306063?v=4" width="56" height="56" alt="sylarchen1389" title="sylarchen1389" /></a>
  <a href="https://github.com/Terry1321"><img src="https://avatars.githubusercontent.com/u/41000037?v=4" width="56" height="56" alt="Terry1321" title="Terry1321" /></a>
  <a href="https://github.com/yuanyuan19"><img src="https://avatars.githubusercontent.com/u/120552623?v=4" width="56" height="56" alt="yuanyuan19" title="yuanyuan19" /></a>
  <a href="https://github.com/ZASENJC"><img src="https://avatars.githubusercontent.com/u/65362072?v=4" width="56" height="56" alt="ZASENJC" title="ZASENJC" /></a>
  <a href="https://github.com/zhoumooooo"><img src="https://avatars.githubusercontent.com/u/271002711?v=4" width="56" height="56" alt="zhoumooooo" title="zhoumooooo" /></a>
</p>

---


## ⚠️ 重要提醒

使用本项目前，请务必仔细阅读以下内容：

- **🚨 服务条款风险**：使用本项目可能违反 Anthropic 等上游服务商的服务条款。请在使用前仔细阅读相关服务商的用户协议，由此产生的一切风险由用户自行承担。
- **⚖️ 合规使用**：请在符合您所在国家或地区法律法规的前提下使用本项目，严禁将其用于任何违法违规用途。
- **📖 免责声明**：本项目仅供技术学习与研究使用，作者不对因使用本项目导致的账户封禁、服务中断、数据丢失或其他任何直接或间接损失承担责任。
- **🚫 无商业授权**：本项目从未授权任何个人或组织基于本项目开展任何形式的商业化运营。任何以本项目名义或基于本项目从事的商业行为均与本项目及其开发者无关，由此产生的一切纠纷、损失和法律责任由行为主体自行承担。

## 图片与视频管理

管理员可从侧栏「媒体生成」集中管理图片、视频账号、分组及按张／按秒／按次价卡。协议平台、已有 Key 与任务绑定保留，详见 [媒体生成管理](docs/media-generation.md)。

## OpenAI 图片输出格式

OAuth / Setup Token 的 GPT Image 1.5、2、2.5、2.6 图片请求以映射后模型调用 Codex 原生端点；2.6 之前的模型保留端点 404/405 时回退 Responses，2.6 不回退。`output_format` / `output_compression` 透传不保证上游按指定格式输出：请求 JPEG/SVG 仍可能返回 4xx 或 HTTP 200、`output_format: "png"` 及 PNG 内容，包括已报告的 `gpt-image-2.5-flare` JPEG 请求。保存或交付前，应核对返回字段（含图片项字段）和真实图片格式，以实际格式设置扩展名和 MIME。成功响应保留状态、内容及 usage；格式不符仍可能计费，自动重试可能重复生成并计费。

## 许可证

本项目基于 [GNU 宽通用公共许可证 v3.0](LICENSE)（或更高版本）授权。

Copyright (c) 2026 Wesley Liddick

---

## 来源与许可

感谢 [ranxi2001/sub2api](https://github.com/ranxi2001/sub2api) 与原始项目 [Wei-Shaw/sub2api](https://github.com/Wei-Shaw/sub2api) 的维护者及贡献者。

本仓库保留 [LICENSE](LICENSE)、[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 和 [LICENSES](LICENSES)。第三方组件各自的许可声明不因本分支修改而改变。
