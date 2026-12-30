# -*- coding: utf-8 -*-
"""Assemble the v3 portable folder.

Teldrive v3 ships a single executable. The database is an embedded SQLite file
created on first run in the fixed per-user data directory, so the bundle has no
PostgreSQL, no config.toml, no GUI executable and no runtime data at all.

    python tools/make_bundle.py dist/teldrive-2-win64 [--public]

The executable must already be present at <bundle>/teldrive.exe (the release
workflow builds it there). `--public` is accepted for compatibility; the bundle
never carries keys because no configuration file is shipped.
"""
import os
import sys

BUNDLE = sys.argv[1] if len(sys.argv) > 1 else "dist/teldrive-2-win64"
PUBLIC = "--public" in sys.argv

README = """Teldrive Portable v3 — 使用说明
================================

从 v3 开始，Teldrive 不再需要 PostgreSQL，也没有单独的 GUI 程序：
只保留一个 teldrive.exe，数据放在固定的用户目录里。

一、启动
--------
双击 teldrive.exe。它会：
  1. 首次运行时创建数据目录（默认 %LOCALAPPDATA%\\Teldrive）和配置/随机密钥；
  2. 打开内嵌的 SQLite 数据库文件 teldrive.db（不需要“初始化数据库”，毫秒级）；
  3. 启动本机服务（默认 http://127.0.0.1:18787/，被占用会自动顺延）；
  4. 自动打开系统默认浏览器进入网页界面。
再次双击只会打开浏览器页面，不会启动第二份服务。
关闭控制台窗口或按 Ctrl+C 即停止服务。开机自启（--autostart）时窗口最小化、不弹浏览器。

二、数据在哪
------------
  %LOCALAPPDATA%\\Teldrive\\teldrive.db      主数据库（单文件，WAL 伴生 -wal/-shm）
  %LOCALAPPDATA%\\Teldrive\\config.toml      配置（含本机随机密钥，请勿泄露）
  %LOCALAPPDATA%\\Teldrive\\logs\\           轮转日志
  %LOCALAPPDATA%\\Teldrive\\backups\\        升级前自动备份与本地快照
解压新版本、替换 exe、把程序挪到别的文件夹、重启电脑，都不会碰这些数据。
旧版便携包里的 config.toml 会在首次启动时自动复制沿用（原文件保留）。
只有你手动删除数据目录，数据才会消失；程序绝不会自动重置。

三、升级
--------
退出正在运行的 Teldrive，用新包的 teldrive.exe 覆盖旧的（或直接运行 Setup 安装包）。
数据目录两种安装方式共用，升级不会动它。旧数据目录若在解压包里面（v2.x），
新的 teldrive.exe 不会再使用它；可将旧 config.toml 放到 exe 同目录以便自动沿用密钥。

四、安装包
----------
推荐使用 Teldrive-Setup-<版本>.exe（按用户安装到 %LOCALAPPDATA%\\Programs\\Teldrive，
创建开始菜单快捷方式，可选桌面图标与开机自启）。卸载默认保留数据，卸载时会询问是否删除数据。
绿色包（本压缩包）解压即用。未签名的程序首次运行可能被 SmartScreen 提示一次：
  * 安装版：仅 Setup 首次运行可能提示；安装后的程序是本地文件，通常不再提示。
  * 绿色包：右键 zip → 属性 → 勾选“解除锁定”后再解压，可减少提示。
  * 校验下载：对照发布页的 SHA256SUMS 检查文件哈希。

五、功能
--------
Telegram 登录与保持登录、文件/文件夹管理、上传下载（后台任务、断点信息保留）、搜索、
分享、API 密钥、多用户/角色、WebDAV 与 Windows 映射盘（挂载时自动检查并修复前置条件，
需要时弹一次 UAC；重启后自动重连）、局域网伴侣访问（扫码申请、电脑批准）、
自动备份上传到 Telegram 备份频道（可设置间隔、内容勾选、密码加密；开启后立即备份一次，
之后服务端按时自动上传，不依赖浏览器）、恢复（手动确认，覆盖/合并）、设置金库、
后台与定期任务、五种界面语言。

六、命令行
----------
  teldrive.exe                 启动服务并打开浏览器（等同双击）
  teldrive.exe --autostart     静默启动（开机自启用，不打开浏览器）
  teldrive.exe run -c config.toml    前台运行（开发/高级用法）
  teldrive.exe check -c config.toml  只校验配置与依赖
  teldrive.exe version         查看版本
数据目录可用环境变量 TELDRIVE_DATA_DIR 或配置项 data-dir 覆盖。

七、隐私与排错
--------------
数据只在本机；媒体内容加密后存在你自己的 Telegram。设置 → 常规可查看数据目录、版本、自启状态
与诊断信息。日志位于数据目录 logs\\teldrive.log（自动轮转，最多 5 份 × 10MB）。
本压缩包不包含任何运行数据、真实密钥或第三方数据库。
"""


def main() -> int:
    os.makedirs(BUNDLE, exist_ok=True)
    # Remove files retired in v3 so an already-populated output folder cannot
    # leak them into the archive.
    for retired in ("teldrive-gui.exe", "config.toml", "start.bat", "stop.bat",
                    "_open-browser.bat", "_init-keys.bat", "postgres.log"):
        path = os.path.join(BUNDLE, retired)
        if os.path.isfile(path):
            os.remove(path)
    for retired_dir in ("pgsql", "data", "bin"):
        path = os.path.join(BUNDLE, retired_dir)
        if os.path.isdir(path):
            import shutil
            shutil.rmtree(path)

    exe = os.path.join(BUNDLE, "teldrive.exe")
    if not os.path.isfile(exe):
        print("ERROR: teldrive.exe must be built into", BUNDLE, "first")
        return 1
    with open(os.path.join(BUNDLE, "使用说明.txt"), "wb") as fh:
        fh.write(b"\xef\xbb\xbf" + README.replace("\n", "\r\n").encode("utf-8"))
    print("bundle ready:", BUNDLE, "public=" + str(PUBLIC),
          "exe=%.1f MB" % (os.path.getsize(exe) / 1048576))
    return 0


if __name__ == "__main__":
    sys.exit(main())
