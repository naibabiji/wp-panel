=== WP Panel Optimizer ===
Contributors: naibabiji
Requires at least: 5.0
Tested up to: 7.1
Requires PHP: 8.1
Stable tag: 1.1.40
License: GPL-2.0+
License URI: https://www.gnu.org/licenses/gpl-2.0.html

与 WP Panel 面板配合使用，在 WordPress 后台管理 FastCGI 缓存、禁止检测更新、禁止文件编辑等优化项，与面板设置双向同步。

== Description ==

WP Panel Optimizer 是 [WP Panel](https://wp-panel.org/) 的配套插件，通过面板 API 与服务器端面板实时同步优化设置。

官网：[WP Panel](https://wp-panel.org/) | 问题反馈：[GitHub Issues](https://github.com/naibabiji/wp-panel/issues)

= 功能 =

* **FastCGI 缓存管理**：在 WordPress 后台开启/关闭 Nginx FastCGI 全站缓存，设置缓存有效期
* **缓存预加载**：手动或清缓存后自动访问本站公开页面，让 Nginx 后台生成 FastCGI 缓存文件
* **禁止检测更新**：完全屏蔽 WordPress 更新检测（仪表盘无红点无通知，检查更新按钮也不生效）。如需更新，先关闭此开关再检查
* **禁止文件编辑**：写入 DISALLOW_FILE_EDIT 常量到 wp-config.php
* **管理栏快捷清除**：在 WordPress 管理栏一键清除 Nginx 缓存
* **自动清除缓存**：发布/更新/删除文章时自动清除缓存
* **与面板双向同步**：修改设置后自动推送到面板，也自动拉取面板最新状态

= 要求 =

* 已安装 WP Panel v1.0.0-beta2+
* 插件由面板自动安装（网站详情页 → WordPress 优化 → 安装配套插件），无需手动上传

== Installation ==

1. 在 WP Panel 面板中进入网站详情页
2. 在「WordPress 优化」卡片中勾选需要启用的优化项
3. 点击「安装配套插件」按钮，面板自动部署插件到网站 wp-content/plugins/
4. 在 WordPress 后台激活插件，或面板自动激活

插件安装后，面板会在 Web 目录外的 /var/wp-panel/site-secrets/<domain>/wp-panel-config.json 写入配置文件（含面板地址和 API Key），并由站点 PHP-FPM pool 向插件提供当前文件路径，无需手动填写凭证，也不依赖 WordPress 站点 URL 推断配置位置。

== Changelog ==

= 1.1.40 =
* 图片优化新增可选的透明 PNG 水印、实时预览和单批跳过。仅影响新上传，水印不可撤销。

= 1.1.39 =
* Add a site-user WP-CLI cache-clear command for AI development, with structured JSON output and explicit site identity handling.

= 1.1.38 =
* Expand the managed-email detail modal with sender, recipients, date, delivery diagnostics, attachments and custom headers.

= 1.1.37 =
* Show audited managed-email body previews in an accessible in-page modal instead of an inline page section.

= 1.1.36 =
* Let authorized site administrators manage the default sender name and Reply-To, respect panel sender-name locks, and send a real managed SMTP test email.

= 1.1.35 =
* Hide Managed Email navigation unless WP Panel has authorized managed SMTP for the site.

= 1.1.34 =
* Integrate Managed Email into the Optimizer navigation and visual design while preserving its separate route and permissions.

= 1.1.33 =
* Clear stale managed-mail conflict state after a known SMTP plugin is removed, while still requiring explicit site confirmation.

= 1.1.32 =
* Preserve both HTML Body and plain-text AltBody after PHPMailer promotes a message to multipart/alternative.

= 1.1.31 =
* Keep WordPress versions without WP_PHPMailer loadable, rebuild a missing managed-mail log table after restore, and fail closed while an opted-in site is paused.

= 1.1.30 =
* Preserve an empty managed-mail custom-header collection as a JSON object so headerless WordPress messages pass strict panel validation.

= 1.1.29 =
* Add optional WP Panel managed SMTP transport with double opt-in, conservative quotas, conflict detection, and site-local full-content email logs.

= 1.1.28 =
* 简化维护密码交互，移除键盘与粘贴事件识别；继续由面板服务端强制执行 30 分钟验证边界

= 1.1.27 =
* 防止浏览器静默自动填充维护密码造成跨 30 分钟边界加时看似无需验证；密码必须由管理员在当前弹窗中主动输入

= 1.1.26 =
* 维护窗口内按实际验证需求显示密码框，明确重新锁定及未跨越 30 分钟验证期限的加时无需再次输入密码

= 1.1.25 =
* 将设置保存反馈移到标签导航下方，避免 WordPress 将通知搬入页眉；临时解锁或重新锁定后自动刷新设置页

= 1.1.24 =
* 将文件保护范围提示改为黄色注意样式，并补充按实际写入范围判断功能可用性的开发约束

= 1.1.23 =
* 文件保护开启时，仅将需要修改 wp-config.php 的设置设为只读；缓存、预加载和图片处理继续可用

= 1.1.22 =
* 更新文件保护提示：优先引导使用临时维护短时解锁，并说明配套插件自身仍可接收面板更新

= 1.1.21 =
* 新增面板内嵌版本检测和“立即更新”入口；更新仍由 WP Panel 执行并保持插件启停状态
* 明确配套插件目录由 WP Panel 托管，AI 开发访问或临时维护期间也可能被面板版本覆盖

= 1.1.20 =
* 重新设计插件设置页视觉，强化面板连接、文件保护和自动更新状态展示，并改善桌面与移动端布局
* 完善“关于与面板同步”，增加同步机制、凭据保护、官网和 Bug 反馈说明

= 1.1.12 =
* 设置页改为标签页布局（缓存与性能 / 图片优化 / 安全与维护 / 关于与面板同步），并修复标签页改造引入的一个 bug：部分表单曾被错误嵌套导致"保存设置"按钮无效
* 修复插件列表页"设置"快捷链接自 1.1.10 模块化重构后失效的问题
* 新增：设置页可直接发起/查看/停止历史图库批量优化，不必去面板后台操作，任务是后台任务，关闭页面不影响处理
* 弱化 WebP 模式的原图删除提示文案，减少对新手用户的误导
* 移除"检查更新"按钮——实际更新完全由 WP Panel 面板统一部署，这个按钮只是查询 GitHub 版本号，不会真正安装任何东西，容易造成误解

= 1.1.11 =
* 新增新上传图片处理：关闭 / 优化模式（JPEG 有损重编码 + PNG 无损压缩）/ WebP 模式（统一转换并删除原图）
* WebP 模式切换时展示一次性兼容性提示（邮件客户端、社交分享卡片、第三方插件对 WebP 支持的注意事项）
* 依赖服务器 PHP exif 扩展做拍照方向修正，缺少该扩展时功能整体不可用并在设置页提示

= 1.1.10 =
* 插件内部代码重构：单文件拆分为按功能划分的模块（缓存与预加载、面板 API 通信、设置页与开关），不改变任何设置项、选项名或对外行为

= 1.1.5 =
* 在插件设置页新增“清除 Nginx 缓存”按钮，方便移动端后台手动清理缓存

= 1.1.4 =
* 优化缓存预加载调度：系统 Cron 每次触发 WordPress 时会主动推进队列，避免单次事件续约不稳定导致队列停滞

= 1.1.3 =
* 新增 FastCGI 缓存预加载：支持手动预加载、清缓存后自动预加载和后台批处理状态显示

= 1.1.2 =
* 修复启用 open_basedir 时，www/裸域配置探测可能触发 PHP Warning 的问题
* 更新配置文件位置说明

= 1.0.0 =
* 初始版本
* FastCGI 缓存管理
* 禁止检测更新 / 禁止文件编辑
* 管理栏清除缓存按钮
* 发布/更新文章自动清除缓存
* 与面板 API 双向同步
