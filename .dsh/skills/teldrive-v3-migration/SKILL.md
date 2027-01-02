---
name: teldrive-v3-migration
description: Continue the Teldrive Portable v3 rework: remove the GUI exe, replace PostgreSQL with an embedded SQLite single-file store while keeping every feature, move data to a fixed directory, persist login, keep automatic Telegram backup upload working, and make WebDAV drive mapping reliable. Use when working on Teldrive Portable v3, its SQLite migration, database backup upload, or WebDAV mount fixes, including after context compaction or in a new session.
whenToUse: 任何涉及 Teldrive Portable v3 / 去 PostgreSQL / SQLite 迁移 / 数据持久化 / 自动备份上传 / WebDAV 挂载修复的任务，或上下文被压缩后继续该项目时。
---

# Teldrive Portable v3 — PostgreSQL → SQLite 重构与稳定性修复

> 用户已明确同意做这次大改，全部功能必须保留。用户对现有 GUI 和 PostgreSQL 极度不满（"越用越恶心"）。
> 本 skill 是压缩会话后的唯一权威上下文；开工前通读，改完代码同步更新本文件。
> 面向执行者的可复核工程日志见仓库根 `DEVLOG.md`（v3.3.0–v3.7.0 发布证据、事故根因、验证命令与遗留项）。

## 快速接手（2027-01-02 12:50 最新状态，先读这段）

- **已发布 v3.7.0**：tag `v3.7.0` = main `3713689`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.7.0 ，资产 `Teldrive-Setup-3.7.0.exe`（20766KB）、`teldrive-2-win64.zip`（26927KB）、`SHA256SUMS`；ci run #32（53249468464）、release run #25（53249472246）success。**外部播放快捷入口**：文件列表选中单个视频/音频后，底部选中操作栏出现播放图标（owner/admin）→ 创建/复用链接并自动复制，提示“外部播放链接已复制”带「QR 码」action → 跳 `/external-playback?qr=<fileId>` 自动打开对应二维码弹窗；桌面右键音视频文件弹出带文件名的自定义菜单（External playback），非媒体保留系统右键；预览顶部按钮保留并共用 hook/Toast。UI tsc/build（167 assets）+ Playwright 8 passed/4 skipped（external-playback + playback-settings，chromium+mobile）通过。详见 §12.16 / DEVLOG §9。

- **已发布 v3.6.0**：tag `v3.6.0` = main `32fdcdb`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.6.0 ，资产 `Teldrive-Setup-3.6.0.exe`（20763KB）、`teldrive-2-win64.zip`（26925KB）、`SHA256SUMS`；ci run #30（53247555045）、release run #24（53247559891）success。**播放预读缓冲可调**：设置 → 偏好设置 → 播放（仅 owner/admin）新增 `Streaming buffer`；默认由 32 MiB 提到 **128 MiB**（每活动流约 128 个 1 MiB 块），预设 32/128/256/512 MiB、1 GiB，自定义 KiB/MiB/GiB，范围 1 MiB–4 GiB 按 1 MiB 向上取整；保存到 `${dataDir}/stream-buffer.json`，无需重启，对新 Range 播放请求生效，已开流需重开视频/重启外部播放器。下载池/读取器通过 `streambuffer.Store.BufferChunks` 动态取块数；旧 `download-read-buffers` 配置忽略，`download-read-parallel` 保留。`/api/playback/settings` GET/PUT。用户明确**不做自动缓存调节，也不做播放时自动上传让路**。全量 Go + UI tsc/build + Playwright 2 passed（Chromium/mobile）+ 真实二进制 401 smoke 通过；真实高码率观看效果待用户确认。详见 §12.15 / DEVLOG §8。

- **已发布 v3.5.0**：tag `v3.5.0` = main `618b1f4`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.5.0 ，资产 `Teldrive-Setup-3.5.0.exe`（20747KB）、`teldrive-2-win64.zip`（26911KB）、`SHA256SUMS`；ci run #28（53159364845）、release run #23（53159368085）success。**新增外部播放短链接**：侧栏「外部播放」（共享给我下、存储上）管理临时通道；视频/音频预览顶部「外部播放」一键创建/复用并自动复制固定短路径 `http(s)://IP:端口/s/六位短码/文件名`（短码按文件固定、关闭期间 404、重新开启复用）。管理页支持复制、二维码、延长（10m/30m/1h/6h/12h/自定义/不自动关闭）、结束单条/全部；设置 → Security → 外部播放可设默认时长（10m/30m/1h/6h/12h/无限制/自定义 1 分钟–365 天；默认 6h）与协议 HTTP/HTTPS（HTTPS 仅局域网 HTTPS 运行时可用；改动仅影响新链接）。服务端状态持久化 `${dataDir}/external-playback.json`；到期或手动结束会取消活动流；`/s/` 无需 Cookie/API Key、支持 GET/HEAD/Range；复用热下载客户端。Go 单测+全量 build/vet/test、UI tsc/build、Playwright 4 passed/2 skipped、真实二进制 404/401 smoke 通过；真实 VLC/MPV/手机播放器取流待用户确认。详见 §12.14 / DEVLOG §7。

- **已发布 v3.4.1**：tag `v3.4.1` = main `f5e7e52`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.4.1 ，资产 `Teldrive-Setup-3.4.1.exe`（20692KB）、`teldrive-2-win64.zip`（26849KB）、`SHA256SUMS`；ci run #26（53152340642）、release run #22（53152345307）success。**修复长视频打开慢/播放 1 秒卡 1 秒**：视频 Range 请求原先每个都新建并认证 Telegram 下载客户端（用户 `config.toml` 里 `download-client-pool=false`），现改为始终注入 `DownloadClientPool` 复用已认证连接（仍 5 分钟空闲回收、退出清理）；移除失效的 `download-client-pool` 配置字段但兼容旧配置（`TestLoadAcceptsLegacyDownloadPoolSwitch`）；`download-read-buffers/parallel` 保留。**声音问题尚未修复**：实测用户长片是 `video/x-matroska` + `A_EAC3` 音轨，Chromium 原生 `<video>` 的 `canPlayType(ec-3)` 为空、播放 5 秒音频解码字节为 0，属于浏览器缺少 E-AC-3 解码器，不是缓冲导致。服务端转码（ffmpeg）方案待用户讨论后做。并发访问暂未加锁/共享缓存，待用户澄清具体场景。详见 §12.13。

- **已发布 v3.4.0**：tag `v3.4.0` = main `d6b8c55`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.4.0 ，资产 `Teldrive-Setup-3.4.0.exe`（约 20.2MB/20701KB）、`teldrive-2-win64.zip`（约 26.2MB/26848KB）、`SHA256SUMS`；ci run #24（53150520734）、release run #21（53150527522）success。**上传新增可选随机分片大小**：默认关闭，关闭时原固定「首选分片大小」UI/请求/行为不变；开启后固定输入框替换为最小/最大范围输入框，默认 512–1024 MiB，允许 64–2000 MiB、16 MiB 对齐、含首尾。浏览器上传每个新会话（每个文件）随机选一次并沿用服务端会话分片；后端直读上传每个展开文件独立用 crypto/rand 随机，选中值写入各自持久化 source job，重试不变。配置保存在 localStorage `teldrive.upload-settings.v2`。Go 单测 + 全量 build/vet/test、UI tsc/build、Playwright 桌面 5 项 + 移动 4 项通过；真实 Telegram 随机分片上传待用户安装确认。详见 §12.12。

- **已发布 v3.3.2**：tag `v3.3.2` = main `302a40e`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.3.2 ，资产 `Teldrive-Setup-3.3.2.exe`（约 20.2MB/20693KB）、`teldrive-2-win64.zip`（约 26.2MB/26845KB）、`SHA256SUMS`；ci run #21（53119933524）、release run #20（53119938742）success。**修复打开存储页 `/storage` 必现 “Something went wrong!”**：后端 `/api/v1/storage/stats` 返回 500，日志 `list storage activity: sql: Scan error on column index 4, name "payload": unsupported Scan, storing driver.Value type string into type *json.RawMessage`。原因是生成查询 `ListRecentStorageActivity` 直接扫描 `user_events.payload` 到 `json.RawMessage`，modernc SQLite 返回 string；新增手写 `sqlcgen.ListRecentStorageActivityPayload` 先扫 `[]byte` 再转 `json.RawMessage`，catalog Dashboard 改调它；`manual_storage_test.go` 真实 SQLite 回归测试。全端共用后端所以全端恢复。详见 §12.11。

- **已发布 v3.3.1**：tag `v3.3.1` = main `75b777b`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.3.1 ，资产 `Teldrive-Setup-3.3.1.exe`（约 20.2MB/20698KB）、`teldrive-2-win64.zip`（约 26.2MB/26843KB）、`SHA256SUMS`；ci run #19、release run #19 success。**解决手机端 PWA 装不上**：原因是 LAN `http://IP:端口` 非安全上下文，Chrome 禁用 SW/一键安装。现在开启局域网并重启后，Teldrive 额外监听局域网 HTTPS（默认 HTTP 端口 +1，当前 18788；端口持久化 `lan-access.json.httpsPort`），数据目录 `tls/` 自动生成本机 CA（10 年）和服务器证书（365 天、30 天内自动续签，SAN 含当前真实 LAN IPv4 + 127.0.0.1/::1/localhost）。电脑端 LAN 设置显示两张 QR：第一步扫 HTTP `/api/lan/setup` 安装本机 CA（下载 `/api/lan/ca.crt`，页面有 Android/iPhone 步骤和“打开 Teldrive HTTPS”按钮）；第二步扫 `pwaUrl`（`https://IP:HTTPS端口/`），首次在电脑批准一次后即可在浏览器/账户页安装 PWA。`/api/system/status` 新增 `pwaUrl`。HTTPS 是不同 origin，之前的 HTTP 设备批准不会共享，需要再批准一次；HTTP 入口继续保留。详见 §12.10。其余同 v3.3.0。

- **已发布 v3.3.0**：tag `v3.3.0` = main `3323acc`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.3.0 ，资产 `Teldrive-Setup-3.3.0.exe`（约 20.2MB）、`teldrive-2-win64.zip`（约 26.2MB）、`SHA256SUMS`；ci run #17（52983193203）、release run #18（52983154702）success。**局域网直达客户端大改**：电脑端设置→局域网显示二维码与地址；批准一次后设备凭据成为整个后端的 first-class 凭据（`X-Teldrive-Device` header + `teldrive_device` HttpOnly Cookie + `apiDeviceCredential` 注入 X-Api-Key + `deviceSessionCookieBridge` + `authorizeManager` 接收 devices store + webdav Browser 用 deviceAuthenticator），不再要求手机输入 API 密钥，头像/图片/视频音频流/下载/PDF/EPUB/文本/备份快照全部自动认证；手机端独立底部五栏导航（文件/搜索/共享/任务/账户）、顶部品牌+搜索、无汉堡抽屉、文件单击打开、多选条换行、远程自动浏览器上传并隐藏 PC 专用操作；移动端视频用原生播放器+横屏/竖屏切换+全屏（支持方向锁则锁定，不支持则旋转舞台兜底）；完整 PWA（manifest、192/512/maskable 图标、apple icon、Service Worker、offline.html、安装面板）。详见 §12.9。

- **已发布 v3.2.2**：tag `v3.2.2` = main `c997ebe`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.2.2 ，资产 `Teldrive-Setup-3.2.2.exe`（约 20.5MB）、`teldrive-2-win64.zip`（约 26.7MB）、`SHA256SUMS`；ci run #14、release run #16 success。**修复未批准局域网设备只显示 “Something went wrong!”**：根路由识别 `/v1/me` 403 `device_not_approved` → 清除失效 device token 并跳转 `/login`（显示“申请访问”面板），auth query 不再对此错误重试；另修复 `NetworkAccessPanel` 把 `Typography.Paragraph` 放进 HeroUI `TextField` 触发 React Aria slot 报错的渲染崩溃（说明文字移到 TextField 外）。用 Playwright 从 `http://192.168.101.80:4173/files` 模拟手机 403，已验证跳到 login 并显示“申请访问”、无错误边界。详见 §12.8。其余功能同 v3.2.1。

- **已发布 v3.2.1**：tag `v3.2.1` = main `c6a9601`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.2.1 ，资产 `Teldrive-Setup-3.2.1.exe`（约 20.5MB）、`teldrive-2-win64.zip`（约 26.7MB）、`SHA256SUMS`；ci run #12、release run #15 success。**修复局域网地址选到虚拟网卡**：Windows 上用 `GetAdaptersAddresses` 元数据只选真实 Up 的 Ethernet/Wi-Fi 网卡，排除代理 TUN/VPN/VirtualBox/VMware/Hyper-V/WSL/Docker 等描述，优先有默认网关；**不写死任何局域网网段**（只排除 loopback/link-local/multicast/unspecified）。本机实测 `/api/system/status.networkUrl` 从 `http://198.18.0.1:18787/`（FlClash）变为 `http://192.168.101.80:18787/`（WLAN）。详见 §12.7。其余功能同 v3.2.0。

- **已发布 v3.2.0**：tag `v3.2.0` = main `bb9cb49`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.2.0 ，资产 `Teldrive-Setup-3.2.0.exe`（约 20.5MB）、`teldrive-2-win64.zip`（约 26.7MB）、`SHA256SUMS`；release run #14、ci run #10 success。**新增：托盘常驻**（发布版 `-H=windowsgui` 无控制台；左键托盘打开浏览器，右键 复制链接/打开浏览器/退出；`--autostart` 静默托盘；WM_CLOSE/安装升级优雅退出；CLI 子命令仍可用）；**WebDAV**：独立 `teldrive.exe elevated-helper webdav-prereq` UAC 提权 helper（直接写注册表+Service Manager 重启 WebClient，无临时 PowerShell 脚本，主程序始终普通权限）、`mount_requires_standard_user` 明确错误码+五语言提示、成功请求不再误记 `webdav.request_failed error=<nil>`；**损坏本地源文件立即 discarded 不重试**；包含 v3.1.1 上传面板计数修复。详见 §12.6。

- **已发布 v3.1.0**：tag `v3.1.0` = main `44aa0c5`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.1.0 ，资产 `Teldrive-Setup-3.1.0.exe`（20.56 MB）、`teldrive-2-win64.zip`（26.64 MB）、`SHA256SUMS`。CI：release run #12 success、ci run #7 success。**新增：默认后端直读上传**（本机回环原生文件/文件夹选择框 → 服务端持久任务直接读源路径，零复制；设置→上传→上传方式可切浏览器上传）；拖拽递归文件夹与 Ctrl+V 文件/截图仍走浏览器上传；两种方式完成后自动刷新列表与容量；上传面板合并显示后端任务（可取消/重试/移除）。

- **上一版 v3.0.1**：tag `v3.0.1` = commit `7404dc4`。Release：https://github.com/w32394045-dotcom/teldrive-portable/releases/tag/v3.0.1 ，CI：release run #11 success、ci run #5 success。v3.0.0（tag 已移到 bb94271）同样发布成功。
- **v3.0.1 内容** = v3.0.0 全部重写 + 登录限流 UX 修复：Telegram 406 `PHONE_PASSWORD_FLOOD` / 420 `FLOOD_WAIT_<n>` → HTTP 429 `login_rate_limited`（带 `Retry-After` 如有），前端五语言提示等待且不要反复点击；验证码错误/过期→422 `telegram_code_invalid`；2FA 密码错→401 `telegram_password_invalid`。
- **用户最近一次操作**：在 v3.0.1 上尝试手机号登录时出现 406 `PHONE_PASSWORD_FLOOD`（截图见会话历史）；已说明这是 Telegram 对账号的临时风控，需等待（一般至少 15–30 分钟，严重时数小时），期间不要再点“发送验证码”，可尝试 QR 码登录。**尚不知道用户重试后是否登录成功**。不是数据丢失或服务故障。
- **机器/环境**：旧 v2.6 包仍在 `C:\Users\ptfm\Downloads\teldrive-2-win64 (4)\teldrive-2-win64\`（12-30 时 `teldrive.exe` PID 5376 在跑；勿动用户目录、勿杀其 postgres）；v3 数据目录 `%LOCALAPPDATA%\Teldrive\`；`repro/` 已清理。仓库仍有大量无关未跟踪文件（ci-lab、nyaasi-onimai*、plugins、tools 下大量旧日志/截图/脚本/actionlint、asar-read.mjs 等）——只 `git add` 任务文件。本地无 Inno Setup（ISCC 未装），Setup 编译由 CI 完成。
- **下一步优先级**：
  1. 跟进用户 Telegram 登录结果；若还失败看新截图或 `%LOCALAPPDATA%\Teldrive\logs\teldrive.log`（区分限流/验证码/2FA/网络）。
  2. 前端 UX 改版（§11）：欢迎/onboarding（数据目录说明）、设置按任务分组、通知中心（待批准设备/备份结果/上传失败）、网页内“退出 Teldrive”/数据目录管理、上传队列续传体验；UI 目前仍是 v2 时代 React 页面（已有五语言）。
  3. P0/P1 剩余：Windows 防火墙规则（局域网手机访问）、DPAPI 保护金库口令/本地凭据与数据目录 ACL、优雅退出/命名互斥单实例/网页退出入口、诊断包与日志脱敏、上传临时文件清理、HTTP 超时/panic recover 细化。
  4. 真实端到端验证：真实 Telegram 账号登录/上传/下载/备份上传到频道/恢复；Windows 资源管理器实际 WebDAV 挂载（net use 逻辑已有单测，未真机端到端）；有真实数据的旧 PG 库导入（目前只验证过旧库 users=0 的路径）。
  5. 旧版 JSON 设置迁移（backup.json / webdav.json / vault / lanaccess / gui.json 从旧包 data 到新数据目录）；当前只沿用旧 config.toml + 导入数据库表。
  6. 发布新版本：改 `.github/release-notes.md` → 提交 → push main → `git tag -a vX.Y.Z -m ... && git push origin vX.Y.Z`（若移动已有 tag：`git tag -f -a <tag> -m ... <commit>` + `git push -f origin <tag>`）；release workflow 会重建 UI→build/vet/test→teldrive.exe→bundle/zip/verify→Inno Setup→SHA256SUMS→gh release assets。
- 详细架构、实现决策、踩坑、待办见下文 §0–§12；用户级记忆技能另见 `teldrive-memory`（`C:\Users\ptfm\.dsh\skills\teldrive-memory\SKILL.md`）。

## 0. 用户确认的最终决策（不要再问，直接照做）

1. **删除 `teldrive-gui.exe`** 和整个原生窗口/托盘/自绘窗口方案。不引入 WebView2，不做浏览器套壳。
   - 只保留 `teldrive.exe` 单入口：双击 → 启动服务 → 用系统默认浏览器打开网页界面。
   - 控制台入口可用（用户已接受），关闭控制台窗口/Ctrl+C 即停止服务；不要弹黑窗子进程。
   - 再次双击：若服务已在运行，只打开浏览器页面，不启动第二份服务。
   - `internal/desktop` 里仍被服务端使用的部分（文件夹选择 `ChooseFolder`、剪贴板 `CopyToClipboard`、必要时的提示框）**不要删**，只移除窗口/托盘壳；`cmd/teldrive-gui`、`internal/desktop` 的窗口文件、`desktop.Run/FocusExisting/Stop`、tray、`appwindow` 等由 GUI 入口专属的代码删除或精简。
   - 删除 `teldrive-gui.exe` 的构建、打包、校验、文档引用（`.github/workflows/release.yml`、`tools/make_bundle.py`、`tools/verify_bundle.py`、README、使用说明、release-notes）。
2. **彻底去掉 PostgreSQL，换成进程内单文件 SQLite**（不是手写 JSON 做主存储；JSON 只留给配置/导出清单）。
   - 驱动用纯 Go 的 `modernc.org/sqlite`，必须保持 `CGO_ENABLED=0` 的静态便携构建。
   - 一个数据文件，如 `data\teldrive.db`（外加 WAL/SHM 伴生文件）。
   - **全部功能保留**：Telegram 登录、保持登录、文件/文件夹、上传下载、搜索、分享、API 密钥、用户/角色/多用户、WebDAV、局域网伴侣访问申请制、设备令牌、备份与恢复（含加密与内容勾选）、设置金库、后台/定期任务、事件、幂等、审计、视图状态、五种语言等。
3. **数据目录移出解压包并固定**：推荐 `%LOCALAPPDATA%\Teldrive\`（可在文档/设置里写明路径）。解压新包、换 exe、移动程序、重启电脑都不能碰数据。
   - 数据文件不存在才新建；存在就直接打开。
   - schema 迁移按版本号增量执行、幂等；迁移前自动备份；失败就停下报错，**绝不删库重建、绝不自动重置**。
   - 第一次升级时自动发现旧便携包里的 `data\pgdata`（例如 `Downloads\teldrive-2-win64 (4)`）并把 Postgres 数据导入 SQLite；原目录保留不动；导入后做数量校验。
   - 重置只能是用户明确确认的操作。
4. **登录真正持久化**：会话/用户/刷新 token 存在 SQLite；本地服务另外把凭据记在数据目录的受限文件里；默认保持登录。端口默认固定 18787，端口变化也不能让用户莫名掉登录。
5. **备份自动上传是核心需求**：现有"数据库备份"功能必须适配 SQLite 并**自动上传**。
   - 定时快照（单文件 SQLite 一致性快照，如 `VACUUM INTO` 或停写/WAL checkpoint 后复制）→ 按现有备份设置上传到 Telegram 频道；支持内容勾选（用户、加密密钥等）与可选 AES-256-GCM + PBKDF2(60 万次) 密码加密。
   - 服务端后台自动执行，不依赖浏览器/页面开着；失败有重试、日志和状态可见；不阻塞正常写入（短事务/快照复制，不在长事务里做网络 IO）。
   - 保留手动备份、手动恢复（输入确认 "restore"）、覆盖/合并策略，以及恢复时对上传中任务的保护。
   - 本地也要有滚动备份（每次 schema 升级前 + 定时），防止迁移/断电把唯一文件写坏。
6. **WebDAV 挂载要一次弄好、稳定可用**：用户原话"注册挂载的时候就给他弄好，不要动不动就会出现挂载不上的问题"。
   - 目前实现：`internal/app/system.go` 的 `serveMount`/`mount`/`ensureMountKey`/`mountURL`，`internal/sysintegration/sysintegration.go` 的 `Mount`（`net use <盘符> http://127.0.0.1:<port>/webdav /user:<user> <password> /persistent:yes`）、`MountStatus`、`Unmount`、`CheckPrerequisites`、`Elevate`。前置条件依赖 Windows `WebClient` 服务自动启动、`HKLM\SYSTEM\CurrentControlSet\Services\WebClient\Parameters` 的 `BasicAuthLevel=2`、`FileSizeLimitInBytes≥1GB`。
   - 必须修到可靠：挂载/注册时自动检查并修复前置条件（需要 UAC 时清楚提示并只对必要操作提权，不要让整个服务/映射在管理员令牌里创建导致资源管理器看不到盘符）；选择可用盘符；使用 Windows WebDAV 重定向器能稳定识别的地址形式（如 `\\127.0.0.1@<port>\DavWWWRoot` 或实测可行的 URL 形式）；`net use` 带正确凭据并 `/persistent:yes`；处理已存在/残留映射、重启后掉盘（开机自启时等服务起来后再挂，失败可重试）；修复重复执行不破坏状态；挂载失败要显示 `net use` 原文和诊断；排查 WebClient 被停/大文件限制/凭据变更/端口变化（旧挂载地址失效）、API key 被吊销后自动重建。
   - 给 WebDAV 服务端本身补大文件、中文路径、断线重连的测试。
   - 需要用户复现时问清报错原文/现象；能在本机复现就自己复现并修。

## 1. 架构决定（维护性/并发/可控性）

- 选 SQLite 而不是手写 JSON 的理由：事务/崩溃恢复/并发控制/索引/外键/分页/全文搜索由数据库保证；JSON 手写持久层在并发、断电半写、丢更新上 bug 面大得多。
- 并发与性能配置（必须落实）：
  - `PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;`
  - 单写多读：写连接池限制 1（或应用层串行化写事务）；读用独立连接池；写事务短小，**绝不在数据库事务里做 Telegram/网络 IO**。
  - 批量写入（文件扫描入库、上传分片记录、事件等按批提交）；避免轮询式任务队列。
  - 全文搜索用 FTS5。
  - 数据库文件只能在本地磁盘（不放 OneDrive/网络盘）。
- River（PostgreSQL 专用队列）替换为持久化任务表 + worker：
  - 原子领取：`UPDATE jobs SET status='running', ... WHERE id = (SELECT id FROM jobs WHERE status='queued' ... ORDER BY ... LIMIT 1) RETURNING ...`（SQLite 不支持 PG 的 `FOR UPDATE SKIP LOCKED`）。
  - 保留任务管理 API/界面语义：队列暂停/恢复、定期任务、备份任务、清理任务（孤儿分片、回收站、事件、上传源等）、失败重试/退避/超时；服务重启后未完成任务继续。
- 需移除的 pg 专属：`pgx`、`sqlc` 的 postgresql 引擎/`pgx/v5` 生成、PostgreSQL 迁移执行器（goose 等）、advisory lock、`JSONB`/数组/`gen_random_uuid()`/`ILIKE`/`DISTINCT ON`/部分索引等改写为 SQLite 等价（JSON 用 TEXT+json 函数或表结构，ID 用应用生成 UUID，布尔/时间统一格式，锁用 DB 表或单写者模型）。
- 可以不用把所有 `sqlcgen` 接口推倒重写：可在保持 repository 接口不变的前提下替换实现，或把 `sqlc.yaml` 改为 sqlite 引擎重新生成（生成代码不手改）。以最小爆炸半径、可测试为准。

## 2. 代码现状与关键位置（开工先核对）

- 仓库根：`C:\Users\ptfm\Documents\deepseek-harness\default-workspace`；Go 模块 `src/teldrive-2/`；打包脚本 `tools/`。
- 最后旧版：`v2.6.0`，commit `626fd2b`（原生窗口 + GUI 启动器修复），release 已由 CI 成功构建。**PostgreSQL 线冻结在 v2.6.0，不再投入**，新改造做 v3.0.0。
- 迁移来源：`src/teldrive-2/db/migrations`（7 个 `.sql`）、`db/queries`（12 个文件：auth/channels/events/files/idempotency/jobs/shares/storage/system/uploads/view_states/audit）、`internal/db/sqlcgen`（17 个 .go，约 236KB）、`sqlc.yaml`（engine: postgresql, sql_package: pgx/v5）。约 **52 个文件**引用 `sqlcgen`/`pgx`。
- River 引用文件：`internal/api/handler_jobs.go`、`handler_periodic_jobs.go`、`internal/app/app.go`、`internal/database/database.go`、`internal/jobs/{api,backup,bot_provision,cleanup,event_cleanup,management,orphan_cleanup,purge,runtime,trash_cleanup,upload_source}.go`、`internal/secureblob/cipher.go`（以实际 grep 为准）。
- 便携启动：`internal/bundled/bundled.go`（`Detect`/`EnsureKeys`/`Launcher`/`Prepare`/`ensureCluster`/`startPostgres`/`StopPostgres`/端口选择在 `port.go`），`cmd/teldrive/launcher.go`、`main.go`、`console_windows.go`。改为 SQLite 后这些 pg 生命周期代码全部删除，只保留密钥生成、端口选择、打开浏览器、单实例探测。
- 应用组装：`internal/app/app.go` 新建 DB、服务、HTTP 路由、workers；`internal/database/database.go` 初始化连接池/River；`internal/authn` 会话/API key；`internal/config` 配置（`database.url` 等 pg 配置要清理或废弃）。
- 数据/设置：`internal/vault`（金库）、`internal/backup`（备份）、`internal/lanaccess`（局域网设备）、`internal/webdav`（WebDAV）、`internal/app/{backup,vault,lan,system,desktop_api,...}.go` 额外 HTTP 面。
- 前端：`ui/`（React 19 + Vite），`ui/src/api/client.ts` 已修复 `openapi-fetch` 请求头保留 bug（`withCredentials(input, init)` 先复制 `Request.headers` 再追加 X-Api-Key/X-Teldrive-Device 等）。**不要回退该修复**；TypeSpec/`openapi/`/`internal/api/gen/`/`ui/src/api/schema.ts` 由生成器拥有，不手改。
- CLI 子命令/测试辅助：`internal/testutil`、集成测试原本用 Podman+Postgres harness（`scripts/test-postgres.sh`），迁 SQLite 后需提供 SQLite 集成/并发测试；纯单元测试 `go test -count=1 -short ./...` 目前 37 个包能过。
- 数据目录现状：便携包 `data/` 内有 `pgdata`、`port`、`initdb.log`、`postgres.log`、`teldrive-gui.log`、`settings`/`vault` 等；新方案统一搬到固定目录，旧包 `data/pgdata` 只读导入。

## 3. 实施顺序（建议，保持每步可构建可测试）

1. **止血/冻线**：保留 v2.6.0 标签不动；删 `teldrive-gui.exe` 构建与打包链、相关文档；只留 `teldrive.exe` 入口与浏览器打开逻辑。把便携启动器里的 pg 生命周期代码标记待删。
2. **固定数据目录 + 配置/密钥迁移**：实现数据目录解析（`%LOCALAPPDATA%\Teldrive` 优先，允许配置覆盖）；首次运行如新目录无数据则找旧包 `data\pgdata`/配置并迁移；`EnsureKeys` 逻辑适配新位置；所有日志、端口文件、设置、金库、备份索引都指向新目录；写清楚路径。
3. **SQLite 存储层**：
   - 新 schema/migrations（SQLite 方言），表覆盖现有全部实体与索引；启用 WAL/外键/busy_timeout；连接池单写多读。
   - 替换 `internal/database`、`sqlc.yaml` 生成、所有 `sqlcgen`/`pgx` 调用（52 个文件）；
   - 先跑通 app 启动、用户/会话/设置/登录持久化，再逐模块：files/folders、uploads、shares、channels、bots、events、idempotency、audit、view_states、storage（局域网设备/凭据/挂载）、jobs。
4. **任务队列替换**：用 SQLite `jobs` 表 + worker 替代 River；覆盖 backup、cleanup、orphan、purge、trash、event_cleanup、bot_provision、upload_source 等；保留 API/UI。
5. **备份适配与自动上传**：SQLite 一致性快照（`VACUUM INTO`/checkpoint+复制）→ 现有备份封装（勾选内容/可选密码 AES-GCM/PBKDF2）→ 定时自动上传 Telegram 频道；恢复流程适配（手动确认、覆盖/合并、上传中保护）；本地滚动备份（升级前必做）。
6. **WebDAV 挂载修复**：按第 0.6 节重做挂载流程与前置条件修复；补服务端稳定性测试。
7. **Postgres → SQLite 数据迁移工具**：用 pgx 只读连接旧库，导出/导入全部表（用户、会话、API keys、channels、bots、files、folders、shares、upload_sessions/parts、jobs、periodic、events、idempotency、audit、view_states、settings、lan devices、storage/mount creds、backup settings 等），做行数/抽样校验；旧库任何情况下不改写。默认自动发现最新旧包数据并导入，导入前备份新库。
8. **清理与收尾**：删除 `pgsql/` 打包（约 100MB）、pg 依赖/配置/文档/脚本；更新 README、使用说明（`tools/make_bundle.py`）、release-notes、verify_bundle（不再要求 pg、不再有 gui exe）；版本 v3.0.0。
9. **测试/压测/发布**：见第 5、6 节。

## 4. 数据目录、迁移与登录细节

- 固定数据目录下建议布局：`teldrive.db`、`teldrive.db-wal`、`teldrive.db-shm`、`backups/`、`logs/`、`vault*`、`settings*`、`port`（如保留）。
- 启动流程：定位数据目录 → 若无 `teldrive.db` 且发现旧数据 → 备份/导入 → 打开 SQLite → `PRAGMA integrity_check`（快速）→ 应用增量 schema 迁移（前备份）→ 启动服务 → 打开浏览器 → 单实例判断（运行中则只打开页面）。
- 数据库损坏/迁移失败处理：保留原文件 + 备份，报明确错误，不自动删除/重建。给出恢复说明（用备份文件替换）。
- 登录：SQLite 里 session/refresh token 持久化；额外本地凭据文件（0600 或 Windows ACL 收紧）供本地服务自动登录/恢复；端口固定 18787（被占用时新实例不应悄悄换端口让 cookie 失效——先探测旧实例，若只是端口被别的程序占用要提示/顺延但本地凭据不依赖 origin）。
- 如果用户从旧包迁移：config 里 signing-key/data-key 必须一并带走（否则旧加密数据/备份解不开）；旧 `data\pgdata` 保留只读；多份旧包时选最新/提示。

## 5. 验收清单（definition of done）

- [ ] 包内只有一个 exe（`teldrive.exe`）+ `pgsql/` 已删除；双击启动无黑窗子进程、无 5433 监听、无 initdb，首次打开秒级；浏览器自动弹出网页界面；退出干净（任务/数据库关闭）。
- [ ] 连续启动多次、重启电脑后启动、把 exe 复制到新文件夹运行、解压新版本覆盖：`teldrive.db` 不被重建，文件/用户/设置/局域网设备/备份设置/WebDAV 配置都在。
- [ ] 登录保持：关浏览器/重启服务/重启电脑/换端口后仍自动登录（或保持登录开关默认开启时免重新登录）。
- [ ] 已有旧 `data\pgdata` 数据能自动/手动迁移到 SQLite，数量校验通过，原目录不动；迁移失败不破坏原数据。
- [ ] 全部 API/UI 功能回归：Telegram 登录/验证码/二步验证、文件列表/上传/下载/重命名/移动/删除/搜索/分享、API 密钥、用户角色、WebDAV 读写、局域网申请/批准/撤销、备份/恢复/加密/勾选、金库、后台任务（暂停/恢复/重试/重启续跑）、事件/审计、五语言。
- [ ] 自动备份上传：按计划在后台生成 SQLite 快照并上传 Telegram 频道，带加密/勾选设置，服务端完成不依赖浏览器；失败重试/日志/状态可见；恢复流程通过（含输入确认、覆盖/合并、上传中保护）；本地升级前备份存在。
- [ ] 并发/性能：WAL 下多任务并发上传+浏览+搜索+WebDAV+局域网访问无明显阻塞/死锁/丢更新；单写队列不超时；批量入库；`PRAGMA integrity_check` ok；杀进程/断电后重启数据完整、任务可续。
- [ ] WebDAV：从零（WebClient 未开、BasicAuthLevel=1、FileSizeLimit 小）点一次挂载即自动修复并成功挂上；重启后自动重连/可见；重复挂载/卸载不残留；凭据被吊销自动重建；失败时有清晰 `net use` 原文/诊断；资源管理器可见盘符（注意不要以管理员令牌创建映射）；大文件/中文路径/断线正常。
- [ ] 诊断：所有错误有日志（固定数据目录 logs），一键/文档化获取状态（版本、数据目录、DB 完整性、端口、WebDAV 前置条件、最近任务）。
- [ ] `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...`、UI `tsc`/`vite build` 通过；新增 SQLite 迁移/并发/备份/WebDAV 测试与 UI E2E。
- [ ] 文档/Release/CI 全更新（无 gui exe、无 pgsql、数据目录说明、升级/迁移说明、v3.0.0 release notes），发布并验证资产。

## 6. 这台机器与仓库的"烂事儿"（踩过的坑，别再犯）

- 工作区 `C:\Users\ptfm\Documents\deepseek-harness\default-workspace`；`src/teldrive-2` 下有 `AGENTS.md`：SQL/TypeSpec 生成物不得手改；SQL 改动后按 `just generate-db` 流程（原项目脚本，迁 SQLite 后按新流程调整）。
- **不要动用户正在运行的便携包**：截至 2026-12-30 19:06，用户在跑 `C:\Users\ptfm\Downloads\teldrive-2-win64 (4)\teldrive-2-win64\teldrive.exe`（PID 5376，5433/18787），并且 `Downloads` 里存在 (2)(3)(4) 多个旧包和 zip；做实验先复制到工作区 `repro\`，完事停止并删除；绝不在用户目录里反复起停/杀库。
- 之前教训：我并发验证 v2.5.1 的 `teldrive.exe` 与用户启动撞车 + 误判；真正根因是 GUI 无控制台启动 `pg_ctl` 弹控制台窗口、Go 输出管道被 postgres 继承导致 `pg_ctl` 永不返回。v2.6.0 已修（`internal/bundled/process_windows.go` 的 `CREATE_NO_WINDOW`；`startPostgres` 只在 `l.out` 是 `*os.File` 时才重定向；`waitPostgres` TCP 就绪等待）。这些 pg 相关代码在 v3 全部删除。
- 用户机器数据：`Downloads\teldrive-2-win64 (4)` 的 `pgdata` 创建于 2026-12-30 18:57（今天重新生成过）；(3) 的 pgdata 创建于 10-17（有旧数据）。迁移工具应能找到并导入（默认最新有数据的旧包，或让用户选）。
- Go 环境：`C:\Users\ptfm\sdk\go`；模块缓存 `C:\Users\ptfm\go\pkg\mod` 部分已下载；网络慢时用 `$env:GOPROXY="https://goproxy.cn,direct"; $env:GOSUMDB="off"`，缓存热后可用 `GOPROXY=off`；**不要把 go 输出管道给 `Select-Object -First`（会杀进程导致假失败/挂起），重定向到日志文件**。
- UI 构建：Node 在 `C:\Users\ptfm\.dsh\dsh-runtimes\dsh-primary-runtime\dependencies\node\bin\node.exe`；`ui` 下 `node node_modules/vite/bin/vite.js build`（约 50s，rolldown；产物含 .br）；tsc 用 `node node_modules/typescript/bin/tsc`；Playwright 用 Chrome Beta `C:\Program Files\Google\Chrome Beta\Application\chrome.exe`。Python 在 `...\dependencies\python\python.exe`（有 Pillow）。
- **PowerShell 5.1 编码坑**：不要用 PowerShell `Get-Content/Set-Content` 改 UTF-8 源码（会乱码）；用 read/edit/write 工具或 Python/Node 脚本。PowerShell 原生命令行 stderr 存在时 `$LASTEXITCODE` 可能显示非 0，要看真实输出。
- 用户跑的是 Windows 10/11；无 Edge/Chrome stable，仅 Chrome Beta；DSH 启动的 GUI 进程托盘 `Shell_NotifyIcon` 会 `Access is denied`（权限环境问题，不是用户桌面问题）；原生窗口自检用进程自身 `PrintWindow`（注意 DPI 感知，150% 缩放下物理 960x705）。v3 无 GUI 窗口，不再需要这些。
- Git/GitHub：`C:\Users\ptfm\.dsh\github.json` 现在是 v2 结构：`accounts[]`，每个 `keys[0].token`；用 `login -eq 'w32394045-dotcom'` 的 token 做 Basic 认证：`git -c "http.extraheader=Authorization: Basic $b64" push origin main`（`x-access-token:<token>`）；tag 推送触发 `.github/workflows/release.yml`（windows-latest，构建 UI+exe、下载 PG（v3 要删）、打包 zip、verify、发 release，约 10+ 分钟；release notes 取自 `.github/release-notes.md`，必须在打 tag 前写好）。GitHub 工具调用要同时传 `account="w32394045-dotcom"`、`apiKey="key1"`。
- 打包：`tools/make_bundle.py`（内置 README/使用说明文本，含配置模板）、`tools/make_zip.py`、`tools/verify_bundle.py`（当前强制要求 `teldrive-gui.exe` 且 >20MB，v3 要改掉；禁止真实密钥/运行数据/.bat）。`git status` 里有大量无关未跟踪文件/目录（`ci-lab*`、`nyaasi-onimai*` 等），**只 add 本任务的改动**；不要提交 `repro/`、`src/teldrive-2/tools/_*`。
- 发布前验证：本地可先用 `repro` 复制包 + `Start-Process`/`cmd /c start` 启动新 exe；确认无残留进程/端口；本地日志中文乱码只是 PowerShell 显示编码问题，文件本身 UTF-8。
- 不要声称未验证的事；每步 build/vet/test 实际跑并留证据。保存截图/日志路径写进 release notes/README 以便用户复核。

## 7. 已完成的旧事（不要回退）

- v2.5.1：修复 `ui/src/api/client.ts` 的 `Request` 请求头丢失（登录报 `request is invalid: Idempotency-Key: field required`），保留回归测试 `ui/e2e/core.spec.ts` "generated requests keep their contract headers"。
- v2.6.0：原生窗口 + GUI 启动器修复（已发布，CI run #8 success）。但用户决定不再保留 GUI，因此窗口代码将在 v3 被删除；底层 `teldrive.exe` 启动器（密钥、端口、打开浏览器）经验保留。
- 全部既有业务功能（登录保持、金库 AES-256-GCM+PBKDF2、备份加密/勾选/恢复确认、局域网申请制、WebDAV、端口不写死、WebDAV 挂载前置条件修复、五种语言、上传稳定性）必须继续存在并迁移到 SQLite 版。

## 8. 超级全面大改：额外审计发现与优化清单（2026-12-30 代码审计）

用户明确说"项目问题太多，要来一次超级整体的大型改"，以下为在去 PG/删 GUI 之外同时要解决的已知问题（按优先级；实现时逐条勾掉并补测试）。

### P0 正确性/数据/安全（v3 必须一起解决）
- **删除 GUI 后 `cmd/teldrive` 缺少 Desktop 桥**：`cmd/teldrive/launcher.go:111`、`main.go` 的 `app.New(..., app.Dependencies{Logger, Version, VaultKey})` 没有传 `Desktop: shellBridge{}`；此前只有 `teldrive-gui` 传了。删 GUI 后「保存到这台电脑」的文件夹选择、`/api/system/status` 的 `desktop` 标志会坏。v3 的 `teldrive.exe` 启动路径必须提供 `ChooseFolder` 原生文件夹选择（可用 `IFileOpenDialog` 或保留 `internal/desktop/folder_windows.go` 的 `ChooseFolder`），并让 `Desktop` 标志为 true。
- **开机自启指向旧 exe**：`internal/sysintegration/sysintegration.go` 的 `AutostartCommand()` 是 `"<当前exe>" --autostart`；`Autostart()` 只检查 Run 键值是否存在，不校验命令是否指向现有 exe。从 v2.6.0 升级/删掉 `teldrive-gui.exe` 后，Run 键会指向不存在的 gui，自启静默失效。v3 必须：启动时检测 Run 键命令与当前 `teldrive.exe --autostart` 不一致就自动改写/提示；`teldrive.exe --autostart` 要真静默启动（不弹黑窗、不开浏览器，只起服务）。
- **`teldrive.exe` 子系统形态需决策**：当前控制台子系统双击会弹黑窗；`-H=windowsgui` 则 CLI 子命令（run/check/version）需要 `AttachConsole(ATTACH_PARENT_PROCESS)` 才能输出。推荐单 exe 用 windowsgui + 对 `run/check/version` attach 父控制台 + 所有日志写固定数据目录的轮转日志；普通双击/自启完全无黑窗，浏览器自动打开。另需给用户一个退出服务的入口（网页设置里的「退出 Teldrive」按钮/桌面无托盘，或保留明确文档）。
- **Windows 防火墙从未处理**：全仓库没有 `netsh advfirewall`/Firewall 规则代码；局域网访问开关只改监听地址，Windows 防火墙可能拦截入站导致手机连不上。开启局域网访问时应自动检测/添加当前用户的入站规则（仅专用/本地网络、TCP 18787，或提示并用一次 UAC 修复），并给出诊断。WebDAV 映射走 loopback 不受影响，但局域网 WebDAV/伴侣页面受影响。
- **日志无轮转**：`internal/logging` 只写到传入 writer；旧 `postgres.log` 曾涨到 18MB。v3 在固定数据目录写带日期/大小轮转的日志（保留份数上限），错误必落盘；提供「导出诊断包」（版本、数据目录、端口、DB integrity、最近日志、WebDAV 前置条件/防火墙、任务状态），不要在界面上只给"失败"。
- **机密落盘保护**：config.toml 里有明文 signing-key/data-key（金库未开启时）；数据目录迁到 LOCALAPPDATA 后应对目录/文件设置仅当前用户 ACL；本地记住登录凭据/金库口令用 Windows DPAPI（CurrentUser）加密而不是明文；日志/错误信息对 token、Authorization、API key、密码做脱敏。
- **WebDAV 重定向器兼容性要全**：`internal/webdav` 仅 ~53KB（5 个文件），需确认实现完整支持 Windows WebClient 所需方法（OPTIONS/PROPFIND Depth/GET+Range/HEAD/PUT/MKCOL/DELETE/MOVE/COPY/**LOCK/UNLOCK**/PROPPATCH 或至少对 Explorer 写场景返回合理响应）、207 Multi-Status XML、路径编码/中文、大文件、并发写；挂载失败不要只报 "net use 失败"，要带原始输出和诊断。
- **WebDAV 挂载提权隔离**：现有 `Elevate()` 用 `Start-Process powershell -Verb RunAs` 只做注册表修复（好），但 `Mount()` 由服务进程执行 `net use`；若用户以管理员身份运行 teldrive.exe，映射建立在提权令牌里，资源管理器（普通令牌）看不到盘符——文档提示不要管理员运行，或检测提权并在普通令牌/ explorer 上下文创建映射；同时把修复逻辑做成幂等、校验生效后再挂载、UAC 被拒时清晰提示。
- **持久映射重连顺序**：`/persistent:yes` 的映射在登录时由 Explorer 尝试连接，早于 Teldrive 服务启动会失败/掉线；v3 启动后（服务就绪后）自动检查并重连之前记录的盘符，端口/API key 变更时先删除旧映射再用新值挂载。
- **schema/版本护栏**：`PRAGMA user_version`（或 migrations 表）记录 schema 版本；遇到比程序更新的数据库拒绝打开并提示升级程序；迁移前本地备份 + 失败回滚到备份副本；旧数据迁移前先备份源不改写。
- **备份上传不能依赖浏览器**：自动备份/上传由服务端任务队列调度（`internal/backup` + jobs），页面关闭、重启服务、重启电脑后计划仍生效；失败指数退避重试 + 状态/最后错误可见；报告上次成功时间；恢复前校验加密密码/内容完整性，恢复时继续拒绝覆盖进行中的上传（保留既有 `RestoreOverwrite` 保护）；本地 `backups/` 滚动保留（例如最近 N 份 + 升级前备份）。

### P1 性能/可靠性
- **上传管线审计**：`internal/uploads/service.go` 默认 `defaultPartSize = 512MB`，需确认上传/下载是否整块读进内存；若是，改流式/临时文件分块 + 内存上限。实现浏览器上传自动续传/重试/队列（关页面或重启后未完成会话可继续）、后台自动开始（选完文件即传）、进度/失败原因清晰；Telegram 分片并发、限流、退避、取消 context 传播、优雅关闭（等在途分片收尾）。
- **下载/流式传输**：Range、背压、读缓冲上限、context 取消、Telegram 客户端连接复用/池化已有（download-client-pool），复核内存与超时；大文件/慢客户端不能拖垮服务。
- **HTTP 服务器超时/限制**：`read/write-timeout = 1h` 对普通 API 过宽，按路由/流式上传下载拆分；加 panic recovery 中间件、请求体大小上限、请求 ID、健康检查；确保所有 goroutine 有 recover/退出路径，优雅关闭（HTTP → workers → DB checkpoint）。
- **任务队列**：SQLite `jobs` 表设计要带 lease/visibility timeout、attempt/max-retry、退避、取消、超时、幂等键、定期任务；启动时回收上次崩溃遗留的 running 任务；任务列表 API/UI 保持；避免所有 worker 轮询空转（条件变量/单 timer）。
- **SQLite 细节**：WAL checkpoint 策略（避免 WAL 无限增长）、`PRAGMA optimize`/定期 `integrity_check`、写事务串行化、批量插入、索引覆盖高频查询（文件列表、上传会话、任务、事件、分享 token、幂等键）；避免 N+1；大列表分页/游标；FTS5 搜索同步维护；备份不能只拷 `.db` 而漏 WAL（用 VACUUM INTO / 停写 checkpoint）。
- **事件/通知**：网页轮询为主（LAN 5s、status 30s、tasks 定时）；v3 添加上传/备份/任务完成与待批准设备的统一通知（Web UI badge/toast + 可选系统通知），事件表保留清理策略；避免高频轮询。
- **登录/会话**：refresh token 轮换与清理任务、设备/会话管理、退出所有会话；本地凭据文件与 SQLite 会话的一致性；端口固定/二次启动只开浏览器；LAN 设备令牌 SHA-256 保持。

### P2 体验/产品
- 网页成为唯一界面后要补回原原生窗口承担的信息：当前地址/局域网地址与二维码（Web 设置页已有地址展示则加 QR）、待批准设备提醒角标、服务状态；「退出 Teldrive」入口（如果进程后台无窗口）；数据目录路径显示 + 打开文件夹 + 切换/迁移数据目录 + 重置（强确认） + 导出/导入数据库文件；版本号/更新检查。
- 错误提示统一：API 错误 envelope 保持一致；系统端点现在混有中文硬编码提示（`internal/app/system.go` 等），统一走前端 i18n 或服务端返回 code + 参数；所有失败给出可操作下一步。
- 备份/恢复页面：显示定时计划、上次成功/下次执行、失败原因/重试按钮、内容勾选与密码强度说明、恢复前摘要与冲突选项。
- WebDAV/局域网页面：一键修复并重检、状态解释（WebClient/注册表/防火墙/盘符）、复制地址/二维码、已批准设备撤销；不要只显示技术报错。
- 上传体验：后台自动上传队列、断点续传、暂停/继续/取消/重试、失败列表、速度/剩余时间、选择文件夹递归上传、冲突策略（已有 ErrUnsupportedConflictPolicy 需补全）。
- 前端性能：`file-manager.tsx` 37KB、`pdf-reader.tsx` 46KB、备份设置 28KB 等大文件拆分；虚拟滚动长列表；路由级懒加载已有；移除 `@ts-ignore` 2 处、减少 `any` 35 处；统一 Query 缓存/失效；检查无障碍与移动端布局；保持五种语言 key 完整（`ui/tools/_i18n_used.mjs` 校验）。
- 搜索：FTS5 全文搜索 + 类型/日期/大小过滤、排序、增量索引；搜索大库性能测试。

### P3 工程/测试/发布
- **新增 CI（现在只有 release.yml）**：push/PR 跑 `go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...`、SQLite 集成测试、UI `tsc`/`vite build`/biome、bundle verify；Go module 缓存；离线/慢网络时 GOPROXY 策略；增加 SQLite 并发/断电恢复/迁移/备份往返/WebDAV 协议/上传续传测试；保留 `-race` 能在 Linux runner 跑的测试。
- **旧 Postgres 集成测试改造**：现有 `scripts/test-postgres.sh` / Podman harness 在 v3 换成 SQLite 内存/临时文件 harness，不依赖容器；`internal/testutil` 适配。
- **拆分超大文件**：`internal/jobs/upload_source.go` 39KB、`internal/api/handler_domains.go` 29KB、`internal/telegramstore/gotd.go` 29KB、`internal/app/backup.go` 25KB、`internal/authn/service.go` 25KB、`internal/backup/restore.go` 25KB、`internal/uploads/service.go` 23KB、`internal/app/app.go` 22KB、`internal/shares/service.go` 20KB、`internal/fileops/service.go` 20KB——按领域拆小文件/接口，降低维护成本。
- **清理死代码/配置**：删除 `internal/legacymigrate`（Postgres 迁移专用，保留到数据迁移完再删）、`internal/desktop` 窗口/托盘代码、`cmd/teldrive-gui`、config 中 `[database]` PostgreSQL 参数/`sqlc` pg 配置/旧 docs；`internal/localtelegram` 仅测试用则标注；移除 go.mod 中 pgx/river/goose 等依赖，保留 rsc.io/qr 仅给设置页 QR 用；`go mod tidy`。
- **文档/发布**：README、使用说明、release-notes 全面更新（单 exe、数据目录、SQLite、自动备份、WebDAV、迁移、无 GUI/无 PG）；`tools/verify_bundle.py` 不再强制 gui/pgsql，改为验证仅 teldrive.exe、无 pg 目录、无数据/密钥、大小阈值、版本号；Release 资产加 SHA256SUMS；可选代码签名/自更新留待用户决定；`使用说明` 中旧 GUI/PG 内容清除。
- **构建配置**：Makefile/justfile/CI 与 `go.mod` 一致；`CGO_ENABLED=0`；`-trimpath -ldflags "-s -w -H=windowsgui -X main.version=... -X main.commit=... -X main.date=..."`；确认 `teldrive.exe version` 在 GUI 子系统下能被控制台捕获输出（用 `teldrive.exe version` 的既有 CI 步骤会失败——CI 里改为 `teldrive.exe version > version.txt` 或提供 `--console`/attach 逻辑）。
- **发布前自测**：在 `repro/` 副本上真实跑：首次启动时间、数据目录在 LOCALAPPDATA、重启后保留、二次启动只开浏览器、备份自动上传到测试频道（或本地文件模拟）、恢复、WebDAV 挂载修复（从故障注册表状态起）、局域网手机申请批准、并发上传 8 路 + 浏览 + 搜索 + WebDAV + 任务、杀进程重启数据完整。

## 9. 交付形态：保留绿色包 + 新增 Setup 安装包（用户 2026-12-30 明确要求）

用户原话：不要再只做绿色免安装包；没签名导致每次打开 exe 都弹 SmartScreen，体验恶心。**保留绿色包（`teldrive-2-win64.zip`），同时必须出 Setup 安装包**。

- **为什么 Setup 能改善**：绿色 zip 从网上下载后带 Mark of the Web，解压出的 exe 每次运行都可能被 SmartScreen 拦；安装器只运行一次（未签名仍可能提示一次），安装出来的 `teldrive.exe` 是本地新文件、没有 MotW，之后从开始菜单/桌面快捷方式启动一般不再每次提示。**实话实说：未签名的 setup.exe 首次仍会被 SmartScreen 拦一次；彻底消除需要 Authenticode 代码签名证书（OV/EV 或 Azure Trusted Signing，需要购买并有对应凭据）。** 发布页必须写清：推荐下载 Setup；绿色包用户可右键 zip→属性→解除锁定（Unblock）再解压，可减少提示；同时提供 `SHA256SUMS`。工作流预留签名步骤（secrets 存在才执行 signtool），没有证书时不要声称已签名。
- **工具**：在 `release.yml` 的 windows-latest 上装 Inno Setup（`choco install innosetup -y`，ISCC 编译 `.iss`）或 NSIS/WiX；安装脚本放 `tools/installer/`（如 `teldrive.iss`），版本号/源目录/输出文件名参数化。产物：`dist/Teldrive-Setup-<version>.exe`，作为 release 资产上传。
- **安装布局与数据**：
  - 默认**按用户安装**（无需管理员）：`%LOCALAPPDATA%\Programs\Teldrive\`，只装 `teldrive.exe`（+许可证/卸载信息）；可提供“为所有用户安装”选项到 Program Files。
  - 固定数据目录 `%LOCALAPPDATA%\Teldrive\` 与绿色包、安装版**共用**；安装/升级/卸载默认都不碰它；卸载时可单独勾选“同时删除数据（不可恢复）”，默认不勾。
  - 稳定 AppId/GUID，新版安装器自动升级旧版并替换文件；绿色包和 Setup 两种发布物都用同一份新 `teldrive.exe`。
- **快捷方式/自启**：开始菜单（必选）+ 桌面快捷方式（可选勾选）；可选“开机自动启动”写入 HKCU Run 指向 `"<安装目录>\teldrive.exe" --autostart`（与设置页开关联动一致）。安装时清理旧的指向 `teldrive-gui.exe` 的 Run 值。
- **安装时处理运行中的程序**：换 exe 前必须优雅停止正在运行的 Teldrive（v3 用命名互斥量/本地 IPC/本地控制端点，见下节；不要靠 HTTP 端口探测或强杀），等待进程退出与数据库关闭后再替换文件；装完可选启动 Teldrive。绿色包覆盖时同样要保证已退出。
- **迁移旧绿色包**：安装器/首次启动检测旧包（`Downloads\teldrive-2-win64*`、旧 `data\pgdata`）并提示/自动导入一次；安装器不删除旧包，只提示可手动清理。
- **卸载**：删除程序文件、快捷方式、HKCU Run 值、本程序创建的 Windows 防火墙规则、WebDAV 持久映射与挂载凭据（token 已失效也应清映射）、证书/安装注册项；数据目录默认保留并告知位置。
- **CI 验证**：release.yml 里用静默安装参数跑一遍安装→启动→停止→升级→卸载（在 windows runner 上），验证文件/快捷方式/Run 键、数据保留、卸载清理；release notes/README/使用说明写明两个下载的区别与 SmartScreen 说明；所有资产加 `SHA256SUMS`。工作流目前只有 release.yml，新任务优先在本地/CI 至少实际产出一次 Setup 并验证。

## 10. 继续审计：又发现/补充的优化点（安装器之外）

- **单实例与进程控制**：删 GUI 后不能再用窗口/托盘；用 Windows 命名互斥量 `Local\Teldrive...`（配合本地 IPC，如命名管道/本地回环控制端点+token 或 HTTP 探测+端口文件）保证第二个实例只打开浏览器；同时给安装器/卸载器/网页“退出 Teldrive”一个**优雅停止**入口（停止接收请求 → 完成任务/回滚租约 → SQLite checkpoint/关闭），不要 `taskkill` 硬杀。监听系统关机/注销事件做 checkpoint（无控制台窗口也要处理）。
- **端口/启动竞态**：端口文件可能过期（旧版本 `data/port`、旧包残留）；启动绑定失败要重试/顺延并写对端口；浏览器应在服务 `/health/live` 就绪后才打开（异步等待，避免打开空白页/连接拒绝）；第二次启动只开浏览器。
- **数据落盘与磁盘管理**：上传临时文件放固定数据目录的 `tmp/`（不放系统临时目录），启动/定期清理孤儿临时文件；监控磁盘空间（WAL/备份/上传临时/Telegram 缓存），空间不足时给出明确错误而不是写坏数据库；备份保留策略与磁盘占用提示；WAL 大小上限/定期 checkpoint/truncate。
- **数据库静态加密/敏感数据**：SQLite 文件本体明文（含文件名等元数据）；系统层面用仅当前用户 ACL + 建议开启 BitLocker/DPAPI（记住的金库口令/本地登录凭据用 DPAPI Protect/Unprotect CurrentUser，不得明文）；cookies/token/API key 继续只存哈希或加密；评估是否需要 SQLCipher（cgo 会破坏 CGO_ENABLED=0，默认不做，文档说明威胁模型）。
- **搜索与中文**：FTS5 的 unicode61 对中文分词差；用 `trigram` tokenizer（支持中文子串/模糊匹配）或额外 LIKE 兜底；索引随文件增删改同步、重建命令、大库搜索性能测试；FTS 与 SQLite 主表一致性校验。
- **备份计划语义**：关机/睡眠/重启错过的计划怎么补跑（catch-up）；时区/夏令时；上次成功/下次执行/错误可见；Telegram 上传限流重试与退避、分片/大文件、备份去重/保留份数/频道清理；本地备份目录滚动保留；恢复前完整性校验（解密、SQLite integrity_check、schema 版本兼容）；升级时备份必须成功才迁移。
- **多用户/局域网安全**：登录/申请接口限流与退避（防暴力猜设备码/API key）；LAN 设备会话与 owner 会话绑定、撤销即时生效；WebDAV 仅 loopback 时也建议随机端口/凭据保护；跨站/Origin/CSRF 已有测试保留；系统端点中文错误统一 i18n；不要在任何响应/日志里泄露密钥/token。
- **WebDAV 服务端性能与正确性**：大目录 PROPFIND 流式生成 XML、分页/缓存；Range/条件请求（If-Match/If-None-Match/Last-Modified）；中文/空格/特殊字符路径编码；并发读写与 SQLite 写串行；Windows 资源管理器复制大量小文件的性能；错误映射；补标准客户端测试（curl、WebClient、rclone）。
- **前端与体验**：单一网页界面承担全部信息：当前地址/局域网地址+二维码（设置页）、待批准设备角标、备份/任务进度、错误详情与日志位置；设置页显示/打开/切换数据目录、重置强确认、导出/导入数据库；上传队列/失败重试/断点续传/速度/剩余时间；去掉硬编码后端中文，统一五语言 i18n；超大文件拆分和虚拟列表；移动端局域网申请页面体验；`@ts-ignore`/`any` 清理。
- **日志/诊断/隐私**：轮转 + 级别配置 + 所有错误落盘（不得静默吞错）；诊断包一键导出（脱敏后）包含版本、数据目录、端口/防火墙、DB integrity/user_version、WebDAV 前置条件、任务与最近日志；对路径/用户名/Token 脱敏。
- **依赖/代码清理**：随 PostgreSQL 移除 pgx/goose/river 等依赖（`go mod tidy` 后核对 go.sum）；删除 `internal/legacymigrate`（迁移完成且数据已导入后）、`cmd/teldrive-gui`、`desktop` 窗口/托盘/应用窗口代码、旧 `browser-profile`残留清理；`internal/localtelegram` 仅测试用途要注明；保留 `rsc.io/qr` 仅用于网页二维码（若改前端 QR 可移除）。
- **Windows 细节测试**：路径含空格/括号（现有 `teldrive-2-win64 (4)`）、中文用户名、长路径（上传临时/备份）；非 ASCII 配置文件；DPI/无控制台；离线/无网络启动；代理网络下 Telegram 登录与上传；Windows Defender/SmartScreen 对新 exe 的影响（减少陌生行为、提供 SHA256 与签名钩子）。
- **CI 与发布**：日常 push/PR CI（当前只有 release.yml）；release 产物 = `teldrive-2-win64.zip`（绿色包）+ `Teldrive-Setup-<version>.exe` + `SHA256SUMS`；CI 在 tag 前跑全量测试；release notes 说明两种包、迁移旧版、SmartScreen/签名现状；README/使用说明/verify_bundle 更新。

## 11. 用户体验与交互设计提案（v3 必须落地，不只是修 bug）

用户 2026-12-30 指出：之前只列了"修什么问题/优化什么"，没提**用户需要的交互体验**。网页现在是唯一界面（没有原生窗口/托盘），所有状态、提醒、设置入口都必须在网页里优雅完成。以下是交互提案与验收感受。

### 11.1 首次打开与登录（Onboarding）
- 双击/开始菜单启动后浏览器直接进入应用（等服务就绪再打开，不出现空白页/连接拒绝/报错弹窗；无黑窗、无"初始化数据库"过程）。
- 未登录时是友好的欢迎页：一句话说明"文件存在你的 Telegram，本地只有一个数据文件，无需安装数据库"；主按钮「用 Telegram 登录」；手机号/QR 码并重，QR 更显眼（手机扫一下最省事）；「API 密钥登录」收进"高级"折叠，避免普通用户误点后报"没有密钥"。
- 登录过程：发送验证码按钮带加载/倒计时/防重复点击；验证码粘贴自动填；2FA 密码步骤有说明；所有错误翻译成可理解的话（"验证码错误/已过期，重新发送"），保留"详情"展开给技术用户；默认勾选「保持登录」并说明"这是你自己的电脑，下次打开不用再登录"。
- 首次欢迎页/完成页显示数据保存位置（`%LOCALAPPDATA%\Teldrive`）与"打开数据文件夹"，让用户安心；旧版本数据发现时显示"发现旧版数据（日期、文件数），是否导入？"向导，带进度、成功摘要、跳过选项，不静默迁移。
- 登录成功直接进入「文件」，默认一切可用（自动建频道/默认设置），不强迫用户先逛设置。

### 11.2 信息架构与导航
- 侧边栏保留：文件 / 搜索 / 共享 / 任务 / 回收站 / 设置；顶栏：存储用量、上传队列入口、通知中心（待批准设备、备份结果、上传/任务失败、版本更新）、当前服务状态（运行中 · 本机地址）。
- 设置从当前十几个平级页面按"任务"分组，减少认知负担（全部保留只是重新分组）：**常规**（外观/语言/开机自启/数据目录/退出程序）、**网络与设备**（局域网访问与待批准设备/WebDAV 挂载/端口地址）、**备份与恢复**、**上传与下载**（并发/保存到这台电脑/冲突策略）、**账号与安全**（会话/API 密钥/用户与角色/金库）、**Telegram**（频道/机器人）。高级配置收进折叠区。
- 所有页面统一：加载用骨架屏而非空白/转圈；空状态有图标+一句解释+主操作按钮（"还没有文件 → 上传文件"）；出错有原因+重试按钮；破坏性操作二次确认并写清后果（"删除后可在回收站找回"）。
- 移动端/局域网申请页优先适配：待批准页有进度感（动画/轮询自动刷新）、被拒绝/被撤销的明确说明、重新申请按钮；批准后进入只读/正常使用视图并显示"正在通过 <电脑名> 访问"。

### 11.3 文件管理交互
- 拖拽文件到窗口任意位置即出现"松开上传到当前文件夹"遮罩；支持选文件/选文件夹递归上传；选完自动开始上传，不用再点一次确认。
- 上传队列（可收起，不阻塞浏览）：每个文件进度、速度、剩余时间、暂停/继续/取消/重试，全部暂停/重试/清除已完成；关闭页面或重启程序后未完成任务自动续传；断网显示"网络断开，恢复后自动继续"；失败项写明原因（网络/Telegram 限流/空间不足/冲突）并可一键重试；完成/失败有 toast + 通知中心记录。
- 冲突策略做成一目了然的对话框：保留两份（自动改名）/替换/跳过/全部应用；重名不偷偷覆盖（补齐现有未实现的 `ErrUnsupportedConflictPolicy`）。
- 文件区：列表/网格切换、排序、面包屑与前进后退、右键菜单 + 多选批量条（下载/移动/复制/删除/分享）；F2 重命名、Delete 删除、Ctrl+F 搜索、Ctrl+A 全选、Esc 关闭/取消；操作成功有轻提示，失败保留选择并说明；乐观更新但失败回滚。
- 搜索：顶部搜索框带实时结果/防抖，支持类型/日期/大小/范围过滤与排序，中文子串搜索可用（FTS5 trigram），结果高亮，无结果给建议；记住最近搜索。
- 分享：分享面板显示链接、复制按钮、有效期/权限一目了然；创建成功直接展示可复制的链接；可管理已创建分享（查看/撤销/过期时间）；对方打开 share 页是简洁的只读下载视图，不暴露后台界面。
- 回收站：可恢复/永久删除，显示占用；批量操作。

### 11.4 WebDAV 挂载体验（重点）
- 用"把网盘挂成资源管理器里的一个盘"这种用户语言，而不是 WebClient/重定向器术语；页面一张卡片：当前状态（未挂载/已挂载到 Z: 盘/需要修复）、主按钮「一键挂载」、次按钮「断开挂载」「打开盘符」。
- 点击后自动完成前置检查/UAC 修复/挂载，全程显示步骤进度（"检查 Windows 设置 → 修复（需要一次管理员确认）→ 挂载到 Z: → 完成"）；UAC 弹窗前先用一句话解释为什么需要管理员；拒绝/取消后给可操作提示，不反复弹；挂载成功显示盘符和资源管理器路径，并自动在启动后重连、掉线一键重挂。
- 失败时显示人话 + "查看诊断"展开原始 `net use`/服务/注册表状态 + "复制诊断信息"；页面上提供"重新检查前置条件"按钮；不要把技术报错直接抛在角落。
- 明确提示"不要用管理员身份运行 Teldrive，否则资源管理器看不到映射盘"（或在程序内处理提升令牌问题）。

### 11.5 局域网伴侣访问体验
- 设置→局域网页面：总开关 + 简洁说明（"同一 Wi-Fi 下的手机/平板可以申请访问，你批准后它才能看到文件"）；开启后显示大二维码 + 可复制地址；开关变化立即生效或显示"正在重启服务…"进度，不要求用户手动重启还看不懂。
- 待批准设备在页面顶部红色/黄色角标 + 全局通知中心 + 浏览器通知（可选），列表直接显示设备名/IP/时间 + 「批准/拒绝」按钮；批准/拒绝即时生效并 toast；已批准设备可随时撤销。无人待批准时显示步骤引导（1 手机扫码 2 电脑批准 3 开始使用）。
- 手机端页面极简：申请中动画/文案（"等待电脑端批准…"）、被拒绝/撤销原因、自动检测状态变化；不暴露登录/设置入口。
- 开启局域网时如防火墙未放行，直接提示并可一键修复（结合 P0 防火墙）。

### 11.6 备份与恢复体验
- 页面文案用"自动备份到 Telegram 频道"；开关 + 简单的频率选择（每 6 小时/每天/每周/自定义，隐藏 cron 语法）；勾选备份内容时每项配解释（如"加密密钥：不备份则换机恢复后文件无法解密"）；密码可空但显示强度与"忘记密码无法恢复"警告。
- 状态卡片：上次备份时间/大小/成功与否、下次执行时间、进行中进度条、"立即备份"按钮、失败原因+重试；快照列表支持查看内容摘要（日期、用户数、文件数、是否加密）、下载/恢复。
- 恢复向导：选择快照 → 输入密码（如有）→ 预览将恢复的内容与数量 → 选择覆盖/合并并用一句话说明差别 → 输入确认 → 进度 → 结果摘要（恢复前自动本地备份一份）；任何失败都不破坏现有数据。
- 本地备份区：显示数据文件位置、本地滚动备份列表、一键导出数据库文件、"打开备份文件夹"。

### 11.7 设置、数据与退出（因为不再有窗口/托盘）
- 顶栏/菜单里明确「退出 Teldrive」：点击后提示"服务将停止，正在进行的上传会保存断点"，优雅停止并显示已退出页面（或关闭提示）；再次双击/点快捷方式重启。
- 设置→常规增加「数据与存储」：数据目录路径 + 打开文件夹 + 更改位置（迁移向导：复制→校验→切换→保留旧备份）、导出/导入数据库、重置（强确认 + 自动先备份 + 输入确认文字）、清理缓存/旧备份、磁盘占用。
- 常规里显示版本、端口、开机自启开关（并显示实际状态：已启用/命令失效可一键修复）；「复制诊断信息/导出诊断包」按钮。
- 外观/语言切换即时生效并记忆；五语言翻译自然、无硬编码中文；时间显示本地化（今天/昨天/具体时间）、文件大小人性化；键盘可操作、焦点可见、对比度达标、尊重减少动效。

### 11.8 错误与反馈原则
- 所有用户可见错误：人话原因 + 下一步行动 + （可选）"详情/日志"展开 + 复制诊断信息；禁止只显示"失败"或裸异常。
- 统一的 Toast（成功轻提示、失败带操作）、通知中心保留历史（备份、上传失败、待批准设备、版本）；加载骨架屏、按钮 pending 态、表单内联校验、危险操作红色且需确认。
- 一致性：同一功能不在多处显示矛盾状态；设置改动后立即反映到顶栏/状态卡片；重启/重连后状态自愈。
- 可用性验收：请用户按"首次打开→登录→上传→搜索→分享→WebDAV 挂载→手机申请批准→备份→恢复→重启→升级安装"完整走一遍，记录卡点；每个关键流程配 Playwright E2E（真实服务 + 模拟 Telegram 后端/文件系统模拟器）。


## 12. 实施进度日志（2026-12-30，上下文压缩时先读这里）

### 已完成（代码可编译：go build ./cmd/... ./internal/... 通过）
- **SQLite schema/迁移**：`db/sqlite/migrations/0001_schema.sql`（全部表+索引，含新增 `jobs`/`job_queues`/`periodic_jobs`）与 `0002_triggers.sql`（把 PG 的 user_events 触发器改写为 SQLite 触发器；`td_now()`/`td_uuid()` 为 Go 注册函数）。包 `db/sqlite` 用 embed 暴露 Files。
- **SQLite 查询**：`db/sqlite/queries/*.sql`（sqlite 方言，176 个查询中的大部分；用 `td_now()`、`td_similarity`、`td_regexp`、`sqlc.slice`、CASE 聚合代替 FILTER、递归 CTE）。不可被 sqlc 解析的查询（递归 CTE+UPDATE、LEFT JOIN 递归、ListFilesAdvanced 动态分类）在 `internal/db/sqlcgen/manual.go`（手写伴随文件，named 参数）、advisory locks 在 `locks_manual.go`、枚举别名在 `enums_alias.go`。**重新生成**：`C:\Users\ptfm\go\bin\sqlc.exe generate`（sqlc.yaml：engine sqlite，pgtype overrides）后需删除生成文件里的 `"github.com/jackc/pgtype"` 伪 import（可跑 `scripts/clean_imports.py`，但它会误删 api/support.go 的 pgtype import，注意补回）。
- **驱动/连接池**：`internal/database/database.go` 重写：包 `modernc.org/sqlite`（纯 Go v1.64.0）+ 包装 driver 把 time.Time 参数格式化为定宽 UTC `2006-01-02 15:04:05.000000000+00:00`（pgtype.Timestamptz 可读、可按文本排序）；注册 `td_now/td_now_plus/td_uuid/td_similarity/td_regexp/td_b64decode`；`Pool`=单写(sql.DB MaxOpenConns=1, `_txlock=immediate`, WAL)+读池(query_only)；`Pool`/`Tx`/`Conn` 同时实现 sqlc DBTX 与 pgx 风格方法（Exec/Query/QueryRow/Commit(ctx)/Rollback(ctx)/BeginTx(ctx,TxOptions)）；`IsUniqueViolation`、`Backup`(VACUUM INTO)、`Checkpoint`、`IntegrityCheck`、`Migrate`（schema_migrations 表、升级前备份 backups/pre-migrate-vN-*.db、事务化、ErrSchemaTooNew 拒绝新库）。`tddb.ErrNoRows = sql.ErrNoRows`。
- **全部包的 pgx→tddb 迁移**：*pgxpool.Pool→*tddb.Pool、pgx.Tx→*tddb.Tx、WithTx(tx)→sqlcgen.New(tx)。涉及 authn/bots/catalog/channels/shares/uploads/fileops/transfer/webdav/backup/events/api/app/jobs/telegramstore/botgateway 等；`internal/legacymigrate`、`internal/testutil/postgres`、`internal/tools/patchsqlc` 已删除。
- **类型适配模式**：sqlc sqlite 对聚合/参数常生成 `interface{}`（可直接接收 pgtype/bool 等实参）；需要整型结果处用 `dbtypes.Int64/Int32/Float64/String/Bool`（`internal/dbtypes/scan.go`）；int32 字段（PartNo 等）在调用处转 int64/int32；`dbtypes/enums.go` 是从旧 models 抽出的枚举；sqlcgen 里 `enums_alias.go` 提供同名别名常量。
- **批量操作去 jsonb_to_recordset**：bots.InsertPending→逐条 InsertPendingBot（ErrNoRows=冲突跳过）；channels.Sync→UpsertDiscoveredChannel；catalog.bulkMove→逐条 MoveFileWithName；catalog.UpdatePartSizesMany→逐条 UpdateFilePartSizes；fileops.copy→逐条 InsertCopiedFile/InsertCopiedFilePart；jobs.cleanup→逐条 DeleteUploadPartForCleanup；shares Update 的 permission 用 `NULLIF(?, '')` 表示未提供；ListFilesAdvanced 手写版Categories 为空=不过滤。
- **事件**：`internal/events/listener.go` 重写为 500ms 轮询 user_event_stream_state（新增查询 ListEventStreamStates）→ hub.Notify；service.go 适配新参数（EventTypesEmpty/EventLimit int64/CursorExists int64）。
- **备份恢复**：`internal/backup/restore.go` SQL 改为 SQLite（? 占位、td_now、plain enum、CAST(id AS TEXT)、逐行 execBatches、去掉 QualifiedName/enum cast）。
- **任务队列（替换 River）**：新 `internal/jobs/queue.go` + 重写 runtime.go/api.go/management.go：`jobs` 表（state: available/retryable/running/completed/discarded/cancelled；args/errors/tags/metadata/output/progress/lease/periodic_id），`job_queues`(暂停)，`periodic_jobs`(cron/@every + next_run_at)；Runtime.Start 恢复中断任务、seed 默认定期任务、每队列 worker goroutine（maintenance×2、uploads×2、default×1）、500ms 调度器；执行用 `Task[T]`/`WorkerDefaults[T]`/`InsertOpts`/`recordOutput`/`jobExecution`（InsertMany、JobUpdate 写 output+progress）代替 river 类型；重试指数退避、discard、取消(running 任务 cancel_requested+ctx cancel)、panic recover、Stop 时把 running 归还 available；cron 五字段解析器+时区+time/tzdata；构造器保持旧签名（encryptor 参数改为 any，忽略）。
- **app.go**：New 里 datadir.Set(cfg.DataDir)→SQLite Open→Migrate(backups 目录)→其余服务照旧；去掉 legacy PG migrate / ConfigureSchema；jobs 构造 schema 传 "main"；vault 不再存/读 database URL；desktopStore 与 vault store 用 datadir.Dir()。
- **固定数据目录**：新 `internal/datadir`（override>env TELDRIVE_DATA_DIR>%LOCALAPPDATA%\Teldrive（非 Windows ~/.teldrive））；config.Config 新增 `DataDir`（koanf `data-dir`，Default() 自动填默认）；database.Config 改为 Path/MaxReaders/BusyTimeout（koanf 标签）；backup.dataDir()/webdav.DataDir() 优先 datadir.Explicit()。
- **打包/启动**：删除 `cmd/teldrive-gui`；`internal/desktop` 只留 ChooseFolder(文件夹选择)、CopyToClipboard(新 clipboard_windows.go/other)、settings(gui.json)、winapi_windows.go；删除窗口/托盘/图标/qr/text；`internal/bundled` 重写为 v3（Layout{Root,DataDir,ConfigPath}、DefaultConfigTemplate、EnsureConfig 从 exe 目录/cwd 的旧 config.toml 复制一次、EnsureKeys、Launcher{SetHTTPAddress/RunningAddress/SelectAddress/ServerURL/OpenBrowserWhenReady}、OpenBrowser；port.go 保留）；`internal/logging/rotate.go` 新增 RotatingFile(10MB×5)；`cmd/teldrive/launcher.go` 重写：任位置运行→datadir→建 logs/backups/tmp→EnsureConfig→EnsureKeys→load config→datadir.Set→UnlockVault→轮转日志→RunningAddress（二次启动只开浏览器 / --autostart 静默）→SelectAddress→app.New(Desktop: shellBridge{})→OpenBrowserWhenReady→Run；`--autostart` 仍 minimizeConsoleWindow。main.go 默认命令不再要求“在 bundle 内”；run/check 前 ensureDataDirForCLI 并传 shellBridge；`pauseWhenDoubleClicked` 改为读 1 字节。
- **测试**：新 `internal/database/database_test.go`（迁移幂等/快照独立可开/拒新 schema/触发器事件/唯一冲突/td_similarity+td_regexp）已通过（`go test ./internal/database` ok）。

### 还没做 / 下一步（按顺序）
1. **清理旧测试**：大量 `*_test.go` 仍引用 pgx/river/已删符号（`go vet ./...`/`go test ./...` 会挂）：删除/改写 PG 集成测试(testutil/postgres、*_integration_test.go 里 build tag 的也引用旧 API)，保留并修复单元测试（jobs runtime_test、bundled_test、port_test、events listener_test、secureblob 等）。目标 `go test -count=1 -short ./...` 全绿 + 新 SQLite 集成/并发测试。
2. **真机冒烟**：`go build -o repro\teldrive.exe ./cmd/teldrive`；设 `TELDRIVE_DATA_DIR` 到临时目录 + 旧 config.toml 副本启动，检查 /health/live、页面、登录（mock/真实）、数据库文件创建在数据目录、重启保留；查 `cfg` 对旧 config 的 [database] 未知键兼容性（如报错需在 loader 忽略或迁移时剥离）。
3. **备份自动上传**：确认 backup.Service 目前只生成 index 快照并上传 Telegram（旧行为）——按用户要求“开了数据库备份就自动上传”→ 确保调度走 SyncBackupPeriodicJob（已有）且实际是 SQLite 整库快照（可用 Pool.Backup + 备份加密/勾选逻辑）上传；保存设置后重启仍生效；本地滚动备份；恢复向导/接口适配；验证。
4. **WebDAV 挂载加固**（尚未动）：见 §0.6/§8：检查→修复（UAC 幂等）→验证→挂载、非管理员上下文、持久化重连、端口变化重建、诊断；WebDAV 服务端大文件/中文/LOCK 测试。
5. **旧 PG 数据导入器**（未写）：在启动时（数据目录无 teldrive.db 且发现 exe 同目录/旧包 data/pgdata 或 %LOCALAPPDATA% 标记）只读连接 PG（pgx 仍在 go.mod 里，可继续用 pgx/v5 连接旧库）导出→写入 SQLite→行数校验；原目录不动。注意用户机器 `C:\Users\ptfm\Downloads\teldrive-2-win64 (4)\teldrive-2-win64\data\pgdata`（v2.6.0 今天是新空库）与 (3)（10-17 有 65MB 旧数据）——默认必须导入最新/自动发现，代码暂按“最新有数据”挑选。go.mod tidy 已把 pgx 等删除的话导入器要重新引入 pgx（仅此包使用）。
6. **防火墙/开机自启迁移/诊断/退出入口/DPAPI/单实例**等 §8/§10 项。
7. **前端 UX**（§11）：onboarding、通知中心、设置分组、数据目录/退出、上传队列续传、i18n；尚未动 UI。
8. **打包/CI**：tools/make_bundle.py、verify_bundle.py、release.yml 仍按 v2（要 gui exe、pgsql、旧 README）——需重写为：只打 teldrive.exe（无 pgsql、无 config.toml 也可——v3 首启自动生成）、Inno Setup `tools/installer/teldrive.iss` 产出 `Teldrive-Setup-<ver>.exe`、SHA256SUMS、release notes 写明两个包和 SmartScreen；日常 CI 工作流；发布 v3.0.0（tag 触发）。当前 go.mod 里 river/pgx 等依赖经 tidy 可能已被移除（仅 secureblob/cipher.go 还留 Encrypt/Decrypt 方法但无 river import）；`go mod tidy` 后 go.sum 正常。
9. 其它：`internal/app/app.go` 里 `database.Migrate` 之后可考虑 quick integrity check；`config.Database` 旧 config 的 [database] 旧键兼容性待实测。


### 12.1 追加进度（2026-12-30 21:17，已提交 3719e76 并推送 main + tag v3.0.0）
- **备份自动上传**：`internal/app/backup.go` PUT 设置时若 `Enabled` 由 false→true，Schedule 同步后立即 `InsertBackup` 排队首份快照；之后由 `periodic_jobs` 的 `@every <interval>` 调度 `BackupWorker` → `backup.Service.Create`（逻辑索引：用户/频道/文件/分片/分享 + 可选密钥，可选 Seal 密码加密）上传 Telegram 备份频道。`internal/backup/restore.go` 已 SQLite 化。
- **WebDAV 挂载**（`internal/sysintegration/sysintegration.go`）：`Mount` 先拒绝管理员令牌（`processElevated`/IsUserAnAdmin）、清理本机 Teldrive 旧映射（127.0.0.1+webdav 且端口/盘符不同）、跳过被占盘符、用 `webdavUNC(url)`→`\\127.0.0.1@端口\path`、`net use drive target /user:mount secret /persistent:yes`，失败带完整 net 输出；`Unmount` 把“找不到网络连接/not found/2250”视为已卸载；`FixCommand` 在注册表写入后 `Stop-Service WebClient -Force; Start-Service WebClient` 让设置生效；`Autostart()` 发现 Run 值不等于当前命令（如旧 teldrive-gui.exe）时 `Enabled=false` + Detail 提示重新开启修复。`internal/app/system.go` 新增 `reconnectMount`，`app.Serve` 启动后异步调用（读取 `webdav.ConfigStore.MountCredentials` 的 secret/drive，要求 Enabled 且前置条件 Ready）。测试已更新（UNC、stale autostart、unmount 语义）。
- **旧 PG 数据导入器**：新 `internal/pgimport/pgimport.go`。`DiscoverLegacyBundles(exeDir)` 扫 exeDir/上一级/兄弟 teldrive-2-win64 及 ~/Downloads、Desktop、Documents 下 `teldrive-2-win64*`/`teldrive-portable*`（要求 config.toml+pgsql/bin/pg_ctl.exe+data/pgdata）；`ChooseLegacySource` 对每个未运行候选复制 pgdata 到 dataDir/tmp/legacy-probe-*、随机端口启动临时 PG 副本、查 users 数，选第一个 >0 的最新源；`MaybeAutoImport`（dataDir/legacy-import.json 不存在且 SQLite users=0 时）：对源再复制启动→pgx 读 teldrive（或 public）schema 14 张表→单事务（PRAGMA defer_foreign_keys=ON）逐行写入→逐表 count 校验→停止删除临时目录→写 legacy-import.json（Source/ImportedAt/Counts）。`startTempPG` 必须把 pg_ctl stdout/stderr 重定向到文件而不是管道（否则 postgres 子进程继承管道导致 Run 永久挂起——这就是首次测试卡 120s 的根因，已修复并验证）。旧 cluster 仍运行（postmasterAlive 用 tasklist）则跳过且不写 marker（下次重试）。launcher 顺序：Discover→若 dataDir 无 config.toml 则 ChooseLegacySource→configCandidates 把该源 config.toml 放首位（保证 data-key 与被导入的加密会话同源）→EnsureConfig→EnsureKeys→load→UnlockVault→logger→RunningAddress→SelectAddress→MaybeAutoImport→app.New。
  - 实测：本机 Downloads (4) 在运行→skipped；(3)/(2) 的旧库 users=0（source_empty）→未真正导入数据行，只验证了流程/副本启动/计数；真实有数据的旧库导入路径未获真实数据验证（逻辑按 14 表列清单与 pgx Values() 值归一化实现，列名与 SQLite schema 对齐）。
- **去依赖**：`go mod tidy` 后 go.mod 只剩 `jackc/pgx/v5`（仅 pgtype 类型 + pgimport 连接旧库）与 `modernc.org/sqlite`；river/riverpro/goose 已移除。删除 `db/migrations`（旧 PG SQL/goose）、`internal/testutil/postgres` 及 38 个依赖它的旧集成测试文件、旧 `cmd/teldrive/launcher_test.go`、`internal/bundled/bundled_test.go`；重写 `internal/config/config_test.go`（默认数据目录/校验/文件+环境变量/旧 [database] 键容忍）、`internal/app/vault_test.go` 去掉 Database.URL。`go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` 全部通过（34 ok）。
- **打包/发布**：`tools/make_bundle.py` 重写（v3：只需已构建的 teldrive.exe；清掉残留 gui/pg/config/脚本/数据；写 使用说明.txt；--public 兼容但无密钥）；`tools/verify_bundle.py` 重写（仅允许 teldrive.exe+使用说明.txt，禁止 gui/pg/config/data/log/脚本，exe>20MB）；新 `tools/installer/teldrive.iss`（Inno Setup：AppId {8F0C2D7B-5E3B-4B4E-9E29-7C3F6B7D9A11}，按用户装 {localappdata}\Programs\Teldrive，PrivilegesRequired=lowest，CloseApplications=yes，开始菜单+可选桌面图标+可选 Run 自启(写 HKCU Run Teldrive → "{app}\teldrive.exe" --autostart, uninsdeletevalue)，[Code] 若未勾自启但旧 Run 指向 teldrive-gui.exe 则改写为当前 exe；卸载时 MsgBox 才 DelTree {localappdata}\Teldrive）；`.github/workflows/release.yml` 重写（build UI→go build/vet/test→build teldrive.exe→make_bundle/zip/verify→装 Inno（自动查找 ISCC.exe，choco install innosetup）→ISCC /DVersion /DSourceExe /DOutputDir→生成 dist/SHA256SUMS→上传 artifacts→tag 时 gh release create/upload zip+setup+SHA256SUMS）；新增 `.github/workflows/ci.yml`（push main/PR：bun build UI、gofmt 检查、go build、go vet、go test -short）。README.md 与 .github/release-notes.md 已按 v3 重写。
- **本地打包验证**：`go build -trimpath -ldflags "-s -w -X main.version=v3.0.0 ..."` → `dist/teldrive-2-win64/teldrive.exe` 75.6MB；make_bundle→zip 25.9MB（比 v2 的 91MB 小很多）；verify_bundle 通过（3 entries: exe+使用说明+目录项）。本地无 Inno Setup（下载安装失败），Setup 编译交给 CI（run #9）。
- **真机冒烟（本地 exe）**：空数据目录 TELDRIVE_DATA_DIR+HTTP=127.0.0.1:18797 启动 0.x 秒 /health/live 200，创建 config.toml/port/teldrive.db(-wal/-shm)/logs/backups/tmp，日志 database.migrated v1,v2 一次；第二次 --autostart 直接退出且只有一个进程；强杀后重启 database.ready schema_version=2 无重复迁移、db 文件 mtime 不变；旧 v2.6 风格 config.toml（含 [database] url/schema 等旧键）被复制到数据目录并成功加载启动（health 200）。未做真实 Telegram 登录/上传/备份上传到频道的端到端验证（本机无可用测试账号/频道授权）。
- **CI 状态（21:17 推送后）**：run #9 release-windows v3.0.0（id 52757980578）与 run #1 ci main（id 52757973816）in_progress。后续会话先查这两个 run 结果；若失败看 job 日志（github-actions action=jobs/logs, account=w32394045-dotcom apiKey=key1）。
- **未完成/后续**：前端 UX 改版（§11，本轮 UI 未改）；防火墙规则/退出按钮/DPAPI/诊断包/单实例互斥（目前靠端口探测）；WebDAV 真机挂载端到端测试（代码+单测已改，未实际 net use 到用户 Explorer）；旧设置 JSON（backup.json/webdav.json/vault/lan/desktop gui.json）不自动搬移；历史 git 脏文件（ci-lab、nyaasi、plugins、tools/_*、tools 下大量旧日志/截图/脚本）未清理；本地 dist/ 未提交（发布由 CI 生成）。


### 12.2 追加（21:26）：CI 首轮结果、slice 生成 Bug 修复、重新打标签
- CI 首轮：release run **#9 success**（UI→build/vet/test→exe→bundle/zip/verify→Inno Setup 安装/编译→SHA256SUMS→artifacts→GitHub Release 全通过，tag v3.0.0@3719e76）。ci run #1 失败于 "Go format check"：本地 PowerShell5 用 `'\\db\\sqlcgen\\'` 过滤生成文件通过，但 runner 上 gofmt 输出的路径分隔符/未格式化生成文件导致 `gofmt -l` 非空；修复：本地 `gofmt -w internal/db/sqlcgen`（已提交格式化后的生成文件）+ ci.yml 改为 `ForEach-Object { $_ -replace '\\','/' } | Where-Object { $_ -notmatch 'db/sqlcgen/' }`。
- **sqlc SQLite slice 生成 Bug（由新集成测试 TestCoreQueriesAgainstSQLite 发现）**：当 `sqlc.slice` 之后还有其它参数时生成代码的 `?N` 编号在切片展开后错位（空切片直接 missing named argument "5"）；同一 slice 在一条 SQL 出现两次时生成代码只替换一次、第二个 `/*SLICE*/?` 残留。受影响：ListUserEventsAfter（EventLimit 在后）、DeleteFileCatalogRowsByIDs、LoadFileSubtrees（UserID 在后/重复）、ListReferencedMessageIDs（两次 slice）。处理：这四个查询移入 `internal/db/sqlcgen/manual.go` 手写（named 参数、动态 IN 占位；ListUserEventsAfter 参数结构体保留 UserID/AfterID/EventTypesEmpty/EventTypes/EventLimit；LoadFileSubtreesRow Kind/Status 为 string、Depth int64 以匹配调用方）。重新生成 sqlc 后务必检查 `grep SLICE internal/db/sqlcgen/*.sql.go` 每个查询只有一个 marker 且生成函数在 slice 之后没有 append。
- 新增 `internal/database/queries_test.go`（TestCoreQueriesAgainstSQLite）：真实 SQLite 上跑真实 sqlcgen：用户/频道、文件树插入、ListFiles/ListFilesAdvanced（drive/folder scope、category、search、name sort）、ListFileParentPaths（手写递归 BFS 路径 /docs、/docs/sub 断言）、Ancestors/Subtree/LoadFileSubtree、Trash/Restore/Revoke 子树（手写 CTE+UPDATE）、CreateFileShare/FileAccessGrant、ResolveFileAccessMany（owner edit/共享 read）、GetDriveStatistics/GetStorageDashboardTotals/CategoryStatistics/ListStorageGrowth(30)/ListUploadDailyStatistics(7)、CreateUploadSession/FindResumableUploadSessions/Claim+MarkUploadPartStored/GetStoredUploadPartSummary、ListSessions、Create/List/GetActiveAPIKeyByHash、ListUserEventsAfter（无过滤/过滤 file.trashed）、GetUserEventCursorState。全部通过；`go vet`、`go test -short ./...`（34 ok）通过。
- 已将修复提交 `bb94271` 推 main，并把 tag **v3.0.0 强制移到 bb94271** → 触发 release run #10（52759543896，queued）与 ci run #2（52759536306，in_progress）；等待二者结果，run #10 成功后发布资产（zip、Teldrive-Setup-3.0.0.exe、SHA256SUMS）即来自修复后的提交。后续只需再 push main 上的文档提交（skill）即可。


### 12.3 追加（22:00 用户反馈）：Telegram 登录 PHONE_PASSWORD_FLOOD 的 UX 修复 → v3.0.1
- 用户截图：点击发送验证码时 Telegram 返回 `rpc error code 406: PHONE_PASSWORD_FLOOD`（验证码/密码尝试过于频繁），后端当作未知错误返回 500 internal_error，前端 toast “Teldrive 發生伺服器錯誤”。这是 Telegram 的临时风控，不是本机故障。
- 修复：`internal/authn/telegram_gateway.go` 新增 `ErrLoginRateLimited` 与 `LoginRateLimitError{RetryAfter, Detail}`（Unwrap 支持 errors.Is）；`internal/logingateway/gotd.go` 新增 `normalizeTelegramLoginError`：识别 `PHONE_PASSWORD_FLOOD`（无等待秒数）与 `FLOOD_WAIT_<n>`（RetryAfter=n 秒），在 Start/StartQR/PollQR/VerifyCode/VerifyPassword 的错误包裹处统一归一化。`internal/api/support.go`：`Problem` 增 `RetryAfter int`，ErrorHandler 写 `Retry-After` 头；mapServiceError 把 ErrLoginRateLimited→429 `login_rate_limited`，`ErrCodeInvalid`→422 `telegram_code_invalid`（独立 code），ErrPasswordInvalid 保持 401 `telegram_password_invalid`。
- 前端：`ui/src/api/errors.ts` 的 `userMessage` 优先按 code 判断：`login_rate_limited`（有 Retry-After 秒数则换算分钟并提示等待 N 分钟，否则提示等待几分钟且不要反复点击）、`telegram_code_invalid`、`telegram_password_invalid`（复用已有翻译 "That password was not accepted. Try again."）。`ui/src/i18n/messages/{zh-CN,zh-TW,ja,ko}.json` 新增 3 条翻译（en 使用 key 本身）。
- 测试：`internal/logingateway/errors_test.go`（406/420→限流、RetryAfter=125s、无关错误不变）、`internal/api/login_errors_test.go`（429+Retry-After 头/body code、无 hint 仍 429、验证码错→422 telegram_code_invalid、密码错→401）。`go test ./internal/logingateway ./internal/api ./internal/authn` 通过；`tsc --noEmit` 通过。
- 发布：更新 `.github/release-notes.md` 为 v3.0.1（顶部写明登录限流修复与等待建议），提交并打 tag **v3.0.1** 触发 release（CI 会先重建 UI，再打 exe/Setup/SHA256SUMS 并发布）；用户需等 release run 成功后再下载 v3.0.1。v3.0.0 资产仍是可用的完整版本（仅缺此登录错误提示）。

### 12.4 v3.0.1 发布终态与交接（2026-12-31 17:42 核对）

- **确认结果（GitHub API 实际查询）**：Release `v3.0.1` 已发布且非 draft/prerelease；资产名与大小：`SHA256SUMS` 180 B、`teldrive-2-win64.zip` 27,255,630 B、`Teldrive-Setup-3.0.1.exe` 20,987,829 B；资产 digest 记录 zip=`sha256:462cc370…`、Setup=`sha256:65dc0eaaf…`（完整值在 GitHub Release/资产 API）。Actions：`release-windows` run #11（id 52766898081，tag v3.0.1）success；`ci` run #5（id 52766891560，main `7404dc4`）success。
- **git 状态**：main 最新 `7404dc4 fix(auth): friendly Telegram login rate-limit handling (PHONE_PASSWORD_FLOOD)`，tag `v3.0.1` 指向它；tag `v3.0.0` 指向 `bb94271`；此前 `0082940`（skill 文档）、`974dd8b`（ci gofmt advisory）、`bb94271`（sqlc.slice 修复 + SQLite 查询集成测试）均已在 main。工作区中任务文件无未提交修改（只余无关 untracked 文件）。本轮 2026-12-31 仅更新了 `.dsh/skills/teldrive-v3-migration/SKILL.md`（尚未 git commit/push，属文档改动；如需同步 main 可只 add 该文件后 commit+push）。
- **本地构建/测试事实（供后续回归基线）**：`go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...`（34 包 ok）在登录修复后全过；`node node_modules/typescript/bin/tsc --noEmit -p tsconfig.json` 通过；`node node_modules/vite/bin/vite.js build` 本地构建成功（ui/dist 未入库，由 CI 重新构建）；`gofmt -l internal cmd` 已格式化 sqlcgen 生成物，CI 仍把 gofmt 设为 advisory（Windows CRLF 假阳性）。
- **需记住的用户体验/产品要求**：用户明确把交互体验放第一位——删除 GUI 后所有状态、提醒、设置必须在网页里优雅完成；不再只列“修什么 bug”，要落地 onboarding、通知中心、设置分组、网页退出/数据管理、上传续传等 §11 清单。用户希望直接动手、用 CI 验证（“你直接在CI跑就可以了”），中文沟通，不要空泛复述。
- **用户对签名/分发的决策**：保留绿色 zip，同时必须有 Setup 安装包；不签名但必须如实说明 SmartScreen；发布页推荐 Setup，附 SHA256SUMS；不声称已签名。Setup 由 Inno Setup 在 CI 的 windows-latest 上自动定位 ISCC（choco install innosetup）编译，本机未装。
- **操作约束**：不要动用户正在用的旧 v2.6 便携包/其 PostgreSQL（Downloads 里的 (4)，以及 (2)(3) 旧包；只可复制/读取）；实验用工作区或临时数据目录并清理；不要提交无关未跟踪文件；不要泄露 `C:\Users\ptfm\.dsh\github.json` 的 token（仅用 PowerShell 读出做 git extraheader / GitHub 工具）。

### 12.5 v3.1.0（2026-12-31 19:00）：默认后端直读上传 + 拖拽/粘贴 + 自动刷新

- **用户决策**：点击上传默认由后端直接读取本机源路径，**不复制临时副本**；设置里保留“浏览器上传”切换；拖拽/粘贴由浏览器上传兜底；**不要在文件页加解释上传方式的提示/徽标/文案**（用户原话：别人本来就不知道你用的什么，没必要增加视觉元素）。设置页可保留必要标签。
- **后端**：
  - `internal/desktop/files_windows.go` 新增 `ChooseFiles`（`GetOpenFileNameW` 多选，1MiB UTF-16 缓冲；hwndOwner=GetForegroundWindow 避免被浏览器挡住；解析单/多选路径）；`folder_windows.go` 给 `SHBrowseForFolderW` 也加前台 owner；上传文件夹时传空 initial，避免 root PIDL 把选择范围锁在初始目录。
  - `internal/app/upload_api.go`：`POST /api/desktop/upload/pick`（owner/admin + 本机回环 `RemoteAddr` 与 `Host` 双重校验；body `{kind:"files"|"folder",destination,parentId?,encryption,conflictPolicy,partSize,partConcurrency}`，**不接受任何客户端路径**）；后端弹原生框后把路径作为 `jobs.UploadBatchArgs`（source type `picked_local`，DestinationPath=basename）入队；返回 `{jobId,batchId,sources:[{name,kind,size}]}`；取消返回 409 `cancelled`，UI 静默。
  - `internal/desktop/settings.go`：`gui.json` 新增 `uploadMode`（缺省/未知→backend，browser 显式保存）；`/api/desktop/downloads` GET 返回、PUT 可改；只 manager 可用，UI 对普通用户隐藏上传方式行，非 manager 自动浏览器上传。
  - `internal/jobs/upload_source.go`：`UploadBatchArgs/UploadSourceArgs` 增 `ConflictPolicy`（空→replace 兼容旧后台导入；picked 传入 UI 设置）；`picked_local` 绕过 `LocalImportRoots`（只由原生框产生，非 admin 不能调 `/v1/jobs`）；`FindResumableUploadSessions` 现按 `conflict_policy` 匹配（原来只 replace，导致默认 rename 的失败任务无法续传）；sqlc 重新生成并 gofmt。
- **前端**：
  - `features/uploads/backend.ts`：`pickBackendUpload`；`useBackendUploadSync` 1.2s 轮询 `/v1/jobs?limit=200&queue=uploads`（仅登录时、retry:false），映射 `teldrive_upload_source` 进度/状态到上传面板，占位 `teldrive_upload_batch` 到子任务出现；首次轮询建立 completed 基线，之后新 completed 触发 `invalidateFilesAfterUpload()`；cancel/retry/remove/clear 封装。
  - `components/upload-shelf.tsx`：合并本地浏览器任务与后端任务；后端任务只显示取消或重试/移除（不显示暂停）。
  - `features/files/file-manager.tsx`：`useBackendUpload = desktop && manager && location.hostname loopback && uploadMode==="backend"`；点击上传走 picker，否则 click 隐藏 FileTrigger；drop 用 `filesFromDropItems`（React Aria DirectoryDropItem 递归 `getEntries`）；document paste：OS 文件/截图 → `filesFromClipboard`（webkitGetAsEntry 递归优先，回退 DataTransfer.files）走浏览器上传，否则内部剪贴板走 `pasteClipboard`；移除了 keydown 的内部 Ctrl+V 拦截，交给原生 paste 事件按优先级判断；搜索/弹窗/可编辑控件不拦截。
  - `features/uploads/invalidation.ts`：失效 `["get","/v1/files"]`、`/v1/files/{fileId}`、drive/categories 统计；浏览器上传完成（含复用已完成 session）与后端轮询发现新 completed 都调用。
  - 上传设置页新增“上传方式 / 后端上传 / 浏览器上传”（服务端 `gui.json`），新 key 已补 zh-CN/zh-TW/ja/ko。
- **验证**：新增 `internal/desktop/settings_test.go`、`files_windows_test.go`、`internal/app/upload_api_test.go`、`internal/jobs/upload_pipeline_test.go`（真实 SQLite + catalog + uploads + pipeline + 内存 Storage：picked_local 直接读盘、保留中文根目录与 nested、写入 catalog、字节一致，rename 生成 `报告 (1).txt`，fail 报错）；`go vet`、`go test -count=1 -short ./...`（35 包 ok）、UI tsc + vite build；Playwright（EdgeCore msedge）`file-manager.spec.ts` 上传设置/队列两项通过、首个上传树测试只缺平台截图基线（功能步骤通过）；`core.spec.ts` drop zone 上传通过；本地 exe 冒烟：临时数据目录 live 200、`/api/system/status` desktop=true、未登录 `/api/desktop/upload/pick` 返回 401。**未用真实鼠标操作原生文件对话框、未在真实 Telegram 账号上端到端上传**。
- **发布**：commit `44aa0c5` push main + tag `v3.1.0`；release run #12（52951866243）success，ci run #7（52951861161）success；资产 `Teldrive-Setup-3.1.0.exe`、`teldrive-2-win64.zip`、`SHA256SUMS` 已上传。

### 12.6 v3.2.0（2026-12-31 20:10）：托盘常驻、独立 UAC helper、WebDAV 体验修复

- **v3.1.1（中间修复，commit `f065da1`）**：上传面板后端任务只把“本页面曾看到活动”的任务计入完成数，轮询/后台节流/重开页面会永久少算已完成兄弟文件（用户截图实际 67 完成显示 64/91）。`ui/src/features/uploads/backend.ts` 改为 `visibleBatchIds`：只要批次内有 active source job（或本页 noteBatch 的 pending batch），就把该批次全部 source jobs 纳入统计；首次 baseline 仍避免显示历史已完成旧批次。用户已确认实际文件正常，只是显示。
- **v3.2.0 托盘**：
  - `internal/tray`：纯 Win32 `Shell_NotifyIconW` + 隐藏窗口消息循环，`tray.ico` 从 v2 历史恢复并 embed。左键 `WM_LBUTTONUP` 调 `bundled.OpenBrowser`；右键菜单 `复制链接`（`desktop.CopyToClipboard(serverURL)` + 气泡提示）/`打开浏览器`/`退出`；`TaskbarCreated` 重新加图标；`WM_CLOSE`/`WM_ENDSESSION` 只取消 app context 优雅停服，不直接销毁窗口；`Close()` 以 `WM_APP+2` 移除图标并退出 UI 线程。
  - `cmd/teldrive/launcher.go`：在 `application.Run(appCtx)` 前 `tray.Start`（非 Windows no-op），`Quit` 调 `stopApp()`；`appCtx` 也传给 OpenBrowserWhenReady；返回后 `tray.Close()`。`cmd/teldrive/main.go`：正常启动 `out=io.Discard`（无控制台）；`attachParentConsole` 让 GUI-subsystem exe 的 `run/check/version` 附着父终端；`reportStartupFailure` 在无控制台且非 `--autostart` 时 MessageBox。
  - `.github/workflows/release.yml`：构建增加 `-H=windowsgui`；版本 smoke 改 `Start-Process -Wait`。CI 测试仍 console 子系统但同一代码。
  - **关键环境发现**：本自动化工具从工作区路径 (`...\default-workspace\dist`) 启动 exe 时 `Shell_NotifyIconW` 返回 Access Denied，但**哈希完全相同的 exe 复制到 `%TEMP%` 或 `%LOCALAPPDATA%` 就成功**；不是托盘代码问题。托盘冒烟须复制 exe 到 `%LOCALAPPDATA%\TeldriveSmoke\` 再跑。已实测：`live=True`、日志 `tray.started`、隐藏窗口 `TeldriveTrayWindow` 存在、`WM_CLOSE` 与 `WM_COMMAND 3103` 均使进程优雅退出并记录 `application.stopped`。未自动验证左键打开浏览器/剪贴板（避免干扰用户桌面）。
- **WebDAV / UAC**：
  - 用户遇到 GUI 显示“未挂载”但 `net use` 有 `Z: \\127.0.0.1@18787\webdav`；`dir Z:\` 和 `dir \\127.0.0.1@18787\webdav\` 均正常。用户误点在 Explorer“网络 → 计算机 → 127.0.0.1@18787”（WebClient 发现项，非盘符，点它会触发 DNS 诊断）。已在回复说明；盘符是 `Z:`。
  - 日志 `webdav.request_failed error=<nil>` 是 `x/net/webdav.Handler` 每次请求（包括成功 OPTIONS/PROPFIND）都调用 Logger 导致；`internal/webdav/handler.go` 回调现在 `err == nil` 直接 return。
  - 管理员身份运行整个 Teldrive 时 `Mount` 主动拒绝（映射盘只在管理员会话可见）→ `sysintegration.ErrElevatedSession`；`app/system.go` 返回 409 `mount_requires_standard_user`；`ui/src/api/errors.ts` 识别 code，四语言补文案；其他 409 仍显示后台消息。
  - `internal/sysintegration`：`Registry` 增 `WriteDWORD`；`platform_windows.go` 新增 `ApplyElevatedWebDAVFix(ctx)`（直接写 WebClient Start=2 / BasicAuthLevel=2 / FileSizeLimitInBytes + `svc/mgr` 设自动启动、停止/启动/等待状态）；`runElevatedHelper(ctx, exe)` 用 `ShellExecuteExW` verb `runas`，参数 `elevated-helper webdav-prereq`，`SEE_MASK_NOCLOSEPROCESS|SEE_MASK_NO_CONSOLE`，等待退出码，UAC 取消失败映射 `errElevationCancelled`。`Manager.Elevate` 不再写临时 PowerShell 脚本；`cmd/teldrive/main.go` 新增 hidden Cobra 子命令 `elevated-helper <task>`；非 Windows stub。
  - 用户已确认按“完全退出管理员版 → 正常启动 → 挂载”成功；独立 helper 未在自动化中实际点 UAC（只验证非提权运行 helper 返回错误且退出码 1）。
- **本机源文件损坏不重试**：`jobs.queue.go` 增 `nonRetryableError`/`isNonRetryable`，`finishFailed` 遇到直接 `discarded`；`UploadSourceWorker.Work` 对本机 local 源 `os.PathError`/`read source: read <path>`/Windows 损坏文本包成 nonRetryable（`isLocalSourceReadFailure`），网络/限流仍重试。用户案例 `D:\Onimai.BDMV.Scans\...\Scans\12.png` 读取报 `The file or directory is corrupted and unreadable`，曾重试 5 次约 20 分钟最终 discarded；其余 90 个完成。加单测 `TestLocalSourceReadFailureIsNonRetryableButNetworkIsNot`。
- **验证**：`go build ./...`、vet、`go test -count=1 -short ./...`（35 包 ok）、UI tsc+vite build；`go run ./cmd/teldrive elevated-helper webdav-prereq` 非提权返回 1；GUI-subsystem `version` 退出码 0；托盘冒烟（从 LOCALAPPDATA 副本）通过；v3.1.1 release #13、v3.2.0 release #14 / ci #10 success。

### 12.7 v3.2.1（2026-12-31 21:20）：局域网地址选中 FlClash 虚拟网卡

- 用户反馈“局域网那个无法打开”。只读检查：服务监听 `:: :18787`、`networkAllowed=true`、三档 Windows 防火墙均为关闭、`http://192.168.56.1:18787/health/live` 本机可达；但 `/api/system/status` 的 `networkUrl` 是 `http://198.18.0.1:18787/`。网卡：`以太网` 192.168.56.1 = VirtualBox Host-Only、`FlClash` 198.18.0.1 = FlClash Tunnel、`WLAN` 192.168.101.80 = Marvell 真实无线网卡。手机打不开 198.18.0.1 是必然。**不是防火墙问题，是通告地址选错。**
- 原 `internal/app/system.go interfaceIPv4s()` 按 `net.Interfaces()` 顺序取第一个 IPv4；首项是虚拟网卡。修复：
  - `internal/app/network_filter.go`：`looksLikeVirtualAdapter(description)`（关键词 + TUN/TAP/VPN/META 单词匹配，不匹配无关词）；`usableLANIPv4` 只排除回环/链路本地/组播/未指定，**不排除任何 198.18/100.64 或家庭网段**（用户明确提醒不要写死局域网 IP/网段）。
  - `internal/app/network_windows.go`：`platformInterfaceIPv4s()` 用 `windows.GetAdaptersAddresses(AF_INET, GAA_FLAG_INCLUDE_GATEWAYS)`，只取 OperStatus Up 且 IfType 6(Ethernet)/71(WiFi)，按 Description/FriendlyName 排除虚拟网卡，收集 `FirstUnicastAddress` 中可用 IPv4，优先 `FirstGatewayAddress != nil` 的网卡，否则物理网卡兜底。`network_other.go` 为非 Windows 回退（net.Interfaces + usableLANIPv4）。`system.go interfaceIPv4s()` 改调 `platformInterfaceIPv4s()`。
  - 单测 `network_filter_test.go`：虚拟描述（FlClash Tunnel/Wintun/VirtualBox/VMware/Hyper-V/Tailscale/Clash Meta）拒绝、真实描述接受；`198.18.0.1` 本身不因网段被排除，私有任意网段可用。
  - 本机构建 console exe 临时数据目录/18816 实测 `/api/system/status`：`networkUrl=http://192.168.101.80:18816/`，证明选中 WLAN；真实用户端口 18787 待更新后同样生效。
- 发布：commit `c6a9601` push main + tag `v3.2.1`；ci run #12（52971278280）、release run #15（52971284574）success；资产已核对。用户尚未确认安装 v3.2.1 后手机实际打开。

### 12.8 v3.2.2（2026-12-31 21:40）：未批准手机落到错误边界 & 申请访问面板崩溃

- 用户安装 v3.2.1 后手机打开 `192.168.101.80:18787`，截图显示浏览器页 “Something went wrong!” + 红字 `This drive is reachable on the network, but this device has not been approved...`。说明 v3.2.1 地址修复生效、手机已到服务；问题在前端未批准流程。
- 根因 1：`routes/__root.tsx` beforeLoad 只在 401 时跳 `/login`；`/api/v1/me` 对未批准设备返回 403 `device_not_approved`，被 `if (!isUnauthorized(error)) throw error` 抛进 TanStack Router 默认错误边界。`auth/queries.ts` 的 `retry` 还把 403 当可重试（多等几秒）。
  - 修复：`api/errors.ts` 新增 `isDeviceNotApproved`；`auth/queries.ts` retry 排除该错误；根路由 catch 该错误时 `clearDeviceToken()`（清除失效/撤销凭据）并 `throw redirect({to:"/login", search:{redirect:location.href}, replace:true})`。登录页在非本机 origin 且无 token 时渲染 `NetworkAccessPanel`。
- 根因 2：`features/lan/NetworkAccessPanel.tsx` 的 `<TextField>` 内放了 `<Typography.Paragraph>`，HeroUI/React Aria slot 校验抛 `A slot prop is required. Valid slot names are "description"和"errorMessage".`，登录页也崩成错误边界。修复：说明段落移到 `</TextField>` 外。
- 验证：Playwright 用 LAN 地址 `http://192.168.101.80:4173/files`（Vite `--host 0.0.0.0`），route 拦截 `**/api/v1/me` 返回 403 `device_not_approved`；修复前 URL 跳 login 但 `has_error=1`（slot 报错）；修复后 `URL=.../login?redirect=...`、`has_error=0`、页面正文含“尚未批准 / 这台设备叫什么？/ 申请访问”。应用户要求不写死网段：v3.2.1 的 `usableLANIPv4` 已去掉 198.18/100.64 网段排除，仅排除回环/链路本地/组播/未指定。
- 发布：commit `c997ebe` push main + tag `v3.2.2`；ci #14（52974089602）、release #16（52974096426）success；资产已核对（20539KB Setup / 26676KB zip）。用户尚未确认安装 v3.2.2 后手机实际申请/批准流程。

### 12.9 v3.3.0（2026-12-31 22:45）：局域网端变成直达客户端：扫码、PWA、移动端重写、视频横竖屏

- 用户评价旧交互“傻逼式”，要求大改几乎全部重做：电脑端扫码入口、完整 PWA、手机/其他设备端重写，底层**完全移植本地 API**（不是旁路/代理），并优化视频横竖屏；并强调“已经在电脑端授权过了为什么还要 API 验证一遍”。排查确认真实原因：设备 JSON 里的 token 只在 guard 被识别，生成 API 的 security 只认 `X-Api-Key`/Bearer/`teldrive_access` cookie，不认 `X-Teldrive-Device`；因此批准后 `/api/v1/me` 仍 401 被弹回 API 密钥登录。**不是让用户再验证，是认证层没打通。**
- 服务端统一认证（`internal/app/lan_guard.go`、`lan.go`、`app.go`、`browser_security.go`、`webdav.go`、`backup.go`、`desktop_api.go`、`vault_api.go`、`system.go`）：
  - `deviceCookieName = "teldrive_device"`：`/api/lan/request/{id}` 领凭据时除 JSON token 外设置 HttpOnly、SameSite=Lax、400 天 Cookie（`setDeviceCookie`），令牌仍是 256-bit `tdl_…`，存 `lan-access.json` 仅 hash；`deviceCredentials` 收集 header/X-Api-Key/Bearer/device cookie 并逐一验证，旧 header 不会遮蔽新 cookie。
  - `apiDeviceCredential(next, lanStore)` 包裹生成 API：若没有真实 X-Api-Key/Authorization，就把 `X-Teldrive-Device` 或 `teldrive_device` 注入为 `X-Api-Key`，生成 API 走 `deviceAuthenticator.AuthenticateAPIKey` → 返回批准者 owner 身份；对旧版已批准设备（只有 localStorage header、没有 cookie）在首个 API 请求自动补发 HttpOnly Cookie，无需重新批准。
  - `authorizeManager(..., stores ...*lanaccess.Store)` 先 `deviceFromRequest`（任一设备凭据）再退回真实访问 Cookie；backup/vault/desktop/lan/system 全部传入 store。`webdav.Browser` 用 `deviceAuthenticator{inner: authService, devices: lanStore}`；`deviceSessionCookieBridge(rootHandler, lanStore)` 把有效设备凭据同时以 `teldrive_access` 请求 Cookie 呈现给只读旧 cookie 名的处理器（WebDAV 配置等）；真实 API key 不被覆盖。
  - `/api/lan/leave`（POST）：撤销当前设备记录并清 `teldrive_device`；手机端“退出登录/移除设备”在非 localhost 走它，不再回到 API 密钥页。
  - `browser_security.go` 的 `hasSessionCookie` 包含 device cookie、`hasExplicitAPICredential` 包含 `X-Teldrive-Device`，保留同源 CSRF 检查。
- 电脑端（`_settings.settings.lan.tsx`）：开启且存在 `networkUrl` 时显示白底二维码（`qrcode.react` QRCodeSVG 180px）+ 地址 + 复制 + 监听/重启 Chip；关闭时不再误显示“重启需要”，若仍监听则提示重启后停止；开启后未监听提示重启一次再扫码。**v3.3.0 仍然保留“开关下次启动生效”，没有改成运行中热切换监听。**
- 手机/远程端：`components/mobile-nav.tsx` 新底部五栏（文件/搜索/共享/任务/账户；任务按 capability 显示），`__root.tsx` 在 <1024px 使用独立 shell：顶部品牌+搜索+主题（无汉堡抽屉），安全区 padding，底部固定导航 + UploadShelf/选择工具条上移；移动端文件 ListFile 显示大小；触摸设备（pointer: coarse）单击文件行直接打开（点 checkbox 仍多选），桌面鼠标保持原选择逻辑；选择工具条手机自动换行圆角 2xl。`file-manager.tsx`：后端直读上传/后台直读入口/保存到这台电脑仅在 local-machine browser 显示，远程强制浏览器上传；`_settings.settings.uploads.tsx` 远程隐藏上传方式选择。
- 登录/申请（`login.tsx`、`NetworkAccessPanel.tsx`、`request.ts`）：非本机 origin 默认只显示申请卡片（标题“从这台设备访问网盘”，不混 API 密钥网关文案）；“改用 API 密钥”是显式兜底；申请中隐藏内部 request id，改友好等待提示；默认设备名用 `t()` 本地化；移除设备走 `leaveDevice()`。
- 视频（`components/viewers/video-viewer.tsx`）：<1024px 或 pointer:coarse 用原生 `<video controls playsInline autoPlay>` + 右上方“横屏/竖屏”“全屏/退出”按钮；`rotate()` 先 requestFullscreen，再尝试 `screen.orientation.lock(target)`；不支持/失败时用 `fixed inset-0` + 旋转 90°舞台兜底；`fullscreenchange` 退出时恢复；桌面仍用 @vplayer/react 不变。Playwright 验证按钮存在、点击后按钮标签从 横屏→竖屏、无 pageerror；**未在真实手机验证真实视频文件的播放/旋转观感。**
- PWA：`ui/public/manifest.webmanifest`（standalone、scope /、start_url /、3 图标、3 快捷方式）、`icons/icon-192.png/icon-512.png/maskable-512.png`（Pillow 生成蓝紫渐变 T 图标）、`images/apple-touch-icon.png` 换新、`sw.js`（`teldrive-v3.3.0`：precache offline/manifest/icons，navigate network-first fallback offline.html，assets/images/fonts/icons cache-first，**绝不缓存 /api /v1 /webdav /health**）、`offline.html`；`main.tsx` 仅在 `import.meta.env.PROD && isSecureContext` 注册 SW。`features/pwa/install.ts` + `components/pwa-install-panel.tsx` + 账户设置安装卡片（useSyncExternalStore 返回稳定 snapshot，修过 React #185 无限渲染）；standalone 检测、iOS/非安全上下文手动手势指引。
  - 已用 Playwright on localhost(preview) 验证：manifest 200 `application/manifest+json`、name Teldrive/display standalone/icons 3、serviceWorker.ready scope、caches=["teldrive-v3.3.0"]、offline 200、安装区存在。**真实后端二进制 smoke** 初次 manifest 被 Windows 注册表当 `text/plain`，已修 `internal/app/webui.go` 强制 `.webmanifest` 为 `application/manifest+json`，并让 `sw.js/manifest/offline.html` `Cache-Control: no-cache`；webui_test 覆盖（sw.js 在 Windows 为 application/javascript，测试两种都接受）。
  - **限制**：LAN HTTP 是非安全上下文，Chrome 不注册 SW、不给一键安装；可用“添加到主屏幕”快捷方式，完整 PWA 离线/安装需 HTTPS 或 localhost。未实现内置 HTTPS 证书。
- 验证：`go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` 全过；UI `tsc --noEmit`、`vite build` 过；Playwright 手机视口（390×844, Android UA, 192.168.101.80 预览）验证：LAN 登录页（申请卡片/无 API 密钥文案混杂）、底部导航=文件|搜索|共享|任务|账户、文件页截图、单击打开视频预览出现横屏/全屏按钮、旋转按钮标签切换、电脑端 LAN 页出现二维码；截图在 `repro/mobile-v33/`（未跟踪）。临时 `ui/mobile-check.mjs`/`ui/pwa-check.mjs` 已删除。
- 发布流程：首次 CI #16 / release #17 因 `TestWebUIHandlerServesPWAManifestWithRegisteredType` 只接受 Unix 的 text/javascript 而失败（Windows runner 报 application/javascript），改测试后提交 `3323acc`、`git tag -f v3.3.0`（tag 对象 f71d735）并 force push tag；main push 第一次 schannel 握手失败，重试成功。**最终 tag v3.3.0 -> `3323acc`；ci #17 success、release #18 success；资产：Teldrive-Setup-3.3.0.exe 20661KB、teldrive-2-win64.zip 26796KB、SHA256SUMS。**
- 待办/未验证：用户安装 v3.3.0 的真机手机流程（扫码→申请→批准→列表/头像/视频/下载）尚未反馈；手机端 API parity 仅由单测+Playwright mock 验证，未用真实手机账号全链路演练；视频真实播放/方向锁定未真机验证；LAN 开关仍需重启才改监听；PWA 在 LAN HTTP 无 SW/一键安装。

### 12.10 v3.3.1（2027-01-01 09:55）：局域网 HTTPS + 本机 CA 引导，手机 PWA 可安装

- 用户反馈“电脑端的 pwa ok 手机的 pwa 没有成功”。根因是浏览器安全上下文限制：`http://192.168.x.x:18787` 非 HTTPS/localhost，Chrome 不注册 Service Worker、不触发 beforeinstallprompt；manifest 与“添加到主屏幕”只能做普通快捷方式。必须给手机一个受信任的 HTTPS origin。
- 新文件 `internal/app/lan_https.go`：
  - `lanHTTPS`：与主 HTTP 共用同一个 root handler，监听 `0.0.0.0:<httpsPort>`；`Start(ctx, handler, httpAddress)` 仅在 `lanStore.NetworkEnabled()` 时启动；`listenLANHTTPS(storedPort, httpPort)` 优先沿用 `lan-access.json.httpsPort`，否则从 httpPort+1（当前 18788）向上找空闲端口，`store.SetHTTPSPort` 持久化保持 PWA origin 稳定；日志 `lan.https_started`/`lan.https_failed`。
  - 证书：`ensureCertificates()` 在 `<dataDir>/tls/` 生成/加载 `ca.crt`/`ca.key`（ECDSA P-256，CA 10 年，Teldrive Local CA）、`server.crt`/`server.key`（365 天，ServerAuth，SAN = `127.0.0.1`,`::1`,`localhost` + `interfaceIPv4s()` 当前物理 LAN IPv4；临近 30 天或 SAN 不覆盖/签名不匹配则重签 leaf，复用 CA）；私钥 `0600`。`lanCertificateIPs()`、`certificateCovers()`、`loadOrCreateCA/loadLeafCertificate`。
  - `lanHTTPS.Shutdown(ctx)` 在 `App.Shutdown` 调用；`App.Serve` 在 jobs 启动后、`http.Serve` 前调用 `a.lanHTTPS.Start`，失败只记 warning 不拖垮 HTTP。`lanaccess.Store` 增加 `HTTPSPort()`/`SetHTTPSPort()`（持久化）与 `HTTPSRunning()`/`SetHTTPSRunning()`（运行时状态），`fileFormat.HTTPSPort json:"httpsPort,omitempty"`；`system.go statusResponse.PWAURL json:"pwaUrl,omitempty"` 由 `lanPWAURL(store)`（仅 running 且有物理 IP 时生成 `https://<ip>:<port>/`）填充。
  - `lan.go`：`lanConfig.dataDir`；`/api/lan/ca.crt`（GET/HEAD，`application/x-x509-ca-cert`、`Content-Disposition: Teldrive-Local-CA.crt`、no-store，文件不存在 404）；`/api/lan/setup`（GET，手机友好 HTML 引导：下载 CA、Android 设置→安全/隐私→加密与凭据→安装证书→CA 证书；iPhone 安装描述文件+证书信任设置完全信任；完成后按钮打开 `pwaUrl`；若 HTTPS 未启动显示警告）。这两个路径在 `/api/lan/` 前缀内，不受 device guard 限制。
- 前端：`features/system/status.ts` schema 加 `pwaUrl`；`_settings.settings.lan.tsx` 在 `enabled && networkUrl && pwaUrl` 时渲染两张 QR（`setupUrl = networkUrl + "api/lan/setup"` 为第一步，`pwaUrl` 为第二步）；无 `pwaUrl` 时保留单张 HTTP QR，并在 `listening && !pwaUrl` 时提示“HTTPS 尚未运行，开启局域网后重启 Teldrive 以安装 PWA”；复制按钮改 `copyValue(value)`，pwaUrl 可复制。新增 10 个文案四语言翻译。
- 测试/验证：`lan_https_test.go` 两个测试：`TestLANHTTPSGeneratesTrustedCertificate`（CA PEM 可做 RootCAs、leaf 由 CA 签名、SAN 覆盖 `lanCertificateIPs()`、有效期 ≤398 天、用 CA 做真实 TLS 信任握手 GET 成功）；`TestLANHTTPSStartServesWithGeneratedTrust`（真实 Start 选端口、持久化、HTTPSRunning、用生成 CA 访问 `https://127.0.0.1:<port>/` 成功）。全量 Go build/vet/test、UI tsc/vite build 通过。**已知未做**：真机 Android/iOS 实际安装用户 CA、Chrome 安装 PWA、HTTPS 下完整设备批准→媒体播放未真机验证；HTTPS 终端设备 origin 需再批准一次；IP 变化后 leaf SAN 需重启 Teldrive 才会重签；LAN 开关仍要重启。曾有一次 Python HTTPS curl/urllib smoke 挂起，原因未确认，已确认无残留监听/进程；Go 真实 Start+TLS 测试通过。
- 发布：commit `75b777b` push main + tag `v3.3.1`；ci run #19（53071833174）、release run #19（53071837213）success；资产：Teldrive-Setup-3.3.1.exe 20698KB、teldrive-2-win64.zip 26843KB、SHA256SUMS。

### 12.11 v3.3.2（2027-01-01 17:40）：修复存储页 `/storage` 必然 500

- 用户截图 `http://127.0.0.1:18787/storage` 显示 “Something went wrong!” 并说每次打开都出现、移动端未测但应全端。只读日志确认：当前用户运行 v3.3.0（PID 10740，2026-12-31 22:52 启动），`GET /api/v1/storage/stats` 持续 status=500；紧随的错误是 `api.request_failed ... error=request failed: list storage activity: sql: Scan error on column index 4, name "payload": unsupported Scan, storing driver.Value type string into type *json.RawMessage`。前端 route loader/ensureQueryData reject 被 TanStack 错误边界显示，不是前端渲染 bug。
- 根因：`internal/db/sqlcgen/storage.sql.go` 生成的 `ListRecentStorageActivity` 把 `Payload json.RawMessage` 直接 `rows.Scan(&i.Payload)`；SQLite `user_events.payload` 是 JSONB/TEXT，modernc 驱动返回 string，database/sql 不支持 string→*json.RawMessage（与之前 `ListUserEventsAfter` 在 manual.go 已修的问题同类）。没有任何事件时查询为空不报错；用户已有上传/文件事件后必然 500。
- 修复：`internal/db/sqlcgen/manual.go` 新增 `ListRecentStorageActivityPayload(ctx, ListRecentStorageActivityParams) ([]*ListRecentStorageActivityRow,error)`，同 SQL（该 user 的 12 种 storage 事件，按 id DESC，LIMIT activity_limit），`var payload []byte; rows.Scan(...,&payload,...); item.Payload=json.RawMessage(payload)`；`internal/catalog/storage.go StorageDashboard` 改调 `queries.ListRecentStorageActivityPayload`。未手改生成文件；生成的旧方法保留未用。
- 回归测试 `internal/db/sqlcgen/manual_storage_test.go`：`modernc.org/sqlite` :memory: 建 user_events 表，插入 `file.created`/`share.created` 两条 payload 带 `name` 的事件，调用新方法验证 2 行、倒序、payload 完整、resource_id/occurred_at 读出。全量 `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` 通过（app/catalog/sqlcgen 均 ok）。本次仅后端 SQL/Go 改动，UI 无改动、无需重新构建前端。
- 发布：commit `302a40e` push main + tag `v3.3.2`；ci #21 success、release #20 success；资产：Teldrive-Setup-3.3.2.exe 20693KB、teldrive-2-win64.zip 26845KB、SHA256SUMS。用户尚未安装 v3.3.2 确认存储页恢复。

### 12.12 v3.4.0（2027-01-01 22:25）：上传可选随机分片大小

- 用户需求：“去在上传增加随机分片大小（可以选择开启如果关闭则跟现在一样包括UI）”，随后澄清“但是随机就是用户指定的范围默认为512-1G”。
- 后端：
  - `internal/app/upload_api.go`：`/api/desktop/upload/pick` 请求增加 `randomPartSize`、`minPartSize`、`maxPartSize`；`normalizePickedRandomChunkRange` 处理默认 512–1024 MiB、范围 64–2000 MiB、min ≤ max；传入 `jobs.UploadBatchArgs` 的 `RandomPartSize`/`MinPartSize`/`MaxPartSize`（JSON `random_part_size`/`min_part_size`/`max_part_size`）。
  - `internal/jobs/upload_source.go`：`UploadBatchWorker.Work` 展开文件后，若启用随机则对每个文件独立调用 `pickRandomChunkSize`（生产 `randomUploadChunkSizeInRange` 用 `crypto/rand.Int`，范围含首尾、16 MiB 对齐）；结果写入各 `UploadSourceArgs.ChunkSize`，因此重试/持久化任务沿用同一大小；关闭时仍用原 `ChunkSize` 归一化路径。`normalizeRandomUploadChunkRange` 负责默认值与归一化。
  - 不改 SQL/schema/生成 API。
- 前端：
  - `ui/src/features/uploads/store.ts`：`UploadSettings` 增加 `randomPartSize`（默认 false）、`randomMinPartSize`（默认 512 MiB）、`randomMaxPartSize`（默认 1024 MiB）；`readSettings`/`setSettings` 归一化（64–2000 MiB，16 MiB 步进，范围自动保持有序）；`partSizeForUpload` 在关闭时原样返回 preferred，开启时从范围随机取一个值；`getOrCreateSession` 仅新建会话时调用。
  - `ui/src/routes/_settings.settings.uploads.tsx`：新增「Random part size」开关；关闭时仍渲染原「Preferred part size」NumberField（布局不变）；开启时替换为 min/max 两个 NumberField，onBlur 对齐并自动把另一端顶到合法值。
  - `ui/src/features/uploads/backend.ts`、`file-manager.tsx`：后端 picker 请求带随机开关与范围；浏览器上传由 store 随机。
  - 四语言翻译补齐（en 源 key 回退）；e2e `file-manager.spec.ts` mock 上传会话回显请求的 `preferredPartSize`，新增三个用例。
- 验证：
  - Go 定向测试：`TestNormalizeRandomUploadChunkRange`、`TestRandomUploadChunkSizeStaysAlignedInsideRange`（200 次抽样、16 MiB 对齐、范围内）、`TestUploadBatchWorkerUsesFreshRandomChunkSizePerFile`、`TestNormalizePickedRandomChunkRange` PASS。
  - 全量 `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` exit 0；UI `tsc --noEmit`、`vite build` exit 0（161 assets precompressed）。
  - Playwright Chromium：5 个相关用例通过（原有加密/固定大小/持久化 2 个 + 新开关/范围编辑 1 个 + 浏览器随机请求 1 个 + 后端 picker 转发 1 个）。mobile：4 passed，1 skipped（backend picker 仅在电脑）。
  - 尚未用真实 Telegram 账号执行随机分片上传；待用户安装确认。
- 发布：commit `d6b8c55`，ci #24（53150520734）、release #21（53150527522）success；资产 Teldrive-Setup-3.4.0.exe 20701KB、teldrive-2-win64.zip 26848KB、SHA256SUMS。

### 12.13 v3.4.1（2027-01-01 22:40）：长视频卡顿修复；E-AC-3 声音问题定位；并发待讨论

- 用户报告：视频播放没有声音、打开加载慢、播放 1 秒卡 1 秒；声音和缓存问题似乎只在大体积/长时长文件出现。另提出需要讨论“无并发多设备访问能力”，并澄清“同一个设备无法同时访问一个文件”。
- 只读检查：
  - 用户当前 v3.3.2（PID 13976，17:43 启动）。视频文件 `e8ba8425-fa2c-4032-a0b1-a01ee29dbafb` = `Shang.Chi...DDP5.1.Atmos.H.264-MZABI.mkv`，大小 7,745,246,582 字节，`video/x-matroska`，未加密，15 个 512 MiB 分片；`d46d82cd-0403-43b2-8466-b39ac7f62a0a` = `Onimai...mp4`，384,139,012 字节，单分片。
  - 读本地源 MKV 前 8 MiB：音频 CodecID `A_EAC3`，视频 `V_MPEG4/ISO/AVC`。用 Edge Chromium 原生 `<video>` 打开本地源播放 5 秒：`canPlayType('audio/mp4; codecs=ec-3')` 为空，`webkitVideoDecodedByteCount` 0→5,564,502，`webkitAudioDecodedByteCount` 保持 0。**无声音是浏览器不支持 E-AC-3/Dolby Digital Plus 音频解码，属于编解码器限制，不是流媒体/分片 bug**；短 MP4 的常见 AAC 音轨正常。要支持必须服务端转码为 AAC/Opus（ffmpeg；涉及体积/缓存/首播延迟/可选安装），尚未实现，待用户讨论。
  - 日志中长片 Range 请求频发且每个 HTTP 请求单独启动/认证 Telegram 下载客户端：用户 `%LOCALAPPDATA%\Teldrive\config.toml` 的 `[telegram] download-client-pool = false`，`download-read-parallel=4`、`buffers=32`。代码 `Downloader.Open` 每个 Range 创建独立下载会话；关闭客户端池时 `OpenDownloadSession` 为每个请求启动新 gotd client（4 条连接）并认证。日志 22:14–22:21 长片手机/本机 206 请求单次耗时常见 2.7–9.6 秒，个别 30–54 秒；短片 MP4 也有 3–24 秒。
- 修复（v3.4.1）：`internal/app/telegram_components.go` 不再依赖 `cfg.Telegram.DownloadClientPool`，始终 `NewDownloadClientPool` 并 `WithDownloadClientPool` 注入 storage；同一用户所有 Range 请求共享已认证下载客户端，仍保留空闲回收/退出关闭。`internal/config/config.go` 删除已废弃的 `DownloadClientPool` 字段；`download-read-buffers`/`download-read-parallel` 保留。`config_test.go` 新增 `TestLoadAcceptsLegacyDownloadPoolSwitch` 验证旧配置中的 `download-client-pool=false` 被忽略仍可加载。这是复用优化，不是并发访问功能；没有新增文件锁或共享数据缓存。
- 并发讨论现状：每个 Range 有独立 `Downloader.Open`/`downloadReader`，无全局或每文件互斥锁；但旧配置关闭连接池时并发同文件会成倍启动 Telegram 客户端，放大延迟和限流风险。用户原句“同一个设备无法同时访问一个文件”可能指同一手机/浏览器同时多次打开同一文件，或手机+电脑同时访问同一文件（后一句与“多设备”字面有歧义），下一步先向用户确认具体复现和期望，再决定是否做共享分块缓存/singleflight、连接池客户端数、并发上限。
- 验证：`go test -count=1 -short ./internal/config/ -run 'TestLoadAcceptsLegacyDownloadPoolSwitch|TestLoadReadsFileAndEnvironment' -v` PASS；`go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` exit 0；telegramstore 下载池共享/并发/回收测试通过。真实网络下用户播放长视频流畅度待确认。
- 发布：commit `f5e7e52`，ci #26（53152340642）、release #22（53152345307）success；资产 Teldrive-Setup-3.4.1.exe 20692KB、teldrive-2-win64.zip 26849KB、SHA256SUMS。

### 12.14 v3.5.0（2027-01-01 23:45）：外部播放短链接管理

- 用户讨论过程：先提出随包 VLC（未采纳），再提出用 ffmpeg 自建播放器（未采纳），最后确定“不转码、不内嵌，给外部播放器一个受控串流地址”。用户明确要求：侧栏管理入口、固定短路径、6–12h 自动关闭且到时间真实断流、可删除/延长/提前结束；设置页增加时长预设 `10m/30m/1h/6h/12h/无限制/自定义` 与协议；UI 与原版简洁风格一致。
- 后端 `internal/streamlinks/store.go`：
  - 数据文件 `${dataDir}/external-playback.json`（0600）；`Settings{DefaultDurationSeconds,Protocol}`，`DefaultDurationSeconds=-1` 表示无限制，默认 6h/HTTP；`Grant{FileID,UserID,Code,Protocol,CreatedAt,ExpiresAt}`。
  - 六位短码 `crypto/rand` 取自 `23456789abcdefghjkmnpqrstuvwxyz`（去除 0/o/1/i/l），按文件固定并持久化；Open 对仍有效通道原样返回，不改变 code/protocol/expiry；过期/手动撤销后 grant 移除但 code 保留，重新开启恢复同地址；List/Get/Resolve 会清理过期；Extend 支持追加有限时长或设 unlimited；Revoke/RevokeAll。
  - `internal/app/external_playback.go`：`/api/external-playback/settings` GET/PUT（仅 owner/admin），`/links` GET/POST/DELETE（全部结束），`/links/{fileId}` GET/DELETE，`/links/{fileId}/extend` POST；`/s/{code}/{name}` 是公开能力路径（无 Cookie/API Key），GET/HEAD、单段 Range、416、`Cache-Control: private,no-store`；Range 读复用 `transfer.Downloader` 和 v3.4.1 热下载客户端。到期 watcher 在 channel 到期时 `cancel()` 活动流；延长会在旧到期时间重新检查并续等；手动 DELETE/全部结束通过活动流注册表立即 cancel。授权信息持久化，失效后新请求 404。
  - `internal/app/webdav.go`/`app.go`：extraAPI 加载 streamlinks store；配置 `dataDir`；管理接口经 security+CSRF，`/s/` 只经 security。HTTP 基址在开启局域网时用 `networkURLFor` 的 LAN IP，否则用 loopback；HTTPS 用 `lanPWAURL`（或持久化 HTTPS 端口），设置中 HTTPS 仅 `lan.HTTPSRunning() && pwaUrl != ""` 可选。
- 前端：
  - 侧栏 `__root.tsx` 在「共享给我」与「存储」之间新增 `External playback`（icon gravity-ui/play，capability `system.manageUsers`）；设置 `_settings.tsx` Security 组 Local network 下新增子页；移动端账户页快捷入口（不增底部第六项）。
  - `routes/external-playback.tsx` + `features/streams/external-playback-page.tsx`：列表/空状态/全部结束；每行文件名、固定 URL、剩余时间、到期时间；操作复制链接、二维码、延长（弹窗：+10m/+30m/+1h/+6h/+12h、自定义值+分钟/小时/天、不自动关闭）、结束确认（单条/全部）；无限制链接隐藏延长并显示 No automatic expiry；倒计时每秒更新，到期自动 refetch 移除。
  - `_settings.settings.external-playback.tsx`：默认时长 Select（5 预设+无限+自定义，自定义 1 分钟–365 天、单位 min/hour/day、Apply），协议 Select（HTTP 推荐、HTTPS 仅可用时）；仅影响新链接；保存用 `updateExternalPlaybackSettings` PUT 全量；query cache 更新。
  - `features/streams/external-playback-button.tsx` 集成到 `file-preview-dialog.tsx` 的 video/audio 头部：点击 POST 创建/复用链接，成功后自动复制 URL + toast（显示“不自动关闭或可在外部播放中结束”），仅 `system.manageUsers` 可见；`api.ts` 使用 apiFetch + zod schema；`durations.ts` 处理单位/格式化/校验。
  - 四语言新增 59 条文案（含错误提示）。
- 测试：
  - `internal/streamlinks/store_test.go`：短码字符/长度/稳定/复用、持久化重载、延长、unlimited、撤销、过期、RevokeAll、设置归一化。
  - `internal/app/external_playback_test.go`：Range 表、206/HEAD/416/Content-Range/Content-Type/Cache-Control、撤销后 404、过期后 404、未知短码 404、活动流取消。
  - 全量 `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` exit 0；UI tsc/vite build exit 0（165 precompressed assets）。
  - `ui/e2e/external-playback.spec.ts` Chromium+mobile：4 passed、2 skipped；桌面覆盖侧栏顺序、复制、二维码、+30m 延长、结束单条、全部结束、设置预设/自定义 2 days/HTTPS、视频预览创建并自动复制；mobile 设置项通过，桌面专属跳过。
  - 真实二进制临时 smoke（端口 18821，临时数据目录）：`GET /s/doesnotexist` 404、未登录 `GET /api/external-playback/settings` 401、应用启动正常；清理完成。
- 已知边界/未验证：
  - 内置浏览器播放器未改；之前讨论的“内置字幕/音轨选择”未实现。外部播放用于 VLC/MPV/手机播放器处理编解码、多音轨、字幕。
  - `/s/` 是 bearer 能力链接，有效期内任何能访问它的客户端可读该文件；短码固定，关闭期间 404，重新开启复用同码。
  - 局域网关闭时 HTTP 地址为 loopback，只能本机播放器用；LAN IP 变化后旧地址失效。HTTPS 需目标播放器信任本机 CA。
  - 真实 VLC/MPV/手机播放器取流、真实到期断流尚未用户验证。
- 发布：commit `618b1f4`，ci #28（53159364845）success、release #23（53159368085）success；资产 Teldrive-Setup-3.5.0.exe 20747KB、teldrive-2-win64.zip 26911KB、SHA256SUMS。

### 12.15 v3.6.0（2027-01-02 12:25）：播放预读缓冲可调（默认 128 MiB）

- 触发：用户反馈高码率视频中途仍卡；在场日志确认 `onimai-to-z-admin/transfer_v1_to_z.py` 后台转存在跑（77 GB 总量约 13% 时上传约 5.3 MB/s、分片 PUT 35–45s/128 MiB），同时本机 Edge 内置播放器连续 Range；旧 `download-read-buffers=32`（4 并行）只剩约 6–8 秒高码率余量。用户确认先把缓冲做成可调并默认 128 MiB，预设 + KB–GB 自定义。
- 后端：
  - 新 `internal/streambuffer/store.go`：`DefaultBytes=128 MiB`、`MinBytes=1 MiB`、`MaxBytes=4 GiB`、`ChunkBytes=1 MiB`；`NormalizeBytes` 向上取整到 1 MiB；`Store{path,mu,bufferBytes}` 线程安全；`Load/Settings/SetBufferBytes/BufferChunks`；数据文件 `stream-buffer.json`（0600，临时文件+rename）；坏 JSON/越界启动报错。
  - `internal/telegramstore/gotd.go`：默认 `defaultTelegramReadBuffers=128`；新增 `WithDownloadReadBuffersFunc(func() int)`，`GotdStorage.readBuffers()` 取动态值，`OpenRange` 与无池 `OpenDownloadSession` 使用；池会话已在创建时捕获块数。`download_pool.go`：`DownloadClientPoolConfig.ReadBuffersFn`，每次 `OpenDownloadSession` 取最新块数。
  - `internal/app/playback_settings.go`：`GET/PUT /api/playback/settings`（owner/admin `authorizeManager`），PUT `{bufferBytes}`；响应 `{bufferBytes,minBufferBytes,maxBufferBytes,chunkBytes}`；越界 422 `invalid_buffer_size`，写失败 500；`webdav.go`/`app.go` 经 security+CSRF 挂载；`telegram_components.go` 从 `datadir.Dir()/stream-buffer.json` 加载并注入。
  - `internal/config/config.go` 移除 `DownloadReadBuffers`（旧键被忽略仍可加载）；`config_test.go` 验证 `download-read-parallel=6` 仍生效；`config.sample.toml` 清理旧 `download-client-pool` 与 `download-read-buffers`。
- 前端：
  - 设置导航 Preferences 新增 `Playback`（`/settings/playback`，capability `system.manageUsers`，图标 PlayIcon 与外部播放共用），位于 Uploads 后、Appearance 前；不动手机底部导航。
  - `ui/src/features/playback/buffer.ts`：单位因子 KiB/MiB/GiB、预设 [32,128,256,512,1024] MiB、`splitBuffer`、`bufferUnitLimits`、`alignedBufferBytes` 向上取整；`api.ts` zod schema + queryOptions + update；`query-keys.ts` 加 `playbackSettings`。
  - `_settings.settings.playback.tsx`：读取失败/加载中状态；Select 预设立即保存，自定义 NumberField + 单位 Select + Apply；无效显示 `Enter a buffer size between 1 MiB and 4 GiB.`；说明“每条活动播放流预算/并发各自占用/仅新播放请求生效，需重开视频或重启外部播放器”；保存成功写 query cache；四语言 17 条文案。
- 验证：`go test -count=1 -short ./internal/streambuffer/ ./internal/telegramstore/ ./internal/config/` PASS；全量 `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` exit 0；UI `tsc --noEmit`、`vite build` exit 0（166 assets）；Playwright `e2e/playback-settings.spec.ts --project=chromium --project=mobile` 2 passed（默认 128、256 预设、自定义 64 MiB、1536 KiB→2 MiB、GiB 1 预设请求体）；临时真实二进制（临时数据目录、端口 18822）GET/PUT `/api/playback/settings` 未登录均 401。
- 决策/边界：**不做缓存自动调节，不做播放时自动上传让路**（用户明确）。缓冲是每活动播放流的内存预读预算，非磁盘缓存；不跨 Range/分片复用，不增加平均吞吐；多流各自占用；改设置只对新的播放请求生效。`stream-buffer.json` 与 `config.toml` 分离，默认 128 MiB。
- 发布：commit `32fdcdb`，ci #30（53247555045）success、release #24（53247559891）success；资产 Teldrive-Setup-3.6.0.exe 20763KB、teldrive-2-win64.zip 26925KB、SHA256SUMS。
- 下一步讨论（已于 v3.7.0 实现，见 §12.16）：文件列表选中单个视频/音频后直接「外部播放」的入口（FileSelectionToolbar 图标按钮 + Toast QR + 桌面右键，保留预览按钮）。

### 12.16 v3.7.0（2027-01-02 12:50）：外部播放快捷入口（选中操作栏 + 桌面右键）

- 用户确认做推荐方案：文件列表选中单个视频/音频 → 底部操作栏播放图标 → 一键创建/复用链接、自动复制、Toast 带二维码/管理入口；同时加桌面右键媒体文件菜单；保留预览顶部按钮。
- 实现：
  - 新 `ui/src/features/streams/use-open-external-playback.ts`：共享 mutation hook。成功后 `invalidateQueries(externalPlaybackLinks)`、`copyText(link.url)`、`toast.success("External playback link copied", {description, action: {label:"QR code", onClick: navigate({to:"/external-playback", search:{qr: link.fileId}})}})`；复制失败 toast.error 也带 QR action；失败 toast 保留“无法开始”。
  - 新 `ui/src/features/streams/media.ts`：`isExternalPlayableFile(file)` = active + `previewMedia` kind video/audio（MIME 前缀 + 扩展名回退，MKV 可识别）。
  - `external-playback-button.tsx` 改用共享 hook（去掉内部 mutation/复制逻辑），保持 owner/admin gating，新增 Toast QR action。
  - `routes/external-playback.tsx`：`validateSearch` 解析可选 `qr`；`external-playback-page.tsx` 用 `useSearch({from:"/external-playback"})`，加载 links 后按 fileId 自动 `setQrLink`，`handledQr` ref 防关闭重开；关闭弹窗 navigate 清除 `qr` 查询参数（replace）。
  - `file-selection-toolbar.tsx`：新增 `onExternalPlayback?` prop，单文件时渲染 PlayIcon icon-only Button（aria-label `External playback`），与其它操作一样受 pending 禁用。
  - `file-manager.tsx`：`canManageExternalPlayback = user.capabilities.includes("system.manageUsers")`；选中单文件且 `isExternalPlayableFile` 时传回调；`contextMenu` state `{file,x,y}`；`FileBrowser.onFileContextMenu` callback 对媒体返回 true、非媒体 false；右键媒体会切 activePane + 单选该文件；菜单操作关闭并 mutate。
  - 新 `file-context-menu.tsx`：`role="menu"` 自定义 fixed 菜单，显示文件名 + PlayIcon「外部播放」；`left/top` 按窗口夹取（232×104 预留）；挂载聚焦菜单项，Esc/window pointerdown 外部/resize/scroll 关闭；按钮 disabled pending；菜单自身右键 preventDefault。
  - `file-browser.tsx`：`FileBrowser`/`FileCollection` 增加 `onFileContextMenu(file,x,y)=>boolean`，`GridListItem.onContextMenu` 合并；true 才 preventDefault，保证非媒体原生菜单。
  - i18n：新增 `File actions` 四语言（zh-CN 文件操作、zh-TW 檔案操作、ja ファイル操作、ko 파일 작업）；其余复用已有外部播放键。
- 测试：新 fixture text 文件 + POST 后 links.push 同步；`external-playback.spec.ts` 新增 2 条 Chromium 用例（选中操作栏：非媒体无按钮、视频按钮创建复制、Toast QR 直达 `/external-playback?qr=` 并打开 URL；右键：非媒体无自定义 menu、媒体菜单项创建外链）；`external-playback.spec.ts` + `playback-settings.spec.ts` 双 project = 8 passed / 4 skipped（桌面用例在 mobile skip）；UI tsc、vite build（167 assets precompressed）exit 0。无后端改动。
- 边界：多选不显示按钮；右键会替换选择为目标文件；仅 owner/admin；共享/分享页未加入口；手机端选中操作栏逻辑复用但本轮移动端只回归设置页，真机触摸选中待确认。
- 发布：commit `3713689`，ci #32（53249468464）success、release #25（53249472246）success；资产 Teldrive-Setup-3.7.0.exe 20766KB、teldrive-2-win64.zip 26927KB、SHA256SUMS。
