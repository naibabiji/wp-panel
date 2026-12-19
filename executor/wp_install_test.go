package executor

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/models"
)

func TestWPInstallManualCredentials(t *testing.T) {
	o := models.WPInstallOptions{Username: "Owner.name_2", Password: "手填'Pass\\word!", Email: "owner+wp@example.test"}
	if err := ValidateWPInstall(o); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(CreateSitePayload{WPInstall: o})
	if err != nil || strings.Contains(string(data), "Pass\\\\word") {
		t.Fatal("credential leaked in task JSON")
	}
	for _, change := range []func(*models.WPInstallOptions){
		func(x *models.WPInstallOptions) { x.Language = "../../de_DE" },
		func(x *models.WPInstallOptions) { x.Language = "unsupported" },
		func(x *models.WPInstallOptions) { x.Username = "0" },
		func(x *models.WPInstallOptions) { x.Username = "admin<script>" },
		func(x *models.WPInstallOptions) { x.Password = "1234567" },
		func(x *models.WPInstallOptions) { x.Password += " " },
		func(x *models.WPInstallOptions) { x.Password = strings.Repeat("'", 2049) },
		func(x *models.WPInstallOptions) { x.Email = "bad@invalid" },
		func(x *models.WPInstallOptions) { x.Title = "<script>" },
	} {
		invalid := o
		change(&invalid)
		if ValidateWPInstall(invalid) == nil {
			t.Fatal("invalid installation accepted")
		}
		if _, err := ReinstallWordPress(context.Background(), "", "", "", "", nil, invalid, false, false, nil, nil); err == nil {
			t.Fatal("reinstall accepted invalid options")
		}
	}
}

func TestWPInstallRunnerUsesStdinAndRequiresVerifiedSuccess(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux runner")
	}
	dir := t.TempDir()
	in := wpCoreRunnerInput{runuser: filepath.Join(dir, "runuser"), root: dir, user: "wp_demo", php: "php"}
	o := models.WPInstallOptions{Username: "Login_1", Password: "Secret-12345678", Email: "owner@example.test"}
	for _, output := range []string{"", "installed:en_US", "installed:ja", "installed", "installed-extra", "Secret-12345678"} {
		script := `#!/bin/sh
case "$*" in *Secret-12345678*) exit 1;; esac
read -r payload || :
case "$payload" in *'"install_themes":["selected"]'*'"remove_unused_themes":true'*) ;; *) exit 1;; esac
case "$payload" in *'"title":"example.test"'*'"password":"Secret-12345678"'*'"url":"https://example.test"'*) ;; *) exit 1;; esac
printf '%s' '` + output + `'
`
		if err := os.WriteFile(in.runuser, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		_, err := installWordPress(context.Background(), in, "example.test", true, o, true, []string{"selected"})
		if (err == nil) != (output == "installed:en_US") || (err != nil && strings.Contains(err.Error(), o.Password)) {
			t.Fatal("runner did not fail closed or leaked output")
		}
	}
}

func TestWPInstallPHPSyntax(t *testing.T) {
	php, err := exec.LookPath("php")
	if err != nil {
		t.Skip("php unavailable")
	}
	cmd := exec.Command(php, "-n", "-l")
	cmd.Stdin = strings.NewReader("<?php\n" + wpInstallPHP)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("PHP syntax: %s", output)
	}
}

func TestWPInstallClearsQueueSecretsOnEarlyFailure(t *testing.T) {
	old := config.AppConfig
	config.AppConfig = &config.Config{Panel: config.PanelConfig{DataDir: t.TempDir()}}
	t.Cleanup(func() { config.AppConfig = old })
	lock, err := acquireSiteCreationLock()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	p := &CreateSitePayload{Domain: "example.test", DBPassword: "db-secret", WPInstall: models.WPInstallOptions{Password: "admin-secret"}}
	result := executeCreateSite(&Task{Payload: p})
	if result.ErrorCode != "site_create_busy" || p.WPInstall.Password != "" || p.DBPassword != "" || p.Domain != "example.test" {
		t.Fatal("completed queue item retained secrets or lost log target")
	}
}

func TestWPInstallPasswordMatchesLoginPOST(t *testing.T) {
	php, err := exec.LookPath("php")
	if err != nil {
		t.Skip("php unavailable")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "wp-admin", "includes"), 0700); err != nil {
		t.Fatal(err)
	}
	// Exercise the actual runner with the login form's add_magic_quotes semantics.
	fixture := `<?php
 define('ABSPATH',__DIR__.'/');
 function is_blog_installed(){return false;}
 function validate_username($name){return true;}
 function is_email($email){return true;}
 function add_filter(...$args){}
 class WP_Locale {}
 function wp_download_language_pack($code){return $code==='zh_CN'?$code:false;}
 function load_default_textdomain($code){return true;}
 function update_option($key,$value){$GLOBALS['savedLang']=$value;}
 function wp_slash($value){return addslashes($value);}
 function wp_install($title,$login,$email,$public,$unused,$password,$language){
   global $stored;
   $stored=$password;
   if($language) update_option('WPLANG',$language);
   return ['user_id'=>1];
 }
 function wp_cache_flush(){}
 function get_user_by($type,$id){
   global $o,$stored;
   return (object)['user_login'=>$o['username'],'user_email'=>$o['email'],'roles'=>['administrator'],'user_pass'=>$stored,'ID'=>1];
 }
 function wp_check_password($password,$stored,$id){
   global $o;
   return $stored===addslashes($o['password']) && $password===$stored;
 }
 function get_option($key){
   global $o,$url;
   return ['WPLANG'=>$GLOBALS['savedLang'],'home'=>$url,'siteurl'=>$url,'blog_public'=>1,'admin_email'=>$o['email'],'db_version'=>1][$key];
 }`
	for name, content := range map[string]string{"wp-load.php": fixture, "wp-admin/includes/upgrade.php": "", "wp-admin/includes/translation-install.php": ""} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	o := models.WPInstallOptions{Username: "Owner", Email: "owner@example.test", Password: `手填'abc"\123`}
	for requested, want := range map[string]string{"": "en_US", "en_US": "en_US", "zh_CN": "zh_CN", "ja": "en_US"} {
		o.Language = requested
		input, err := json.Marshal(map[string]any{"root": root, "url": "https://example.test", "options": o})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(php, "-n", "-r", wpInstallPHP)
		cmd.Stdin = strings.NewReader(string(input))
		if out, err := cmd.Output(); err != nil || string(out) != "installed:"+want {
			t.Fatalf("login or locale verification failed for %q: %v", requested, err)
		}
	}
}

func TestWPInstallThemeCleanup(t *testing.T) {
	php, err := exec.LookPath("php")
	if err != nil {
		t.Skip("php unavailable")
	}
	root := t.TempDir()
	includes := filepath.Join(root, "wp-admin", "includes")
	if err := os.MkdirAll(includes, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"update-core", "class-wp-filesystem-base", "class-wp-filesystem-direct"} {
		if err := os.WriteFile(filepath.Join(includes, name+".php"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"child", "parent", "custom", "selected", "bundled", "renamed"} {
		if err := os.MkdirAll(filepath.Join(root, "wp-content", "themes", name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	// Record deletion requests without touching any actual themes.
	const fixture = `
define('ABSPATH',getcwd().'/');
function get_option($key){global $opts;return $opts[$key];}
function get_stylesheet(){return get_option('stylesheet');}
function get_template(){return get_option('template');}
class ThemeFixture {
    function __construct($slug){$this->slug=$slug;}
    public $slug;
    function get_stylesheet(){return $this->slug;}
    function get_template(){return $this->slug==='child'?'parent':$this->slug;}
    function get_stylesheet_directory(){return ABSPATH.'wp-content/themes/'.$this->slug;}
    function get($key){
        if($key==='TextDomain')return $this->slug;
        return $this->slug==='renamed'?'https://example.test/':"https://wordpress.org/themes/$this->slug/";
    }
}
function wp_get_themes(){global $themes;return $themes;}
class WP_Filesystem_Direct {
    function rmdir($path,$recursive){echo basename($path)."\n";}
}
foreach(['child','parent','custom','selected','bundled','renamed'] as $slug){
    $themes[$slug]=new ThemeFixture($slug);
    if($slug!=='custom')$_new_bundled_files["themes/$slug/"]='7.2';
}
$opts=['stylesheet'=>'child','template'=>'parent'];
wp_panel_clean_bundled_themes(['selected']);
$opts['template']='missing';
wp_panel_clean_bundled_themes([]);
$opts=['stylesheet'=>'bundled','template'=>'bundled'];
wp_panel_clean_bundled_themes(['child']);
$_new_bundled_files=[];
wp_panel_clean_bundled_themes([]);
`
	cmd := exec.Command(php, "-n", "-r", wpThemeCleanupPHP+fixture)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "bundled\nselected\n" {
		t.Fatalf("unexpected theme cleanup: %q (%v)", out, err)
	}
}
