# 日月 API 165 的独立 Cloudflare Tunnel 入口

连接器使用官方 cloudflared 2026.12.2 Linux amd64 发布件。安装脚本核对固定 SHA-256，systemd 通过 LoadCredential 在启动时读取 root 独占、0600 的 token 文件。运行进程使用动态用户，连接数和就绪度只在 127.0.0.1:20365 可见。隧道密钥不属于发布源码。

## 入口

Cloudflare 的已发布应用路由使用以下设置

| 字段 | 值 |
| --- | --- |
| 外部域名 | tapi.riyuexy.cc |
| Path | 留空 |
| 服务 | HTTPS，127.0.0.1:18443 |
| Origin Server Name | sapi.riyuexy.cc |
| HTTP Host Header | sapi.riyuexy.cc |
| 关闭 TLS 验证 | 关闭，保持证书校验 |

仅在宿主机回环监听，通过本机专用端口信任 CF-Connecting-IP。转发时覆盖客户端提供的 IP 头，沿用原站地域配置、subapi 与雷池调度。仅接 /responses、/responses/、/v1/、/v1beta/ 的 API，根路径和其他路径返回 404。Tunnel 的请求计时写在 /var/log/riyue-ingress/tunnel-165.log，保留 Ray、状态、字节和时间，不含请求正文或授权。原站独立入口不改动。

## 运维

install.py 仅用于首次安装，从 stdin 读取 riyue-tunnel-165.service 文件内容。单独使用受保护的管理通道把隧道凭据置于 /etc/riyue-tunnel-165/token，父目录权限 0700，文件权限 0600。核对服务摘要后执行 systemctl enable --now riyue-tunnel-165.service。在服务器运行 python3 -B status.py 验证连接和本机就绪度。已有安装时优先核对身份，不覆盖现有文件。

本目录在工作区位于 ops/tunnel-165。verify_fixture.py 使用 ops/relay-codex-20261219 下的 fixture.py，release_origin.py 复用该目录的 release.py。两份依赖与仓库 .releases/ingress-codex-20261219 中的对应文件字节相同。本机远程操作依赖工作区提供的固定 SSH 通道和报告目录，凭据与运行状态不包含在源码里。先执行 verify_fixture.py，之后依次执行 release_origin.py preflight、apply、verify。隔离的同版 Nginx 用合成请求验证客户端地址、地域规则、分段流响应和大包，正式入口仅以无效鉴权验证。

## 回退

在 CF 控制台停用这一条公开路由，保留其他域名。确认本机连接器独占该隧道后，执行 systemctl disable --now riyue-tunnel-165.service。对比 /opt/riyue-tunnel-165/ingress/ 的 before.json、tunnel.conf、rotate.conf、deployed.json，确认文件仍与本次新增内容一致，再仅撤下 riyue-tunnel-165.conf 和对应轮转规则。核对 worker、临时目录权限和其他反代摘要，正式语法检查通过后平滑重载，并复验原有 443。若文件已变化则先人工合并。保留业务数据、日志、凭据及回退证据。
