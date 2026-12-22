package executor

import (
	"encoding/json"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func appFixture(t *testing.T) managementHint {
	t.Helper()
	u, e := user.Current()
	if e != nil {
		t.Fatal(e)
	}
	dir, e := os.MkdirTemp("", "测试 app ")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	script := `#!/bin/bash
set -eu
[[ "$0" == ./manage.sh && ! -t 0 && -z "${PANEL_SECRET:-}" ]]
case "$1" in
 status)
  [[ "$2" == --json ]]
  if test -f live; then echo '{"success":true,"status":"running"}';else echo '{"success":true,"status":"stopped"}';fi;;
 start) touch live;;
 stop) rm -f live;;
 restart) sleep 0.35; echo '{"success":false,"code":"APP_BUSY"}';exit 2;;
esac`
	if e = os.WriteFile(filepath.Join(dir, "manage.sh"), []byte(script), 0600); e != nil {
		t.Fatal(e)
	}
	return managementHint{Directory: dir, User: u.Username, Program: "/usr/bin/bash", Arguments: []string{"./manage.sh"}, Format: "json-v1", Actions: map[string][]string{"status": {"status", "--json"}, "start": {"start"}, "stop": {"stop"}, "restart": {"restart"}}}
}
func TestProxyManagement(t *testing.T) {
	setupProxyRuntime(t)
	t.Setenv("PANEL_SECRET", "secret")
	m := appFixture(t)
	s, e := applyProxyChange(&ProxyChange{Action: "create", Draft: testProxyDraft()})
	if e != nil {
		t.Fatal(e)
	}
	req := AppRequest{Revision: s.Revision, Action: "status"}
	if _, e = ManageApp(s.ID, req); e == nil {
		t.Fatal("unapproved")
	}
	approve := func() {
		_, e := ManageApp(s.ID, AppRequest{Action: "approve", Revision: s.Revision, Proposal: &m})
		if e != nil {
			t.Fatal(e)
		}
		c, e := AppControls(s.ID)
		if e != nil || c.Spec == nil || c.Last != nil {
			t.Fatal(c, e)
		}
		req.Approval = c.Approval
	}
	approve()
	run := func(action, want string) {
		t.Helper()
		req.Action = action
		j, e := ManageApp(s.ID, req)
		if e != nil {
			t.Fatal(action, e)
		}
		if action == "restart" {
			if _, e = ManageApp(s.ID, req); !errors.Is(e, errAppBusy) {
				t.Fatal("overlap", e)
			}
		}
		for i := 0; i < 250; i++ {
			time.Sleep(10 * time.Millisecond)
			c, e := AppControls(s.ID)
			if e != nil || c.Last == nil || c.Last.ID != j.ID {
				t.Fatal(c, e)
			}
			if c.Last.Result != "pending" {
				if c.Last.Result != want {
					t.Fatal(action, c.Last.Result)
				}
				return
			}
		}
		t.Fatal("no result")
	}
	run("status", "stopped")
	run("start", "completed")
	run("status", "running")
	run("stop", "completed")
	run("restart", "app_busy")
	s, e = applyProxyChange(&ProxyChange{Action: "pause", ID: s.ID, Revision: s.Revision})
	if e != nil {
		t.Fatal(e)
	}
	req.Revision = s.Revision
	run("start", "completed")
	req.Proposal = &m
	if _, e = ManageApp(s.ID, req); e == nil {
		t.Fatal("spec injection")
	}
	req.Proposal = nil
	os.WriteFile(m.Directory+"/manage.sh", []byte("exit 0"), 0600)
	if _, e = ManageApp(s.ID, req); !errors.Is(e, errAppUnsafe) {
		t.Fatal("script replaced", e)
	}
	req.Action = "revoke"
	if _, e = ManageApp(s.ID, req); e != nil {
		t.Fatal(e)
	}
	stale := req
	approve()
	if _, e = ManageApp(s.ID, stale); e == nil {
		t.Fatal("stale approval")
	}
	d := s.ProxyDraft
	d.Config.Routes[0].Upstream.URL = "http://127.0.0.1:20001"
	if _, e = applyProxyChange(&ProxyChange{Action: "edit", ID: s.ID, Revision: s.Revision, Draft: d}); e != nil {
		t.Fatal(e)
	}
	if a, e := currentApproval(s.ID); e != nil || a != "" {
		t.Fatal("target change", a, e)
	}
}
func TestProxyManagementRunner(t *testing.T) {
	m := appFixture(t)
	p, e := inspectApp(m)
	if e != nil {
		t.Fatal(e)
	}
	defer p.dir.Close()
	if got := p.run(m, "restart", 40*time.Millisecond); got != "timeout" {
		t.Fatal(got)
	}
	if e = os.Symlink("manage.sh", m.Directory+"/alias.sh"); e != nil {
		t.Fatal(e)
	}
	m.Arguments = []string{"./alias.sh"}
	if _, e = inspectApp(m); e == nil {
		t.Fatal("symlink")
	}
	var o appOutput
	o.Write([]byte(strings.Repeat("secret", 10000)))
	if !o.overflow || o.Len() > 16384 || appResult("status", "json-v1", &o, nil) != "unknown" {
		t.Fatal("unbounded")
	}
	for _, s := range []string{"success", `{"success":false,"status":"running"}`, `{"success":true,"status":"bad"}`} {
		var b appOutput
		b.Write([]byte(s))
		if appResult("status", "json-v1", &b, nil) != "unknown" {
			t.Fatal(s)
		}
	}
}
func TestProxyManagementRegistration(t *testing.T) {
	setupProxyRuntime(t)
	m := appFixture(t)
	var v map[string]any
	json.Unmarshal([]byte(testManifest), &v)
	v["management"] = m
	raw, _ := json.Marshal(v)
	r := registerApp(uint32(os.Getuid()), "register", raw)
	if !r.Success {
		t.Fatal(r)
	}
	list, e := ProxyRegistrations()
	if e != nil || len(list) != 1 || list[0].Preview.Proposal == nil {
		t.Fatal(list, e)
	}
	d := testProxyDraft()
	d.Config = list[0].Preview.Config
	s, e := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ManageApp(s.ID, AppRequest{Action: "approve", Registration: r.ID, Revision: s.Revision, Proposal: &m}); e != nil {
		t.Fatal(e)
	}
	if !registerApp(uint32(os.Getuid()), "unregister", withdrawPlayer(r.Revision)).Success {
		t.Fatal("unregister")
	}
	if a, e := currentApproval(s.ID); e != nil || a != "" {
		t.Fatal("withdraw", a, e)
	}
}

func TestProxyManagementIsolated(t *testing.T) {
	setupProxyRuntime(t)
	m := appFixture(t)
	d := testProxyDraft()
	create := func(domain string) ProxySite {
		d.Primary = domain
		s, e := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = ManageApp(s.ID, AppRequest{Action: "approve", Revision: s.Revision, Proposal: &m}); e != nil {
			t.Fatal(e)
		}
		return s
	}
	first, second := create("one.example.com"), create("two.example.com")
	a, e := AppControls(first.ID)
	if e != nil || len(a.Domains) != 2 {
		t.Fatal(a, e)
	}
	b, e := AppControls(second.ID)
	if e != nil || a.Approval == b.Approval {
		t.Fatal(b, e)
	}
	if _, e = ManageApp(first.ID, AppRequest{Action: "restart", Approval: a.Approval, Revision: first.Revision}); e != nil {
		t.Fatal(e)
	}
	if _, e = ManageApp(second.ID, AppRequest{Action: "stop", Approval: b.Approval, Revision: second.Revision}); !errors.Is(e, errAppBusy) {
		t.Fatal("shared lock", e)
	}
	if _, e = applyProxyChange(&ProxyChange{Action: "pause", ID: second.ID, Revision: second.Revision}); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 200; i++ {
		c, e := AppControls(first.ID)
		if e != nil {
			t.Fatal(e)
		}
		if c.Last != nil && c.Last.Result == "app_busy" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("missing result")
}

func TestProxyRegistrationEmptyArguments(t *testing.T) {
	setupProxyRuntime(t)
	m := managementHint{User: "test", Program: "/usr/bin/docker", Unit: "player", Arguments: []string{}, Actions: map[string][]string{"status": {"status"}}}
	var v map[string]any
	json.Unmarshal([]byte(testManifest), &v)
	v["management"] = m
	raw, _ := json.Marshal(v)
	r := registerApp(uint32(os.Getuid()), "register", raw)
	if !r.Success {
		t.Fatal(r)
	}
	list, e := ProxyRegistrations()
	if e != nil || len(list) != 1 || list[0].Preview.Proposal == nil {
		t.Fatal(list, e)
	}
	d := testProxyDraft()
	d.Config = list[0].Preview.Config
	s, e := applyProxyChange(&ProxyChange{Action: "create", Draft: d})
	if e != nil {
		t.Fatal(e)
	}
	req := AppRequest{Registration: r.ID}

	uid := uint32(os.Getuid())
	m.Arguments = nil
	if !matchingCandidate(s, req, m, uid) {
		t.Fatal("omitted arguments rejected")
	}
	m.Arguments = []string{"compose"}
	if matchingCandidate(s, req, m, uid) {
		t.Fatal("different arguments accepted")
	}
	m.Arguments = nil
	m.Unit = "other"
	if matchingCandidate(s, req, m, uid) {
		t.Fatal("different unit accepted")
	}
}
