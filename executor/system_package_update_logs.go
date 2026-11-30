package executor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/naibabiji/wp-panel/config"
)

const systemUpdateLogLimit = 8 << 20
const systemUpdateLogCount = 10
const systemUpdateLogTailLimit = 64 << 10

var systemUpdateLogID = regexp.MustCompile(`^[0-9]{1,19}$`)
var dpkgFailurePackage = regexp.MustCompile(`(?m)^dpkg: error processing package ([a-z0-9][a-z0-9+.-]*(?::[a-z0-9-]+)?)`)
var updateDiagnosticURL = regexp.MustCompile(`(?i)\b(?:https?|ftp|ssh)://[^\s<>"']+`)
var updateDiagnosticSecret = regexp.MustCompile(`(?im)\b([a-z0-9_-]*(?:password|passwd|authorization|login|username|token|api[_-]?key|secret)[a-z0-9_-]*[ \t]*[:=][ \t]*).*$`)
var updateDiagnosticAddress = regexp.MustCompile(`(?i)\b(?:could not resolve|temporary failure resolving|could not connect to|connect to|connecting to)\s+('[^']*'|"[^"]*"|[^\s,]+)|\[IP:[^\]]*\]|\((?:[0-9]{1,3}\.){3}[0-9]{1,3}\)|\([0-9a-f]*:[0-9a-f:.]+\)`)
var updateDiagnosticEscape = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)

type systemUpdateLogContext struct{}

type systemUpdateLog struct {
	file      *os.File
	remaining int
	last      []byte
	truncated bool
}

type SystemUpdateLogEntry struct {
	ID        string `json:"id"`
	StartedAt string `json:"started_at"`
}

func openSystemUpdateLog(dir, id string) (*systemUpdateLog, error) {
	if !systemUpdateLogID.MatchString(id) {
		return nil, fs.ErrInvalid
	}
	dir = filepath.Join(dir, "system-update-logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.OpenFile(id+".log", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	entries := listSystemUpdateLogs(root.FS())
	for _, entry := range entries[min(len(entries), systemUpdateLogCount):] {
		_ = root.Remove(entry.ID + ".log")
	}
	return &systemUpdateLog{file: f, remaining: systemUpdateLogLimit - systemUpdateLogTailLimit - 128}, nil
}

func listSystemUpdateLogs(fsys fs.FS) []SystemUpdateLogEntry {
	files, _ := fs.ReadDir(fsys, ".")
	entries := make([]SystemUpdateLogEntry, 0)
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".log")
		if !ok || !systemUpdateLogID.MatchString(id) || !file.Type().IsRegular() {
			continue
		}
		nanos, err := strconv.ParseInt(id, 10, 64)
		if err == nil {
			entries = append(entries, SystemUpdateLogEntry{id, time.Unix(0, nanos).UTC().Format(time.RFC3339)})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID > entries[j].ID })
	return entries
}

func SystemUpdateLogs(cfg *config.Config) []SystemUpdateLogEntry {
	root, err := os.OpenRoot(filepath.Join(cfg.Panel.DataDir, "system-update-logs"))
	if err != nil {
		return nil
	}
	defer root.Close()
	return listSystemUpdateLogs(root.FS())
}

func OpenSystemUpdateLog(cfg *config.Config, id string) (*os.File, error) {
	if !systemUpdateLogID.MatchString(id) {
		return nil, fs.ErrInvalid
	}
	root, err := os.OpenRoot(filepath.Join(cfg.Panel.DataDir, "system-update-logs"))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(id + ".log")
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	return root.Open(id + ".log")
}

func (l *systemUpdateLog) Write(p []byte) (int, error) {
	// Keep the end of the active command for classification even if the
	// downloadable transcript has reached its on-disk limit.
	const tailLimit = systemUpdateLogTailLimit
	if len(p) >= tailLimit {
		l.last = append(l.last[:0], p[len(p)-tailLimit:]...)
	} else {
		if excess := len(l.last) + len(p) - tailLimit; excess > 0 {
			l.last = append(l.last[:0], l.last[excess:]...)
		}
		l.last = append(l.last, p...)
	}
	if l.file != nil {
		n := min(l.remaining, len(p))
		written, err := l.file.Write(p[:n])
		l.remaining -= written
		if (err != nil || n < len(p)) && !l.truncated {
			l.truncated = true
			l.remaining = 0
			_, _ = io.WriteString(l.file, "\n[WP Panel transcript truncated]\n")
		}
	}
	return len(p), nil
}

func (l *systemUpdateLog) close() {
	if l.truncated {
		_, _ = io.WriteString(l.file, "\n[End of last stage]\n")
		_, _ = l.file.Write(l.last)
	}
	_ = l.file.Close()
}

func systemUpdateLogFromContext(ctx context.Context) *systemUpdateLog {
	l, _ := ctx.Value(systemUpdateLogContext{}).(*systemUpdateLog)
	return l
}

func SystemUpdateDiagnostic(log io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(log, systemUpdateLogLimit))
	if err != nil {
		return "", err
	}
	const excerptLimit = 16 << 10
	excerpt := raw
	if len(raw) > excerptLimit {
		start := len(raw) - excerptLimit
		if newline := bytes.IndexByte(raw[start:], '\n'); newline >= 0 {
			start += newline + 1
		}
		var header []byte
		if newline := bytes.IndexByte(raw[:min(len(raw), 512)], '\n'); newline >= 0 {
			header = append(header, raw[:newline+1]...)
		}
		header = append(header, "[Earlier output omitted; see task log]\n"...)
		excerpt = append(header, raw[start:]...)
	}
	text := updateDiagnosticEscape.ReplaceAllString(string(excerpt), "")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = updateDiagnosticURL.ReplaceAllString(text, "[URL redacted]")
	text = updateDiagnosticSecret.ReplaceAllString(text, "${1}[redacted]")
	text = updateDiagnosticAddress.ReplaceAllStringFunc(text, func(match string) string {
		if strings.HasPrefix(match, "[") || strings.HasPrefix(match, "(") {
			return "[IP redacted]"
		}
		if i := strings.LastIndex(match, " to "); i >= 0 {
			return match[:i+4] + "[host redacted]"
		}
		return "Could not resolve [host redacted]"
	})
	text = strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text)
	return strings.ToValidUTF8(text, "�"), nil
}

func classifySystemUpdateFailure(stage, output string) (code, pkg string) {
	if match := dpkgFailurePackage.FindStringSubmatch(output); match != nil {
		pkg = match[1]
		simple, _, _ := strings.Cut(pkg, ":")
		switch simple {
		case "grub-pc", "grub-efi-amd64", "grub-efi-amd64-signed":
			return "installation_grub", pkg
		}
		return "installation_package", pkg
	}
	if strings.Contains(output, "Could not get lock") || strings.Contains(output, "is another process using it?") {
		return "installation_busy", ""
	}
	switch {
	case stage == "services":
		return "installation_health", ""
	case stage == "refresh":
		return "installation_sources", ""
	case strings.Contains(output, "Failed to fetch") || strings.Contains(output, "Unable to fetch some archives"):
		return "installation_download", ""
	case strings.Contains(output, "end of file on stdin at conffile prompt"):
		return "installation_interaction", ""
	case strings.Contains(output, "Unmet dependencies") || strings.Contains(output, "unmet dependencies"):
		return "installation_dependencies", ""
	default:
		return "installation_failed", ""
	}
}

func updateLogStage(l *systemUpdateLog, stage string) {
	_, _ = fmt.Fprintf(l, "\n[%s] %s\n", time.Now().UTC().Format(time.RFC3339), stage)
	l.last = l.last[:0]
}
