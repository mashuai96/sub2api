# Responses 入口：上传进度保护与流计时

只在指定虚拟站点的 HTTP/1.1 Codex POST /responses、/v1/responses 使用。请求须明确声明 256 KiB 至 8 MiB 的长度，分块、Upgrade 和 compact 除外。保持入口完整收包、禁止代理自动重发和关闭流缓冲。宽限 30 秒后，连续两个 45 秒窗口各增加不足 256 KiB 才在派发前返回 408 upload_stalled，关闭此连接；完成收包即退出计时。不是 120 秒的生成时限。持续极慢的合法上传同样可能收到 408；故障网络不保证客户端一定收到错误。

本目录含该次发布的全部增量源文件，沿用父提交完整项目。生产证书、站点私有配置、SSH 凭据、业务数据和日志不进入 Git。render.py 基于主机保留的哈希固定原件插入 Lua 与日志段，绝不以模板覆盖站点。release.py 的硬校验绑定本次部署清单，不能直接用于其他环境。记录仅含时间、状态、长度、有限枚举和校验后的关联标识；不保存请求或响应正文。既有日志目录仅 root 可读，沿用现有轮转。

在受信管理通道核对主机、槽位、路由和 worker 身份。用 parts.read_parts(目录) 加载片段；先核对 snapshot、summary 和三份输入/输出摘要。只有在同一二进制的隔离镜像中完成 fixture.tests('bounds'/'framing'/'time') 才执行 release.deploy(parts, 复核后的快照指纹, apply=True)。隔离环境由 fixture.make_image() 从本机运行库打包，使用独立无网络容器，无生产挂载，受限 PID、CPU、内存。bounds 加速时钟；time 使用正式阈值。test_client.py 的参数为本地测试客户端程序，使用临时配置及回环模拟服务。

正式配置语法检查前后验证进程、临时目录及所有保护文件。平滑加载后执行 live_checks.probe_live() 和 assert_live(result)，包括 32 MiB 以上的无效凭据鉴权。server 提供 401 才表示鉴权测试通过；没有付费推理。若需回退，先检查 release.ARCH 中的前后快照，当前与 activation.json 完全一致时才可运行 release.rollback()；遇到独立变更停止并逐项合并，不覆盖其他人的配置。回退后重新核对鉴权和健康。保留归档。

第二次平滑加载只补充观测：读取首次变更前的三份归档原件并按摘要复验，回退目标为第一版。压缩流只记录编码、首个与最后一个非空分片、EOF，terminal=encoded 不等同于完成。非压缩流仅识别有限 SSE 帧标记；unseen 表示未观察到，不是失败判决。sub_client 限制为本域名上游返回的合法 UUID，用于匹配 Sub 的 client_request_id；入站 client 可能跨多轮复用，不直接按其认定一条请求。terminal_output_flush 是到下一跳的写出证据，EOF 是入口观察值，两者均不保证客户端已经处理事件。
