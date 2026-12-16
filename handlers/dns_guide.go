package handlers

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/naibabiji/wp-panel/executor"
	"github.com/naibabiji/wp-panel/i18n"
	"github.com/naibabiji/wp-panel/models"
)

type dnsGuideRecord struct {
	Domain    string   `json:"domain"`
	Zone      string   `json:"zone"`
	Host      string   `json:"host"`
	Status    string   `json:"status,omitempty"`
	Addresses []string `json:"addresses,omitempty"`
}

func guideIPv4(value string) bool {
	ip, err := netip.ParseAddr(value)
	return err == nil && ip.Is4() && (ip.IsPrivate() || isPublicAddress(ip))
}

func guideRecord(domain string) dnsGuideRecord {
	r := dnsGuideRecord{Domain: domain}
	zone := executor.ICANNRegisteredDomain(domain)
	if zone == "" {
		return r
	}
	r.Zone = zone
	r.Host = "@"
	if domain != zone {
		r.Host = strings.TrimSuffix(domain, "."+zone)
	}
	return r
}

func (r *dnsGuideRecord) check(ctx context.Context, target string, lookup func(context.Context, string) ([]net.IPAddr, error)) {
	ips, err := lookup(ctx, r.Domain+".")
	if err != nil {
		var dnsErr *net.DNSError
		r.Status = "failed"
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			r.Status = "missing"
		}
		return
	}
	matched, other := false, false
	for _, ip := range ips {
		address := ip.IP.String()
		r.Addresses = append(r.Addresses, address)
		if address == target {
			matched = true
		} else {
			other = true
		}
	}
	switch {
	case len(ips) == 0:
		r.Status = "missing"
	case target == "":
		r.Status = "observed"
	case matched && other:
		r.Status = "mixed"
	case matched:
		r.Status = "matched"
	default:
		r.Status = "different"
	}
}

func (h *WebsiteHandler) DNSGuide(c *gin.Context) {
	var req struct {
		Domain  string   `json:"domain"`
		Aliases []string `json:"aliases"`
		Target  string   `json:"target"`
		Check   bool     `json:"check"`
	}
	if c.ShouldBindJSON(&req) != nil || !executor.IsValidDomain(req.Domain) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse(i18n.T(i18n.LangFromRequest(c.Request), "dns.invalid")))
		return
	}
	target := req.Target
	if !guideIPv4(target) {
		target = ""
	}
	records := []dnsGuideRecord{}
	suggestion := executor.SuggestDomainAlias(req.Domain)
	for _, domain := range uniqueRequestDomains(req.Domain, req.Aliases) {
		if !executor.IsValidDomain(domain) {
			c.JSON(http.StatusBadRequest, models.ErrorResponse(i18n.T(i18n.LangFromRequest(c.Request), "dns.invalid")))
			return
		}
		if domain == suggestion {
			suggestion = ""
		}
		records = append(records, guideRecord(domain))
	}
	if req.Check {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		for i := range records {
			records[i].check(ctx, target, net.DefaultResolver.LookupIPAddr)
		}
	}
	// Keep the empty list for older clients that read candidates.length.
	c.JSON(http.StatusOK, models.SuccessResponse(gin.H{"records": records, "suggestion": suggestion, "candidates": []string{}, "target": target}))
}
