# Sub MS.3 → 官方 v2.32.1 / MS.92 · 空闲 9010 发布

## 最终结果

- **部署完成**：服务器北京时间 **2026-12-23 17:25:36**，9010 升级至 **2.32.1-riyue-ms.92**，镜像标签 riyue/sub2api:2.32.1-ms.92-r2。
- **源码基线**：用户明确指定 sub_ms_3；从已发布 MS.91（9380445b771dcd6702f96b6b45b7487e9570eed7）保留全部选定二开，三方合入官方 v2.32.1（eff6ae3491a16ae238d6d700174d52a517e15239）。发布前、发布后 GitHub 最新正式发行均为 v2.32.1，发布时间 2026-12-22T18:44:26Z。
- **槽位选择**：现场健康头、近十分钟日志与反代配置共同确认 9009 承接业务，9010 无在途。只更新 9010，未切流。清理后 9009 仍有 91 个在途、9010 为 0；保留 9009 writer 与 9010 reader/后台禁用原配置。
- **源码发布**：mashuai96/sub2api main 正常快进。构建提交 5a22b420ead5b91ab5c312f51b7151c7f6f8b483；精确部署源文件提交 70af6249758341f8c379c89bab4d9e5d7abfef95（只另归一化已有审计工具的 CRLF，使 Git blob 与部署 LF 字节一致，无业务行为变化）。最后证据提交见 github.json。

## 二开保留与合并

保留 MS.91 所有 10,571 个应用源文件，其中 10,004 个 Git blob 原样保留，567 个随官方或兼容修改，新增 248 个，最终应用源清单 10,819 项。旧 .releases 历史和 main 上独立 Tunnel 归档均保留，未强推。官方共改 806 文件，43 个与二开重叠；12 文件/17 冲突块已结合两侧语义解决。

保留账号缓存读取 cap/multiplier/subtract、冻结采样、白名单、客户 API usage/用量/扣费一致，账号采购成本仍按原始用量和倍率；保留小输入换号、独立 TPS/缓存列、两行延迟、缓存审计与客户脱敏、原有历史迁移及视频表兼容。

官方新增音频用量细分后，缓存扣减同步更新音频/图片子项及分轮总和，Gemini 返回与结算使用同一分类，保持原始采购依据。未知图片与缓存交集不猜测独立模态计价。关闭二开和非 Token 计费沿用原行为。

上游新增 supervisor 后，原 PID 1 的 SIGUSR1 未向 worker 传递，导致发布结束不能退出维护。补充转发给活跃/排空 worker，初始化 worker 在 READY 后补发。此信号不触发热重启；独立进程测试和完整维护往返均通过。

## 验证

- 前端 build（文案完整性、vue-tsc、Vite）通过，363 个资源含 index。全量 746 文件/7853 测试：7798 通过、53 跳过，2 个原版断言与保留二开冲突。明确断言默认缓存字段与性能列后，涉及 6 文件的 225 项全过，原测试失败均消除；未将跳过计为通过。
- 后端全量 unit：59,385 通过、1,199 跳过；唯一失败是只读源挂载无法生成 .entc。仅为该 fixture 提供 tmpfs 后 Ent schema 测试通过，业务无修改。
- 缓存/小输入/音频专项普通 223、竞态 223 全过。维护信号修复后，server 与 cmd/server 竞态 1,679 通过、2 跳过。
- 集成 24 项全过。第一轮一个测试在 DROP 隔离数据库时超过 15 秒，不是业务断言失败；停止同时运行的隔离服务、完成 checkpoint 后复测通过。一次调试重试只跑到 5 项，因标签替换不正确，不作为集成证据；最终 integration3 使用正确 integration 标签。
- 新备份完整恢复成功；新迁移 apply/check/apply 三遍通过。17 个新增迁移，原 552 条 checksum 保留，总计 569。MS.92、MS.91、MS.90 共同读升级后的库，health/readyz/public/home 200、匿名 models 401，旧版实际启动回退通过，迁移日志不被旧启动改写。
- 最终镜像专门验证维护 true → false → true → false，worker instance 未替换。正式上线后完整 363 资源哈希一致；index 按官方逻辑仅剥离已知的动态配置脚本、站名及 favicon 后核对静态模板，不将运行时 nonce 和站点设置误判为文件变化。
- 113 个其他容器身份/启动/配置、反代与 WAF 指纹未改变；现有 settings、groups、账号倍率/并发/优先级摘要不变。未登录客户、未付费推理、未回放客户请求。

## 发布过程与最终身份

首轮候选进入维护后不能退出，自动回退到 MS.90；9009 保持服务。新建测试复现到 supervisor 忽略 SIGUSR1 后修复。再次尝试曾因保留的旧迁移容器同名而拒绝启动迁移助手，未换业务镜像；更名助手后成功。失败记录保留，不覆盖为成功。17 个迁移仅在第一轮正式应用，后续均幂等检查，无逆迁移。

- 最终 9010 容器：3a39449f46032588d510e229ee3ca501559f68aa3eca256aa58fd7049f385907。
- 最终镜像：sha256:36fe09ed31b4d2dc6694bba131962b675319ff00728b64b9fa8bf34dcc8841e6。
- 程序 SHA256：d7c43203588b3dc17792724bfb7e9d792f16dd17c45b7a0eed1ab2d849cc313a。
- 源码清单 SHA256：633b010e116d5d3547b88cc1d7e87a45450cb290bf0b38142ee62b26387beafd。
- 9009 保留容器：56f65576ad86ec251d06c9a7a520a6ec7b9cd8e36204fa2e1c7c4027bd7789be。
- Compose：/opt/sub-ms-9010-ms54-20261127/ui-fix/compose.json，仅镜像字段变化。

## 备份与回退

目录 /opt/sub-ms3-9010-ms92-20261223：

- backup/full.dump：4,877,241,556 bytes，SHA256 8a071f032a3de63048a3b4d5f6cb37a93429e09c5aeda859576717b1a25fa418。完整隔离恢复耗时约 494 秒，pg_restore 0。
- source-r2.tar.gz：含完整 10,819 源文件及 363 嵌入前端资源，SHA256 467eac2e2b16f82f27742a4c48ec707e6e73d1bad5dfd105d6f3da357f18ee4b。
- compose-before.json 和 MS.90 回退镜像 sha256:34f72789e89c62e09ce702800505c79751ab7a48b332ffe47624c4e7c6fb7842 保留。
- MS.91、MS.90 前两次完整备份及源码、挂载恢复库保留；不因路径日期删除数据。

回退时先重新核对路由和在途，按维护协议排空 9010，恢复旧 Compose 镜像字段，检查健康和维护退出；已验证旧程序兼容新 schema，不逆迁移或恢复整库覆盖线上数据。

## 清理

服务器已停止本次 6 个隔离运行服务，保留容器及其挂载，未删除容器/卷、数据库记录、生产日志。删除 7 个明确审核的暂存包/重复 image 构建目录，共 484,890,962 bytes。无构建运行时仅执行超过 24h 未使用 builder 缓存清理，工具报告 335.2 MB。当前及回退镜像都保留，首轮镜像仍被停止的测试容器引用，因此未强删。挂载的 gocache/source/恢复库也保留。

服务器可用空间 1,354,012,348,416 → 1,354,848,727,040 bytes，净增 836,378,624 bytes，含同期业务写入。

本机只清理本轮 8 项依赖和传输暂存，逻辑 598,530,987 bytes；F 盘可用空间 528,085,409,792 → 528,161,239,040 bytes，实际增加 75,829,248 bytes（依赖含硬链接）。完整源码、构建前端、报告及既有回退源码包保留；Git 干净。清理后 health/readyz 均 200，控制头 maintenance=false，363 资源复核仍通过。

证据：merge-plan.json、retention.json、test-unit.json、schema-result.json、test-cache.json、test-race.json、test-lifecycle.json、test-integration3.json、fixture-r2.json、promotion-apply.json、post-verification.json、github.json、cleanup-result.json、cleanup-local-result.json。
