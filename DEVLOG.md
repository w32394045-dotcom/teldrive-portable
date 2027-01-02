# Teldrive Portable v3 开发日志

## 0. 元信息

| 项 | 值 |
| --- | --- |
| 项目 | Teldrive Portable v3（仓库 `w32394045-dotcom/teldrive-portable`） |
| 最近更新 | 2027-01-02（Asia/Shanghai） |
| 最新版本 | v3.7.0，tag `v3.7.0` = `3713689` |
| 详细交接 | `.dsh/skills/teldrive-v3-migration/SKILL.md`；长期记忆 `~/.dsh/skills/teldrive-memory/SKILL.md` |
| 依据 | 用户反馈原话、GitHub Actions 运行结果、Release 资产、本机命令输出、`%LOCALAPPDATA%\Teldrive\logs\teldrive.log` |
| 标注约定 | **已实测**＝本机实际运行/查询过；**待真机**＝模拟或单测过关但未在真实手机确认；**推断**＝未直接验证 |

## 1. 当前发布基线

| 版本 | 代码提交 | 关键内容 | CI / Release | 产物 |
| --- | --- | --- | --- | --- |
| v3.7.0 | `3713689` | 外部播放快捷入口：文件列表选中操作栏 + Toast 二维码直达 + 桌面右键菜单 | CI #32（53249468464）/ Release #25（53249472246），均 success | Setup 20766 KB、zip 26927 KB、SHA256SUMS |
| v3.6.0 | `32fdcdb` | 播放预读缓冲可调：默认 128 MiB，预设 32 MiB–1 GiB，自定义 KiB–GiB，保存后对新播放请求即时生效 | CI #30（53247555045）/ Release #24（53247559891），均 success | Setup 20763 KB、zip 26925 KB、SHA256SUMS |
| v3.5.0 | `618b1f4` | 外部播放：固定短链接、二维码、到期硬关闭、时长/协议设置 | CI #28（53159364845）/ Release #23（53159368085），均 success | Setup 20747 KB、zip 26911 KB、SHA256SUMS |
| v3.4.1 | `f5e7e52` | 视频 Range 请求复用热 Telegram 下载客户端，修复打开慢/反复缓冲 | CI #26（53152340642）/ Release #22（53152345307），均 success | Setup 20692 KB、zip 26849 KB、SHA256SUMS |
| v3.4.0 | `d6b8c55` | 可选随机上传分片大小（用户范围，默认 512–1024 MiB） | CI #24（53150520734）/ Release #21（53150527522），均 success | Setup 20701 KB、zip 26848 KB、SHA256SUMS |
| v3.3.2 | `302a40e` | 修复 `/storage` 必然 500 | CI #21（53119933524）/ Release #20（53119938742），均 success | Setup 20693 KB、zip 26845 KB、SHA256SUMS |
| v3.3.1 | `75b777b` | 局域网 HTTPS + 本机 CA 引导，手机可安装 PWA | CI #19（53071833174）/ Release #19（53071837213），均 success | Setup 20698 KB、zip 26843 KB、SHA256SUMS |
| v3.3.0 | `788c3cd`（tag/main 随后 `3323acc`） | 局域网直达客户端、扫码、移动端外壳、PWA、视频横竖屏 | CI #17（52983193203）/ Release #18（52983154702），均 success | Setup 20661 KB、zip 26796 KB、SHA256SUMS |

发布页：https://github.com/w32394045-dotcom/teldrive-portable/releases

## 2. v3.3.0 — 局域网直达客户端（2026-12-31）

### 触发

用户反馈局域网端交互不可用，评价“傻逼式的交互……几乎全都要重做”，明确要求：

- 电脑端增加扫码入口、完整 PWA；
- 手机 / 其他设备端重写，底层“完全移植本地的 api 接口”，直接连接电脑后端；
- 视频支持横屏 / 竖屏切换；
- 质疑“已经在电脑端授权过了为什么还要再用 api 验证一遍”。

### 根因与修复

- **重复 API 密钥登录**：设备 token 原本只在 `networkGuard` 被识别；生成 API 的 security 只接受 `X-Api-Key` / Bearer / `teldrive_access` Cookie，不认 `X-Teldrive-Device`。批准后 `/api/v1/me` 仍 401，被弹回 API 密钥登录页。
- **统一认证**：`teldrive_device` HttpOnly Cookie（claim 时下发）与 `X-Teldrive-Device` header 并存；`apiDeviceCredential` 将设备凭据桥接为生成 API 的 `X-Api-Key`；`authorizeManager` 接收 `lanaccess.Store`；`webdav.Browser` 改用 `deviceAuthenticator`；`deviceSessionCookieBridge` 兼容只读 `teldrive_access` 的旧处理器。旧版已批准设备首个 API 请求自动补 Cookie。
- **手机端**：新增底部五栏导航（文件 / 搜索 / 共享 / 任务 / 账户）、顶部品牌与搜索、无汉堡抽屉；触摸设备单击文件直接打开；选择工具条换行；远程端仅浏览器上传并隐藏“保存到电脑”等 PC 专属操作。
- **电脑端**：设置 → 局域网显示二维码 + 地址。
- **视频**：手机端原生 `<video>`，增加横屏 / 竖屏与全屏按钮；支持方向锁定则调用 `screen.orientation.lock`，否则旋转播放舞台兜底。
- **PWA**：manifest、192/512/maskable 图标、Apple Touch Icon、Service Worker（`teldrive-v3.3.0`）、`offline.html`、账户页安装面板。

### 验证（已实测）

- `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` 通过；UI `tsc --noEmit`、`vite build` 通过。
- Playwright 手机视口 390×844、Android UA、LAN 预览：登录申请页、底部导航、文件页、单击打开视频预览、横屏/竖屏按钮标签切换无 pageerror、电脑端 LAN 二维码页。
- localhost 验证 manifest 200、Service Worker 激活、缓存 `teldrive-v3.3.0`、offline 200、安装区存在。
- 截图目录（未入库）：`repro/mobile-v33/`。

### 失败与订正

- 首次 CI #16 / Release #17 失败：测试只接受 Unix 的 `text/javascript`，Windows runner 报 `application/javascript`；修正测试同时接受两种 MIME，提交 `3323acc`，强制更新 tag 后 CI #17 / Release #18 通过。
- 已知限制：LAN 开关仍需重启 Teldrive 才改变监听；LAN HTTP 非安全上下文，Chrome 不注册 Service Worker / 一键安装；真实手机视频方向锁未实测。

## 3. v3.3.1 — 手机 PWA：局域网 HTTPS 与本机 CA（2027-01-01）

### 触发

用户反馈原话：“电脑端的pwaok手机的pwa没有成功”。

### 根因

- 桌面端 `http://localhost` 是安全上下文，manifest 与 Service Worker 正常；
- 手机访问 `http://192.168.x.x:18787` 属于非安全来源，Chrome 禁用 Service Worker 与 `beforeinstallprompt`；只能使用普通“添加到主屏幕”快捷方式。这不是页面代码或手机操作问题。

### 改动

- `internal/app/lan_https.go`：局域网 HTTPS 监听复用同一个 root handler；默认使用 HTTP 端口 +1（当前 18788），端口写入 `lan-access.json` 的 `httpsPort` 并持久化。
- 数据目录 `tls/` 自动生成：本机 CA（ECDSA P-256，10 年）、服务器证书（365 天，到期前 30 天内自动续签；SAN 含当前物理 LAN IPv4、`127.0.0.1`、`::1`、`localhost`）；私钥 0600。
- `/api/lan/ca.crt` 下载本机 CA；`/api/lan/setup` 提供手机安装引导页（Android / iPhone 步骤 + 打开 HTTPS 按钮）。
- `/api/system/status` 新增 `pwaUrl`；局域网设置页改为两步二维码：
  1. 仅首次：扫描 HTTP `/api/lan/setup` 安装 CA；
  2. 打开 `https://<局域网IP>:18788/`，首次批准设备后安装 PWA。
- HTTPS 是不同 origin，之前的 HTTP 设备批准不会共享，需要在电脑端再批准一次；HTTP 入口保留。

### 验证

| 项 | 命令 / 路径 | 结果 | 标注 |
| --- | --- | --- | --- |
| 证书与信任 | `go test -count=1 -short ./internal/app -run TestLANHTTPS` | `TestLANHTTPSGeneratesTrustedCertificate`、`TestLANHTTPSStartServesWithGeneratedTrust` 均 PASS | 已实测 |
| 全量 Go | `go build ./...`、`go vet`、`go test -count=1 -short ./...` | 通过（exit 0） | 已实测 |
| UI | `tsc --noEmit`、`vite build` | 通过（exit 0） | 已实测 |
| 真机安装 CA / Chrome 安装 PWA | 用户 Android / iPhone | 未执行 | 待真机 |

### 失败与未决

- 曾有一次临时 Python HTTPS smoke 检查挂起，原因未确认；已确认 18819/18820 无残留监听、临时文件清理；Go 真实 TLS 测试通过。
- IP 变化后服务器证书需重启重签；LAN 开关仍需重启才改变监听。

## 4. v3.3.2 — 存储页必然报错（2027-01-01）

### 触发

用户截图 `http://127.0.0.1:18787/storage` 显示 `Something went wrong!`，原话：“修复每次打开存储都会弹出这个移动端未测但意思是全部端都会出现”。

### 基线（只读检查）

- 当前运行版本 v3.3.0（PID 10740，2026-12-31 22:52:26 启动）。
- `%LOCALAPPDATA%\Teldrive\logs\teldrive.log` 在 2027-01-01 17:26:17–17:26:35 记录 `GET /api/v1/storage/stats` 连续 `status=500`。
- 同请求错误：`request failed: list storage activity: sql: Scan error on column index 4, name "payload": unsupported Scan, storing driver.Value type string into type *json.RawMessage`。
- 结论：前端 route loader 因接口 500 reject 进入错误边界；根因在后端 SQLite 扫描。

### 根因

`internal/db/sqlcgen/storage.sql.go` 生成的 `ListRecentStorageActivity` 将 `user_events.payload` 直接 `rows.Scan` 到 `json.RawMessage`。SQLite 驱动 `modernc.org/sqlite` 对该 JSON 文本列返回 Go `string`，`database/sql` 不支持 `string` → `*json.RawMessage`。没有活动记录时查询为空不报错；账号已有文件 / 上传 / 分享等事件后必然 500。

### 改动

| 文件 | 改动 |
| --- | --- |
| `internal/db/sqlcgen/manual.go` | 新增 `ListRecentStorageActivityPayload`：用相同 SQL，先把 `payload` 扫描进 `[]byte`，再赋值 `json.RawMessage(payload)` |
| `internal/catalog/storage.go` | `StorageDashboard` 改调 `ListRecentStorageActivityPayload` |
| `internal/db/sqlcgen/manual_storage_test.go` | 新增真实 `modernc.org/sqlite` 回归测试，建 `user_events` 表并插入两条事件 |
| `.github/release-notes.md` | 新增 v3.3.2 说明 |

未改前端代码；未手改生成文件；生成的旧 `ListRecentStorageActivity` 保留但不再被调用。

### 验证

| 项 | 命令 / 路径 | 结果 | 标注 |
| --- | --- | --- | --- |
| 回归测试 | `go test -count=1 ./internal/db/sqlcgen/ -run TestListRecentStorageActivityPayload` | PASS；两条事件 payload 完整、倒序、resource_id/occurred_at 正确 | 已实测 |
| 全量 Go | `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` | 全部通过（exit 0；app/catalog/sqlcgen ok） | 已实测 |
| 用户安装 v3.3.2 后打开 `/storage` | 真实用户数据 | 未执行 | 待用户确认 |

### 发布

- commit `302a40e` push main + tag `v3.3.2`；CI #21 success、Release #20 success。
- 资产：`Teldrive-Setup-3.3.2.exe` 20693 KB、`teldrive-2-win64.zip` 26845 KB、`SHA256SUMS`。
- 更新方式：托盘退出旧版 → 安装 v3.3.2 → 正常启动 → 重新打开“存储”。无需清缓存、重新登录或重新批准设备。

## 5. v3.4.0 — 上传可选随机分片大小（2027-01-01）

### 触发

- 用户原话：“去在上传增加随机分片大小（可以选择开启如果关闭则跟现在一样包括UI）”。
- 需求澄清：“但是随机就是用户指定的范围默认为512-1G”。

### 设计

- 新设置默认关闭。关闭时保留现有固定「首选分片大小」输入框与全部原有上传行为；开启后固定输入框替换为最小/最大范围输入框，默认 512–1024 MiB。
- 范围允许 64–2000 MiB，按 16 MiB 步进对齐，包含首尾；设置和原有上传设置一起保存在当前浏览器的 `teldrive.upload-settings.v2` 中。
- 浏览器上传：新建上传会话时选一次随机大小；服务端把 `partSize` 写入会话，恢复/重试仍使用原值，不会中途换分片重新切文件。
- 后端直读上传：桌面选择框确认后，批次任务按文件展开；每个文件独立用 `crypto/rand` 从范围取对齐值，并写入各自的持久化 `UploadSourceArgs.ChunkSize`。重试沿用该值。
- 未启用随机的旧任务、API 调用、WebDAV 与备份上传不受影响；本次不改 Telegram 登录、上传分片协议或数据库 schema。

### 改动

| 文件 | 改动 |
| --- | --- |
| `ui/src/features/uploads/store.ts` | `UploadSettings` 增加 `randomPartSize`、`randomMinPartSize`、`randomMaxPartSize`；读取/保存时归一化范围；新增 `partSizeForUpload` 供浏览器新会话使用 |
| `ui/src/routes/_settings.settings.uploads.tsx` | 增加随机开关；关闭时保持原「首选分片大小」行；开启时显示默认 512–1024 MiB 的最小/最大输入框并自动保持 min ≤ max |
| `ui/src/features/uploads/backend.ts`、`file-manager.tsx` | 后端直读请求携带 `randomPartSize`、`minPartSize`、`maxPartSize`；随机模式以一个合法的最小值填充旧 fallback 字段 |
| `internal/app/upload_api.go` | `/api/desktop/upload/pick` 接收并校验范围（默认 512–1024 MiB、允许 64–2000 MiB、min ≤ max），传入 `jobs.UploadBatchArgs` |
| `internal/jobs/upload_source.go` | `UploadBatchWorker` 对每个展开文件独立随机选择对齐分片；固定路径保持原 `normalizeUploadChunkSize`；选中值直接写入 source job |
| `ui/src/i18n/messages/{zh-CN,zh-TW,ja,ko}.json` | 新增随机开关、范围与输入框文案翻译 |
| 测试 | Go：`upload_source_test.go`、`upload_api_test.go`；Playwright：`file-manager.spec.ts` 新增三类用例 |

### 验证

| 项 | 命令 / 路径 | 结果 | 标注 |
| --- | --- | --- | --- |
| 随机后端行为 | `go test -count=1 -short ./internal/jobs/ ./internal/app/ -run ...` | 范围归一化、默认 512–1024 MiB、200 次抽样范围与 16 MiB 对齐、每文件独立选值调用、API 默认与非法范围校验全部 PASS | 已实测 |
| 全量 Go | `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` | exit 0；app、desktop、jobs、uploads 等包通过 | 已实测 |
| UI 构建 | `tsc --noEmit -p tsconfig.json`、`vite build` | exit 0；生产构建成功（161 precompressed assets） | 已实测 |
| 桌面视口 E2E | Playwright `e2e/file-manager.spec.ts --project=chromium --grep "upload settings\|random upload settings\|backend upload picker"` | 5 项通过：旧固定设置行为、默认关闭、范围编辑/自动约束/持久化、浏览器上传请求取值、后端直读请求携带范围 | 已实测 |
| 移动视口 E2E | 同上 `--project=mobile` | 4 项通过、1 项跳过（native backend picker 仅在本地电脑测） | 已实测 |
| 真实 Telegram 随机分片上传 | 安装 v3.4.0 后用户上传 | 未执行 | 待用户确认 |

### 订正与坑

- 范围输入初版 E2E 预期输入 600 后仍为 600；按现有统一“四舍五入到最近 16 MiB”规则实际为 608。修正测试预期，不改变用户输入归一化规则。
- 浏览器/后端两路都要接入，否则默认“后端直读上传”不会生效；后端按文件而非按批次取随机值，并用 jobs 的持久化参数锁定重试行为。
- 曾尝试用临时 Playwright 截图测试误带入整份 spec 的测试注册导致跑全套，已终止并删除临时文件；未提交测试产物。

### 发布

- commit `d6b8c55` push main + tag `v3.4.0`；CI #24 success、Release #21 success。
- 资产：`Teldrive-Setup-3.4.0.exe` 20701 KB、`teldrive-2-win64.zip` 26848 KB、`SHA256SUMS`。
- 更新方式：托盘退出旧版 → 安装 v3.4.0 → 设置 → 上传 → 需要时开启「随机分片大小」；默认关闭，原有布局/行为不变。真实 Telegram 上传与范围随机效果待用户确认。

## 6. v3.4.1 — 视频 Range 请求复用热下载连接（2027-01-01）

### 触发与诊断

- 用户反馈：播放视频无声音、打开加载慢、播放 1 秒卡 1 秒，“声音/缓存问题只在大体积或长时长文件出现”；另提出需要讨论并发访问能力，并澄清指同一个文件无法同时被并发访问。
- 只读用户数据：`Shang.Chi...DDP5.1.Atmos.H.264-MZABI.mkv` 大小 7,745,246,582 字节（7.2 GiB）、`video/x-matroska`、15 个 512 MiB Telegram 分片、未加密；`Onimai...mp4` 大小 384,139,012 字节、单分片。
- 声音根因（已实测）：读取本地源文件前 8 MiB，Matroska 音频 `CodecID = A_EAC3`（Dolby Digital Plus / DDP5.1 Atmos）。用 Edge Chromium 原生 `<video>` 直接打开本地文件 5 秒：`canPlayType('audio/mp4; codecs=ec-3')` 为空、`webkitVideoDecodedByteCount` 从 0 → 5,564,502、`webkitAudioDecodedByteCount` 保持 0。视频轨 H.264 可解码，但浏览器没有 E-AC-3 解码器 → 有画面无声音，与文件大小无直接因果，只是与该类长片音轨相关。短 MP4 的单分片/常见 AAC 不是同一问题。**本次不做音频转码**；需要服务端 ffmpeg/转码缓存方案，单列为待讨论决策。
- 卡顿根因（代码 + 日志证据，待用户实测确认）：用户配置中 `download-client-pool = false`，每个 HTTP Range 请求都会由 `OpenDownloadSession` 启动并认证一套新的 Telegram 客户端（4 条连接）；浏览器拖动/缓冲会发多个 Range 请求。`%LOCALAPPDATA%\Teldrive\logs\teldrive.log` 在 22:14–22:21 记录长片手机/本机多个 206 请求，单个请求耗时常见 2.7–9.6 秒，个别 30–54 秒；短 MP4 也有 3–24 秒请求。长片请求更多，因此更明显。
- 并发访问：代码中每个 Range 请求有独立的 `Downloader.Open`/`downloadReader`，没有全局或按文件互斥锁；但热连接关闭时每个请求都新建 Telegram 客户端，并发同文件会放大连接/认证成本与限流风险。本次只做连接复用，不新增按文件并发锁，也不改变谁可访问的权限模型。

### 改动

| 文件 | 改动 |
| --- | --- |
| `internal/app/telegram_components.go` | `DownloadClientPool` 改为始终创建并注入 `GotdStorage`；复用同一用户已认证下载客户端，仍保留 5 分钟空闲回收及 App 关闭清理 |
| `internal/config/config.go` | 移除已失效的 `download-client-pool` 配置字段；`download-read-buffers` 与 `download-read-parallel` 保留 |
| `internal/config/config_test.go` | 新增 `TestLoadAcceptsLegacyDownloadPoolSwitch`：带 `download-client-pool=false` 的旧配置仍能加载，并保留 48/6 的读取调优值 |

### 验证

| 项 | 命令 / 路径 | 结果 | 标注 |
| --- | --- | --- | --- |
| 配置兼容 | `go test -count=1 -short ./internal/config/ -run 'TestLoadAcceptsLegacyDownloadPoolSwitch|TestLoadReadsFileAndEnvironment' -v` | PASS | 已实测 |
| 下载池 | `go test -count=1 -short ./internal/telegramstore/ ./internal/app/` | PASS；池的共享/并发会话/回收/连接数已有测试通过 | 已实测 |
| 全量 Go | `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` | exit 0 | 已实测 |
| 真实网络大视频流畅度 | 用户安装 v3.4.1 后播放 | 未执行 | 待用户确认 |

### 发布

- commit `f5e7e52` push main + tag `v3.4.1`；CI #26 success、Release #22 success。
- 资产：`Teldrive-Setup-3.4.1.exe` 20692 KB、`teldrive-2-win64.zip` 26849 KB、`SHA256SUMS`。
- 更新方式：退出旧版 → 安装 v3.4.1 → 正常打开长视频；旧配置中的 `download-client-pool = false` 会被忽略，无需手动改配置。

## 7. v3.5.0 — 外部播放短链接管理（2027-01-01）

### 触发与方案

- 用户先讨论 VLC 外挂、ffmpeg 自建转码播放器，最后定下更简单的方向：**不内嵌播放器、不转码，让外部播放器直接读取 Teldrive 的临时串流地址**；浏览器只做文件/通道管理。VLC/MPV/手机本地播放器自己处理 E-AC-3/DDP、MKV、多音轨和内嵌字幕。
- 用户要求：侧栏新增管理入口，链接固定短路径按文件走，6–12h 自动关闭且到时间真正断流；可删除、延长时间、提前结束；设置中提供 `10m / 30m / 1h / 6h / 12h / 无时间限制 / 自定义`，以及协议选项。UI 保持简洁，不堆砌。
- 最终实现：侧栏「外部播放」在「共享给我」下、「存储」上；手机端不增底部第六项，改由账户页快捷入口 + 设置菜单进入。主管理页与设置子页分开：管理页管当前链接，设置页管生成规则。

### 改动

| 文件 / 包 | 改动 |
| --- | --- |
| `internal/streamlinks/store.go` | 新包：JSON 持久化（数据目录 `external-playback.json`，0600）；Settings（默认时长秒数/-1 无限制、protocol）；Grant（fileId、userId、六位短码、protocol、createdAt、expiresAt）；稳定短码（crypto/rand，字符集去除 0/o/1/i/l）；Open 复用有效通道、List/Get/Resolve/Extend/Revoke/RevokeAll、过期清理；设置归一化 |
| `internal/app/external_playback.go` | `/api/external-playback/settings`（GET/PUT）、`/links`（GET/POST/DELETE all）、`/links/{fileId}`（GET/DELETE）、`/links/{fileId}/extend`（POST）；owner/admin 鉴权；`/s/{code}/{name}` 公开能力路径（无 Cookie/API Key），GET/HEAD/单段 Range/416；到期 watcher 与手动结束取消活动流；响应含剩余时间、固定 URL、协议、unlimited；HTTP 默认局域网地址（未开局域网则 loopback），HTTPS 使用局域网 HTTPS 端口 |
| `internal/app/webdav.go`、`app.go` | newExtraAPI 加载外部播放 store；注入 externalLinks/externalStream；管理接口经 security + CSRF 中间件，公开 `/s/` 只经 security；数据目录传入 |
| `ui/src/routes/external-playback.tsx`、`features/streams/external-playback-page.tsx` | 管理页：空状态、链接列表、剩余时间/到期时间、复制、二维码弹窗、延长弹窗（预设 + 自定义 + 不自动关闭）、结束确认、全部结束 |
| `ui/src/routes/_settings.settings.external-playback.tsx` | 设置页：默认时长 Select（五预设 + 无限制 + 自定义；自定义分钟/小时/天，1 分钟–365 天）、协议 Select（HTTP 推荐、HTTPS 仅局域网 HTTPS 运行时可用）；改动仅影响新链接 |
| `ui/src/features/streams/{api.ts,durations.ts,duration-fields.tsx,external-playback-button.tsx}` | 类型/zod schema、query keys、查询与 mutation、时长拆分/格式化、数字+单位输入、播放器入口按钮（当前用户需有 `system.manageUsers`；成功后自动复制链接并提示） |
| `ui/src/routes/__root.tsx`、`_settings.tsx`、`_settings.settings.index.tsx`、`components/file-preview-dialog.tsx` | 侧栏入口、设置 Security 下入口、账户页移动快捷入口、视频/音频预览顶部「外部播放」按钮 |
| `ui/src/i18n/messages/{zh-CN,zh-TW,ja,ko}.json` | 新增 59 条外部播放相关文案（时长预设、管理页、错误提示、设置说明） |
| 测试 | `internal/streamlinks/store_test.go`、`internal/app/external_playback_test.go`、`ui/e2e/external-playback.spec.ts` |

### 验证

| 项 | 命令 / 路径 | 结果 | 标注 |
| --- | --- | --- | --- |
| 存储单测 | `go test -count=1 -short ./internal/streamlinks/` | 短码稳定/复用/重启持久化、延长、无限制、撤销、全部撤销、过期清理、设置归一化 PASS | 已实测 |
| 串流单测 | `go test -count=1 -short ./internal/app/ -run 'TestParseExternalRange|TestExternalStream'` | Range 解析表、206/HEAD/416、撤销 404、过期 404、活动流取消 PASS | 已实测 |
| 全量 Go | `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` | exit 0；app、config、streamlinks 等 ok | 已实测 |
| UI | `tsc --noEmit -p tsconfig.json`、`vite build` | exit 0；165 assets precompressed | 已实测 |
| E2E | Playwright `e2e/external-playback.spec.ts --project=chromium --project=mobile` | 4 passed、2 skipped：桌面侧栏顺序、复制/二维码/延长/结束、设置预设/自定义/无限制/协议、视频预览创建并自动复制；移动设置页通过 | 已实测 |
| 真实二进制 smoke | 临时数据目录 + 端口 18821 启动：`GET /s/doesnotexist`、`GET /api/external-playback/settings` | 404 / 401；应用正常启动，临时进程/目录已清理 | 已实测 |
| 真实外部播放器取流 | 用户安装后用 VLC/MPV/手机播放器打开 | 未执行 | 待用户确认 |

### 边界与未决

- 内置浏览器播放器本次不改；外部播放解决编解码/多音轨/内嵌字幕，由目标播放器负责。此前讨论的“内置播放器选择字幕/音轨”没有继续实现。
- `/s/` 是无登录能力链接：有效期内任何能访问该短地址的设备都可读这一文件；关闭后 404，重新开启复用同一短码。请按临时分享链接对待。
- 协议 HTTPS 仅局域网 HTTPS 运行时可用，且目标播放器需信任本机 CA；HTTP 兼容性最好，但同一局域网链路上是明文（短码足够随机、有效期有限）。
- 链接地址中的主机按当前网络地址生成；更换局域网 IP 后旧地址无法连接，需要重新获取当前 URL（短码不变）。局域网未开启时生成的 HTTP 地址为本机 loopback，只能本机播放器使用。
- 尚未用真实 VLC/MPV/手机播放器做安装后取流验证。

### 发布

- commit `618b1f4` push main + tag `v3.5.0`；CI #28（53159364845）success、Release #23（53159368085）success。
- 资产：`Teldrive-Setup-3.5.0.exe` 20747 KB、`teldrive-2-win64.zip` 26911 KB、`SHA256SUMS`。
- 更新方式：托盘退出旧版 → 安装 v3.5.0 → 侧栏「外部播放」或视频/音频预览顶部入口；设置 → Security → 外部播放可改默认时长/协议。

## 8. v3.6.0 — 播放预读缓冲可调（2027-01-02）

### 触发与决策

- 用户反馈高码率视频观看途中仍会卡顿，并主动确认当时机器上的 `onimai-to-z-admin/transfer_v1_to_z.py` 大文件转存是并发因素。现场日志：转存 S01E02 时分片 PUT 约 35–45 秒/128 MiB、脚本状态上传约 5.3 MB/s，总目标 77 GB 仅完成约 13%；同期本机 Edge 网页播放器对 `Onimai...REMUX.AVC.FLAC...mkv` 连续发 Range 请求，单个 206 生命周期 1.35s–43.88s。
- 诊断结论：v3.4.1 已解决热连接复用；当前 `download-read-parallel=4`、`download-read-buffers=32` 只给单流约 32–36 MiB 服务端预读，128 Mbps 以下高码率 REMUX 只够数秒抖动。用户决定先把缓冲区暴露为可调项并默认提高到 128 MiB，预设 + 自定义（KB–GB）。
- 用户随后明确：不做缓存大小自动调节，也不做“播放时自动给上传让路”。外部播放入口扩展到文件列表选中操作是下一步讨论项，尚未在本版实现。

### 改动

| 文件 / 包 | 改动 |
| --- | --- |
| `internal/streambuffer/store.go`、`store_test.go` | 新包：数据目录 `stream-buffer.json` 持久化 `bufferBytes`（0600）；默认 128 MiB，范围 1 MiB–4 GiB，按 1 MiB 块向上取整；`BufferChunks()` 给读取器使用；坏文件/非法范围明确报错 |
| `internal/telegramstore/gotd.go`、`download_pool.go`、`buffer_provider_test.go` | 新增 `WithDownloadReadBuffersFunc` 与 `DownloadClientPoolConfig.ReadBuffersFn`；默认缓冲常量 128；每次新建 Range reader/下载会话读取最新块数，旧 reader 保持启动时容量 |
| `internal/app/playback_settings.go` | `/api/playback/settings` GET/PUT（owner/admin）：返回 `bufferBytes` 与 min/max/chunk 约束；非法范围 422，保存失败 500 |
| `internal/app/telegram_components.go`、`webdav.go`、`app.go` | 启动加载 stream-buffer store；注入 gotd storage 与下载客户端池；extra API 经 security + CSRF 挂载设置接口 |
| `internal/config/config.go`、`config_test.go`、`config.sample.toml` | 移除 `DownloadReadBuffers` 字段，旧 `download-read-buffers` 被忽略仍可加载；`download-read-parallel` 保留 |
| `ui/src/routes/_settings.tsx`、`_settings.settings.playback.tsx` | 设置 → 偏好设置 → 播放（仅 `system.manageUsers` 可见）；页面预设 32 MiB / 128 MiB / 256 MiB / 512 MiB / 1 GiB + 自定义；自定义单位 KiB/MiB/GiB，1 MiB–4 GiB，向上取整提示；保存成功更新 query cache，注明仅新播放请求生效 |
| `ui/src/features/playback/{buffer.ts,api.ts}`、`api/query-keys.ts`、四语言 i18n | 字节/单位换算、预设判定、zod schema、查询与 mutation、17 条文案四语言补齐 |
| `ui/e2e/playback-settings.spec.ts` |  Chromium + mobile：默认 128 MiB、切 256 MiB、自定义 64 MiB、1536 KiB→2 MiB、切 GiB→1 GiB 并验证 PUT 请求体 |

### 验证

| 项 | 命令 / 路径 | 结果 |
| --- | --- | --- |
| 存储单测 | `go test -count=1 -short ./internal/streambuffer/` | 默认 128、取整、上下界、持久化重载、坏文件拒绝 PASS |
| 缓冲提供器 / 配置 | `go test -count=1 -short ./internal/telegramstore/ ./internal/config/` | 运行时块数变化、默认 128、旧配置兼容 PASS |
| 全量 Go | `go build ./...`、`go vet ./internal/... ./cmd/...`、`go test -count=1 -short ./...` | exit 0；app、config、streambuffer、telegramstore 等 ok |
| UI | `tsc --noEmit -p tsconfig.json`、`vite build` | exit 0；166 assets precompressed |
| E2E | Playwright `e2e/playback-settings.spec.ts --project=chromium --project=mobile` | 2 passed |
| 真实二进制 smoke | 临时数据目录 + 端口 18822：GET/PUT `/api/playback/settings` 未登录 | 均返回 401，应用正常启动，临时文件/进程已清理 |
| 真实效果 | 用户安装后以 128 MiB/自定义值观看高码率视频 | 未验证，待用户确认；平均吞吐不受缓冲大小影响 |

### 边界

- 预读缓冲是每条活动播放流的内存预算，多 Range/多设备并发各自占用；页面已注明。它不是磁盘缓存，不跨 Range 复用、不改变分片边界，也不增加 Telegram 平均吞吐。
- 修改只对新的播放请求生效；正在播放的流需重新打开视频或重启外部播放器。
- 旧 `download-read-buffers` 配置键被忽略，新默认固定为 128 MiB；UI 设置持久化于数据目录，不写回 `config.toml`。

### 发布

- commit `32fdcdb` push main + tag `v3.6.0`；CI #30（53247555045）success、Release #24（53247559891）success。
- 资产：`Teldrive-Setup-3.6.0.exe` 20763 KB、`teldrive-2-win64.zip` 26925 KB、`SHA256SUMS`。

## 9. v3.7.0 — 外部播放快捷入口（2027-01-02）

### 触发与决策

- 用户反馈外部播放必须打开视频预览才能点按钮，操作麻烦；讨论后选定：文件列表选中单个视频/音频后底部操作栏出现播放图标，创建/复用链接并自动复制，Toast 带「QR 码」入口；桌面端再加右键媒体文件菜单。保留预览顶部按钮；多选批量与悬停小按钮暂不做。

### 改动

| 文件 | 改动 |
| --- | --- |
| `features/streams/use-open-external-playback.ts` | 新建共享 mutation hook：`POST /external-playback/links`，成功后失效链接列表、复制 URL、toast 成功/失败提示并带「QR 码」action；action 导航 `/external-playback?qr=<fileId>`；失败/复制失败均给用户反馈 |
| `features/streams/media.ts` | `isExternalPlayableFile`：active 文件 + 预览的 `previewMedia`（MIME/扩展名回退）判定 video/audio |
| `features/streams/external-playback-button.tsx` | 预览顶部按钮改用共享 hook，保持原权限 gating 与文案，现在 toast 也带 QR 入口 |
| `routes/external-playback.tsx`、`features/streams/external-playback-page.tsx` | route `validateSearch` 接收 `qr`；页面用 `useSearch` 找对应链接并自动打开二维码 `AppDialog`，用 `handledQr` ref 防止关闭后立即重开；关闭时清 `qr` 查询参数 |
| `features/files/file-selection-toolbar.tsx` | 新 `onExternalPlayback` 可选 prop；仅单个文件且父级传入时渲染 PlayIcon 图标按钮（aria-label External playback），禁用态随 pending |
| `features/files/file-manager.tsx` | 权限 `system.manageUsers` + 单选中媒体文件时传 `onExternalPlayback`；底部操作栏 pending 包含外链 mutation；页面状态 `contextMenu{file,x,y}`，右键媒体文件选中目标；操作直接 mutate 并关闭菜单；新渲染 FileContextMenu |
| `features/files/file-context-menu.tsx` | 新自定义右键菜单：fixed 定位并按视口夹取，显示文件名 + PlayIcon「外部播放」，聚焦菜单项，Esc/点击外部/滚动/resize 关闭；非媒体不拦截系统菜单 |
| `features/files/file-browser.tsx` | `FileBrowser` 与 `FileCollection` 增加 `onFileContextMenu(file,x,y)=>boolean`，在 `GridListItem.onContextMenu` 调用；true 才 `preventDefault`，否则保留原生菜单 |
| 四语言 i18n | 新增 `File actions` 翻译；复用已有 `External playback`、`QR code` 等键 |
| `ui/e2e/external-playback.spec.ts` | 测试 fixture 增加 text 文件与 POST 后 links 同步；新增两条 Chromium 用例：选中媒体→操作栏创建→toast QR→自动打开对应二维码弹窗；右键非媒体不出自定义菜单 / 右键媒体菜单项创建链接 |

### 验证

| 项 | 命令 / 路径 | 结果 |
| --- | --- | --- |
| UI 类型检查 | `tsc --noEmit -p tsconfig.json` | exit 0 |
| UI 生产构建 | `node node_modules/vite/bin/vite.js build` | exit 0；167 assets precompressed |
| Playwright 回归 | `external-playback.spec.ts` + `playback-settings.spec.ts`，`--project=chromium --project=mobile --workers=1` | 8 passed / 4 skipped（桌面侧栏/设置/预览/选中操作栏/右键/播放缓冲 + mobile 设置与播放缓冲） |
| 后端 | 未改后端；接口、权限、store 不变 | 无需重跑新代码；v3.6.0 全量 Go 已通过 |

### 边界 / 未验证

- 多选时不显示外部播放按钮；右键只对单个目标文件操作（右键会替换当前选择为右键目标）。
- 仅 owner/admin 可见；共享给我/分享页等非拥有者列表未加此入口。
- 手机端选中操作栏复用同一按钮，但本轮自动化只跑了桌面操作栏/右键；移动端已有设置页回归通过，真机触摸选中体验待用户确认。

### 发布

- commit `3713689` push main + tag `v3.7.0`；CI #32（53249468464）success、Release #25（53249472246）success。
- 资产：`Teldrive-Setup-3.7.0.exe` 20766 KB、`teldrive-2-win64.zip` 26927 KB、`SHA256SUMS`。

## 10. 可复用坑清单

| # | 症状 | 根因 | 修法 | 防复发 |
| --- | --- | --- | --- | --- |
| 1 | `/storage` 每次 Something went wrong | SQLite JSON 文本列返回 string，不能直接 Scan 进 `json.RawMessage` | 先扫描到 `[]byte` 再转 `json.RawMessage`（`manual.go` 的 `ListRecentStorageActivityPayload`） | `manual_storage_test.go` 用真实 modernc SQLite 插入两条事件做回归 |
| 2 | 批准后仍要求 API 密钥 | 设备凭据只过 guard，生成 API 不认 `X-Teldrive-Device` | 设备 Cookie + `apiDeviceCredential` 桥接 + 旧处理器设备身份支持 | `lan_auth_bridge_test.go` 覆盖 header/cookie/旧 handler 路径 |
| 3 | 手机装不上 PWA，电脑 localhost 正常 | LAN HTTP 非安全上下文，Chrome 禁用 SW / 安装 | 局域网 HTTPS + 本机 CA 引导页 | `lan_https_test.go` 测 CA、SAN、信任握手、Start |
| 4 | Windows runner 的 MIME 测试失败 | `.js` 被报成 `application/javascript` 而非 `text/javascript` | 测试同时接受两种标准 MIME；`.webmanifest` 显式设为 `application/manifest+json` | `webui_test.go` |

## 11. 待决 / 遗留

- **待用户确认**：安装 v3.4.0 后真实上传（固定/随机）正常；安装 v3.3.2 后 `/storage` 恢复；手机端 CA 安装后已确认可安装 PWA（用户 2027-01-01 22:xx 反馈“现在可以了”，曾疑为缓存未刷新）。
- **待真机**：真实手机视频播放与横竖屏方向锁；Android / iPhone 安装本机 CA 的具体系统菜单差异。
- **已知限制**：局域网开关仍需重启 Teldrive 生效；HTTPS origin 需要重新批准设备一次；IP 变化后 leaf 证书需重启重签。
- **后续候选**：运行中热切换监听、证书/设备状态的全局通知徽标。
- **待讨论（视频音频）**：长片 E-AC-3/DDP 音轨需要服务端转码为 AAC/Opus（依赖 ffmpeg 体积/缓存/启动延迟）或明确提示不支持；暂未实现。
- **待讨论（并发访问）**：确认用户所说“同一个设备无法同时访问一个文件”的具体复现（同一手机/浏览器多标签同时打开、还是手机+电脑同时播放）；是否要加同文件共享分块缓存与 singleflight、连接池客户端数、并发上限与限流策略。
- **待用户确认（v3.5.0）**：真实 VLC/MPV/手机播放器能否用短链接正常播放、延长与到期断流是否如预期；协议 HTTP/HTTPS 与局域网地址可用性。
- **待用户确认（v3.6.0）**：安装后 128 MiB 或自定义缓冲对高码率视频的实际改善；不做自动调节、不做上传让路。
- **已实现（v3.7.0）**：文件列表选中单个视频/音频后底部操作栏播放图标创建/复制，Toast 的 QR 码直达二维码弹窗；桌面右键媒体文件菜单；预览按钮保留。
