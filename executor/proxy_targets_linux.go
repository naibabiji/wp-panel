package executor

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	fullContainerID  = regexp.MustCompile("^[a-f0-9]{64}$")
	protectedService = regexp.MustCompile(`^(?:wp[-_]?panel|wppanel|server-panel|nginx|apache2|mysql|mariadb|redis|php[0-9.]*-fpm|docker|containerd|ssh|sshd|systemd|dbus|cron|nftables|fail2ban|network|networkmanager|networking|ufw|polkit|sudo|rsyslog|user|getty|system|cloud-init)(?:[.@_-]|$)`)
)

const localDocker = "unix:///var/run/docker.sock"

// Only inspect a named target on explicit approval and before an authorized
// action. Never parse or run a Compose project supplied by a local user.
func inspectManagedTarget(m managementHint, id appIdentity) (*appProgram, error) {
	p := &appProgram{identity: id}
	args := []string{}
	switch m.mode() {
	case "docker", "compose":
		filter := "name=^/" + regexp.QuoteMeta(m.Unit) + "$"
		if m.mode() == "compose" {
			filter = "label=com.docker.compose.project=" + m.Unit
		}
		args = []string{"--host", localDocker, "container", "ls", "--all", "--no-trunc", "--filter", filter, "--format", "{{.ID}} {{.State}} {{.Names}}"}
	case "systemd":
		if id.UID != 0 || protectedService.MatchString(strings.ToLower(m.Unit)) {
			return nil, errAppUnsafe
		}
		args = []string{"show", "--no-pager", "--property=Id,LoadState,FragmentPath,DropInPaths,NeedDaemonReload,ActiveState", m.Unit}
	case "pm2":
		// PM2 normally spawns a daemon. Require the user's existing runtime.
		info, e := os.Lstat(filepath.Join(id.Home, ".pm2", "rpc.sock"))
		if e != nil || info.Mode()&os.ModeSocket == 0 || info.Sys().(*syscall.Stat_t).Uid != id.UID {
			return nil, errAppRuntime
		}
		args = []string{"jlist"}
	default:
		return nil, errAppUnsafe
	}
	b, e := p.call(m.Program, args, nil, m.User, 4*time.Second)
	if e != nil || b.overflow {
		return nil, errAppRuntime
	}
	switch m.mode() {
	case "docker", "compose":
		e = p.dockerTargets(m, b.String())
	case "systemd":
		e = p.systemTarget(m, b.String())
	case "pm2":
		e = p.pmTarget(m, b.Bytes())
	}
	if e != nil {
		return nil, e
	}
	return p, nil
}

func (p *appProgram) dockerTargets(m managementHint, out string) error {
	seen := map[string]bool{}
	running, stopped := 0, 0
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || !fullContainerID.MatchString(fields[0]) || seen[fields[0]] || len(seen) >= 64 {
			return errAppRecheck
		}
		if m.mode() == "docker" && (fields[2] != m.Unit || len(seen) > 0) {
			return errAppRecheck
		}
		seen[fields[0]] = true
		p.identity.Targets = append(p.identity.Targets, fields[0])
		switch fields[1] {
		case "running":
			running++
		case "exited", "created":
			stopped++
		}
	}
	slices.Sort(p.identity.Targets)
	p.state = "degraded"
	if running == len(seen) {
		p.state = "running"
	} else if stopped == len(seen) {
		p.state = "stopped"
	}
	return nil
}

func (p *appProgram) systemTarget(m managementHint, out string) error {
	props := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(l, "=")
		props[k] = v
	}
	path := "/etc/systemd/system/" + m.Unit
	if props["Id"] != m.Unit || props["LoadState"] != "loaded" || props["FragmentPath"] != path || props["DropInPaths"] != "" || props["NeedDaemonReload"] != "no" {
		return errAppRecheck
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 || info.Size() > 1<<20 {
		return errAppUnsafe
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return errAppUnsafe
	}
	p.identity.Digest = fmt.Sprintf("%x", sha256.Sum256(data))
	p.state = "unknown"
	switch props["ActiveState"] {
	case "active":
		p.state = "running"
	case "inactive":
		p.state = "stopped"
	case "failed":
		p.state = "degraded"
	}
	return nil
}

func (p *appProgram) pmTarget(m managementHint, out []byte) error {
	var list []struct {
		ID   *int   `json:"pm_id"`
		Name string `json:"name"`
		Env  struct {
			Path   string `json:"pm_exec_path"`
			Status string `json:"status"`
		} `json:"pm2_env"`
	}
	if json.Unmarshal(out, &list) != nil {
		return errAppRuntime
	}
	for _, app := range list {
		if app.Name != m.Unit {
			continue
		}
		if app.ID == nil || *app.ID < 0 || p.state != "" || !filepath.IsAbs(app.Env.Path) {
			return errAppRecheck
		}
		p.identity.Targets = []string{strconv.Itoa(*app.ID), app.Env.Path}
		p.state = "degraded"
		switch app.Env.Status {
		case "online":
			p.state = "running"
		case "stopped":
			p.state = "stopped"
		}
	}
	if p.state == "" {
		return errAppRecheck
	}
	return nil
}

func (p *appProgram) runManagedTarget(m managementHint, action string, limit time.Duration) string {
	if action == "status" {
		return p.state
	}
	if action != "start" && action != "stop" && action != "restart" {
		return "failed"
	}
	var args []string
	switch m.mode() {
	case "docker", "compose":
		if len(p.identity.Targets) == 0 {
			return "changed"
		}
		args = append([]string{"--host", localDocker, "container", action}, p.identity.Targets...)
	case "systemd":
		args = []string{"--no-ask-password", "--no-pager", action, m.Unit}
	case "pm2":
		if action == "start" {
			if p.state == "running" {
				return "completed"
			}
			if p.state != "stopped" {
				return "failed"
			}
			action = "restart"
		}
		args = []string{action, p.identity.Targets[0]}
	default:
		return "failed"
	}
	b, e := p.call(m.Program, args, nil, m.User, limit)
	return commandResult(action, "", b, e)
}
