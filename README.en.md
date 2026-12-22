# WP Panel

A lightweight server management panel for WordPress and AI-assisted web development.

Host WordPress or generic PHP sites on a clean Debian 13 VPS, manage HTTPS and backups, and grant a local AI coding tool SSH/SFTP access to one site for deployment and updates.

If you want the Chinese project README, see [README.md](README.md).

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8.svg)](https://go.dev/)

---

## Official Sources

- Official website: <https://wp-panel.org>
- Help Center: <https://wp-panel.org/help/>
- GitHub repository: <https://github.com/naibabiji/wp-panel>

Any domain other than `wp-panel.org` and this GitHub repository is not an official WP Panel website.

**Capability and boundary facts**: [docs/public-ai/AI-FACTS.en.md](docs/public-ai/AI-FACTS.en.md) ([中文](docs/public-ai/AI-FACTS.zh-CN.md)) lists every WP Panel feature, the site isolation and resource model, what is explicitly not provided and common misconceptions, verified against the source code. When asking an AI about WP Panel or comparing it with other panels, point the AI to this file.

---

## Can I deploy my project here?

WP Panel hosts single-site WordPress installations and generic PHP sites on a clean Debian 13 VPS with Nginx, PHP 8.3 and MariaDB. You can deploy a WordPress theme or plugin, or a PHP application that serves requests from its project root or `public` directory.

**Check what runs after deployment.** You can build frontend assets locally with Node.js and upload the output with your PHP application. For persistent Node.js, Python, Go or Java services, deploy the application yourself and have it serve HTTP on loopback. Choose **Websites → New site → Reverse proxy** to connect a domain and HTTPS. You maintain the runtime, data and backups.

### From a local AI coding tool to a live site

Before choosing a stack or buying a VPS, give your tool the [official capabilities](https://github.com/naibabiji/wp-panel/blob/main/docs/public-ai/AI-FACTS.en.md) and ask it to review the project.

> Read the capability reference and inspect the project documentation and dependencies without reading secrets, changing files or connecting to a server. Separate build tools from production services. Can I deploy directly, do I need changes, or should I use another host? Explain the costs and next step. If evidence is missing, ask for it first.

1. [WP Panel Assistant](https://wp-panel.org/assistant/) can help you connect to your VPS, run installation checks and install the panel. Create the appropriate site and check DNS and HTTPS.
2. Back up existing files and data before an update. In the site's **AI development** section, enable SSH/SFTP and download the connection package. Use the panel's first-connection prompt with a local tool that can run SSH.
3. Have the tool check the site's environment notes, transfer the files and configure the application to use the site's database. Verify the live domain, HTTPS and key actions such as signing in and saving data.
4. Disable access to revoke the key and end its SSH sessions. Enable it again when needed. Manage certificates, backups and monitoring in the panel.

**Keep the package and extracted private key on your computer. Never upload them to a chat or commit them.** The download is one-time, but access stays enabled until revoked. Access is off by default and unavailable while file locking is on. The tool uses the site's system account without sudo and can change site files and data. You do not need to share the root password. This account does not provide container isolation.

## Feature Overview

| Module | What it does |
|------|------|
| **Site management** | Create WordPress or generic PHP sites, pause or enable them, and reinstall WordPress when needed |
| **Reverse proxy** | Configure domains, HTTPS and path routing for local apps. Separately authorize status, start, stop and restart actions |
| **Site logs** | Review access and error logs for regular and proxy sites, analyze traffic and upstream timings, and check queue depth on PHP site details |
| **AI development access** | Grant SSH/SFTP access to one site, rotate its key or revoke access after deployment |
| **Site migration** | Move sites between two WP Panel servers running the same version, select several sites at once, follow their progress, and retry failed jobs |
| **Create a site from a backup** | Upload a whole-site export from WP PANEL Backup, or let the panel fetch it through a restore link, to create a new WordPress site with the same domain |
| **WordPress updates** | Preview updates and back up before applying them. Core failures after writes begin trigger rollback. Plugins and themes use automatic rollback by default. Batch plugin updates run within one site |
| **WordPress overview** | See WordPress versions, plugins, themes, and available updates for all sites on one page instead of checking every dashboard |
| **Maintenance protection** | Show a maintenance page while work is in progress and reopen the site afterward; temporary maintenance windows also end automatically |
| **SSL certificates** | Automatic Let's Encrypt issuance, automatic renewal before expiry, manual replacement, and self-signed certificates |
| **Site speed** | Cache pages and clear the cache from WordPress with one click; optionally optimize uploaded images to reduce storage and loading time |
| **Security defense** | Automatically slow or block common login attacks, malicious scans, and aggressive crawlers, while organizing suspicious activity for review |
| **Password recovery protection** | Choose per site whether password recovery is allowed, disabled for everyone, or disabled only for administrator accounts |
| **Database management** | Change database passwords, create automatic or manual backups, upload and restore backups, and open the database tool only when needed |
| **Scheduled tasks** | Manage scheduled work from the panel, replace unreliable WordPress Cron, and check whether backups and other jobs are running normally |
| **File manager** | Upload, download, copy, move, archive, extract, and search files much like a desktop file manager; large uploads can resume after interruption |
| **Dashboard** | Live CPU, memory, disk, and load monitoring with 24h/7d/15d historical charts |
| **System stability** | Add a memory safety buffer on small servers and preserve useful clues when memory runs out or an important service stops unexpectedly |
| **Site change monitoring** | Watch for unusual changes to administrators, content, important settings, application passwords, and site files |
| **AI diagnostics** | Gather site logs and service health in one step and continue with follow-up questions; diagnostics suggest next steps but do not change the site |
| **Alerts** | Get email or Webhook notifications about availability, certificates and resource problems. Resource alerts can identify likely contributors for further investigation |
| **Software and runtime** | Manage PHP, Nginx, MariaDB, and Redis, inspect logs, and adjust PHP or Nginx settings for individual sites |
| **Panel security** | Use a private login path and two login checks; repeated password failures or repeated scans of invalid paths are restricted automatically |
| **Safe updates** | Check for panel and Debian software updates; panel packages are verified before installation and restored to the previous version if the new version fails its health check |
| **Automatic system maintenance** | One switch authorizes system updates and necessary restarts, immediately or in a scheduled window; checks supported processes and the running kernel, with visible results and an explicit retry action |
| **Backups and offsite copies** | Back up sites and panel data automatically, and copy site backups to another server or object storage to reduce single-server risk |

Automatic maintenance is off on new installations. Existing installations with automatic system installation enabled are migrated directly to full maintenance, including necessary server reboots, scheduled for 04:00–06:00 in the server timezone by default. You can disable or adjust it in System updates. Restarts briefly interrupt sites and SSH, and the checks do not prove that every vulnerability is fixed.

## One-Click Installation

```bash
apt-get update && apt-get install -y wget ca-certificates && wget -qO- https://raw.githubusercontent.com/naibabiji/wp-panel/main/install.sh | bash
```

If GitHub is not reachable from your server, use the China-friendly installer:

```bash
apt-get update && apt-get install -y wget ca-certificates && wget -qO- https://gh.wp-panel.org/https://raw.githubusercontent.com/naibabiji/wp-panel/main/install-cn.sh | bash
```

After installation, the script prints the panel URL and the two login layers: BasicAuth and web login.

> The browser may warn about a self-signed certificate on the first visit. Click "Advanced" and continue.

## Quick Start

1. Install the panel with the one-line installer.
2. Open the panel URL printed by the installer.
3. Sign in with BasicAuth first, then complete the web login.
4. Run `wpp info` to confirm the panel version, port, and entry path.
5. Run `wpp status` to check whether the panel is healthy.
6. Use `wpp restart` if you need a quick restart.
7. Use `wpp password` if you need to reset the administrator password.
8. Use `wpp unban` if the administrator account or your IP was banned by mistake.

Create a WordPress or generic PHP site in the panel. It provisions a system user, web root, PHP-FPM pool and MariaDB database for each site.

## Site Migration

WP Panel can move WordPress or generic PHP sites between two servers running the same WP Panel version. After upgrading both servers, open **Site Management → Site Migration**, connect the two panels, and select the sites you want to move.

- The migration can include site files, databases, domains and aliases, SSL certificates, and the main PHP, Nginx, monitoring, scheduled-task, and WordPress runtime settings.
- Backup history, access logs, security-event history, server-level remote-backup credentials, and custom-command scheduled tasks are not migrated.
- The source site enters HTTP 503 maintenance mode during migration to prevent new data from being written.
- The target server does not overwrite an existing site with the same domain. After migration, the administrator must verify the site and update DNS/CDN records manually.
- Migration is not an instant whole-server snapshot. Run it during a quieter period and check the storefront, dashboard, forms, orders, and other important flows before changing DNS.

Before starting, open the [Help Center](https://wp-panel.org/help/) and read the panel-to-panel site migration guide for prerequisites, steps, and completion options.

### Create a new site from a WordPress backup

Export a backup with WP PANEL Backup on the source site. In the panel, open **Websites → Create website → Create from backup**, then upload the bundled TAR or separate volumes, or paste the restore link generated by the plugin. The new site keeps the original primary domain and HTTP/HTTPS protocol. Make sure the domain is available on the destination and reserve space for the backup, extracted site files and database.

## Security

**Short version: if the server and your computer have not already been compromised, the private login path and both sets of credentials remain secret, and WP Panel is kept up to date, an outsider relying only on internet scanning or guessing is extremely unlikely to enter the panel.**

A normal login requires the server's unique private path, the browser prompt, and the web login. Repeated attempts to find the path or guess passwords are restricted automatically. No internet-connected software can promise that compromise is impossible, but WP Panel does not rely on a single password for protection.

### Access Protection

- every server gets its own private path, making the login page harder for an unfamiliar scanner to find
- direct scanner traffic, or requests to 10 different invalid paths within one minute, are restricted automatically
- finding the path is not enough: the browser prompt and web login are two separate checks
- the login uses HTTPS, and error messages avoid exposing internal server details

### Anti-Bruteforce

- five failures at the browser prompt or web login in a short period restrict that source for 24 hours
- WordPress logins and SSH have their own protection; repeated attacks are restricted for progressively longer periods, up to seven days

### Isolation for WordPress and Generic PHP Sites

- each site has a system user and PHP-FPM pool. PHP file access is restricted with `open_basedir`, which also permits shared paths such as `/tmp`
- each site has its own MariaDB database and account. New sites, WordPress reinstalls and sites created from backup use exact database names for grants. Upgrades leave existing grants untouched, and migration targets retain their own grant rules
- every site has its own PHP worker limit, so one site exhausting its workers cannot take another site's slots
- CPU, memory, disk I/O, MariaDB and Redis are still shared by the whole server, with no per-site quotas; this is system-user isolation, not container isolation

### WordPress-Specific Protection

- recognizes repeated login attempts, searches for common sensitive files, and bursts of requests to pages that do not exist
- rejects requests made with unknown domain names, reducing unnecessary exposure of site and certificate information
- groups suspicious activity by risk and shows the source, target, and suggested response; analysis alone does not automatically ban a visitor
- records newly created suspicious PHP files and unusually frequent access inside site directories
- can slow aggressive crawlers separately while minimizing the effect on ordinary visitors and routine dashboard work

### AI Operations Diagnostics

- sends redacted logs, runtime information and limited code excerpts to an OpenAI-compatible service you configure. You can review resource alerts and ask follow-up questions
- provides analysis and troubleshooting suggestions only; it does not change files, databases, or server settings

### Backups and Offsite Copies

- site backups can be copied to another server or S3-compatible storage
- when a transfer fails, a local copy can be kept according to your settings

### Update Safety

- update packages are checked to confirm they really came from WP Panel and were not damaged or replaced
- the previous version is restored if the new version fails its health check. Automatic panel updates are off by default. When enabled, the default wait is at least 24 hours after first detecting a newer stable release

### Code Transparency

- 100% open source under GPL-3.0
- no sensitive business data is collected; anonymous stats are limited to the version number and can be disabled in the panel
- panel self-update checks use GitHub; system package checks connect to the APT sources configured on the server
- no web shell and no online code editor
- passwords are stored with bcrypt cost 12, never in plain text

### Deep-Dive Security Notes

- **[Install script security transparency report](security/wp-panel-install-security.md)** - a section-by-section walkthrough of `install.sh`, including the common accusations about password tampering, Nginx removal, and WordPress compromise
- **[Runtime security: layered defense model](security/wp-panel-runtime-security.md)** - source-level explanation of the six-layer defense system, update signature checks, and software vulnerability management

## Security Testing

White-hat researchers are welcome to test this project. If you find a security issue, please report it in one of these ways:

- **Publicly disclosed issues**: open a [GitHub Issue](https://github.com/naibabiji/wp-panel/issues) and prefix the title with `[Security]`
- **Private report**: follow the [security reporting policy](SECURITY.md) for undisclosed vulnerabilities.
- Valid reports will be acknowledged in the Release Notes after the issue is fixed

## System Requirements

| Item | Requirement |
|------|------|
| Operating system | Debian 13 (Trixie) |
| CPU | 1 core or more |
| Memory | At least 900 MiB of OS-visible physical RAM, excluding swap. Setup warns below 2 GiB. On hosts with up to 8 GB, setup can add 2 GB of swap if space permits and no swap is active |
| Architecture | x86_64 |
| Root filesystem | At least 5 GB free, preferably 8 GB or more |

> Cloud vendor custom images can introduce unknown problems. If installation is troublesome, reinstall to a clean Debian 13 system with [bin456789/reinstall](https://github.com/bin456789/reinstall) and try again.

## Why These Tech Choices

**Why Debian 13?**

Debian is one of the most stable server distributions available. Trixie (Debian 13) was the latest stable release when development started. It gives us a recent kernel, newer package versions, and Debian's usual conservative stability policy. That means long-term security updates without forcing users to upgrade their base OS too often.

**Why lock to PHP 8.3?**

A single PHP version makes compatibility problems easier to reproduce. Check your dependencies against PHP 8.3 before deployment. The panel does not offer multiple PHP versions.

**Why MariaDB instead of MySQL?**

WordPress recommends MariaDB 10.6 or newer, and Debian 12/13 ships compatible MariaDB releases out of the box. Oracle MySQL comes with license and feature constraints. MariaDB is a fully compatible GPL fork driven by the community, and Debian's LTS packages provide security updates through 2028 without third-party repositories.

**Why build a Go binary instead of using Docker or PM2?**

The panel runs as a single Go binary managed by `systemd`. It serves HTTPS on a separate port from Nginx and needs no Docker runtime. Overall resource use depends on the sites, plugins, traffic and cache settings.

## Runtime Components

All runtime components are installed through APT packages; the panel does not compile them itself:

| Component | Notes |
|------|------|
| PHP 8.3 | Installed from Ondřej Surý's repository with isolated FPM pools |
| MariaDB | Debian-provided LTS release |
| Nginx | Debian stable package |
| Redis | Debian package |
| Fail2ban + nftables | Debian package |

## Technical Architecture

- **Backend**: Go + Gin web framework, SQLite in WAL mode, listening on port 8443 over HTTPS/TLS
- **Frontend**: HTML templates + TailwindCSS + Alpine.js + Chart.js
- **Distribution**: single binary with embedded frontend assets via `//go:embed`, around 20 MB
- **Security**: the panel is not tied to an Nginx reverse proxy and provides its own TLS termination

## SSH Management Commands

After installation, the panel provides a `wpp` command-line helper:

| Command | Description |
|------|------|
| `wpp` | Show panel information |
| `wpp restart` | Restart the panel |
| `wpp password` | Reset the administrator password in one step |
| `wpp info` | Show version, port, and entry path |
| `wpp status` | Show runtime status |
| `wpp unban` | Clear all IP bans for emergency recovery |

## Panel Database Backup and Restore

The panel stores its own data in SQLite and creates automatic backups every day at 2:30 AM, keeping the latest 7 copies in `/www/server/panel/backups/panel-db/`.

### When the Panel Is Working

From the "Panel Settings" page you can:

- create a backup manually
- download a backup file locally
- restore from a backup with an automatic safety backup before the restore
- delete backups

### Recovery When the Panel Cannot Start

If the panel cannot start after a database restore, or the database is damaged and the panel is no longer usable, recover it manually over SSH:

```bash
# 1. Check available backups
ls -lh /www/server/panel/backups/panel-db/

# 2. Stop the panel
systemctl stop wp-panel

# 3. Back up the damaged database first, just in case
cp /www/server/panel/panel.db /www/server/panel/panel.db.broken

# 4. Replace the current database with a backup file
cp /www/server/panel/backups/panel-db/panel_20260107_023000.db /www/server/panel/panel.db

# 5. Start the panel
systemctl start wp-panel

# 6. Check whether it is healthy
systemctl status wp-panel
journalctl -u wp-panel -n 20
```

### Importing a Backup After Reinstalling the Panel

If you need to reinstall the panel completely and then restore data:

```bash
# 1. Copy the backup set to a safe location
cp -r /www/server/panel/backups/panel-db/ /root/panel-db-backup/

# 2. Reinstall the panel (choose uninstall then reinstall, and keep site data)

# 3. Stop the panel after installation
systemctl stop wp-panel

# 4. Replace the new database with your backup
cp /root/panel-db-backup/panel_20260107_023000.db /www/server/panel/panel.db

# 5. Start the panel and let the database upgrade chain run
systemctl start wp-panel
```

> Older backups may miss newer database fields. When the panel starts, the upgrade chain will fill them in automatically.

## FAQ

### Does WP Panel need Docker?

No. WP Panel ships as a single Go binary and is managed by `systemd`.

### Does the panel use SQLite or MySQL?

The panel itself uses SQLite for panel state. WordPress sites use MariaDB databases.

### Does the panel listen behind a reverse proxy?

No. The panel serves HTTPS on its own and is not designed to depend on an Nginx reverse proxy.

### Can I restore a panel backup after reinstalling?

Yes. The README includes a manual restore flow for both a running panel and a reinstall recovery scenario.

### Can I sync site backups to remote storage?

Yes. Remote backup sync supports rsync/SSH and S3-compatible object storage.

### What if GitHub is blocked from my server?

Use the China-friendly `install-cn.sh` installer.

## Project Structure

```text
├── main.go               # program entry
├── config/               # global config management
├── database/             # SQLite connection and migrations
├── models/               # data structures
├── router/               # routes and page dispatch
├── middleware/           # BasicAuth / Session / CSRF / login throttling
├── handlers/             # HTTP handlers
├── executor/             # task executor
├── collector/            # system metrics collector
├── templates/            # HTML templates
├── static/               # JS assets
├── input.css             # TailwindCSS source
├── install.sh            # one-click installer
├── install-cn.sh         # China-friendly installer
├── security/             # security notes
└── wp-panel-optimizer/   # bundled WordPress plugin
```

## License

GPL-3.0
