# 日月 API 165 的独立 Cloudflare Tunnel 入口

连接器使用官方 cloudflared 2026.12.2 Linux amd64 发布件。安装脚本核对固定 SHA-256，systemd 通过 LoadCredential 在启动时读取 root 独占、0600 的 token 文件。运行进程使用动态用户，连接数和就绪度只在 127.0.0.1:20365 可见。隧道密钥不属于发布源码。

## 入口

Cloudflare 的已发布应用路由使用以下设置

| 字段 | 值 |
| --- | --- |
| 外部域名 | svipapi.riyuexy.cc |
| Path | 留空 |
| 服务 | HTTPS，127.0.0.1:18443 |
| Origin Server Name | svipapi.riyuexy.cc |
| HTTP Host Header | svipapi.riyuexy.cc |
| 关闭 TLS 验证 | 关闭，保持证书校验 |

仅在宿主机回环监听，通过本机专用端口信任 CF-Connecting-IP。转发时覆盖客户端提供的 IP 头，沿用原站地域配置、subapi 与雷池调度。仅接 /responses、/responses/、/v1/、/v1beta/ 的 API，根路径和其他路径返回 404。Tunnel 的请求计时写在 /var/log/riyue-ingress/tunnel-165.log，保留 Ray、状态、字节和时间，不含请求正文或授权。原站独立入口不改动。

## 运维

install.py 仅用于首次安装，从 stdin 读取 riyue-tunnel-165.service 文件内容。单独使用受保护的管理通道把隧道凭据置于 /etc/riyue-tunnel-165/token，父目录权限 0700，文件权限 0600。核对服务摘要后执行 systemctl enable --now riyue-tunnel-165.service。在服务器运行 python3 -B status.py 验证连接和本机就绪度。已有安装时优先核对身份，不覆盖现有文件。

本目录在工作区位于 ops/tunnel-165。verify_fixture.py 使用 ops/relay-codex-20261219 下的 fixture.py，release_origin.py 复用该目录的 release.py。两份依赖与仓库 .releases/ingress-codex-20261219 中的对应文件字节相同。本机远程操作依赖工作区提供的固定 SSH 通道和报告目录，凭据与运行状态不包含在源码里。先执行 verify_fixture.py，之后依次执行 release_origin.py preflight、apply、verify。隔离的同版 Nginx 用合成请求验证客户端地址、地域规则、分段流响应和大包，正式入口仅以无效鉴权验证。

## 回退

本次更新仅替换专用回环入口的域名。已有 svipapi 的 A 记录仍可直连原站，先核实 Cloudflare 的隧道应用路由，再将该名称的 DNS 记录切到对应的代理 CNAME。保留原记录内容与代理状态，避免先删记录留下解析空档。公网验证时核对 /v1/models 未授权返回 401，并用 CF Ray ID 在隧道入口日志中查找同一条请求。

如需回退公网流量，先恢复该域名原先的直连记录并验证 443。若还需撤销本次本机入口修改，核对 /opt/riyue-tunnel-165/ingress-svip/ 下的 before.json、previous.conf、tunnel.conf 及 deployed.json。只有当前文件仍与本次部署一致时才恢复 previous.conf。前后核对 worker 身份、临时目录权限和其他站点配置，正式检查通过再平滑重载。保留原连接器、日志、凭据及此前版本的回退资料。
