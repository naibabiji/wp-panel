package handlers

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/naibabiji/wp-panel/executor"
	"github.com/naibabiji/wp-panel/i18n"
	"github.com/naibabiji/wp-panel/models"
)

type siteLogTarget struct {
	dir, kind string
	proxy     bool
}

func (l siteLogTarget) allowed(name string) bool {
	if l.proxy {
		return executor.IsProxyLogFile(l.kind, name)
	}
	return isAllowedSiteLogFilename(l.kind, name)
}

func websiteLog(c *gin.Context, action func(siteLogTarget, *gin.Context)) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(400, models.ErrorResponse("无效的网站ID"))
		return
	}
	s := getWebsiteByID(id)
	if s == nil {
		c.JSON(404, models.ErrorResponse("网站不存在"))
		return
	}
	kind := c.Query("type")
	if _, ok := siteLogBaseName(kind); !ok {
		c.JSON(400, models.ErrorResponse("日志类型无效，仅支持 error、access 或 security"))
		return
	}
	if kind == "security" && s.SiteType != "wordpress" {
		c.JSON(400, models.ErrorResponse("仅 WordPress 站点支持安全日志"))
		return
	}
	action(siteLogTarget{dir: s.LogDir, kind: kind}, c)
}

func (*WebsiteHandler) ViewLogs(c *gin.Context) { websiteLog(c, siteLogTarget.preview) }

func (*WebsiteHandler) ListLogFiles(c *gin.Context) { websiteLog(c, siteLogTarget.files) }

func (*WebsiteHandler) DownloadLogFile(c *gin.Context) { websiteLog(c, siteLogTarget.download) }

func (*WebsiteHandler) ClearLogs(c *gin.Context) { websiteLog(c, siteLogTarget.clear) }

func proxyLogFile(action func(siteLogTarget, *gin.Context)) gin.HandlerFunc {
	return func(c *gin.Context) {
		kind := c.Query("type")
		if kind != "access" && kind != "error" {
			proxyError(c, 400, "invalid")
			return
		}
		s, err := executor.GetProxySite(c.Param("id"))
		if err != nil || s.State == "deleting" {
			proxyError(c, 404, "read_error")
			return
		}
		dir, err := s.ProxyLogDirectory()
		if err != nil {
			proxyError(c, 403, "read_error")
			return
		}
		action(siteLogTarget{dir: dir, kind: kind, proxy: true}, c)
	}
}

var (
	ProxyViewLogs        = proxyLogFile(siteLogTarget.preview)
	ProxyListLogFiles    = proxyLogFile(siteLogTarget.files)
	ProxyDownloadLogFile = proxyLogFile(siteLogTarget.download)
	ProxyClearLogs       = proxyLogFile(siteLogTarget.clear)
)

func singleLogFile(st os.FileInfo) bool {
	sys, ok := st.Sys().(*syscall.Stat_t)
	return st.Mode().IsRegular() && ok && sys.Nlink == 1
}

// Only current files may be truncated. Pin the verified descriptor for the
// whole operation, including downloads that overlap a rotation.
func (l siteLogTarget) open(name string, flags int) (*os.File, error) {
	path, err := l.resolve(name)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0644)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err == nil && singleLogFile(st) {
		return f, nil
	}
	f.Close()
	return nil, os.ErrPermission
}

func (l siteLogTarget) preview(c *gin.Context) {
	lines, _ := strconv.Atoi(c.Query("lines"))
	if lines <= 0 || lines > 5000 {
		lines = 200
	}
	base, _ := siteLogBaseName(l.kind)
	f, err := l.open(base, os.O_RDONLY)
	var content string
	if err == nil {
		defer f.Close()
		content = tailLog(f, lines)
	} else if !os.IsNotExist(err) {
		c.JSON(403, models.ErrorResponse("禁止访问该日志文件"))
		return
	}
	if content == "" {
		content = i18n.TE(c.Request, "website.log_empty_or_missing")
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, models.SuccessResponse(gin.H{"log_type": l.kind, "content": content}))
}

func (l siteLogTarget) files(c *gin.Context) {
	files, err := l.list()
	if err != nil {
		c.JSON(403, models.ErrorResponse("读取日志文件列表失败"))
		return
	}
	c.JSON(200, models.SuccessResponse(gin.H{"log_type": l.kind, "files": files}))
}

func (l siteLogTarget) download(c *gin.Context) {
	name := strings.TrimSpace(c.Query("file"))
	if !l.allowed(name) {
		c.JSON(400, models.ErrorResponse("日志文件名无效"))
		return
	}
	f, err := l.open(name, os.O_RDONLY)
	if os.IsNotExist(err) {
		c.JSON(404, models.ErrorResponse("日志文件不存在"))
		return
	}
	if err != nil {
		c.JSON(403, models.ErrorResponse("禁止下载该日志文件"))
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		c.JSON(500, models.ErrorResponse("读取日志文件失败"))
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeContent(c.Writer, c.Request, name, info.ModTime(), f)
}

func (l siteLogTarget) clear(c *gin.Context) {
	if c.Query("file") != "" {
		c.JSON(400, models.ErrorResponse("仅允许清空当前日志"))
		return
	}
	name, _ := siteLogBaseName(l.kind)
	flags := os.O_WRONLY
	if !l.proxy {
		flags |= os.O_CREATE
	}
	f, err := l.open(name, flags)
	if err == nil {
		defer f.Close()
		err = f.Truncate(0)
	} else if l.proxy && os.IsNotExist(err) {
		err = nil
	}
	if err != nil {
		c.JSON(403, models.ErrorResponse("清空日志失败"))
		return
	}
	c.JSON(200, models.SuccessResponse(gin.H{"message": "日志已清空"}))
}

func tailFile(path string, n int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	return tailLog(f, n)
}

func tailLog(f *os.File, n int) string {
	info, err := f.Stat()
	if err != nil || n < 1 {
		return ""
	}
	// Grow only when a short tail cannot supply the requested line count.
	limit := min(info.Size(), int64(n)*4096)
	var data []byte
	for size := min(int64(64<<10), limit); ; size = min(size*2, limit) {
		data = make([]byte, size)
		count, _ := f.ReadAt(data, info.Size()-size)
		data = bytes.TrimSuffix(data[:count], []byte("\n"))
		if size == limit || bytes.Count(data, []byte("\n")) >= n {
			break
		}
	}
	end := len(data)
	for range n {
		end = bytes.LastIndexByte(data[:end], '\n')
		if end < 0 {
			break
		}
	}
	return string(data[end+1:])
}

type siteLogFileInfo struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modified_at"`
	Current    bool      `json:"current"`
	Compressed bool      `json:"compressed"`
}

func siteLogBaseName(logType string) (string, bool) {
	switch logType {
	case "access":
		return "access.log", true
	case "error":
		return "error.log", true
	case "security":
		return "wp-security.log", true
	default:
		return "", false
	}
}

func isAllowedSiteLogFilename(logType, name string) bool {
	baseName, ok := siteLogBaseName(logType)
	if !ok || name == "" || name != filepath.Base(name) {
		return false
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return false
	}
	if name == baseName {
		return true
	}

	if strings.HasPrefix(name, baseName+".") {
		suffix := strings.TrimPrefix(name, baseName+".")
		suffix = strings.TrimSuffix(suffix, ".gz")
		return suffix != "" && allDigits(suffix)
	}

	if strings.HasPrefix(name, baseName+"-") {
		suffix := strings.TrimPrefix(name, baseName+"-")
		suffix = strings.TrimSuffix(suffix, ".gz")
		if len(suffix) == 14 {
			_, err := time.Parse("20060102150405", suffix)
			return err == nil
		}
		_, err := time.Parse("2006-01-02", suffix)
		return err == nil
	}

	return false
}

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (l siteLogTarget) resolve(filename string) (string, error) {
	logDir := l.dir
	if !l.allowed(filename) {
		return "", fmt.Errorf("invalid log filename")
	}
	cleanLogDir := filepath.Clean(logDir)
	if cleanLogDir == "." || !filepath.IsAbs(cleanLogDir) {
		return "", fmt.Errorf("invalid log dir")
	}
	cleanPath := filepath.Clean(filepath.Join(cleanLogDir, filename))
	if filepath.Dir(cleanPath) != cleanLogDir {
		return "", fmt.Errorf("log path outside site log dir")
	}
	return cleanPath, nil
}

func (l siteLogTarget) list() ([]siteLogFileInfo, error) {
	logDir := l.dir
	baseName, ok := siteLogBaseName(l.kind)
	if !ok {
		return nil, fmt.Errorf("invalid log type")
	}
	cleanLogDir := filepath.Clean(logDir)
	if cleanLogDir == "." || !filepath.IsAbs(cleanLogDir) {
		return nil, fmt.Errorf("invalid log dir")
	}

	entries, err := os.ReadDir(cleanLogDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []siteLogFileInfo{}, nil
		}
		return nil, err
	}

	files := make([]siteLogFileInfo, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		cleanPath, err := l.resolve(name)
		if err != nil {
			continue
		}
		info, err := os.Lstat(cleanPath)
		if err != nil || !singleLogFile(info) {
			continue
		}
		files = append(files, siteLogFileInfo{
			Name:       name,
			Size:       info.Size(),
			ModifiedAt: info.ModTime(),
			Current:    name == baseName,
			Compressed: strings.HasSuffix(name, ".gz"),
		})
	}

	sort.Slice(files, func(i, j int) bool {
		if files[i].Current != files[j].Current {
			return files[i].Current
		}
		if !files[i].ModifiedAt.Equal(files[j].ModifiedAt) {
			return files[i].ModifiedAt.After(files[j].ModifiedAt)
		}
		return files[i].Name < files[j].Name
	})

	return files, nil
}
