package handlers

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/executor"
	"github.com/naibabiji/wp-panel/i18n"
	"github.com/naibabiji/wp-panel/models"
	"golang.org/x/crypto/ssh"
)

type AIDevelopmentAccessHandler struct{}

type aiDevelopmentCredential struct {
	PrivateKey  []byte
	PublicKey   string
	Fingerprint string
}

func (h *AIDevelopmentAccessHandler) Status(c *gin.Context) {
	siteID, site, ok := aiDevelopmentSiteFromRequest(c)
	if !ok {
		return
	}
	item, err := database.GetAIDevelopmentAccess(c.Request.Context(), database.GetDB(), int64(siteID))
	if errors.Is(err, database.ErrAIDevelopmentAccessNotFound) {
		c.JSON(http.StatusOK, models.SuccessResponse(gin.H{
			"enabled": false, "status": "disabled", "system_user": site.SystemUser,
			"web_root": site.WebRoot, "tools": executor.DevelopmentToolsStatus(c.Request.Context()),
		}))
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "common.operation_failed")))
		return
	}
	c.JSON(http.StatusOK, models.SuccessResponse(gin.H{
		"enabled": item.Status == "enabled", "status": item.Status, "operation": item.Operation,
		"system_user": item.SystemUser, "web_root": item.WebRoot, "key_fingerprint": item.KeyFingerprint,
		"enabled_at": item.EnabledAt, "last_error": item.LastError,
		"tools": executor.DevelopmentToolsStatus(c.Request.Context()),
	}))
}

func (h *AIDevelopmentAccessHandler) Enable(c *gin.Context) {
	_, site, ok := aiDevelopmentSiteFromRequest(c)
	if !ok {
		return
	}
	var req struct {
		ConfirmDomain string `json:"confirm_domain"`
		InstallWPCLI  bool   `json:"install_wp_cli"`
		InstallNodeJS bool   `json:"install_nodejs"`
		Force         bool   `json:"force"`
		RepairSSH     bool   `json:"repair_ssh_public_key_authentication"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ConfirmDomain) != site.Domain {
		c.JSON(http.StatusBadRequest, models.ErrorResponse(i18n.TE(c.Request, "ai_development.confirm_domain_invalid")))
		return
	}
	if site.FileLockEnabled {
		c.JSON(http.StatusLocked, models.ErrorResponse(i18n.TE(c.Request, "ai_development.file_lock_enabled")))
		return
	}
	sshRepaired, err := executor.EnsureAIDevelopmentSSHResult(c.Request.Context(), site.SystemUser, site.Domain, req.RepairSSH)
	if err != nil {
		log.Printf("检查 AI SSH 公钥认证失败 site=%d repair=%v: %v", site.ID, req.RepairSSH, err)
		if errors.Is(err, executor.ErrAIDevelopmentSSHPublicKeyAuthDisabled) && !req.RepairSSH {
			respondAIDevelopmentSSHRepairRequired(c)
			return
		}
		if errors.Is(err, executor.ErrAIDevelopmentSSHEnvironment) {
			c.JSON(http.StatusConflict, models.ErrorResponseWithCode("ai_development_ssh_environment_unavailable", i18n.TE(c.Request, "ai_development.ssh_environment_unavailable")))
		} else {
			c.JSON(http.StatusConflict, models.ErrorResponseWithCode("ai_development_ssh_repair_failed", i18n.TE(c.Request, "ai_development.ssh_repair_failed")))
		}
		return
	}
	knownHosts, err := executor.ReadSSHHostKnownHosts()
	if err != nil {
		log.Printf("读取 SSH 主机公钥失败 site=%d: %v", site.ID, err)
		c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "common.operation_failed")))
		return
	}
	if req.InstallWPCLI {
		if err := executor.InstallDevelopmentTool(c.Request.Context(), "wp-cli"); err != nil {
			log.Printf("安装 AI 开发组件失败 tool=wp-cli site=%d: %v", site.ID, err)
			if errors.Is(err, executor.ErrWPCLIProxyDownloadFailed) {
				c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "software.wp_cli_proxy_download_failed")))
				return
			}
			c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "ai_development.tool_install_failed", i18n.P{"tool": "WP-CLI"})))
			return
		}
	}
	if req.InstallNodeJS {
		if err := executor.InstallDevelopmentTool(c.Request.Context(), "nodejs"); err != nil {
			log.Printf("安装 AI 开发组件失败 tool=nodejs site=%d: %v", site.ID, err)
			c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "ai_development.tool_install_failed", i18n.P{"tool": "Node.js + npm"})))
			return
		}
	}
	credential, err := generateAIDevelopmentCredential()
	if err != nil {
		log.Printf("生成 AI SSH 密钥失败 site=%d: %v", site.ID, err)
		c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "common.operation_failed")))
		return
	}
	service := executor.NewAIDevelopmentAccessService(database.GetDB())
	if err := service.Enable(c.Request.Context(), websiteAIDevelopmentSite(site), credential.PublicKey, credential.Fingerprint, sessionUsername(c), req.Force, req.RepairSSH, true); err != nil {
		log.Printf("开启 AI 开发访问失败 site=%d force=%v: %v", site.ID, req.Force, err)
		if errors.Is(err, executor.ErrAIDevelopmentSiteBusy) && (!req.Force || !sshRepaired) {
			c.JSON(http.StatusConflict, models.ErrorResponseWithCode(
				"ai_development_site_busy",
				i18n.TE(c.Request, "ai_development.enable_failed_busy"),
			))
			return
		}
		if errors.Is(err, executor.ErrAIDevelopmentSSHPublicKeyAuthDisabled) && !req.RepairSSH {
			respondAIDevelopmentSSHRepairRequired(c)
			return
		}
		if sshRepaired {
			c.JSON(http.StatusConflict, models.ApiResponse{
				Success: false,
				Message: i18n.TE(c.Request, "ai_development.enable_failed_after_ssh_repair"),
				Data:    gin.H{"ssh_repaired": true},
			})
			return
		}
		c.JSON(http.StatusConflict, models.ErrorResponse(i18n.TE(c.Request, "ai_development.enable_failed")))
		return
	}
	host := requestSSHHost(c.Request)
	packageData, err := buildAIDevelopmentCredentialPackage(site.Domain, site.SiteType, host, executor.DetectSSHPort(c.Request.Context()), site.SystemUser, site.WebRoot, knownHosts, credential)
	if err != nil {
		log.Printf("构建 AI SSH 连接包失败 site=%d: %v", site.ID, err)
		c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "ai_development.package_failed_rotate")))
		return
	}
	writeAIDevelopmentPackage(c, site.Domain, packageData)
}

func respondAIDevelopmentSSHRepairRequired(c *gin.Context) {
	c.JSON(http.StatusConflict, models.ErrorResponseWithCode(
		"ai_development_ssh_pubkey_repair_required",
		i18n.TE(c.Request, "ai_development.ssh_pubkey_repair_required"),
	))
}

func (h *AIDevelopmentAccessHandler) Rotate(c *gin.Context) {
	_, site, ok := aiDevelopmentSiteFromRequest(c)
	if !ok {
		return
	}
	var req struct {
		RepairSSH bool `json:"repair_ssh_public_key_authentication"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse(i18n.TE(c.Request, "common.invalid_params")))
		return
	}
	if err := executor.EnsureAIDevelopmentSSH(c.Request.Context(), site.SystemUser, site.Domain, req.RepairSSH); err != nil {
		if errors.Is(err, executor.ErrAIDevelopmentSSHPublicKeyAuthDisabled) && !req.RepairSSH {
			respondAIDevelopmentSSHRepairRequired(c)
			return
		}
		if errors.Is(err, executor.ErrAIDevelopmentSSHEnvironment) {
			c.JSON(http.StatusConflict, models.ErrorResponseWithCode("ai_development_ssh_environment_unavailable", i18n.TE(c.Request, "ai_development.ssh_environment_unavailable")))
		} else {
			c.JSON(http.StatusConflict, models.ErrorResponseWithCode("ai_development_ssh_repair_failed", i18n.TE(c.Request, "ai_development.ssh_repair_failed")))
		}
		return
	}
	knownHosts, err := executor.ReadSSHHostKnownHosts()
	if err != nil {
		log.Printf("读取 SSH 主机公钥失败 site=%d: %v", site.ID, err)
		c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "common.operation_failed")))
		return
	}
	credential, err := generateAIDevelopmentCredential()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "common.operation_failed")))
		return
	}
	service := executor.NewAIDevelopmentAccessService(database.GetDB())
	if err := service.Rotate(c.Request.Context(), websiteAIDevelopmentSite(site), credential.PublicKey, credential.Fingerprint); err != nil {
		log.Printf("轮换 AI SSH 密钥失败 site=%d: %v", site.ID, err)
		c.JSON(http.StatusConflict, models.ErrorResponse(i18n.TE(c.Request, "ai_development.rotate_failed")))
		return
	}
	packageData, err := buildAIDevelopmentCredentialPackage(site.Domain, site.SiteType, requestSSHHost(c.Request), executor.DetectSSHPort(c.Request.Context()), site.SystemUser, site.WebRoot, knownHosts, credential)
	if err != nil {
		log.Printf("构建 AI SSH 轮换连接包失败 site=%d: %v", site.ID, err)
		c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "ai_development.package_failed_rotate")))
		return
	}
	writeAIDevelopmentPackage(c, site.Domain, packageData)
}

func (h *AIDevelopmentAccessHandler) Disable(c *gin.Context) {
	siteID, _, ok := aiDevelopmentSiteFromRequest(c)
	if !ok {
		return
	}
	service := executor.NewAIDevelopmentAccessService(database.GetDB())
	if err := service.Disable(c.Request.Context(), int64(siteID)); err != nil {
		log.Printf("关闭 AI 开发访问失败 site=%d: %v", siteID, err)
		c.JSON(http.StatusConflict, models.ErrorResponse(i18n.TE(c.Request, "ai_development.disable_failed")))
		return
	}
	c.JSON(http.StatusOK, models.SuccessResponse(gin.H{"message": i18n.TE(c.Request, "ai_development.disabled")}))
}

func aiDevelopmentSiteFromRequest(c *gin.Context) (int, *models.Website, bool) {
	siteID, err := strconv.Atoi(c.Param("id"))
	if err != nil || siteID <= 0 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse(i18n.TE(c.Request, "common.invalid_params")))
		return 0, nil, false
	}
	site := getWebsiteByID(siteID)
	if site == nil {
		c.JSON(http.StatusNotFound, models.ErrorResponse(i18n.TE(c.Request, "ai_development.site_not_found")))
		return 0, nil, false
	}
	return siteID, site, true
}

func websiteAIDevelopmentSite(site *models.Website) executor.AIDevelopmentSite {
	return executor.AIDevelopmentSite{
		ID: int64(site.ID), Domain: site.Domain, SiteType: site.SiteType, SystemUser: site.SystemUser, WebRoot: site.WebRoot,
		LogDir: site.LogDir, PHPPoolPath: site.PHPPoolPath, NginxConfPath: site.NginxConfPath,
		DBName: site.DBName, DBUser: site.DBUser,
	}
}

func generateAIDevelopmentCredential() (aiDevelopmentCredential, error) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return aiDevelopmentCredential{}, err
	}
	privateBlock, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		return aiDevelopmentCredential{}, err
	}
	sshPublic, err := ssh.NewPublicKey(public)
	if err != nil {
		return aiDevelopmentCredential{}, err
	}
	return aiDevelopmentCredential{
		PrivateKey:  pem.EncodeToMemory(privateBlock),
		PublicKey:   strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPublic))),
		Fingerprint: ssh.FingerprintSHA256(sshPublic),
	}, nil
}

func buildAIDevelopmentCredentialPackage(domain, siteType, host string, port int, systemUser, webRoot, knownHosts string, credential aiDevelopmentCredential) ([]byte, error) {
	if strings.TrimSpace(knownHosts) == "" {
		return nil, errors.New("SSH host keys are unavailable")
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	projectName := aiDevelopmentProjectName(domain)
	prefix := projectName + "/"
	files := map[string]struct {
		content []byte
		mode    os.FileMode
	}{
		prefix + "AGENTS.md":                  {content: []byte(buildAIDevelopmentProjectInstructions(domain, siteType, webRoot)), mode: 0644},
		prefix + "CLAUDE.md":                  {content: []byte("Read and follow AGENTS.md completely before working on this project.\n"), mode: 0644},
		prefix + "README.md":                  {content: []byte(buildAIDevelopmentProjectReadme(domain, projectName)), mode: 0644},
		prefix + ".gitignore":                 {content: []byte(".wp-panel-ai/\n"), mode: 0644},
		prefix + ".wp-panel-ai/id_ed25519":    {content: credential.PrivateKey, mode: 0600},
		prefix + ".wp-panel-ai/known_hosts":   {content: []byte(knownHosts), mode: 0600},
		prefix + ".wp-panel-ai/ssh_config":    {content: []byte(fmt.Sprintf("Host wp-panel-ai\n  HostName %s\n  Port %d\n  User %s\n  HostKeyAlias wp-panel-ai-target\n  IdentitiesOnly yes\n  StrictHostKeyChecking yes\n  ConnectTimeout 15\n", host, port, systemUser)), mode: 0600},
		prefix + ".wp-panel-ai/CONNECTION.md": {content: []byte(buildAIDevelopmentConnectionGuide(domain, host, port, systemUser, webRoot)), mode: 0644},
		prefix + ".wp-panel-ai/connect.sh":    {content: []byte("#!/bin/sh\nset -eu\ncredential_dir=$(CDPATH= cd -- \"$(dirname -- \"$0\")\" && pwd)\nkey=$credential_dir/id_ed25519\nconfig=$credential_dir/ssh_config\nknown_hosts=$credential_dir/known_hosts\n\nfor required_file in \"$key\" \"$config\" \"$known_hosts\"; do\n  if [ ! -f \"$required_file\" ] || [ -L \"$required_file\" ]; then\n    echo \"WP Panel AI connection file is missing or is not a regular file: $required_file\" >&2\n    exit 1\n  fi\ndone\nif ! chmod 600 \"$key\" \"$known_hosts\"; then\n  echo \"Unable to secure the WP Panel AI connection files. Ensure the current user owns them.\" >&2\n  exit 1\nfi\n\ncd -- \"$credential_dir\"\nexec ssh -F \"$config\" -i \"$key\" -o UserKnownHostsFile=known_hosts wp-panel-ai \"$@\"\n"), mode: 0700},
		prefix + ".wp-panel-ai/connect.ps1":   {content: []byte("param(\n    [Parameter(Position = 0, ValueFromRemainingArguments = $true)]\n    [string[]]$RemoteCommand\n)\n\n$ErrorActionPreference = 'Stop'\n$CredentialDir = Split-Path -Parent $MyInvocation.MyCommand.Path\n$ConfigPath = Join-Path $CredentialDir 'ssh_config'\n$KeyPath = Join-Path $CredentialDir 'id_ed25519'\n$KnownHostsPath = Join-Path $CredentialDir 'known_hosts'\n$CurrentIdentity = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name\n\nforeach ($ProtectedPath in @($KeyPath, $KnownHostsPath)) {\n    & icacls.exe $ProtectedPath /inheritance:r /grant:r \"$($CurrentIdentity):(F)\" | Out-Null\n    if ($LASTEXITCODE -ne 0) {\n        throw \"Unable to secure the WP Panel AI connection file: $ProtectedPath\"\n    }\n}\n\n$SSHArguments = @('-F', $ConfigPath, '-i', $KeyPath, '-o', 'UserKnownHostsFile=known_hosts', 'wp-panel-ai')\nif ($RemoteCommand.Count -gt 0) {\n    $SSHArguments += ($RemoteCommand -join ' ')\n}\n\nPush-Location -LiteralPath $CredentialDir\ntry {\n    & ssh.exe @SSHArguments\n    $SSHExitCode = $LASTEXITCODE\n} finally {\n    Pop-Location\n}\nexit $SSHExitCode\n"), mode: 0644},
	}
	for name, file := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(file.mode)
		writer, err := archive.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := writer.Write(file.content); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

const aiDevelopmentConnectionCommands = `Run each command in its own local tool call. Set the tool's working directory to the extracted project root (the folder containing AGENTS.md and .wp-panel-ai). Use a non-interactive remote command for the self-check. Run the SSH and SCP commands directly, without an outer timeout, pipe, or local output redirection. Use the AI tool's normal approval flow if it blocks network access.

### Linux, macOS, or WSL

~~~sh
bash .wp-panel-ai/connect.sh 'echo SSH_OK'
~~~

~~~sh
scp -B -F .wp-panel-ai/ssh_config -i .wp-panel-ai/id_ed25519 -o UserKnownHostsFile=.wp-panel-ai/known_hosts wp-panel-ai:WP-PANEL-AI-HANDOFF.md ./WP-PANEL-AI-HANDOFF.md
~~~

~~~sh
scp -B -F .wp-panel-ai/ssh_config -i .wp-panel-ai/id_ed25519 -o UserKnownHostsFile=.wp-panel-ai/known_hosts ./handoff.tar.gz 'wp-panel-ai:/tmp/REPLACE_WITH_PRINTED_DIRECTORY/upload.tar.gz'
~~~

### Windows PowerShell

~~~powershell
.\.wp-panel-ai\connect.ps1 'echo SSH_OK'
~~~

~~~powershell
scp.exe -B -F .wp-panel-ai/ssh_config -i .wp-panel-ai/id_ed25519 -o UserKnownHostsFile=.wp-panel-ai/known_hosts wp-panel-ai:WP-PANEL-AI-HANDOFF.md ./WP-PANEL-AI-HANDOFF.md
~~~

~~~powershell
scp.exe -B -F .wp-panel-ai/ssh_config -i .wp-panel-ai/id_ed25519 -o UserKnownHostsFile=.wp-panel-ai/known_hosts ./handoff.tar.gz 'wp-panel-ai:/tmp/REPLACE_WITH_PRINTED_DIRECTORY/upload.tar.gz'
~~~

The self-check should print SSH_OK and exit successfully. It also secures the private key before SCP runs. The download example copies the site's handoff into the local project. Keep it local. For the optional upload, prepare the local archive and replace the example destination with the exact remote path from the private-directory example in .wp-panel-ai/CONNECTION.md. Use the same package alias, config, key, and known_hosts for every command. Use a separate destination if a local file already exists.

For other remote commands, pass a single quoted command to the same connect script. Non-interactive commands and SCP may start in the site's SSH home directory. Use the absolute WebRoot from the server handoff when accessing site files.
`

func buildAIDevelopmentConnectionGuide(domain, host string, port int, systemUser, webRoot string) string {
	return fmt.Sprintf(`# Connection details

- Site: %s
- Remote WebRoot: %s
- SSH user: %s
- SSH host: %s
- SSH port: %d

%s
## Troubleshoot by stage

- Local tool approval or socket: If "approval required" or "socket: Operation not permitted" appears before SSH reaches the server, check the AI tool's shell/network approval and try the same command in a normal local terminal for comparison. Run the command on its own first. Use the normal approval flow. Local terminal success points to a local tool restriction.
- DNS, TCP, or handshake: For a timeout or connection refusal, re-run the same SCP download with scp -v (scp.exe -v on Windows) and the same arguments, or run the SSH diagnostic below. Check that the configured hostname and port are reachable from this client. A hostname that reaches the web panel through an HTTP proxy or CDN may need a direct SSH endpoint. Report an unreachable endpoint to the administrator.
- Server identity: On "Host key verification failed" or a changed-host-key warning, stop and ask the administrator to verify the correct target and fingerprint. Keep strict host-key checking enabled.
- Authentication: On "Permission denied (publickey)", check the user configured in the package, whether access is still enabled, whether the package was rotated, and whether the key exists with the permissions applied by the connect script. If package files are missing, extract the full ZIP again.
- Transfer: If SSH_OK succeeds but copying fails, use scp -v with the same package arguments. After authentication, a subsystem error points to SFTP availability. A missing path or file permission error at that stage calls for checking the absolute remote path, site-user access, and local destination. OpenSSH 9.0 and later use SFTP for SCP by default.

~~~sh
ssh -vvv -o ControlMaster=no -o ControlPath=none -F .wp-panel-ai/ssh_config -i .wp-panel-ai/id_ed25519 -o UserKnownHostsFile=.wp-panel-ai/known_hosts wp-panel-ai 'echo SSH_OK'
~~~

On Windows, use ssh.exe with the same arguments. When reporting a failure, share the stage and the relevant error without credentials or full diagnostic logs.

## Verify an archive download and upload

After the self-check, run this from the local project root. The remote command creates a private temporary directory as the site user and packages only the handoff file as an example. For a real task, select only the authorized, non-secret files needed for that task.

~~~sh
bash .wp-panel-ai/connect.sh 'set -efu; cd; d=$(mktemp -d /tmp/wp-panel-ai.XXXXXXXX); tar -czf $d/handoff.tar.gz WP-PANEL-AI-HANDOFF.md; sha256sum $d/handoff.tar.gz'
~~~

On Windows PowerShell, pass that same single-quoted remote command to .\.wp-panel-ai\connect.ps1. The archive source is the handoff file in the SSH login home. The generated temporary path contains no spaces.

Copy the absolute archive path printed alongside the SHA-256 into the download command. Replace the example path with that exact path. On Windows use scp.exe with the same arguments.

~~~sh
scp -B -F .wp-panel-ai/ssh_config -i .wp-panel-ai/id_ed25519 -o UserKnownHostsFile=.wp-panel-ai/known_hosts 'wp-panel-ai:/tmp/REPLACE_WITH_PRINTED_DIRECTORY/handoff.tar.gz' ./handoff.tar.gz
~~~

Use sha256sum ./handoff.tar.gz on Linux/WSL, shasum -a 256 ./handoff.tar.gz on macOS, or Get-FileHash -Algorithm SHA256 ./handoff.tar.gz in PowerShell. Compare it with the remote SHA-256, then inspect the archive with tar -tzf ./handoff.tar.gz (tar.exe on Windows). If the task also requires an upload, run the upload example above using the same remote directory. Use the connect script to run sha256sum on the absolute remote upload.tar.gz path and compare it with the local hash. Keep uploads in the private directory until a separate site change is authorized.

After verification, replace REPLACE_WITH_PRINTED_DIRECTORY with the generated directory in the cleanup command. On Windows, pass the same remote command to .\.wp-panel-ai\connect.ps1. If verification fails, keep the temporary files long enough to diagnose or retry the copy. Never include .wp-panel-ai or credentials in a transfer.

~~~sh
bash .wp-panel-ai/connect.sh 'set -eu; d=/tmp/REPLACE_WITH_PRINTED_DIRECTORY; rm -f $d/handoff.tar.gz $d/upload.tar.gz; rmdir $d'
~~~
`, domain, webRoot, systemUser, host, port, aiDevelopmentConnectionCommands)
}

func buildAIDevelopmentProjectInstructions(domain, siteType, webRoot string) string {
	projectTitle := "WP Panel Remote AI Project"
	applicationGuidance := "Before choosing tools or making assumptions, inspect the actual files, entry points, dependencies, runtime configuration and available logs to determine what application this site runs. Do not assume WordPress or another framework."
	if siteType == "wordpress" {
		projectTitle = "WP Panel Remote WordPress Project"
		applicationGuidance = "Inspect the WordPress core, theme, plugins, custom code, runtime configuration and available logs before making changes."
	}
	return fmt.Sprintf(`# %s

This package connects to %[2]s. Website files remain on the server at %[3]s.

## Start here

For Nginx and PHP settings, read the private server-side ~/WP-PANEL-RUNTIME.conf snapshot. It includes this site’s custom rules and selected global settings. Propose changes for the administrator to apply in WP Panel.

Run the SSH self-check below. Then read ~/WP-PANEL-AI-HANDOFF.md on the server and confirm the site and WebRoot. When the task involves WP Panel settings or server-level behavior, read ~/WP-PANEL-CAPABILITIES.md before acting or recommending a panel workflow.

%s
See .wp-panel-ai/CONNECTION.md for troubleshooting and the verified transfer workflow.

## WP Panel boundaries

- Work only on this website and its database. Do not use sudo or modify WP Panel, system services or other sites.
- Do not print, copy, commit or upload passwords, private keys, cookies, tokens, API keys, salts, full wp-config.php contents, Git credentials or payment credentials.
- %s
- If a required development tool or another system component is missing, use the current server-side operations.software capability to guide the administrator. Do not attempt system installation or rely on a menu name copied into this package.
- Never print, copy, commit or upload anything inside .wp-panel-ai. It contains connection credentials, the pinned server identity, connection scripts and connection details, and is excluded by .gitignore.
- AI development access cannot coexist with a site maintenance window or site migration. The administrator must close AI development access before using either WP Panel workflow; closing access terminates this SSH session.
- Treat the current server-side ~/WP-PANEL-AI-HANDOFF.md and ~/WP-PANEL-CAPABILITIES.md as authoritative. The downloaded package can become older than the running panel; if it conflicts with either server document, follow the server document. Do not copy capability claims from this local file or rely on remembered menu names.
`, projectTitle, domain, webRoot, aiDevelopmentConnectionCommands, applicationGuidance)
}

func buildAIDevelopmentProjectReadme(domain, projectName string) string {
	return fmt.Sprintf(`# %s AI project

1. Extract this ZIP to a secure local location.
2. Open the extracted %s folder as the project in your AI development tool.
3. Copy the first-message prompt shown by WP Panel and send it to the AI.
4. The AI runs the SSH self-check and reads the current server-side handoff documents.

%s
See .wp-panel-ai/CONNECTION.md for troubleshooting and the verified transfer workflow.

The hidden .wp-panel-ai folder contains the one-time SSH credential, pinned server identity, connection scripts and connection details. It is excluded by .gitignore. Never share or commit it.

Generating a replacement package invalidates the old package and disconnects existing AI sessions. The server-side documents are refreshed by the running WP Panel and are authoritative even when this downloaded package is older.
`, domain, projectName, aiDevelopmentConnectionCommands)
}

func aiDevelopmentProjectName(domain string) string {
	var name strings.Builder
	for _, character := range strings.TrimSpace(domain) {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || character == '.' || character == '-' || character == '_' {
			name.WriteRune(character)
		} else {
			name.WriteByte('-')
		}
	}
	base := strings.Trim(name.String(), ".-_")
	if base == "" {
		base = "website"
	}
	return base + "-wp-panel-ai"
}

func requestSSHHost(req *http.Request) string {
	host := req.Host
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return "SERVER_IP"
	}
	return host
}

func writeAIDevelopmentPackage(c *gin.Context, domain string, data []byte) {
	c.Header("Cache-Control", "no-store, private")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.zip"`, aiDevelopmentProjectName(domain)))
	c.Data(http.StatusOK, "application/zip", data)
}

func sessionUsername(c *gin.Context) string {
	value, _ := c.Get("session_username")
	username, _ := value.(string)
	return strings.TrimSpace(username)
}

func rejectIfAIDevelopmentAccessActive(c *gin.Context, siteID int) bool {
	blocked, err := database.IsAIDevelopmentAccessBlocking(c.Request.Context(), database.GetDB(), int64(siteID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse(i18n.TE(c.Request, "common.operation_failed")))
		return true
	}
	if blocked {
		c.JSON(http.StatusConflict, models.ErrorResponse(i18n.TE(c.Request, "ai_development.operation_blocked")))
		return true
	}
	return false
}
