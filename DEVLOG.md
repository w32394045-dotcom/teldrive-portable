# Teldrive Portable v3 开发日志

## 0. 元信息

| 项 | 值 |
| --- | --- |
| 项目 | Teldrive Portable v3（仓库 `w32394045-dotcom/teldrive-portable`） |
| 最近更新 | 2027-01-01（Asia/Shanghai） |
| 最新版本 | v3.3.2，tag `v3.3.2` = `302a40e` |
| 详细交接 | `.dsh/skills/teldrive-v3-migration/SKILL.md`；长期记忆 `~/.dsh/skills/teldrive-memory/SKILL.md` |
| 依据 | 用户反馈原话、GitHub Actions 运行结果、Release 资产、本机命令输出、`%LOCALAPPDATA%\Teldrive\logs\teldrive.log` |
| 标注约定 | **已实测**＝本机实际运行/查询过；**待真机**＝模拟或单测过关但未在真实手机确认；**推断**＝未直接验证 |

## 1. 当前发布基线

| 版本 | 代码提交 | 关键内容 | CI / Release | 产物 |
| --- | --- | --- | --- | --- |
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

## 5. 可复用坑清单

| # | 症状 | 根因 | 修法 | 防复发 |
| --- | --- | --- | --- | --- |
| 1 | `/storage` 每次 Something went wrong | SQLite JSON 文本列返回 string，不能直接 Scan 进 `json.RawMessage` | 先扫描到 `[]byte` 再转 `json.RawMessage`（`manual.go` 的 `ListRecentStorageActivityPayload`） | `manual_storage_test.go` 用真实 modernc SQLite 插入两条事件做回归 |
| 2 | 批准后仍要求 API 密钥 | 设备凭据只过 guard，生成 API 不认 `X-Teldrive-Device` | 设备 Cookie + `apiDeviceCredential` 桥接 + 旧处理器设备身份支持 | `lan_auth_bridge_test.go` 覆盖 header/cookie/旧 handler 路径 |
| 3 | 手机装不上 PWA，电脑 localhost 正常 | LAN HTTP 非安全上下文，Chrome 禁用 SW / 安装 | 局域网 HTTPS + 本机 CA 引导页 | `lan_https_test.go` 测 CA、SAN、信任握手、Start |
| 4 | Windows runner 的 MIME 测试失败 | `.js` 被报成 `application/javascript` 而非 `text/javascript` | 测试同时接受两种标准 MIME；`.webmanifest` 显式设为 `application/manifest+json` | `webui_test.go` |

## 6. 待决 / 遗留

- **待用户确认**：安装 v3.3.2 后 `/storage` 恢复；安装 v3.3.1+ 后真机完成 CA 安装、HTTPS 设备批准、Chrome 安装 PWA。
- **待真机**：真实手机视频播放与横竖屏方向锁；Android / iPhone 安装本机 CA 的具体系统菜单差异。
- **已知限制**：局域网开关仍需重启 Teldrive 生效；HTTPS origin 需要重新批准设备一次；IP 变化后 leaf 证书需重启重签。
- **后续候选**：运行中热切换监听、证书/设备状态的全局通知徽标。
