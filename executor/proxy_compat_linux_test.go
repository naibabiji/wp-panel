package executor

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestProxyExistingPrograms(t *testing.T) {
	for _, tc := range []struct{ name, prog, contents string }{
		{"extensionless", "./manage", "#!/bin/bash\n[[ $0 == ./manage && $1 == status ]] && echo running\n"},
		{"direct", "./controller", "#!/bin/sh\ntest \"$1\" = status && echo stopped\n"},
		{"python", "/usr/bin/python3", "import sys\nassert sys.argv[1]=='status'\nprint('running')\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := appFixture(t)
			m.Format = ""
			m.Program = tc.prog
			m.Arguments = nil
			m.Actions["status"] = []string{"status"}
			file := m.Program
			if tc.name == "python" {
				file = "./admin.py"
				m.Arguments = []string{file}
			}
			path := filepath.Join(m.Directory, file)
			if err := os.WriteFile(path, []byte(tc.contents), 0700); err != nil {
				t.Fatal(err)
			}
			p, e := inspectApp(m)
			if e != nil {
				t.Fatal(e)
			}
			defer p.close()
			want := "running"
			if tc.name == "direct" {
				want = "stopped"
			}
			if got := p.run(m, "status", time.Second*4); got != want {
				t.Fatalf("%s != %s", got, want)
			}
			os.Remove(path)
			os.Symlink("manage.sh", path)
			if _, e = inspectApp(m); e == nil {
				t.Fatal("linked program accepted")
			}
		})
	}
}

func TestProxyTargetPolicy(t *testing.T) {
	m := managementHint{Program: "/usr/bin/docker", Unit: "music", Actions: map[string][]string{"restart": {"restart"}}}
	for _, bad := range []string{"all", "-a", "*", "app;id", "app a", "../a"} {
		v := m
		v.Unit = bad
		if v.valid() {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{"/usr/bin/sh", "/bin/bash", "../../tool", "./-c", "./a.sh && id", "/usr/bin/env"} {
		v := m
		v.Program = bad
		v.Directory = "/srv/app"
		v.Unit = ""
		if v.valid() {
			t.Fatal(bad)
		}
	}
	for _, name := range []string{"nginx.service", "mariadb.service", "php8.3-fpm.service", "wp-panel.service", "ssh.service", "systemd-logind.service"} {
		if !protectedService.MatchString(name) {
			t.Fatal(name)
		}
	}
	p := &appProgram{}
	if p.systemTarget(managementHint{Unit: "dev.service"}, "Id=ssh.service\nFragmentPath=/etc/systemd/system/dev.service") == nil {
		t.Fatal("alias")
	}
	if p.pmTarget(m, []byte(`[{"name":"music","pm_id":0,"pm2_env":{"pm_exec_path":"/srv/a.js","status":"online"}}]`)) != nil || p.state != "running" {
		t.Fatal("PM2 lookup")
	}
	if new(appProgram).pmTarget(m, []byte("[]")) == nil {
		t.Fatal("missing PM2 app")
	}
	id := strings.Repeat("a", 64)
	if new(appProgram).dockerTargets(m, id+" running other") == nil {
		t.Fatal("wrong name")
	}
	m.Arguments = []string{"compose"}
	p = &appProgram{}
	if p.dockerTargets(m, id+" running a\n"+strings.Repeat("b", 64)+" exited b") != nil || p.state != "degraded" {
		t.Fatal("partial")
	}
	for text, want := range map[string]string{"stopped": "stopped", "OK": "unknown", "private value": "unknown", `{"success":false,"code":"PERMISSION_DENIED"}`: "permission", `{"success":false,"code":"RUNTIME_UNAVAILABLE"}`: "runtime"} {
		var b appOutput
		b.Write([]byte(text))
		if got := appResult("status", "", &b, nil); got != want {
			t.Fatal(got)
		}
	}
}

func TestProxyLiveDockerControl(t *testing.T) {
	if os.Getenv("WPP_TEST_APP_DOCKER") != "1" {
		t.Skip("opt in to disposable Docker containers")
	}
	u, e := user.Current()
	if e != nil {
		t.Fatal(e)
	}
	name := fmt.Sprintf("wpp-control-%d", time.Now().UnixNano())
	docker := func(args ...string) string {
		b, e := exec.Command("/usr/bin/docker", append([]string{"--host", localDocker}, args...)...).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	create := func(n string) string {
		id := docker("create", "--pull=never", "--network=none", "--label", "com.docker.compose.project="+name, "--name", n, "nginx:stable-alpine")
		if !fullContainerID.MatchString(id) {
			t.Fatal("unexpected id")
		}
		t.Cleanup(func() { exec.Command("/usr/bin/docker", "--host", localDocker, "rm", "-f", id).Run() })
		return id
	}
	id := create(name)
	create(name + "-other")
	m := managementHint{Program: "/usr/bin/docker", User: u.Username, Unit: name, Actions: map[string][]string{"status": {"status"}, "start": {"start"}, "restart": {"restart"}, "stop": {"stop"}}}
	act := func(a, want string) appIdentity {
		t.Helper()
		p, e := inspectApp(m)
		if e != nil {
			t.Fatal(e)
		}
		if got := p.run(m, a, 15*time.Second); got != want {
			t.Fatalf("%s got %s", a, got)
		}
		return p.identity
	}
	old := act("status", "stopped")
	act("start", "completed")
	act("status", "running")
	m.Arguments = []string{"compose"}
	act("status", "degraded")
	act("start", "completed")
	act("status", "running")
	act("restart", "completed")
	act("stop", "completed")
	act("status", "stopped")
	m.Arguments = nil
	docker("rm", id)
	create(name)
	if reflect.DeepEqual(old, act("status", "stopped")) {
		t.Fatal("replacement inherited identity")
	}
}
