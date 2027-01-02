# Teldrive Portable v3

**Windows 上双击即用的个人网盘。** 一个 `teldrive.exe` + 一个内嵌的 SQLite 数据文件 + 浏览器里的网页界面：把 Telegram 变成自己的网盘，支持文件管理、上传下载、分享、WebDAV 挂载盘、局域网伴侣访问、自动备份上传到 Telegram 备份频道。

[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)
![Platform](https://img.shields.io/badge/platform-Windows%2010%2F11-0078D6.svg)
[![Release](https://img.shields.io/github/v/release/w32394045-dotcom/teldrive-portable?label=release)](https://github.com/w32394045-dotcom/teldrive-portable/releases)

## v3 的大变化

- **没有独立的 GUI 程序，托盘内置在 `teldrive.exe`**：普通启动不显示黑色控制台，托盘图标常驻并自动打开浏览器页面。关闭浏览器不会停止服务；左键点击托盘重新打开页面；右键菜单可“复制链接 / 打开浏览器 / 退出”，只有点托盘“退出”才会停止服务。再次双击只会打开浏览器页面，不会启动第二份服务或第二个托盘图标。
- **彻底去掉 PostgreSQL**：没有 `pgsql\` 目录、没有 5433 端口、没有 initdb、没有“初始化数据库”。数据存在进程内的单文件 SQLite（纯 Go，`CGO_ENABLED=0`，WAL 模式，单写多读），启动毫秒级。
- **数据不再放在解压目录里**：固定放在 `%LOCALAPPDATA%\Teldrive\`（可用 `data-dir` 或环境变量 `TELDRIVE_DATA_DIR` 覆盖）。解压新包、换 exe、把程序挪到别的文件夹、重启电脑都不会碰数据；程序绝不会自动重建或清空数据库。升级时 schema 迁移按版本增量执行，迁移前自动 `VACUUM INTO` 备份到 `backups\`。
- **登录真正保持**：用户、会话、刷新令牌都在 `teldrive.db` 里，`config.toml`（含本机密钥）和 `vault` 也都在数据目录；关浏览器、重启程序、重启电脑、换端口后依然保持登录。
- **自动备份上传**：在网页「设置 → 备份」开启后立刻在后台排队第一份快照，之后由服务端任务队列按时自动生成并上传到你的 Telegram 备份频道（不需要浏览器开着）；失败自动退避重试、状态可见；可选密码加密与内容勾选。
- **旧版数据自动导入**：首次启动 v3 时，如果发现旧的便携包（exe 同目录、上一级目录或 `下载` 里的 `teldrive-2-win64*`），会沿用同一旧包的 `config.toml` 密钥，并把旧 PostgreSQL 数据导入新的 SQLite。旧目录只读：导入是在临时副本上启动旧数据库完成的，原目录不动；导入后逐表校验行数。**升级前请先彻底退出旧版 Teldrive**（旧库被占用时会跳过并在下次启动重试）。
- **WebDAV 挂载更稳**：挂载时自动检查并修复前置条件（WebClient 服务与注册表，需要时弹一次 UAC 并重启 WebClient 使其生效）；需要管理员权限的修复由独立的短生命周期提权 helper 进程完成，主程序始终保持普通用户权限、无需重启；映射盘在普通用户会话中创建，使用 `\\127.0.0.1@端口\webdav`；自动清理旧端口/旧凭据的残留映射；绝不以管理员令牌创建映射（那样资源管理器看不到盘符）；重启后服务就绪时自动重连；失败时带上真实原因。
- **局域网端变成直达客户端（v3.3.0/v3.3.1）**：电脑端「设置 → 局域网」显示二维码与地址；v3.3.1 起自动开启局域网 HTTPS（默认 HTTP 端口 +1，例如 `18788`），设置页提供两步二维码：先扫码安装一次性本机 CA 证书，再扫码打开 `https://局域网IP:18788/` 安装 PWA。电脑批准一次后，手机直接以电脑主人的身份使用完整 Teldrive 后端——生成 API、文件、上传下载、分享、备份、系统设置与 WebDAV 配置都走同一套 API，不再要求输入 API 密钥；头像、图片、视频流、下载等原生浏览器请求通过 HttpOnly 设备 Cookie 自动认证。手机端有独立底部导航外壳与移动端视频横竖屏/全屏控制，并带完整 PWA 清单、图标、安装面板、Service Worker 离线壳。
- **外部播放（v3.5.0）**：侧栏「外部播放」管理临时通道；在视频/音频预览点击「外部播放」即生成固定短链接并复制，支持二维码、延长、提前结束与全部结束。设置 → Security → 外部播放可配置默认时长（10 分钟 / 30 分钟 / 1 小时 / 6 小时 / 12 小时 / 无限制 / 自定义）和 HTTP/HTTPS 协议；到期或手动结束后服务端硬关闭并终止正在播放的流。适合把长片交给 VLC/mpv/手机播放器直接拉流，不改文件、不转码。
- **播放缓冲可调（v3.6.0）**：设置 → 偏好设置 → 播放 → 流式缓冲，默认 128 MiB（由 32 MiB 提升），预设 32 MiB / 128 MiB / 256 MiB / 512 MiB / 1 GiB，也可自定义 KiB / MiB / GiB（1 MiB–4 GiB，按 1 MiB 向上取整）。这是每条活动播放流的服务端预读内存；保存后对新的播放请求立即生效，无需重启，已打开的流需重新打开视频或重启外部播放器。旧 `download-read-buffers` 配置项被忽略。
- **外部播放快捷入口（v3.7.0）**：文件列表选中单个视频/音频后，底部操作栏出现播放图标，一键创建/复用链接并自动复制，提示里的「QR 码」直接打开对应二维码；桌面端右键音视频文件也有「外部播放」菜单，非音视频仍用系统右键菜单。仅所有者/管理员可用，预览顶部按钮保留。

## 下载与安装

发布页提供三种资产：

| 资产 | 说明 |
| --- | --- |
| `Teldrive-Setup-<版本>.exe` | **推荐**。按用户安装到 `%LOCALAPPDATA%\Programs\Teldrive`，开始菜单快捷方式，可选桌面图标与开机自启，无需管理员权限。卸载默认保留数据（会单独询问是否删除）。 |
| `teldrive-2-win64.zip` | 绿色包：解压后只有 `teldrive.exe` 与 `使用说明.txt`，双击即用。 |
| `SHA256SUMS` | 两个包的 SHA-256 校验值。 |

**关于 SmartScreen**：本项目目前没有代码签名证书。未签名的 `Setup.exe` 首次运行仍可能被 SmartScreen 提示一次；安装后的 `teldrive.exe` 是本地文件，通常不再提示。绿色包是网络来源的 zip，可先右键 zip → 属性 → 勾选“解除锁定”再解压以减少提示。要彻底消除提示需要 Authenticode 代码签名证书（工作流已按未签名如实标注，不声称已签名）。

## 快速开始

1. 运行 Setup 安装包，或解压绿色包后双击 `teldrive.exe`；
2. 程序创建 `%LOCALAPPDATA%\Teldrive\`（`config.toml` 首次自动生成并写入随机密钥，`teldrive.db` 自动创建），启动服务并打开浏览器；
3. 在网页里用手机号或 QR 码登录 Telegram，「保持登录」默认开启；
4. 退出：右键托盘图标 →「退出」。关闭浏览器页面不会停止服务。开机自启（`--autostart`）时只启动服务和托盘，不打开浏览器。

默认地址 `http://127.0.0.1:18787/`；端口被占用时自动顺延并把实际端口记在数据目录的 `port` 文件里。

## 数据目录

```
%LOCALAPPDATA%\Teldrive\
  teldrive.db (+ -wal/-shm)   主数据库（SQLite，WAL）
  config.toml                 本机配置与随机密钥（0800 权限语义，请勿外传）
  port                        最近一次实际监听的地址
  logs\teldrive.log           轮转日志（每份 10 MB，保留 5 份）
  backups\                    升级前自动备份 pre-migrate-v*.db 等本地快照
  tmp\                        上传/导入临时文件
  legacy-import.json          旧版数据导入报告（行数统计）
```

设置页与旧版设置的 JSON 文件（金库、备份计划、WebDAV 开关、挂载凭据、局域网设备、保存设置等）也都在这个目录里。

## 功能

| 功能 | 说明 |
| --- | --- |
| Telegram 登录 | 手机号 / QR 码 / 2FA 密码，API 密钥登录；保持登录默认开启 |
| 文件管理 | 列表/网格、上传/下载/重命名/移动/复制/删除/回收站、搜索（正则与相似度模糊匹配）、分享（密码/有效期/次数/权限）、保存到这台电脑 |
| 上传下载 | **默认后端直读上传**：点击上传由 Windows 原生选择框选文件/文件夹，服务端直接读取源路径并交给持久化任务（不复制缓存，关闭页面/重启后继续）；设置里可切回浏览器上传。拖拽/粘贴（含文件夹与截图）走浏览器上传兜底；两种方式完成后自动刷新文件列表。支持固定首选分片或用户指定范围的随机分片（随机默认关闭；关闭时保持原 512 MiB 首选分片与界面，开启默认 512–1024 MiB、按 16 MiB 步进，每个文件独立取值），以及并发、加密、断点续传与重试 |
| 多用户与权限 | 首位用户为 owner，可设 admin/user、禁用用户；会话管理；API 密钥 |
| 设置金库 | AES-256-GCM + PBKDF2(SHA-256, 60 万次) 封装 signing-key/data-key/加密密钥 |
| 备份与恢复 | 逻辑索引快照上传 Telegram 备份频道（用户/频道/文件/分片/分享等，可选加密密钥）；可选密码加密；恢复支持覆盖/合并、输入确认、上传中保护 |
| WebDAV | 标准 WebDAV 方法（golang.org/x/net/webdav，含 LOCK/UNLOCK/PROPFIND/PUT/COPY/MOVE），支持 rclone 与资源管理器；一键挂映射盘 |
| 局域网伴侣访问 | 电脑端二维码/地址（v3.3.1 起含两步扫码：安装本机 CA 证书 → 打开受信任局域网 HTTPS）→ 手机扫码申请 → 电脑端批准 → 手机直接使用完整本地 API（无需 API 密钥；媒体/下载共用设备 Cookie）；可随时撤销；移动端独立底部导航、单击打开、视频横竖屏切换与全屏；PWA 应用清单/安装面板/离线壳（HTTPS 下真正可安装，Service Worker 可用）。局域网地址自动选择真实 Wi-Fi/以太网网卡，排除代理 TUN、VPN 与虚拟机虚拟网卡（不写死网段） |
| 外部播放 | 文件列表选中单个视频/音频后可从底部操作栏创建/复用链接并自动复制，提示的 QR 码直达对应二维码；桌面右键音视频同样有「外部播放」；预览顶部按钮保留。稳定六位短码路径 `/s/短码/文件名`，无 Cookie/API Key 即可交给外部播放器；管理页显示剩余时间并支持复制、二维码、延长、结束单条/全部；设置页可设默认有效时长（10 分钟、30 分钟、1 小时、6 小时、12 小时、无限制、自定义 1 分钟–365 天）和 HTTP/HTTPS 协议；到期/结束会取消活动流；通道持久化到数据目录 `external-playback.json` |
| 播放缓冲 | 设置 → 偏好设置 → 播放 → 流式缓冲：默认 128 MiB，预设 32 MiB/128 MiB/256 MiB/512 MiB/1 GiB，自定义 KiB/MiB/GiB（1 MiB–4 GiB，1 MiB 取流块向上取整）；每条活动播放流独立预算，持久化到数据目录 `stream-buffer.json`；保存即对新的 Range 播放请求生效，浏览器内置与外部播放共用 |
| 后台与定期任务 | SQLite `jobs`/`periodic_jobs`：上传清理、事件清理、回收站清理、永久删除、孤儿分片清理、定期备份；队列暂停/恢复、周期任务增删改、重试/取消/清理 |
| 用户事件 | 文件/上传/分享/频道变化写入 `user_events`，SSE 实时推送到界面（SQLite 触发器 + 轮询唤醒） |
| 界面 | 五种语言（简中/繁中/英/日/韩）、深浅色主题、移动端适配 |

## 命令行

```
teldrive.exe                         启动服务与托盘并打开浏览器（双击等价）
teldrive.exe --autostart             静默启动（开机自启：只显示托盘、不打开浏览器）
teldrive.exe run -c config.toml      前台运行（开发/高级用法）
teldrive.exe check -c config.toml    校验配置并初始化依赖
teldrive.exe version                 查看版本
```

配置优先级：默认值 < `config.toml` < `TELDRIVE_*` 环境变量 < 命令行标志。旧版 v2 的 `[database] url/schema/...` 键会被忽略，不再使用。

## 从源码构建

```powershell
# 1. 构建网页界面（Go 二进制内嵌 ui/dist）
cd src/teldrive-2/ui; bun install --frozen-lockfile; bun run build
# 2. 构建后端（纯 Go，无 CGO）
cd ..; $env:CGO_ENABLED="0"; go build ./...
go vet ./internal/... ./cmd/...
go test -count=1 -short ./...
# 3. 打包绿色包与校验
go build -trimpath -ldflags "-s -w -X main.version=v3.0.0" -o ../../dist/teldrive-2-win64/teldrive.exe ./cmd/teldrive
python ../../tools/make_bundle.py ../../dist/teldrive-2-win64 --public
python ../../tools/make_zip.py ../../dist/teldrive-2-win64 ../../dist/teldrive-2-win64.zip
python ../../tools/verify_bundle.py ../../dist/teldrive-2-win64.zip
# 4. 安装包（需要 Inno Setup 6）
ISCC.exe /DVersion=3.0.0 /DSourceExe=<...>/dist/teldrive-2-win64/teldrive.exe /DOutputDir=<...>/dist tools/installer/teldrive.iss
```

GitHub Actions：`.github/workflows/ci.yml` 在 push/PR 上跑界面构建 + `gofmt`/`go build`/`go vet`/`go test -short`；`.github/workflows/release.yml` 在 `v*` 标签上构建绿色包、Setup 安装包与 `SHA256SUMS` 并发布 Release。

## 数据库与 SQL

- schema 与迁移：`src/teldrive-2/db/sqlite/migrations/*.sql`（`0001_schema.sql` + `0002_triggers.sql`），编译时嵌入；运行时 `internal/database.Migrate` 按版本应用并记录在 `schema_migrations` 表与 `PRAGMA user_version`；数据库比程序新时拒绝打开（`ErrSchemaTooNew`）。
- 查询：`src/teldrive-2/db/sqlite/queries/*.sql`，`sqlc.yaml` 使用 sqlite 引擎生成到 `internal/db/sqlcgen`；少量 sqlc SQLite 解析器不支持的语句（递归 CTE+UPDATE 等）在同目录 `manual.go`/`locks_manual.go` 手写维护。重新生成后需删除生成文件里多余的 `github.com/jackc/pgtype` import。
- 并发模型：单写连接（`MaxOpenConns=1`、`BEGIN IMMEDIATE`）+ 只读连接池（WAL、`query_only`）；写事务短小、不做网络 IO；批量操作在事务内逐行执行。
- 驱动：`modernc.org/sqlite`（纯 Go），包装驱动把所有时间参数写成定宽 UTC 文本 `2006-01-02 15:04:05.000000000+00:00`，并注册 `td_now()/td_now_plus()/td_uuid()/td_similarity()/td_regexp()/td_b64decode()` SQL 函数。

## 旧版数据导入

- 自动触发条件：数据目录里没有 `legacy-import.json` 且 `users` 表为空；发现旧包（含 `pgsql/bin/pg_ctl.exe`、`data/pgdata`、`config.toml`）且旧 PostgreSQL 未运行。
- 流程：选择 `users` 行数 > 0 的最新旧包 → 沿用该包的 `config.toml`（保证 data-key 与加密会话匹配）→ 复制 `pgdata` 到 `tmp/legacy-pg-*` 并在随机本机端口启动临时 PostgreSQL → 用 `pgx` 只读读取 → 在一个 SQLite 事务里写入 `users/channels/bots/bots计数/files/file_parts/upload_sessions/upload_parts/file_shares/file_access_grants/file_view_states/api_keys/sessions/audit_events` → 逐表比对行数 → 停止并删除临时目录 → 写 `legacy-import.json`。
- 原始旧目录不被写入；旧 PostgreSQL 若仍在运行则跳过本次并提示，下次启动重试。旧版 `telegram_login_flows`、`idempotency_keys`、`user_events` 等临时数据不导入。
- 旧包内的其它设置文件（备份/WebDAV/金库等 JSON）不在导入范围。

## 目录结构（仓库）

```
src/teldrive-2/          Go 后端（internal/* 领域包、cmd/teldrive 入口、ui 网页界面、db/sqlite 数据库）
tools/                   打包：make_bundle.py / make_zip.py / verify_bundle.py / installer/teldrive.iss
.github/workflows/       ci.yml（日常检查）+ release.yml（标签发布）
.dsh/skills/teldrive-v3-migration/  本项目 v3 改造的完整决策、进度与验收清单
```
