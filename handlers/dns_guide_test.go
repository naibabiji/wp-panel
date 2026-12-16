package handlers

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestDNSGuidePreview(t *testing.T) {
	for _, tc := range []struct{ domain, zone, host string }{
		{"example.com", "example.com", "@"}, {"www.example.com.cn", "example.com.cn", "www"},
		{"demo.shop.example.co.uk", "example.co.uk", "demo.shop"}, {"example.invalid", "", ""}, {"co.uk", "", ""},
		{"example.github.io", "", ""},
	} {
		r := guideRecord(tc.domain)
		if r.Zone != tc.zone || r.Host != tc.host {
			t.Errorf("%s: %+v", tc.domain, r)
		}
	}
	for _, ip := range []string{"127.0.0.1", "0.0.0.0", "100.64.0.5", "198.51.100.1", "169.254.1.2", "::1", "8.8.8.8:80", "2606:4700:4700::1111"} {
		if guideIPv4(ip) {
			t.Errorf("unexpected candidate %s", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "10.0.0.1", "172.16.0.1", "192.168.42.123"} {
		if !guideIPv4(ip) {
			t.Errorf("expected usable address %s", ip)
		}
	}
}

func TestDNSGuideHandler(t *testing.T) {
	for _, tc := range []struct {
		body               string
		code, count        int
		suggestion, target string
	}{
		{`{"domain":"example.com","target":"192.168.1.2"}`, 200, 1, "www.example.com", "192.168.1.2"},
		{`{"domain":"www.example.com","target":"8.8.8.8"}`, 200, 1, "example.com", "8.8.8.8"},
		{`{"domain":"example.com","aliases":["WWW.example.com","www.example.com","example.com","blog.example.org"]}`, 200, 3, "", ""},
		{`{"domain":"example.com","aliases":["https://bad.example.com"],"check":true}`, 400, 0, "", ""},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/websites/dns-guide", strings.NewReader(tc.body))
		new(WebsiteHandler).DNSGuide(c)
		var response struct {
			Data struct {
				Records            []dnsGuideRecord
				Candidates         []string
				Suggestion, Target string
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		d := response.Data
		if len(d.Candidates) != 0 {
			t.Fatal("unexpected network interface fallback")
		}
		if w.Code != tc.code || len(d.Records) != tc.count || d.Suggestion != tc.suggestion || d.Target != tc.target {
			t.Errorf("%s: %s", tc.body, w.Body.String())
		}
		for _, r := range d.Records {
			if r.Status != "" || len(r.Addresses) != 0 {
				t.Fatal("preview returned DNS results")
			}
		}
	}
}

func TestDNSGuideLookup(t *testing.T) {
	a := net.IPAddr{IP: net.ParseIP("8.8.8.8")}
	v6 := net.IPAddr{IP: net.ParseIP("2001:db8::1")}
	for _, tc := range []struct {
		ips          []net.IPAddr
		err          error
		target, want string
	}{
		{nil, &net.DNSError{IsNotFound: true}, "", "missing"},
		{nil, context.DeadlineExceeded, "", "failed"},
		{[]net.IPAddr{a}, nil, "", "observed"},
		{[]net.IPAddr{a}, nil, "8.8.8.8", "matched"},
		{[]net.IPAddr{a, v6}, nil, "8.8.8.8", "mixed"},
		{[]net.IPAddr{a}, nil, "1.1.1.1", "different"},
	} {
		r := guideRecord("example.com")
		r.check(context.Background(), tc.target, func(_ context.Context, name string) ([]net.IPAddr, error) {
			if name != "example.com." {
				t.Fatal(name)
			}
			return tc.ips, tc.err
		})
		if r.Status != tc.want || len(r.Addresses) != len(tc.ips) {
			t.Errorf("%s: %+v", tc.want, r)
		}
	}
}
