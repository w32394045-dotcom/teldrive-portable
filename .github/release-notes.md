# Teldrive Portable v3.0.0 — 单文件 SQLite · 去掉 GUI 与 PostgreSQL · Setup 安装包

这是对整个项目的一次底层重写：不再有 `teldrive-gui.exe`，不再需要 PostgreSQL，只保留一个 `teldrive.exe`、一个数据文件 `teldrive.db` 和浏览器里的网页界面。所有业务功能全部保留，并补齐了备份自动上传与 WebDAV 挂载的可靠性。

## 下载哪个

| 资产 | 说明 |
| --- | --- |
| **`Teldrive-Setup-<版本>.exe`（推荐）** | 安装包：按用户安装到 `%LOCALAPPDATA%\Programs\Teldrive`（无需管理员权限），创建开始菜单快捷方式，可勾选桌面图标与开机自启；装完可直接启动。卸载时默认保留数据，只有明确回答“是”才会删除数据目录。 |
| `teldrive-2-win64.zip` | 绿色包：解压后只有 `teldrive.exe` 和 `使用说明.txt`，双击即用；不再携带 PostgreSQL（约 100MB）与 GUI 程序。 |
| `SHA256SUMS` | 两个安装包的 SHA-256 校验值。 |

### 关于 SmartScreen（如实说明）

本项目**尚未做代码签名**。未签名的 `Setup.exe` 第一次运行仍可能被 SmartScreen 提示一次；安装出来的 `teldrive.exe` 是本地文件，之后从开始菜单/桌面启动通常不会再被拦。绿色包是网络来源的 zip，可右键 zip → 属性 → 勾选“解除锁定”后再解压，能减少提示。要彻底消除提示需要 Authenticode 代码签名证书（OV/EV 或 Azure Trusted Signing）；工作流没有假装已签名。

## 这一版改了什么

### 1. 删除 GUI 入口
- 移除 `teldrive-gui.exe`、原生窗口、托盘图标和所有相关打包/文档。
- 只保留 `teldrive.exe`：双击 → 启动服务 → 服务就绪后打开系统默认浏览器。再次双击只会打开网页，不会启动第二份服务。
- 开机自启（`teldrive.exe --autostart`）最小化控制台、不弹浏览器；如果旧的 Run 注册表项仍指向已删除的 `teldrive-gui.exe`，设置页会显示“已失效”，重新开启自启即可改写到当前的 `teldrive.exe`。
- 关闭控制台窗口或 Ctrl+C 停止服务（不再有托盘退出入口）。

### 2. PostgreSQL → 内嵌 SQLite 单文件
- 去掉 `pgsql\` 目录、5433 端口、`initdb`/`pg_ctl`、River 任务队列与 PostgreSQL 专属 SQL；改用纯 Go 的 `modernc.org/sqlite`（`CGO_ENABLED=0` 静态构建），进程内打开。
- 一个数据库文件 `teldrive.db`（WAL 模式）。**没有“初始化数据库”步骤**：文件不存在才创建，存在就直接打开。
- 并发：单写连接 + 只读连接池（WAL、`query_only`），短事务但不在事务内做网络 IO，批量写入在事务内逐行执行；`busy_timeout`、唯一约束识别、完整性检查。
- schema 迁移按版本增量执行、事务化；升级前自动 `VACUUM INTO` 备份到数据目录 `backups\pre-migrate-v*.db`；数据库比程序新时拒绝打开；任何失败都不会清空或重建数据。
- 搜索：SQLite 正则函数 + trigram 相似度函数 + `LIKE`；日期/大小排序游标、递归 CTE 目录树、部分唯一索引等全部以 SQLite 方言保留。
- 后台任务：新的 SQLite 持久化队列（`jobs`/`job_queues`/`periodic_jobs`）替代 River：原子领取、重试退避、租约、panic 保护、取消、队列暂停/恢复、定期任务（cron 与 `@every`）增删改查、进度/输出记录、重启恢复中断任务。任务管理界面与 API 保持可用。
- 事件：原 PostgreSQL 触发器改写为 SQLite 触发器写入 `user_events`；SSE 唤醒由 LISTEN/NOTIFY 改为轻量轮询状态表。

### 3. 数据移出解压目录，登录真正持久化
- 数据目录固定为 `%LOCALAPPDATA%\Teldrive\`（配置项 `data-dir` 或环境变量 `TELDRIVE_DATA_DIR` 可覆盖）：`teldrive.db`、`config.toml`（含随机密钥）、`vault`、备份/WebDAV/局域网/保存设置、`logs\`、`backups\`、`tmp\`、`port` 全在这里。
- 解压新包、替换 exe、把程序挪到别的文件夹、重启电脑都不会碰数据；登录会话与刷新令牌存在数据库里，换浏览器/重启/端口顺延后依然有效。
- 首次运行自动生成 `config.toml`（随机 signing-key/data-key，文件权限 0600 语义）；不再在发行包里放配置与占位符密钥。
- 日志改为轮转文件 `logs\teldrive.log`（每份 10MB，保留 5 份），启动失败会提示日志路径。

### 4. 旧版数据自动导入
- 首次启动 v3 时自动发现旧的便携包（exe 同目录/上一级，以及 `下载`、`桌面`、`文档` 里的 `teldrive-2-win64*`），优先选择真正有用户数据的最新旧包，并沿用**同一个旧包**的 `config.toml` 密钥（每个旧包各有自己的随机密钥，混用会导致加密会话无法解密）。
- 旧 PostgreSQL 目录**只读**：先复制到数据目录的 `tmp\legacy-pg-*`，在随机本机端口启动临时 PostgreSQL，用 `pgx` 读取并写入 SQLite，在一个事务里完成，随后逐表校验行数，最后停止并删除临时目录；原目录一个字节都不改。
- 导入表：用户、频道、机器人及其计数、文件与分片、上传会话与分片、分享、访问授权、阅读状态、API 密钥、会话、审计事件。临时性数据（登录流程、幂等键、事件）不导入。
- **升级前请先彻底退出旧版 Teldrive**：旧 PostgreSQL 仍在运行时会跳过并在下次启动重试（不写导入标记）。
- 旧包里的备份/WebDAV/金库等 JSON 设置文件不自动搬移。

### 5. 备份自动上传（这次特别修好）
- 「设置 → 备份」的自动备份开关一旦打开，立即在后台排队第一份快照，此后按所选间隔自动生成并上传到你的 Telegram 备份频道——由服务端任务调度执行，页面关着、浏览器退出也会跑。
- 保留内容勾选（用户/加密密钥等）、可选密码加密（AES-256-GCM + PBKDF2-SHA256 60 万次）、频道复用、本地/频道快照记录、失败退避重试、状态可见、手动“立即备份”、恢复向导（输入确认、覆盖/合并、上传中保护）。
- 与 SQLite 一致性：备份内容是从数据库读取的完整逻辑索引（用户/频道/文件/分片/分享等），不是拷贝正在写入的数据库文件；数据库文件本身的滚动备份由 `backups\` 里的 `VACUUM INTO` 快照负责。

### 6. WebDAV 挂载可靠性
- 挂载前自动检查 WebClient 服务启动类型、`BasicAuthLevel`、`FileSizeLimitInBytes`；需要时弹一次 UAC 修复并**重启 WebClient 使注册表生效**，等待生效后再挂载。
- 使用 Windows WebDAV 重定向器稳定的 UNC 形式 `\\127.0.0.1@端口\webdav`，而不是直接传 `http://` URL。
- 自动先清理旧的 Teldrive 本机映射（旧端口、已轮换的凭据），不会因为盘符已被占用而失败；没有可用盘符时给出明确提示。
- 检测到进程以管理员身份运行时拒绝创建映射并说明原因（提权会话里的映射盘普通资源管理器看不到）；只有注册表修复那一小步单独提权。
- 服务端使用标准的 `golang.org/x/net/webdav`（含 LOCK/UNLOCK/PROPFIND/PUT/COPY/MOVE），大文件上传落盘到数据目录 `tmp\`。
- 重启后服务就绪时自动重连上次的映射盘；端口变化或密钥吊销时自动重建；失败时返回 `net use` 原始输出。
- 自启状态会识别指向旧程序/旧路径的失效 Run 项。

### 7. 其它修复与加固
- `teldrive.exe` 的“保存到这台电脑”在删除 GUI 后重新具备原生文件夹选择（Desktop 桥接由主程序提供）。
- 设置金库不再封装/恢复数据库连接地址（SQLite 路径不是密钥）。
- 去掉了过时的 PostgreSQL 专属迁移代码、Podman/PostgreSQL 集成测试脚手架；新增 SQLite 数据库测试（迁移幂等、快照、拒绝更新 schema、触发器事件、唯一冲突、搜索函数）。

## 已知事项
- 界面仍是原来的 React 网页（五种语言），本轮未做大规模交互改版；数据目录/退出等入口目前以命令行与数据目录说明为主。
- 未签名程序的 SmartScreen 提示见上。
- 从 v2 升级请先退出旧版；旧包里的临时事件、登录流程、幂等记录不迁移；旧 JSON 设置文件不自动搬移。
- 如果在旧版仍运行时首次启动了 v3，v3 会先用全新的配置与数据库启动；之后请按上文的导入说明处理，避免密钥与旧库不匹配。

## 校验

发布页的 `SHA256SUMS` 同时覆盖绿色 zip 与 Setup 安装包；下载后可运行 `certutil -hashfile <文件> SHA256` 对照。
