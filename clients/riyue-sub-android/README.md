# 日月 Sub · Android 管理端

独立安装包，内置 Sub MS.100 前端。使用仓库根目录的 frontend、docs/legal 与本目录的覆盖脚本构建，不修改站点或后端。仅面向管理员，支持首页、账号、用户、订单、使用记录、渠道状态和鹈鹕测智。1.0.2 仅账号默认打开简表，支持完整账号管理；其余六页直接使用原版 Vue 组件。使用记录的「查看明细」可跳到用量、错误请求和排行；导出 Excel 时选取 Android 文档位置，单次上限 32 MiB。

- Android 9+，使用系统 WebView，固定站点 riyuexy.cc。登录沿用站点的邮箱、密码、协议和二次验证，登录信息由 Android Keystore 保护。
- 安装入口 https://riyuexy.cc/sub-app/ 。更多 → 更新中心可检查在线更新或选择本地 APK。校验更新签名、包名、版本和签名证书后由 Android 确认安装。
- Windows 构建：JDK 17、Android 35 SDK/Build Tools、Python 3.11+ 和 cryptography、pywin32、Node 与前端锁定的 pnpm。设置 RIYUE_JDK、RIYUE_ANDROID_JAR、RIYUE_BUILD_TOOLS，指向对应目录或文件。
- 在该目录运行 `python -B build/prepare.py --base ../../frontend --deps`，构建来自 releases 记录的配套前端，不要混用旧的前端暂存目录。在仓库下 `.build/riyue-android-20270102/frontend` 执行 `pnpm exec vue-tsc --noEmit` 和 `pnpm exec vite build`。如使用离线 SheetJS，传入 `--sheetjs` 指向经过构建脚本摘要核验的 0.20.3 目录。
- `python -B build/apk.py --qa` 创建独立包名的隔离测试包。仅在持有发布签名的本机运行 `python -B build/apk.py`，再运行 `python -B release/site.py`。不要提交密钥、签名凭据、编译目录或运行数据。发布文件与证书的 SHA-256 见 releases。
