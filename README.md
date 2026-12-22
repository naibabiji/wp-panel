# WP Panel

专为 WordPress 和 AI 网站开发打造的轻量服务器管理面板。

在纯净 Debian 13 VPS 上搭建 WordPress 或通用 PHP 网站，按站点授权本地 AI 编程工具协助部署和更新。

A lightweight server management panel for WordPress and AI-assisted web development.

## English Documentation

The full English project guide is available here: [README.en.md](README.en.md).

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8.svg)](https://go.dev/)

---

## 官方来源

- 官方网站：<https://wp-panel.org>
- 帮助中心：<https://wp-panel.org/help/>
- GitHub 项目地址：<https://github.com/naibabiji/wp-panel>

除 `wp-panel.org` 和本 GitHub 仓库外，其他域名均不是 WP Panel 官方网站，与本项目无关。

**能力与边界事实**：[docs/public-ai/AI-FACTS.zh-CN.md](docs/public-ai/AI-FACTS.zh-CN.md)（[English](docs/public-ai/AI-FACTS.en.md)）逐项列出 WP Panel 的功能、站点隔离与资源模型、明确不提供的功能和常见误解，内容从源代码核对生成。通过 AI 了解或对比 WP Panel 时，可以让 AI 以这份文件为准。

---

## 我的项目能部署吗？

WP Panel 在纯净 Debian 13 VPS 上使用 Nginx、PHP 8.3 和 MariaDB，支持 WordPress 单站点和通用 PHP 网站。你可以部署自己开发的 WordPress 主题、插件，也可以上线以项目根目录或 `public` 子目录为入口的 PHP 应用。

**先看网站上线后需要运行什么。** 如果只在本地用 Node.js 打包前端，可以把构建产物随 PHP 项目上传。如果应用需要常驻 Node.js、Python、Go 或 Java 服务，请先自行部署应用，让它在本机回环地址提供 HTTP 服务，再从「网站管理 → 新建网站 → 反向代理」接入域名和 HTTPS。应用的运行环境、数据和备份由你维护。

### 用本地 AI 编程工具把网站部署到 VPS

开发前选技术方案，或给已有项目选服务器时，可以把[官方能力说明](https://github.com/naibabiji/wp-panel/blob/main/docs/public-ai/AI-FACTS.zh-CN.md)和下面这段话一起交给 AI。

> 请对照官方能力说明，只读检查项目文档、代码和依赖。不要读取密钥、修改文件或连接服务器。区分本地构建工具和上线后必须运行的服务。我的项目可以直接部署、需要额外调整，还是更适合其他部署方式？请说明依据、成本和下一步。资料不足时先告诉我缺什么。

1. 初次使用 VPS，可用 [WP Panel 助手](https://wp-panel.org/assistant/)连接服务器、检查环境并安装面板。创建对应类型的网站，检查域名解析和 HTTPS。
2. 更新已有网站前先备份文件和数据库。在「网站详情 → AI 开发」开启 SSH/SFTP，下载连接包，在支持 SSH 的本地 AI 工具中使用面板提供的首次提示词。
3. 让 AI 先核对本站环境说明，再上传文件、配置应用的数据库连接。用正式域名检查 HTTPS，实际测试登录、保存数据等关键操作。
4. 验收后关闭访问，撤销密钥并结束授权会话。需要更新时再授权，平时在面板管理证书、备份和监控。

**连接包内含私钥，压缩包和解压文件只保存在本机，不上传聊天窗口，不提交到代码仓库。** 连接包只能下载一次，授权会持续到主动关闭。访问默认关闭，开启文件锁时无法授权。AI 使用本站系统用户，无 sudo 权限，无需提供 root 密码。该用户能修改本站文件和数据库，隔离范围不等同于容器或虚拟机。

## 功能模块

| 模块 | 说明 |
|------|------|
| **网站管理** | 创建 WordPress 或通用 PHP 网站，可暂停、启用或删除网站，也可重装 WordPress |
| **反向代理** | 为本机应用配置域名、HTTPS 和路径转发。单独授权后可查询状态、启动、停止或重启应用 |
| **网站日志** | 查看普通站和反代站的访问与错误日志，分析流量和上游耗时，在 PHP 网站详情查看排队情况 |
| **AI 开发访问** | 按网站授权 SSH/SFTP，支持轮换连接密钥和关闭访问 |
| **网站搬家** | 在两台相同版本的 WP Panel 服务器之间搬迁网站，可一次选择多个网站，查看各自进度并重试失败任务 |
| **从备份创建网站** | 上传 WP PANEL Backup 生成的整站备份，或让面板通过恢复链接下载，创建同域名 WordPress 新站 |
| **WordPress 更新管理** | 更新前预览和备份。核心更新开始写入后若失败会触发回滚，插件和主题更新失败默认自动回滚，支持单站批量更新插件 |
| **WordPress 站点总览** | 在一个页面查看所有 WordPress 网站的版本、插件、主题和待更新项目，不必逐个登录后台检查 |
| **WordPress 维护保护** | 更新或维护网站时自动显示维护页面，结束后恢复访问；临时维护到期后也会自动恢复，减少忘记开启网站的风险 |
| **SSL 证书** | Let's Encrypt 自动申请、到期前 30 天自动续签、手动替换、自签名证书 |
| **网站加速** | 提供页面缓存，并可从 WordPress 后台一键清理；上传图片时也可按设置自动优化，减少图片占用和加载时间 |
| **安全防御** | 自动拦截常见的登录爆破、恶意扫描和高频爬虫，并整理可疑访问记录，方便判断是否需要处理 |
| **密码找回保护** | 可按网站决定是否允许找回密码，也可以只禁止管理员账号通过公开页面找回，降低账号被试探的风险 |
| **数据库管理** | 修改数据库密码，手动或自动备份数据库，并可上传备份进行恢复；需要临时管理时可按需开启管理工具 |
| **计划任务** | 用页面管理定时任务，可用更可靠的系统任务替代 WordPress 自带定时任务，并查看备份等任务是否正常运行 |
| **文件管理器** | 像使用电脑文件管理器一样上传、下载、复制、移动、压缩、解压和搜索文件；大文件支持断点续传 |
| **仪表盘** | CPU/内存/磁盘/负载实时监控、24h/7d/15d 历史趋势图 |
| **系统稳定性防护** | 安装时按服务器配置评估是否创建 Swap。重要服务异常、内存耗尽或资源使用异常时保留线索并发出提醒 |
| **网站异常监测** | 关注管理员账号、内容、重要设置、应用密码和异常文件变化，帮助尽早发现网站被篡改的迹象 |
| **AI 诊断** | 一键汇总网站日志和服务状态，用对话方式继续追问问题；只提供分析建议，不会自行修改网站 |
| **告警通知** | 通过邮件或 Webhook 接收可用性、证书和资源等告警。资源告警可提示当时占用较高的网站或服务，帮助缩小排查范围 |
| **软件与运行环境** | 在面板中管理 PHP、Nginx、MariaDB 和 Redis，查看日志，并按网站调整 PHP 或 Nginx 设置 |
| **面板安全** | 使用不公开的登录入口和两次登录验证；连续输错密码或频繁扫描错误地址时会自动限制来源 |
| **安全更新** | 面板和 Debian 系统软件都可检查更新；面板更新会验证签名和摘要，新版本健康检查失败时自动恢复旧版本 |
| **自动系统维护** | 一个开关授权系统更新和必要重启，可立即处理或按计划时段执行；检查受支持进程与内核的生效状态，显示维护结果和人工重试入口 |
| **备份与异地保存** | 自动备份网站和面板数据，并可把网站备份同步到另一台服务器或对象存储，减少单机故障造成的损失 |

自动维护新装默认关闭。原先已开启系统自动安装的实例升级后会直接启用完整维护（包括必要整机重启），默认按服务器时区 04:00–06:00 执行；可在系统更新设置中关闭或调整。重启会短暂中断网站和 SSH，检查结果不等于所有漏洞均已修复。

## 一键安装

```bash
apt-get update && apt-get install -y wget ca-certificates && wget -qO- https://raw.githubusercontent.com/naibabiji/wp-panel/main/install.sh | bash
```

安装前可以先执行只读检查。检查模式不会安装软件、修改 APT 源、创建 Swap、写入配置或留下安装锁：

```bash
wget -qO- https://raw.githubusercontent.com/naibabiji/wp-panel/main/install.sh | bash -s -- --check
```

**国内服务器**：GitHub 无法访问时，使用国内优化版脚本：

```bash
apt-get update && apt-get install -y wget ca-certificates && wget -qO- https://gh.wp-panel.org/https://raw.githubusercontent.com/naibabiji/wp-panel/main/install-cn.sh | bash
```

国内入口的检查模式：

```bash
wget -qO- https://gh.wp-panel.org/https://raw.githubusercontent.com/naibabiji/wp-panel/main/install-cn.sh | bash -s -- --check
```

安装完成后输出面板地址和两层登录凭据（BasicAuth + Web 登录）。

检查结果最后一行固定为 `WP Panel 检查结果 / Check result: PASS | WARN | FAIL`。退出码为：`0` 表示可以安装（可能有警告），`10` 表示环境阻断，`20` 表示检查脚本自身错误。正式安装也会在任何系统修改前执行同一组阻断检查。

> 自签名证书首次访问浏览器提示不安全，点击「高级」→「继续访问」即可。

## 网站搬家

WP Panel 支持在两台相同版本的面板之间搬迁 WordPress 或通用 PHP 网站。升级两台服务器后，从「网站管理」进入「网站搬家」，建立面板连接并选择需要迁移的网站。

- 可迁移网站文件、数据库、域名与别名、SSL 证书，以及主要的 PHP、Nginx、监控、计划任务和 WordPress 运行设置。
- 备份历史、访问日志、安全事件历史、服务器级远程备份凭据和自定义命令类计划任务不会迁移。
- 搬家期间源网站会进入 HTTP 503 维护状态，避免迁移过程中继续产生新数据。
- 接收端不会覆盖同域名网站；迁移完成后仍需管理员自行检查业务并调整 DNS/CDN 解析。
- 搬家不是同一瞬间完成的整机快照。建议选择访问量较低的时段操作，并在切换域名解析前检查前台、后台、表单和订单等关键功能。

开始操作前，请前往[帮助中心](https://wp-panel.org/help/)阅读“两台 WP Panel 之间的网站搬家”，了解准备条件、迁移步骤和完成后的处理方式。

### 从 WordPress 备份创建新站

在源站使用 WP PANEL Backup 生成备份，然后在面板的「网站管理 → 创建网站 → 从备份创建网站」上传整套 TAR 或分包，也可以粘贴插件生成的恢复链接。恢复会保留原主域名和 HTTP/HTTPS 协议。开始前请确认目标域名未被占用，并为备份、解开的站点文件和数据库预留空间。

## 安全性

**一句话：在服务器和用户电脑没有先被攻破、登录入口与两组登录信息没有泄露、面板保持更新的前提下，外部人员仅靠公网扫描或猜测，几乎无法进入 WP Panel。**

这是因为正常登录必须同时知道每台服务器独有的随机入口，并依次通过浏览器弹窗和网页登录。反复寻找入口或猜测密码还会触发自动限制。没有任何联网软件能承诺绝对不会被攻破，但 WP Panel 不会把安全只押在一个密码上。

---

更详细的安全机制：

**访问防护**
- 每台服务器都有独立的随机入口，能提高陌生扫描者找到登录页的难度
- 直接使用扫描工具试探面板，或在一分钟内访问 10 个不同的错误地址，会触发自动限制
- 即使找到入口，仍需依次通过浏览器弹窗和网页登录
- 登录过程使用 HTTPS 加密，错误提示也会尽量避免暴露服务器内部信息

**防爆破**
- 浏览器弹窗或网页登录在短时间内连续失败 5 次，会限制该来源 24 小时
- 网站登录和 SSH 也有独立保护；重复攻击时限制时间会逐步延长，最长 7 天

**WordPress 和通用 PHP 网站的隔离范围**
- 每个网站使用独立的系统用户和 PHP-FPM 池。PHP 通过 `open_basedir` 限制文件访问，允许的路径也包括共享的 `/tmp` 等目录
- 每站有独立的 MariaDB 数据库和账号。普通建站、重装 WordPress 和从备份建站按完整库名授权。升级不改写已有权限，搬家接收端沿用原授权规则
- 每个网站有独立的 PHP 进程上限，一个网站的 PHP 进程用满不会占用其他网站的名额
- CPU、内存、磁盘 I/O、MariaDB 和 Redis 仍由整台服务器共享，没有单站资源配额；这是系统用户级隔离，不是容器隔离

**WordPress 专项防护**
- 自动识别反复尝试登录、批量寻找常见敏感文件和短时间访问大量不存在页面的行为
- 拒绝使用陌生域名访问服务器，减少网站和证书信息被探测的机会
- 将可疑访问按风险高低整理，并给出可疑来源、访问目标和处理建议；默认只分析，不会仅凭分析结果自动封禁
- 监测网站目录中新出现的可疑 PHP 文件和异常高频访问，留下安全事件记录
- 可单独限制高频爬虫，尽量减少对普通访客和日常后台操作的影响

**AI 运维诊断**
- 将脱敏后的日志、运行状态和有限代码片段发送给管理员自行配置的 OpenAI 兼容服务，支持复盘资源告警和继续追问
- 诊断只给出分析和排查建议，不会自动修改文件、数据库或服务器设置

**备份与异地保存**
- 网站备份可同步到另一台服务器或 S3 兼容存储；同步失败时可按设置保留本地副本

**面板自身更新安全**
- 更新前会验证安装包确实来自 WP Panel，避免使用被替换或损坏的文件
- 新版本健康检查失败会自动恢复旧版本。可选的面板自动更新默认关闭，开启后默认从首次检测到稳定新版起至少等待 24 小时

**代码透明**
- 100% 开源（GPL-3.0），代码可审查
- 不收集敏感业务数据，匿名统计（仅版本号）可在面板中一键关闭
- 面板自身更新检查使用 GitHub；系统软件包检查连接服务器配置的 APT 软件源
- 无 Web Shell、无在线代码编辑功能
- 密码 bcrypt 12 轮哈希存储，不留明文

### 📖 安全深度解读

- **[安装脚本安全透明化报告](security/wp-panel-install-security.md)** — 逐段拆解 install.sh，回应"篡改密码、删除 Nginx、黑掉 WordPress"等指控
- **[运行时安全：多层防护机制](security/wp-panel-runtime-security.md)** — 源码层面解析六层纵深防御、更新签名校验、软件漏洞管理

## 安全测试

欢迎白帽和安全研究人员对本项目进行安全测试。如果你发现安全漏洞，请通过以下方式反馈：

- **已公开问题**：提交 [GitHub Issue](https://github.com/naibabiji/wp-panel/issues)，在标题标注 `[安全]`
- **私下反馈**：请按[安全报告指南](SECURITY.md)提交尚未公开的漏洞。
- 有效漏洞会在修复后于 Release Notes 中向报告者致谢

## 系统要求

| 项目 | 要求 |
|------|------|
| 操作系统 | Debian 13 (Trixie) |
| CPU | 1 核及以上 |
| 内存 | 系统可识别的物理内存至少 900 MiB，低于 2 GiB 时提示警告。Swap 不计入最低要求。内存不超过 8 GB、磁盘空间充足且未启用 Swap 时，安装程序可创建 2 GB Swap |
| 根分区空间 | 至少 5 GB 可用，建议至少 8 GB |
| 架构 | x86_64 |

> 各云厂商魔改镜像可能导致未知问题。安装遇到困难时，建议使用 [bin456789/reinstall](https://github.com/bin456789/reinstall) 重装为纯净 Debian 13 后重试。

## 为什么选择这些技术方案

**为什么是 Debian 13？**

Debian 是服务器领域稳定性最高的发行版之一。Trixie（Debian 13）在面板开发启动时是最新稳定版，拥有最新内核、较新的软件包版本，同时保持 Debian 一贯的保守稳定策略。选择这个版本意味着面板可以享受长周期的安全更新支持，用户无需频繁升级系统。

**为什么锁定 PHP 8.3？**

面板统一使用 PHP 8.3，便于复现和排查兼容性问题。部署前请核对项目和插件的 PHP 版本要求，面板不提供多版本切换。

**为什么是 MariaDB 而非 MySQL？**

WordPress 官方推荐 MariaDB 10.6 或更高版本。Debian 自带的 MariaDB 满足此要求。MariaDB 是由社区驱动的 GPL 分支，兼容 MySQL，并可直接获得 Debian 软件源提供的安全更新，无需添加第三方数据库仓库。

**为什么是自己编的 Go 二进制，不用 Docker/PM2？**

面板以单个 Go 程序运行，由 `systemd` 管理，无需 Docker。面板和 Nginx 使用独立端口提供 HTTPS。整机资源需求取决于网站负载、插件和缓存配置。

## 运行组件

所有组件通过 APT 包管理器安装，面板不自行编译：

| 组件 | 说明 |
|------|------|
| PHP 8.3 | Ondřej Surý 源，独立 FPM Pool 隔离 |
| MariaDB | Debian 自带 LTS 版本 |
| Nginx | Debian 自带稳定版 |
| Redis | Debian 自带 |
| Fail2ban + nftables | Debian 自带 |

## 技术架构

- **后端**：Go + Gin Web 框架，SQLite (WAL 模式)，端口 8443 (HTTPS/TLS)
- **前端**：HTML 模板 + TailwindCSS + Alpine.js + Chart.js
- **分发**：单一二进制文件（前端资源通过 `//go:embed` 编译内嵌），约 20 MB
- **安全**：面板不与 Nginx 反向代理耦合，独立 TLS 加密

## SSH 管理命令

安装后面板提供 `wpp` 命令行工具：

| 命令 | 说明 |
|------|------|
| `wpp` | 查看面板信息 |
| `wpp restart` | 重启面板 |
| `wpp password` | 一键重置管理员账号密码 |
| `wpp info` | 查看版本/端口/入口 |
| `wpp status` | 查看运行状态 |
| `wpp unban` | 清空所有 IP 封禁（管理员被误封时紧急恢复） |

## 面板数据库备份与恢复

面板使用 SQLite 存储数据，每天凌晨 2:30 自动备份到 `/www/server/panel/backups/panel-db/`，保留最近 7 份。

### 面板正常时

在「面板设置」页面可以：
- 手动创建备份
- 下载备份文件到本地
- 从备份恢复（恢复前自动创建安全备份，恢复后面板自动重启）
- 删除备份

### 面板无法启动时的恢复步骤

如果面板恢复数据库后无法启动，或数据库损坏导致面板无法运行，请通过 SSH 手动恢复：

```bash
# 1. 查看可用备份
ls -lh /www/server/panel/backups/panel-db/

# 2. 停止面板
systemctl stop wp-panel

# 3. 备份当前损坏的数据库（以防万一）
cp /www/server/panel/panel.db /www/server/panel/panel.db.broken

# 4. 用备份替换当前数据库（替换为实际的备份文件名）
cp /www/server/panel/backups/panel-db/panel_20260107_023000.db /www/server/panel/panel.db

# 5. 启动面板
systemctl start wp-panel

# 6. 检查是否正常
systemctl status wp-panel
journalctl -u wp-panel -n 20
```

### 重装面板后导入备份

如果需要完全重装面板并恢复数据：

```bash
# 1. 先保存备份文件到安全位置
cp -r /www/server/panel/backups/panel-db/ /root/panel-db-backup/

# 2. 重装面板（选择"卸载后重新安装"，保留网站数据）

# 3. 安装完成后停止面板
systemctl stop wp-panel

# 4. 用备份替换新数据库
cp /root/panel-db-backup/panel_20260107_023000.db /www/server/panel/panel.db

# 5. 启动面板（自动执行数据库升级）
systemctl start wp-panel
```

> **注意**：旧版备份可能缺少新版数据库字段，面板启动时会自动通过升级链补齐。

## 项目结构

```
├── main.go               # 程序入口
├── config/               # 全局配置管理
├── database/             # SQLite 连接与迁移
├── models/               # 数据结构
├── router/               # 路由 + 页面分发
├── middleware/            # BasicAuth / Session / CSRF / 登录限流
├── handlers/             # HTTP 处理器
├── executor/             # 任务执行器
├── collector/            # 系统指标采集
├── templates/            # HTML 模板
├── static/               # JS
├── input.css             # TailwindCSS 源文件
├── install.sh            # 一键安装脚本
├── install-cn.sh         # 国内优化版安装脚本
├── security/             # 安全说明文档
└── wp-panel-optimizer/   # WordPress 配套插件
```

## License

GPL-3.0
