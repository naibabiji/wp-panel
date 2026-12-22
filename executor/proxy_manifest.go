package executor

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/naibabiji/wp-panel/config"
)

const appLimit = 64 << 10

func DecodeProxyJSON(data []byte, out any) error {
	if !utf8.Valid(data) || config.ValidateJSONKeys(data) != nil {
		return errors.New("JSON 格式无效或字段重复")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return errors.New("字段名称或类型错误")
	}
	return nil
}

type appManifest struct {
	Version      int               `json:"schema_version"`
	Application  *ProxyApplication `json:"application"`
	Upstream     *ProxyTarget      `json:"upstream"`
	Routes       []ProxyRoute      `json:"routes"`
	Requirements ProxyRequirements `json:"requirements"`
	Options      ProxyOptions      `json:"proxy"`
	Health       *ProxyHealth      `json:"health"`
	Management   *managementHint   `json:"management"`
}

// A validated proposal has no execution authority.
type managementHint struct {
	User      string              `json:"suggested_user"`
	Program   string              `json:"program"`
	Directory string              `json:"working_directory"`
	Unit      string              `json:"unit"`
	Arguments []string            `json:"arguments"`
	Actions   map[string][]string `json:"actions"`
	Format    string              `json:"status_format"`
}

var (
	appEntryRE = regexp.MustCompile(`^\./[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,126}$`)
	appUnitRE  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_@.-]{0,245}\.service$`)
	appNameRE  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,95}$`)
)

func (m managementHint) mode() string {
	switch m.Program {
	case "/usr/bin/bash":
		return "bash"
	case "/usr/bin/python3":
		return "python"
	case "/usr/bin/systemctl":
		return "systemd"
	case "/usr/bin/docker":
		if len(m.Arguments) == 1 && m.Arguments[0] == "compose" {
			return "compose"
		}
		return "docker"
	case "/usr/local/bin/pm2", "/usr/bin/pm2":
		return "pm2"
	}
	if appEntryRE.MatchString(m.Program) {
		return "executable"
	}
	return ""
}

func (m managementHint) valid() bool {
	if len(m.Actions) == 0 || m.User != "" && !proxyKeyRE.MatchString(m.User) {
		return false
	}
	mode := m.mode()
	switch mode {
	case "bash", "python", "executable":
		if !strings.HasPrefix(m.Directory, "/") || len(m.Directory) > 1024 || m.Unit != "" || strings.IndexFunc(m.Directory, unicode.IsControl) >= 0 {
			return false
		}
		if mode == "executable" {
			if len(m.Arguments) != 0 {
				return false
			}
		} else if len(m.Arguments) != 1 || !appEntryRE.MatchString(m.Arguments[0]) {
			return false
		}
	case "systemd", "docker", "compose", "pm2":
		if m.Directory != "" || m.Format != "" || mode != "compose" && len(m.Arguments) != 0 {
			return false
		}
		if mode == "systemd" {
			if !appUnitRE.MatchString(m.Unit) {
				return false
			}
		} else if !appNameRE.MatchString(m.Unit) || m.Unit == "all" {
			return false
		}
	default:
		return false
	}
	jsonStatus := false
	for action, args := range m.Actions {
		if action != "status" && action != "start" && action != "stop" && action != "restart" {
			return false
		}
		if len(args) == 0 || args[0] != action {
			return false
		}
		if len(args) == 1 {
			continue
		}
		if action != "status" || len(args) != 2 || args[1] != "--json" {
			return false
		}
		jsonStatus = true
	}
	return jsonStatus && m.Format == "json-v1" || !jsonStatus && m.Format == ""
}

type ProxyPreview struct {
	Config            ProxyConfig     `json:"config"`
	IgnoredManagement bool            `json:"management_ignored"`
	Proposal          *managementHint `json:"proposal,omitempty"`
}

func ParseProxyManifest(raw []byte) (ProxyPreview, error) {
	var m appManifest
	var out ProxyPreview
	invalid := errors.New("INVALID_MANIFEST")
	if len(raw) > appLimit || DecodeProxyJSON(raw, &m) != nil {
		return out, invalid
	}
	if m.Version != 1 {
		return out, errors.New("UNSUPPORTED_VERSION")
	}
	if m.Application == nil || (m.Upstream == nil) == (m.Routes == nil) || m.Management != nil && !m.Management.valid() {
		return out, invalid
	}
	// Require canonical lowercase keys, reject null scalars and control characters.
	var tree map[string]any
	if json.Unmarshal(raw, &tree) != nil || !validManifestValue(tree) {
		return out, invalid
	}
	if m.Health != nil && (m.Upstream != nil) == (m.Health.Route != "") {
		return out, invalid
	}
	if m.Upstream != nil {
		m.Routes = []ProxyRoute{{ID: "root", Path: "/", Upstream: *m.Upstream}}
	}
	c := ProxyConfig{Routes: m.Routes, Application: m.Application, Options: m.Options, Health: m.Health, Requirements: m.Requirements, HTTPS: true}
	if err := c.normalize(); err != nil {
		return out, err
	}
	out.Config = c
	out.Proposal = m.Management
	return out, nil
}

func validManifestValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return strings.IndexFunc(x, unicode.IsControl) < 0
	case map[string]any:
		for k, v := range x {
			if k != strings.ToLower(k) || !validManifestValue(v) {
				return false
			}
			if strings.HasSuffix(k, "_timeout_s") && v == float64(0) {
				return false
			}
		}
	case []any:
		for _, v := range x {
			if !validManifestValue(v) {
				return false
			}
		}
	}
	return true
}
