package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/models"
)

var wpInstallLogin = regexp.MustCompile("^[a-zA-Z0-9_.@-]{1,60}$")
var wpInstallMailbox = regexp.MustCompile("^[a-zA-Z0-9!#$%&'*+/=?^_{}|~.\x60-]+$")

func WPInstallDefaultEmail() string {
	var email string
	if db := database.GetDB(); db != nil {
		_ = db.QueryRow("SELECT svalue FROM security_settings WHERE skey='admin_email'").Scan(&email)
	}
	if address, err := mail.ParseAddress(email); err == nil {
		return address.Address
	}
	return strings.TrimSpace(email)
}

func validWPInstallEmail(email string) bool {
	local, domain, ok := strings.Cut(email, "@")
	return ok && len(email) <= 100 && wpInstallMailbox.MatchString(local) && IsValidDomain(domain)
}

// wp_signon reads the slashed POST password. Check the WordPress byte limit
// before a reinstall can drop the original database. NUL is rejected separately.
func wpLoginPasswordBytes(password string) int {
	return len(password) + strings.Count(password, "'") + strings.Count(password, `"`) + strings.Count(password, `\`)
}

// Validate before provisioning resources, especially before destructive reinstall.
func ValidateWPInstall(o models.WPInstallOptions) error {
	if o.Language != "" && !slices.ContainsFunc(WPInstallLanguages, func(lang WPInstallLanguage) bool { return lang.Code == o.Language }) {
		return errors.New("请选择有效的 WordPress 网站语言")
	}
	if !wpInstallLogin.MatchString(o.Username) || o.Username == "0" {
		return errors.New("WordPress 用户名请使用 1–60 个英文字母、数字或 . _ @ -，不能仅为 0")
	}
	if utf8.RuneCountInString(o.Password) < 8 || wpLoginPasswordBytes(o.Password) > 4096 || strings.TrimSpace(o.Password) != o.Password || strings.ContainsAny(o.Password, "\x00\r\n") {
		return errors.New("WordPress 密码至少 8 个字符，不能有首尾空白或换行")
	}
	if !validWPInstallEmail(o.Email) {
		return errors.New("请填写有效的 WordPress 管理员邮箱（最多 100 个字符）")
	}
	if len(o.Title) > 1024 || strings.ContainsAny(o.Title, "\x00\r\n<>") {
		return errors.New("WordPress 网站标题过长或包含不支持的字符")
	}
	return nil
}

// Only a fresh package is bootstrapped. Never pass credentials via argv, env or a file.
const wpInstallPHP = `
$input=json_decode(stream_get_contents(STDIN),true,16,JSON_THROW_ON_ERROR);
$o=$input['options'];
$url=$input['url'];
$host=parse_url($url,PHP_URL_HOST);
$secure=parse_url($url,PHP_URL_SCHEME)==='https';
chdir($input['root']) || exit(1);
$_SERVER['HTTP_HOST']=$_SERVER['SERVER_NAME']=$host;
$_SERVER['SERVER_PORT']=$secure?'443':'80';
$_SERVER['HTTPS']=$secure?'on':'off';
$_SERVER['PHP_SELF']=$_SERVER['SCRIPT_NAME']=$_SERVER['REQUEST_URI']='/wp-admin/install.php';
$_SERVER['SCRIPT_FILENAME']=getcwd().'/wp-admin/install.php';
$_SERVER['REQUEST_METHOD']='GET';
$_SERVER['DOCUMENT_ROOT']=getcwd();
define('WP_INSTALLING',true);
define('WP_HTTP_BLOCK_EXTERNAL',true);
define('DISABLE_WP_CRON',true);
// Avoid inheriting a localized ZIP's default when the user chose English.
$GLOBALS['locale']='en_US';
ob_start();
require getcwd().'/wp-load.php';
require_once ABSPATH.'wp-admin/includes/upgrade.php';
if(is_blog_installed() || !validate_username($o['username']) || !is_email($o['email'])) exit(1);
add_filter('pre_wp_mail','__return_true');
$requested=$o['language']?:'en_US';
$language='en_US';
if($requested!=='en_US'){
    require_once ABSPATH.'wp-admin/includes/translation-install.php';
    // Only the official translations API and core language ZIP may go online.
    define('WP_ACCESSIBLE_HOSTS','api.wordpress.org,downloads.wordpress.org');
    $only_pack=static function($pre,$args,$target)use($requested){
        if($target==='https://api.wordpress.org/translations/core/1.0/' ||
           preg_match('~^https://downloads\.wordpress\.org/translation/core/[A-Za-z0-9._-]+/'.preg_quote($requested,'~').'\.zip$~D',$target))return $pre;
        return new WP_Error('blocked');
    };
    add_filter('pre_http_request',$only_pack,10,3);
    add_filter('http_request_args',static function($args){
        $args['timeout']=min(15,$args['timeout']);
        $args['redirection']=0;
        return $args;
    });
    if(wp_download_language_pack($requested)===$requested && load_default_textdomain($requested)){
        $language=$requested;
        $GLOBALS['locale']=$language;
        $GLOBALS['wp_locale']=new WP_Locale();
    }
    add_filter('pre_http_request',static function(){return new WP_Error('blocked');});
}
$public=$o['discourage_indexing']?0:1;
// Match wp-admin/install.php and the POST value read by wp_signon.
$password=wp_slash($o['password']);
// WordPress stores US English as an empty WPLANG, even in localized packages.
$wpLang=$language==='en_US'?'':$language;
$result=wp_install($o['title'],$o['username'],$o['email'],$public,'',$password,$wpLang);
if($wpLang==='') update_option('WPLANG','');
wp_cache_flush();
$user=get_user_by('id',$result['user_id']);
if(!$user || $user->user_login!==$o['username'] || $user->user_email!==$o['email']
 || !in_array('administrator',$user->roles,true) || !wp_check_password($password,$user->user_pass,$user->ID)
 || get_option('siteurl')!==$url || get_option('home')!==$url || (int)get_option('blog_public')!==$public
 || get_option('WPLANG')!==$wpLang || get_option('admin_email')!==$o['email'] || !get_option('db_version')) exit(1);
ob_end_clean();
fwrite(STDOUT,'installed:'.$language);
`

func wpInstallRunner(wwwRoot, root, systemUser string) (wpCoreRunnerInput, error) {
	runner, err := newDefaultWPCorePHPRunner(wwwRoot)
	if err != nil {
		return wpCoreRunnerInput{}, err
	}
	return runner.validate(wpCoreUpdateExecution{WebRoot: root, SystemUser: systemUser})
}

func installWordPress(ctx context.Context, in wpCoreRunnerInput, domain string, ssl bool, o models.WPInstallOptions) (string, error) {
	if o.Language == "" {
		o.Language = "en_US"
	}
	o.Title = strings.TrimSpace(o.Title)
	if o.Title == "" {
		o.Title = domain
	}
	url := "http://" + domain
	if ssl {
		url = "https://" + domain
	}
	data, err := json.Marshal(map[string]any{"root": in.root, "url": url, "options": o})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, in.runuser, "-u", in.user, "--", in.php,
		"-d", "open_basedir="+in.root+":/tmp:/usr/share/php",
		"-d", "disable_functions="+sitePHPDisabledFunctions(),
		"-d", "display_errors=0", "-d", "log_errors=0", "-d", "memory_limit=256M",
		"-r", wpInstallPHP)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "HOME=" + in.home}
	cmd.Stdin = bytes.NewReader(data)
	out := newCountingSink(64, true)
	cmd.Stdout = out
	wpInventoryConfigureCommand(cmd)
	err = cmd.Run()
	_, overflow, result := out.snapshot()
	if err != nil || overflow || (string(result) != "installed:"+o.Language && string(result) != "installed:en_US") {
		return "", errors.New("WordPress 初始化或管理员验证失败")
	}
	return strings.TrimPrefix(string(result), "installed:"), nil
}
