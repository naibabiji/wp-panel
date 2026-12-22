package executor

import (
	"bufio"
	"log"
	"os"
	"path/filepath"
)

const wpScript = `#!/bin/bash
# WP Panel CLI — wpp

BIN=/usr/local/bin/wp-panel
CFG=/www/server/panel/config.json
SVC=wp-panel

red()  { echo -e "\033[31m$*\033[0m"; }
green(){ echo -e "\033[32m$*\033[0m"; }
dim()  { echo -e "\033[2m$*\033[0m"; }

diag() {
    local issues=0

    # 1. 二进制
    if [ -x "$BIN" ]; then
        green "✓ 二进制: $BIN"
    elif [ -f "$BIN" ]; then
        red "✗ 二进制无执行权限: $BIN"
        echo "   → 修复: chmod +x $BIN"
        issues=$((issues+1))
    else
        red "✗ 二进制不存在: $BIN"
        echo "   → 面板可能未安装或安装不完整，请重新运行 install.sh"
        issues=$((issues+1))
        return $issues
    fi

    # 2. 配置文件
    if [ -f "$CFG" ]; then
        if python3 -c "import json; json.load(open('$CFG'))" 2>/dev/null; then
            green "✓ 配置文件: $CFG"
        else
            red "✗ 配置文件 JSON 格式错误: $CFG"
            echo "   → 修复: 检查文件内容或从备份恢复"
            issues=$((issues+1))
        fi
    else
        red "✗ 配置文件不存在: $CFG"
        echo "   → 面板可能未安装，请重新运行 install.sh"
        issues=$((issues+1))
        return $issues
    fi

    # 3. 数据库
    DB=$(python3 -c "import json; d=json.load(open('$CFG')); print(d.get('sqlite',{}).get('path',''))" 2>/dev/null)
    if [ -n "$DB" ] && [ -f "$DB" ]; then
        green "✓ 数据库: $DB"
    elif [ -n "$DB" ]; then
        red "✗ 数据库文件不存在: $DB"
        echo "   → 数据库文件丢失，检查磁盘空间或从备份恢复"
        issues=$((issues+1))
    else
        dim "? 未能读取数据库路径"
    fi

    # 4. systemd 服务文件
    if [ -f "/etc/systemd/system/${SVC}.service" ]; then
        green "✓ systemd 服务文件: /etc/systemd/system/${SVC}.service"
    else
        red "✗ systemd 服务文件缺失"
        echo "   → 修复: 重新运行 install.sh"
        issues=$((issues+1))
        return $issues
    fi

    # 5. 端口
    PORT=$(python3 -c "import json; d=json.load(open('$CFG')); print(d['panel'].get('tls_port', d['panel']['port']))" 2>/dev/null)
    if [ -n "$PORT" ]; then
        if ss -tlnp 2>/dev/null | grep -q ":${PORT} "; then
            green "✓ 端口 ${PORT} 已监听"
        else
            dim "? 端口 ${PORT} 未监听（面板未在运行）"
        fi
    fi

    # 6. systemd 状态
    if systemctl is-active --quiet "$SVC"; then
        green "✓ 服务状态: 运行中"
    else
        red "✗ 服务状态: 未运行"
        issues=$((issues+1))
        echo ""
        echo "── 最近的错误日志 ──"
        journalctl -u "$SVC" -n 20 --no-pager --lines=6 2>/dev/null | tail -20
        echo "── 日志结束 ──"
        echo ""
        echo "→ 查看完整日志: journalctl -u $SVC -n 50 --no-pager"
    fi

    if [ $issues -eq 0 ]; then
        echo ""
        green "所有检查通过"
    else
        echo ""
        red "发现 ${issues} 个问题"
    fi
}

case "${1:-}" in
    # Candidate registration never requires reading panel configuration.
    app) exec "$BIN" "$@" ;;
    restart)
        echo "正在重启面板..."
        if systemctl restart "$SVC" 2>/dev/null; then
            sleep 2
            if systemctl is-active --quiet "$SVC"; then
                green "WP Panel 已重启，运行中"
            else
                red "WP Panel 重启后未能启动"
                echo ""
                echo "── 最近日志 ──"
                journalctl -u "$SVC" -n 20 --no-pager 2>/dev/null | tail -20
                echo "── 结束 ──"
                echo ""
                echo "→ 运行 'wpp status' 进行完整诊断"
            fi
        else
            red "systemctl restart 失败，服务可能未安装"
            echo "→ 运行 'wpp status' 进行诊断"
        fi
        ;;
    password)
        $BIN --reset-admin
        ;;
    info)
        $BIN --info
        ;;
    capabilities)
        shift
        $BIN --capabilities "$@"
        ;;
    status)
        if [ "${2:-}" = "--json" ]; then
            $BIN --status --json
        else
            echo "WP Panel 诊断检查"
            echo "=================="
            echo ""
            diag
        fi
        ;;
    sites)
        if [ "${2:-}" = "list" ] && [ "${3:-}" = "--json" ]; then
            $BIN --sites-list --json
        else
            red "用法: wpp sites list --json"
            exit 2
        fi
        ;;
    site)
        if [ "${2:-}" = "create" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--dry-run" ] && [ "${6:-}" = "--json" ]; then
            $BIN --site-create "$4" --dry-run --json
        elif [ "${2:-}" = "create" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--aliases" ] && [ -n "${6:-}" ] && [ "${7:-}" = "--dry-run" ] && [ "${8:-}" = "--json" ]; then
            $BIN --site-create "$4" --site-aliases "$6" --dry-run --json
        elif [ "${2:-}" = "create" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--plan-digest" ] && [ -n "${6:-}" ] && [ "${7:-}" = "--json" ]; then
            $BIN --site-create "$4" --plan-digest "$6" --json
        elif [ "${2:-}" = "create" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--aliases" ] && [ -n "${6:-}" ] && [ "${7:-}" = "--plan-digest" ] && [ -n "${8:-}" ] && [ "${9:-}" = "--json" ]; then
            red "执行计划时不需要重复提供 --aliases"
            exit 2
        elif [ "${2:-}" = "backup" ] && [ "${3:-}" = "database" ] && [ "${4:-}" = "--domain" ] && [ -n "${5:-}" ] && [ "${6:-}" = "--dry-run" ] && [ "${7:-}" = "--json" ]; then
            $BIN --site-database-backup "$5" --dry-run --json
        elif [ "${2:-}" = "backup" ] && [ "${3:-}" = "database" ] && [ "${4:-}" = "--domain" ] && [ -n "${5:-}" ] && [ "${6:-}" = "--plan-digest" ] && [ -n "${7:-}" ] && [ "${8:-}" = "--json" ]; then
            $BIN --site-database-backup "$5" --plan-digest "$7" --json
        elif [ "${2:-}" = "cache" ] && [ "${3:-}" = "clear" ] && [ "${4:-}" = "--domain" ] && [ -n "${5:-}" ] && [ "${6:-}" = "--dry-run" ] && [ "${7:-}" = "--json" ]; then
            $BIN --site-cache-clear "$5" --dry-run --json
        elif [ "${2:-}" = "cache" ] && [ "${3:-}" = "clear" ] && [ "${4:-}" = "--domain" ] && [ -n "${5:-}" ] && [ "${6:-}" = "--plan-digest" ] && [ -n "${7:-}" ] && [ "${8:-}" = "--json" ]; then
            $BIN --site-cache-clear "$5" --plan-digest "$7" --json
        elif [ "${2:-}" = "pause" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--dry-run" ] && [ "${6:-}" = "--json" ]; then
            $BIN --site-pause "$4" --dry-run --json
        elif [ "${2:-}" = "pause" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--plan-digest" ] && [ -n "${6:-}" ] && [ "${7:-}" = "--json" ]; then
            $BIN --site-pause "$4" --plan-digest "$6" --json
        elif [ "${2:-}" = "resume" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--dry-run" ] && [ "${6:-}" = "--json" ]; then
            $BIN --site-resume "$4" --dry-run --json
        elif [ "${2:-}" = "resume" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--plan-digest" ] && [ -n "${6:-}" ] && [ "${7:-}" = "--json" ]; then
            $BIN --site-resume "$4" --plan-digest "$6" --json
        elif [ "${2:-}" = "show" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--json" ]; then
            $BIN --site-show "$4" --json
        else
            red "用法: wpp site create|backup database|cache clear|pause|resume --domain <domain> --dry-run|--plan-digest <digest> --json"
            exit 2
        fi
        ;;
    ssl)
        if [ "${2:-}" = "status" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--json" ]; then
            $BIN --ssl-status "$4" --json
        else
            red "用法: wpp ssl status --domain <domain> --json"
            exit 2
        fi
        ;;
    backup)
        if [ "${2:-}" = "list" ] && [ "${3:-}" = "--domain" ] && [ -n "${4:-}" ] && [ "${5:-}" = "--json" ]; then
            $BIN --backup-list "$4" --json
        else
            red "用法: wpp backup list --domain <domain> --json"
            exit 2
        fi
        ;;
    unban)
        $BIN --unban-all
        ;;
    check)
        echo "WP Panel 诊断检查"
        echo "=================="
        echo ""
        diag
        ;;
    log)
        journalctl -u "$SVC" -n "${2:-30}" --no-pager 2>/dev/null
        ;;
    *)
        $BIN --info 2>/dev/null
        echo ""
        if [ -f "$CFG" ]; then
            PORT=$(python3 -c "import json; d=json.load(open('$CFG')); print(d['panel']['port'])" 2>/dev/null)
            SUFFIX=$(python3 -c "import json; d=json.load(open('$CFG')); print(d['panel']['random_suffix'])" 2>/dev/null)
            IP=$(hostname -I 2>/dev/null | awk '{print $1}')
            TLS_PORT=$(python3 -c "import json; d=json.load(open('$CFG')); print(d['panel'].get('tls_port', d['panel']['port']))" 2>/dev/null)
            [ -n "$TLS_PORT" ] && [ -n "$SUFFIX" ] && [ -n "$IP" ] && echo "面板地址: https://$IP:$TLS_PORT/$SUFFIX"
        fi
        if systemctl is-active --quiet "$SVC"; then
            green "运行状态: 运行中"
        else
            red "运行状态: 未运行"
            echo ""
            echo "── 自动诊断 ──"
            diag
        fi
        echo ""
        echo "用法: wpp <命令>"
        echo "  wpp restart     重启面板"
        echo "  wpp status      完整诊断检查"
        echo "  wpp status --json 只读状态 JSON"
        echo "  wpp sites list --json 列出网站"
        echo "  wpp site show --domain <domain> --json 查看网站状态"
        echo "  wpp site cache clear --domain <domain> --dry-run --json 生成缓存清理计划"
        echo "  wpp site cache clear --domain <domain> --plan-digest <digest> --json 执行已确认缓存清理计划"
        echo "  wpp site backup database --domain <domain> --dry-run --json 生成数据库备份计划"
        echo "  wpp site backup database --domain <domain> --plan-digest <digest> --json 执行已确认数据库备份计划"
        echo "  wpp site pause|resume --domain <domain> --dry-run --json 生成操作计划"
        echo "  wpp site pause|resume --domain <domain> --plan-digest <digest> --json 执行已确认计划"
        echo "  wpp ssl status --domain <domain> --json 查看 SSL 状态"
        echo "  wpp backup list --domain <domain> --json 查看备份列表"
        echo "  wpp log [N]     查看最近 N 条日志（默认30）"
        echo "  wpp password    一键重置管理员账号密码"
        echo "  wpp unban       一键清空所有IP封禁"
        echo "  wpp app register|unregister --stdin    登记或撤销独立应用接入建议"
        echo "  wpp capabilities [--json]  查看当前版本能力 manifest"
        ;;
esac
`

// legacyWPCommandMarker is the exact second line of the pre-wpp-rename
// script (see git history of this file). It's used to recognize a leftover
// /usr/local/bin/wp created by an older version of this panel, as opposed
// to a real WP-CLI install that happens to live at the same path. Matching
// requires an exact, line-anchored match — not a substring — so it can't be
// tripped by "wpp" or by unrelated text elsewhere in a user's own script.
const legacyWPCommandMarker = "# WP Panel CLI — wp"

// legacyMarkerScanLines caps how many lines of a candidate legacy file are
// inspected, so a user file placed at the same path is never read in full.
const legacyMarkerScanLines = 5

func EnsureWPCommand() {
	path := "/usr/local/bin/wpp"
	if err := writeFileAtomic(path, []byte(wpScript), 0755); err != nil {
		log.Printf("wpp 命令安装失败 (%s): %v", path, err)
	}
	removeLegacyWPCommand()
}

// removeLegacyWPCommand cleans up the old /usr/local/bin/wp shortcut from
// versions prior to the wpp rename, so it stops shadowing a real WP-CLI
// install. It only removes the file if one of its first few lines is an
// exact match for legacyWPCommandMarker; a user-installed WP-CLI (or any
// other file) at the same path is left untouched.
func removeLegacyWPCommand() {
	removeLegacyWPCommandAt("/usr/local/bin/wp")
}

// removeLegacyWPCommandAt implements removeLegacyWPCommand against an
// explicit path so it can be exercised against a temp file in tests.
func removeLegacyWPCommandAt(legacyPath string) {
	file, err := os.Open(legacyPath)
	if err != nil {
		return
	}
	defer file.Close()

	matched := false
	scanner := bufio.NewScanner(file)
	for i := 0; i < legacyMarkerScanLines && scanner.Scan(); i++ {
		if scanner.Text() == legacyWPCommandMarker {
			matched = true
			break
		}
	}
	if !matched {
		return
	}
	if err := os.Remove(legacyPath); err != nil {
		log.Printf("清理旧版 wp 命令失败 (%s): %v", legacyPath, err)
	}
}

// writeFileAtomic writes data to path via a temp file + rename in the same
// directory, so a concurrent reader (e.g. someone running wpp mid-upgrade)
// never observes a partially-written script.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".wpp-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}
