package executor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNginxDefaultServers(t *testing.T) {
	for _, d := range []string{"listen 80 default_server;", "listen [::]:80 default_server;", "return 444;", "listen 443 ssl default_server;", "listen [::]:443 ssl default_server;", "ssl_reject_handshake on;"} {
		if strings.Count(nginxDefaultServers, d) != 1 {
			t.Fatal(d)
		}
	}
	for _, old := range []string{"", "previous TLS config"} {
		for _, fail := range []string{"-t", "-s reload", ""} {
			path := filepath.Join(t.TempDir(), "defaults.conf")
			if old != "" {
				if err := os.WriteFile(path, []byte(old), 0644); err != nil {
					t.Fatal(err)
				}
			}
			var calls []string
			run := func(args ...string) error {
				cmd := strings.Join(args, " ")
				calls = append(calls, cmd)
				if cmd == fail {
					return errors.New("injected")
				}
				return nil
			}
			err := publishNginxConfig(path, nginxDefaultServers, run)
			if (err == nil) != (fail == "") {
				t.Fatal(err)
			}
			want := old
			if fail == "" {
				want = nginxDefaultServers
				if err := publishNginxConfig(path, nginxDefaultServers, run); err != nil {
					t.Fatal(err)
				}
			}
			data, err := os.ReadFile(path)
			if string(data) != want || (want == "") != os.IsNotExist(err) {
				t.Fatalf("want %q got %s %v", want, data, err)
			}
			sequence := "-t,-s reload"
			if fail == "-t" {
				sequence = "-t"
			}
			if strings.Join(calls, ",") != sequence {
				t.Fatal(calls)
			}
		}
	}
}

func TestNginxDefaultHTTPConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "defaults.conf")
	for _, addr := range []string{"0.0.0.0:80", "[::]:80", "0.0.0.0:8080"} {
		err := publishNginxConfig(path, nginxDefaultServers, func(args ...string) error {
			return errors.New("nginx: [emerg] a duplicate default server for " + addr + " in default.conf:2")
		})
		if err == nil || strings.Contains(err.Error(), "80 端口已有默认主机") != strings.HasSuffix(addr, ":80") {
			t.Fatal(addr, err)
		}
	}
}

const debianIndex = `<!DOCTYPE html>
<html>
<head>
<title>Welcome to nginx!</title>
<style>
html { color-scheme: light dark; }
body { width: 35em; margin: 0 auto;
font-family: Tahoma, Verdana, Arial, sans-serif; }
</style>
</head>
<body>
<h1>Welcome to nginx!</h1>
<p>If you see this page, the nginx web server is successfully installed and
working. Further configuration is required.</p>

<p>For online documentation and support please refer to
<a href="http://nginx.org/">nginx.org</a>.<br/>
Commercial support is available at
<a href="http://nginx.com/">nginx.com</a>.</p>

<p><em>Thank you for using nginx.</em></p>
</body>
</html>
`

func TestDebianDefaultUpgrade(t *testing.T) {
	for _, scenario := range []string{"stock", "panel limits", "custom config", "extra file", "edited index", "-t", "-s reload"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			for _, sub := range []string{"sites-enabled", "sites-available", "conf.d", "html"} {
				if err := os.Mkdir(filepath.Join(dir, sub), 0755); err != nil {
					t.Fatal(err)
				}
			}
			write := func(path, body string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			check := func(path, want string) {
				t.Helper()
				b, err := os.ReadFile(path)
				if err != nil || string(b) != want {
					t.Fatalf("%s: %q %v", path, b, err)
				}
			}
			source := dir + "/sites-available/default"
			link := dir + "/sites-enabled/default"
			defaults := dir + "/conf.d/wppanel-ssl-default.conf"
			root := dir + "/html"
			config := `# Debian
server {
 listen 80 default_server;
 listen [::]:80 default_server;
 root /var/www/html;
 index index.html index.htm index.nginx-debian.html;
 server_name _;
 location / {
   try_files $uri $uri/ =404;
 }
}
`
			write(root+"/index.nginx-debian.html", debianIndex)
			switch scenario {
			case "custom config":
				config = strings.Replace(config, "server_name _;", "server_name example.org;", 1)
			case "panel limits":
				config = rewriteRateLimitDirectives(config, "    limit_req zone=wp_req_limit burst=400 nodelay;", "", true, false)
			case "extra file":
				write(root+"/index.html", "custom")
			case "edited index":
				write(root+"/index.nginx-debian.html", strings.Replace(debianIndex, "Welcome", "welcome", 1))
			}
			write(source, config)
			write(defaults, "previous TLS config")
			if err := os.Symlink(source, link); err != nil {
				t.Fatal(err)
			}
			custom := scenario == "custom config" || scenario == "extra file" || scenario == "edited index"
			calls := 0
			run := func(args ...string) error {
				calls++
				check(dir+"/conf.d/wppanel-proxy-map.conf", nginxProxyMap)
				if calls <= 2 {
					return nil
				}
				if _, err := os.Lstat(link); (err == nil) != custom {
					t.Fatalf("unexpected link state %v", err)
				}
				if custom {
					return errors.New("a duplicate default server for [::]:80 in default:2")
				}
				if strings.Join(args, " ") == scenario {
					return errors.New("injected")
				}
				return nil
			}
			err := installNginxDefaults(dir, root, run)
			check(source, config)
			if custom || strings.HasPrefix(scenario, "-") {
				if err == nil || errors.Is(err, errHTTPDefaultConflict) != custom {
					t.Fatal(err)
				}
				check(defaults, "previous TLS config")
				check(link, config)
				return
			}
			if err != nil || calls != 4 {
				t.Fatal(calls, err)
			}
			check(defaults, nginxDefaultServers)
			matches, _ := filepath.Glob(dir + "/wppanel-default-backup-*/default.conf")
			if len(matches) != 1 {
				t.Fatal(matches)
			}
			check(matches[0], config)
			if err = installNginxDefaults(dir, root, run); err != nil || calls != 4 {
				t.Fatal(calls, err)
			}
		})
	}
}

func TestSplitLegacyProxyMap(t *testing.T) {
	for _, fail := range []bool{false, true} {
		dir := t.TempDir()
		if err := os.Mkdir(dir+"/conf.d", 0755); err != nil {
			t.Fatal(err)
		}
		path := dir + "/conf.d/wppanel-ssl-default.conf"
		old := strings.Replace(nginxDefaultServers, "server {", nginxProxyMap+"server {", 1)
		if err := os.WriteFile(path, []byte(old), 0644); err != nil {
			t.Fatal(err)
		}
		err := installNginxDefaults(dir, "", func(...string) error {
			if fail {
				return errors.New("injected")
			}
			return nil
		})
		data, _ := os.ReadFile(path)
		mapping, e := os.ReadFile(dir + "/conf.d/wppanel-proxy-map.conf")
		if fail {
			if err == nil || string(data) != old || !os.IsNotExist(e) {
				t.Fatal(err, e)
			}
		} else if err != nil || string(data) != nginxDefaultServers || string(mapping) != nginxProxyMap {
			t.Fatal(err, e)
		}
	}
}
