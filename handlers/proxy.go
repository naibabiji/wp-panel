package handlers

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/naibabiji/wp-panel/executor"
	"github.com/naibabiji/wp-panel/i18n"
	"github.com/naibabiji/wp-panel/models"
)

func proxyError(c *gin.Context, code int, key string) {
	c.JSON(code, models.ErrorResponseWithCode(key, i18n.T(i18n.LangFromRequest(c.Request), "proxy."+key)))
}

func proxyRead(c *gin.Context, v any) bool {
	b, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10))
	if err != nil || executor.DecodeProxyJSON(b, v) != nil {
		proxyError(c, 400, "invalid")
		return false
	}
	return true
}

func ProxyList(c *gin.Context) {
	data, err := executor.ListProxySites()
	if err != nil {
		proxyError(c, 500, "read_error")
		return
	}
	c.JSON(200, models.SuccessResponse(data))
}

func ProxyRegistrations(c *gin.Context) {
	data, err := executor.ProxyRegistrations()
	if err != nil {
		proxyError(c, 500, "read_error")
		return
	}
	c.JSON(200, models.SuccessResponse(data))
}

func ProxyRemoveRegistration(c *gin.Context) {
	var req struct {
		Revision int64 `json:"revision"`
	}
	if !proxyRead(c, &req) {
		return
	}
	if req.Revision < 1 {
		proxyError(c, 400, "invalid")
		return
	}
	removed, err := executor.RemoveProxyRegistration(c.Param("id"), req.Revision)
	if err != nil {
		proxyError(c, 500, "candidate_error")
		return
	}
	if !removed {
		proxyError(c, 409, "candidate_changed")
		return
	}
	c.JSON(200, models.SuccessResponse(true))
}

func ProxyShow(c *gin.Context) {
	s, err := executor.GetProxySite(c.Param("id"))
	if err != nil {
		proxyError(c, 404, "read_error")
		return
	}
	c.JSON(200, models.SuccessResponse(s))
}

func ProxyAccess(c *gin.Context) {
	s, err := executor.GetProxySite(c.Param("id"))
	if err != nil {
		proxyError(c, 404, "read_error")
		return
	}
	c.JSON(200, models.SuccessResponse(s.AccessInfo()))
}

func ProxyPreview(c *gin.Context) {
	b, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	if err != nil {
		proxyError(c, 400, "invalid")
		return
	}
	preview, err := executor.ParseProxyManifest(b)
	if err != nil {
		proxyError(c, 400, "invalid")
		return
	}
	c.JSON(200, models.SuccessResponse(preview))
}

func ProxyCheck(c *gin.Context) {
	var in struct {
		Draft executor.ProxyDraft `json:"draft"`
		ID    string              `json:"id"`
	}
	if !proxyRead(c, &in) {
		return
	}
	checks, err := executor.CheckProxy(c.Request.Context(), in.Draft)
	if err != nil {
		proxyError(c, 400, "invalid")
		return
	}
	sites, err := executor.ListProxySites()
	if err != nil {
		proxyError(c, 500, "read_error")
		return
	}
	out := gin.H{"routes": checks, "related_domains": executor.RelatedProxyDomains(sites, in.Draft.Config, in.ID)}
	if in.ID != "" {
		s, err := executor.GetProxySite(in.ID)
		if err != nil {
			proxyError(c, 404, "read_error")
			return
		}
		out["saved_entry"] = s.EntryCheck(c.Request.Context())
	}
	c.JSON(200, models.SuccessResponse(out))
}

func ProxyWrite(c *gin.Context) {
	var p executor.ProxyChange
	if c.Request.Method == "POST" && c.Param("id") == "" {
		p.Draft.Config.ErrorLog = true
	}
	if !proxyRead(c, &p) {
		return
	}
	p.ID = c.Param("id")
	ok := false
	switch c.Request.Method {
	case "POST":
		if p.ID == "" {
			ok = p.Action == "create"
		} else {
			ok = p.Action == "auto" || p.Action == "manual" || p.Action == "remove"
		}
	case "PUT":
		ok = p.ID != "" && (p.Action == "edit" || p.Action == "logs" || p.Action == "pause" || p.Action == "enable")
	case "DELETE":
		ok = p.ID != "" && p.Action == "delete"
	}
	if !ok || p.ID != "" && p.Revision < 1 || p.Action != "manual" && (p.Key != "" || p.Certificate != "") {
		proxyError(c, 400, "invalid")
		return
	}
	if p.Action == "create" || p.Action == "edit" {
		if err := p.Draft.Normalize(); err != nil {
			proxyError(c, 400, "invalid")
			return
		}
	}
	if executor.GlobalQueue == nil {
		proxyError(c, 503, "busy")
		return
	}
	result := <-executor.GlobalQueue.Enqueue(executor.TaskProxyChange, &p).ResultCh
	if !result.Success {
		c.JSON(409, models.ErrorResponseWithCode(result.ErrorCode, result.Message))
		return
	}
	c.JSON(200, models.SuccessResponse(result.Data))
}

func ProxyManagement(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		view, err := executor.AppControls(c.Param("id"))
		if err != nil {
			proxyError(c, 404, "read_error")
			return
		}
		c.JSON(200, models.SuccessResponse(view))
		return
	}
	var req executor.AppRequest
	if !proxyRead(c, &req) {
		return
	}
	job, err := executor.ManageApp(c.Param("id"), req)
	if err != nil {
		key := "changed"
		switch err.Error() {
		case "unsafe", "busy", "runtime", "recheck":
			key = err.Error()
		}
		proxyError(c, 409, "control_"+key)
		return
	}
	c.JSON(200, models.SuccessResponse(job))
}
