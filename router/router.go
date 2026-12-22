package router

import (
	"database/sql"
	"embed"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
	"github.com/naibabiji/wp-panel/executor"
	"github.com/naibabiji/wp-panel/handlers"
	"github.com/naibabiji/wp-panel/i18n"
	"github.com/naibabiji/wp-panel/middleware"

	"github.com/gin-gonic/gin"
)

var panelVersion string

var i18nKeys = []string{
	"dns.copied",
	"dns.copy_failed",
	"dns.protocol",
	"dns.path",
	"dns.port",
	"dns.invalid",
	"dns.duplicate",
	"dns.failed",
	"dns.missing",
	"dns.observed",
	"dns.matched",
	"dns.mixed",
	"dns.different",
	"settings.maintenance_state_attention",
	"settings.maintenance_state_reboot_unknown",
	"settings.maintenance_install_deferred",
	"settings.maintenance_reason_backup",
	"settings.maintenance_reason_apt",
	"settings.maintenance_reason_migration",
	"settings.maintenance_reason_wp",
	"settings.maintenance_reason_panel",
	"settings.maintenance_reason_site",
	"settings.maintenance_round",
	"settings.maintenance_migration_notice",
	"settings.maintenance_reboot",
	"settings.maintenance_reboot_kernel",
	"settings.system_update_status_runtime_unknown",

	"settings.maintenance_scheduled",
	"settings.maintenance_immediate",
	"settings.maintenance_window",
	"settings.maintenance_window_help",
	"settings.maintenance_no_notifications",
	"settings.maintenance_unavailable",
	"settings.maintenance_retry",
	"settings.maintenance_retry_confirm",
	"settings.maintenance_retry_accepted",
	"settings.maintenance_diagnosis_copied",
	"settings.maintenance_retry_unavailable",
	"settings.maintenance_state_not_checked",
	"settings.maintenance_state_checked",
	"settings.maintenance_state_waiting",
	"settings.maintenance_state_busy",
	"settings.maintenance_state_unknown",
	"settings.maintenance_state_requested",
	"settings.maintenance_state_failed",
	"settings.maintenance_state_completed",
	"settings.maintenance_reason_attention",
	"settings.maintenance_reason_ready",
	"settings.maintenance_reason_installing",
	"settings.maintenance_reason_completed",
	"settings.maintenance_reason_requested",
	"settings.maintenance_reason_migrated",
	"settings.maintenance_reason_busy",
	"settings.maintenance_reason_budget",
	"settings.system_update_auto_install",
	"settings.system_update_auto_install_help",
	"alert.type_system_maintenance",
	"alert.rule_system_maintenance",

	"anomaly.disabled", "anomaly.pending", "anomaly.last_success", "anomaly.post_count", "anomaly.application_password_count", "anomaly.application_password_pending", "anomaly.database_object_count", "anomaly.database_object_pending",
	"anomaly.plugin_required", "anomaly.multisite_unsupported", "anomaly.site_busy", "anomaly.site_unavailable",
	"anomaly.sample_malformed", "anomaly.sample_too_large",
	"anomaly.busy", "anomaly.invalid", "anomaly.failed",
	"alert.type_wp_admin_change", "alert.type_wp_post_volume", "alert.type_wp_content_change", "alert.type_wp_content_volume", "alert.type_wp_setting_change", "alert.type_wp_application_password", "alert.type_wp_database_object", "alert.type_wp_code_integrity",
	"maintenance.locked", "maintenance.unlocked", "maintenance.unlocked_permanent", "maintenance.unlocking",
	"maintenance.relocking", "maintenance.relock_failed", "maintenance.unknown", "maintenance.state_unknown",
	"maintenance.operation_unavailable", "maintenance.verification_failed", "maintenance.password_required",
	"maintenance.lock_mode_required",
	"maintenance.copied", "maintenance.invalid_configuration",
	"portable_import.expired",
	"portable_import.receiving",
	"portable_import.validating",
	"portable_import.downloading",
	"portable_import.resources",
	"portable_import.files_stage",
	"portable_import.database",
	"portable_import.configuration",
	"portable_import.https",
	"portable_import.publishing",
	"portable_import.succeeded",
	"portable_import.failed",
	"portable_import.interrupted",
	"portable_import.empty_log",
	"portable_import.cleanup_retry",
	"portable_import.cleanup",
	"portable_import.confirm_cleanup_retry",
	"portable_import.confirm_delete_task",
	"portable_import.confirm_delete_task_resources",
	"portable_import.submit_not_started",
	"portable_import.separate",
	"portable_import.bad_manifest",
	"portable_import.incomplete",
	"portable_import.part_uploaded",
	"portable_import.part_downloaded",
	"portable_import.part_downloading",
	"portable_import.part_download_pending",
	"portable_import.part_verifying",
	"portable_import.part_uploading",
	"portable_import.part_resume",
	"portable_import.part_pending",
	"auth.connect_failed",
	"auth.login_failed",
	"auth.missing_credentials",
	"auth.session_expired",
	"settings.saving",
	"security.save_settings",
	"backups.backup_auto",
	"backups.backup_manual",
	"backups.authorize_delete_tasks",
	"backups.authorize_rebuild_tasks",
	"backups.batch_saved",
	"backups.batch_saved_with_skips",
	"backups.confirm_rebuild_tasks",
	"backups.duplicate_mode_tasks",
	"backups.actions",
	"backups.clean_record",
	"backups.collapse_all",
	"backups.confirm_clean_record",
	"backups.confirm_delete_local",
	"backups.delete",
	"backups.deleted",
	"backups.download",
	"backups.expand_all",
	"backups.mode_full",
	"backups.mode_incremental",
	"backups.no_backups",
	"backups.summary_db_count",
	"backups.summary_file_count",
	"backups.transport_failed",
	"backups.transport_local",
	"backups.transport_missing",
	"backups.transport_synced",
	"backups.reconcile_remote_status",
	"backups.reconcile_success",
	"backups.reconciling",
	"backups.remote_disabled",
	"backups.remote_disabled_help",
	"backups.remote_enabled",
	"backups.remote_enabled_help",
	"backups.saving",
	"backups.remote_chain_healthy",
	"backups.remote_chain_cleanup_pending",
	"backups.remote_chain_repair_pending",
	"backups.remote_chain_rebuild",
	"backups.remote_chain_unknown",
	"backups.transport_synced_remote_only",
	"common.cancel",
	"common.confirm",
	"common.none",
	"common.operation_success",
	"common.save",
	"common.network_error",
	"common.operation_failed",
	"common.request_cancelled",
	"common.request_failed",
	"common.request_timeout",
	"common.saving",
	"common.service_busy",
	"common.service_exception",
	"cron.day_separator",
	"cron.full_backup",
	"cron.incremental_backup",
	"cron.schedule_daily",
	"cron.schedule_monthly",
	"cron.schedule_quarterly",
	"cron.schedule_weekly",
	"cron.weekday_friday",
	"cron.weekday_monday",
	"cron.weekday_saturday",
	"cron.weekday_sunday",
	"cron.weekday_thursday",
	"cron.weekday_tuesday",
	"cron.weekday_wednesday",
	"database.adminer_active_for",
	"database.adminer_database_password",
	"database.adminer_database_password_help",
	"database.adminer_disable",
	"database.adminer_disabled",
	"database.adminer_duration",
	"database.adminer_enable",
	"database.adminer_enable_failed",
	"database.adminer_enabled",
	"database.adminer_expires_at",
	"database.adminer_help",
	"database.adminer_indefinite",
	"database.adminer_minutes",
	"database.adminer_open",
	"database.adminer_starting",
	"database.adminer_stopping",
	"database.adminer_title",
	"database.adminer_warning",
	"dashboard.chart_load",
	"dashboard.chart_memory",
	"dashboard.chart_iowait",
	"dashboard.chart_steal",
	"dashboard.chart_disk_read",
	"dashboard.chart_disk_write",
	"dashboard.cpu_wait_steal",
	"dashboard.close",
	"dashboard.swap_usage",
	"dashboard.system_updates",
	"dashboard.tooltip_time",
	"dashboard.update_available",
	"files.root_directory",
	"help.copy_failed",
	"help.email_copied",
	"help.wechat_copied",
	"settings.account_saved_please_relogin",
	"settings.ai_settings_saved",
	"settings.api_key_placeholder",
	"settings.auto_update_saved",
	"settings.available_count",
	"settings.backing_up",
	"settings.backup_finished",
	"settings.backup_now",
	"settings.basic_auth_password_min_length",
	"settings.check_updates",
	"settings.checking",
	"settings.command_copied",
	"settings.command_copied_short",
	"settings.connection_mode_advanced_help",
	"settings.connection_mode_auto_help",
	"settings.confirm_delete_backup",
	"settings.confirm_delete_local_wp_package",
	"settings.confirm_root_password_change",
	"settings.confirm_restore_db_backup",
	"settings.confirm_system_update",
	"settings.confirm_update_version",
	"settings.connection_failed",
	"settings.connection_failed_with_reason",
	"settings.connection_ok",
	"settings.connection_ok_with_latency",
	"settings.current_password_required",
	"settings.current_panel_password_required",
	"settings.change_root_password",
	"settings.server_reboot_title",
	"settings.server_reboot_summary",
	"settings.server_reboot",
	"settings.server_rebooting",
	"settings.confirm_server_reboot",
	"settings.server_reboot_started",
	"settings.server_reboot_failed",
	"settings.changing_root_password",
	"settings.delete",
	"settings.deleted",
	"settings.deleting",
	"settings.disabled",
	"settings.downloaded",
	"settings.downloading",
	"settings.downloading_update_package",
	"settings.enabled",
	"settings.failed",
	"settings.new_password_min_length",
	"settings.no_changes",
	"settings.no_data",
	"settings.ntp_not_synced",
	"settings.ntp_synced",
	"settings.one_click_update",
	"settings.online_download",
	"settings.package_download_complete",
	"settings.package_not_installed",
	"settings.package_ready",
	"settings.wp_package_check_status_failed",
	"settings.wp_package_check_status_up_to_date",
	"settings.wp_package_check_status_updated",
	"settings.wp_package_never_checked",
	"settings.panel_restarting",
	"settings.passwords_not_match",
	"settings.preparing_update",
	"settings.proxy_required",
	"settings.refresh",
	"settings.restoring",
	"settings.hide_root_password",
	"settings.root_password_changed",
	"settings.root_password_copied",
	"settings.root_password_copy_failed",
	"settings.root_password_generated",
	"settings.root_password_max_length",
	"settings.root_password_min_length",
	"settings.show_root_password",
	"settings.panel_db_restore_status_unknown",
	"settings.save_account_settings",
	"settings.save_ai_settings",
	"settings.save_failed",
	"settings.save_settings",
	"settings.save_before_copy_command",
	"settings.saved",
	"settings.saving",
	"settings.success",
	"settings.running",
	"settings.waiting",
	"settings.skipped",
	"settings.info",
	"settings.unknown_status",
	"settings.system_update_already_running",
	"settings.system_update_completed",
	"settings.system_update_failed",
	"settings.system_update_start_failed",
	"settings.system_update_status_checking_packages",
	"settings.system_update_status_checking_services",
	"settings.system_update_status_failed",
	"settings.system_update_log_missing",
	"settings.system_update_log_ai_intro",
	"settings.system_update_status_health_failed",
	"settings.system_update_status_interrupted",
	"settings.system_update_status_preflight",
	"settings.system_update_status_queued",
	"settings.system_update_auto_saved",
	"settings.system_update_auto_status_running",
	"settings.system_update_auto_status_failed",
	"settings.system_update_auto_status_up_to_date",
	"settings.system_update_auto_status_updates_available",
	"settings.system_update_auto_status_update_not_started",
	"settings.system_update_auto_status_update_started",
	"settings.system_update_status_refresh",
	"settings.system_update_status_start_failed",
	"settings.system_update_status_success",
	"settings.system_update_status_success_reboot",
	"settings.system_update_status_removal_blocked",
	"settings.system_update_status_upgrading",
	"settings.system_update_removal_ai_prompt",
	"settings.system_update_removal_unknown",
	"settings.system_update_removal_copied",
	"settings.system_update_removal_copy_failed",
	"settings.test",
	"settings.test_connection",
	"settings.test_failed",
	"settings.testing",
	"settings.time_sync_triggered",
	"settings.total_records",
	"settings.unknown_error",
	"settings.up_to_date_message",
	"settings.update_completed_refresh",
	"settings.update_completed_restart",
	"settings.update_now",
	"settings.update_started",
	"settings.update_status_timeout",
	"settings.updated",
	"settings.updating",
	"settings.upload_failed",
	"settings.upload_package",
	"settings.upload_success",
	"settings.uploading",
	"settings.zip_only",
	"site_migration.connected",
	"site_migration.peer_status_paired",
	"site_migration.peer_status_pending",
	"site_migration.add_receiving_server",
	"site_migration.hide_pairing",
	"site_migration.copied",
	"site_migration.copy_failed",
	"site_migration.operation_failed",
	"site_migration.peer_in_use",
	"site_migration.peer_not_paired",
	"site_migration.peer_auth_failed",
	"site_migration.peer_task_not_ready",
	"site_migration.peer_protocol_mismatch",
	"site_migration.peer_unreachable",
	"site_migration.peer_database_busy",
	"site_migration.peer_http_error",
	"site_migration.peer_invalid_response",
	"site_migration.replace_connection_confirm",
	"site_migration.package_generated",
	"site_migration.preflight_complete",
	"site_migration.estimate_summary",
	"site_migration.direction_source",
	"site_migration.direction_target",
	"site_migration.sending_server",
	"site_migration.receiving_server",
	"site_migration.progress_waiting_source",
	"site_migration.progress_queued",
	"site_migration.progress_preparing_source",
	"site_migration.progress_receiving",
	"site_migration.progress_receiving_bytes",
	"site_migration.progress_receiving_speed",
	"site_migration.progress_sending",
	"site_migration.progress_waiting_first_shard",
	"site_migration.progress_sending_bytes",
	"site_migration.progress_sending_speed",
	"site_migration.progress_extracting",
	"site_migration.progress_remote_extracting",
	"site_migration.progress_building_target",
	"site_migration.progress_importing_database",
	"site_migration.progress_publishing_files",
	"site_migration.progress_finalizing_publish",
	"site_migration.progress_activating",
	"site_migration.progress_processing",
	"site_migration.progress_decision",
	"site_migration.progress_retryable_failure",
	"site_migration.progress_manual_failure",
	"site_migration.progress_interrupted",
	"site_migration.start_confirm",
	"site_migration.started",
	"site_migration.retry_queued",
	"site_migration.delete_task",
	"site_migration.delete_source_task_confirm",
	"site_migration.delete_target_task_confirm",
	"site_migration.task_deleted",
	"site_migration.completed",
	"site_migration.completed_delete_queued",
	"site_migration.restore_source_confirm",
	"site_migration.cancel_migration",
	"site_migration.cancel_migration_confirm",
	"site_migration.source_restored_dns_reminder",
	"site_migration.target_ready_dns_reminder",
	"site_migration.custom_command_warning",
	"alert.saving",
	"alert.send_failed",
	"alert.sending",
	"alert.smtp_copy",
	"alert.smtp_copy_failed",
	"alert.smtp_copy_success",
	"alert.smtp_config_saved",
	"alert.managed_mail_settings_saved",
	"alert.smtp_diagnose",
	"alert.smtp_diagnosing",
	"alert.smtp_diagnostic_copy",
	"alert.smtp_diagnostic_copied",
	"alert.smtp_diagnostic_help",
	"alert.smtp_diagnostic_report",
	"alert.smtp_diagnostic_stage_authentication",
	"alert.smtp_diagnostic_stage_dns",
	"alert.smtp_diagnostic_stage_ipv4_tcp",
	"alert.smtp_diagnostic_stage_ipv6_tcp",
	"alert.smtp_diagnostic_stage_tcp",
	"alert.smtp_diagnostic_stage_tls",
	"alert.smtp_diagnostic_stage_smtp",
	"alert.smtp_diagnostic_stage_submission",
	"alert.smtp_diagnostic_stage_https_control",
	"alert.smtp_diagnostic_stage_alternative_2525",
	"alert.smtp_diagnostic_success",
	"alert.smtp_diagnostic_dns_failed",
	"alert.smtp_diagnostic_tcp_refused",
	"alert.smtp_diagnostic_tcp_timeout",
	"alert.smtp_diagnostic_tcp_failed",
	"alert.smtp_diagnostic_possible_upstream_filter",
	"alert.smtp_diagnostic_tls_failed",
	"alert.smtp_diagnostic_starttls_unavailable",
	"alert.smtp_diagnostic_auth_failed",
	"alert.smtp_diagnostic_auth_requires_encryption",
	"alert.smtp_diagnostic_auth_unavailable",
	"alert.smtp_diagnostic_greeting_timeout",
	"alert.smtp_diagnostic_submit_failed",
	"alert.smtp_diagnostic_smtp_failed",
	"alert.smtp_diagnostic_alt_2525",
	"alert.smtp_import",
	"alert.smtp_import_cancelled",
	"alert.smtp_import_prompt",
	"alert.smtp_import_success",
	"alert.smtp_overwrite_confirm",
	"alert.test_send",
	"alert.type_backup_failed",
	"alert.type_cpu_high_load",
	"alert.type_cron_failed",
	"alert.type_disk_pressure",
	"alert.type_memory_low",
	"alert.type_oom",
	"alert.type_panel_update",
	"alert.type_remote_backup_failed",
	"alert.type_service_abnormal",
	"alert.type_site_unavailable",
	"alert.type_fpm_queue",
	"alert.type_ssl_expire",
	"alert.type_system_update",
	"alert.type_website_expiry",
	"alert.type_wp_fake_search_bot",
	"alert.type_wp_sqli_probe",
	"alert.webhook_config_saved",
	"alert.webhook_url_required",
	"alert.wp_security_config_saved",
	"cron.confirm_delete",
	"cron.confirm_run_paused",
	"cron.deleted_success",
	"cron.job_created",
	"cron.job_run_success",
	"cron.job_running",
	"cron.job_updated",
	"cron.load_failed",
	"cron.load_failed_with_error",
	"cron.run",
	"cron.full_backup",
	"cron.smart_incremental",
	"cron.select_target_site",
	"cron.status_disabled",
	"cron.status_enabled",
	"cron.status_migration_locked",
	"cron.status_site_paused",
	"cron.task_type_command",
	"cron.task_type_file_backup",
	"database.backup_count",
	"database.collapse_backups",
	"database.never_backed_up",
	"database.no_databases",
	"database.no_search_results",
	"database.php_password_help",
	"database.refresh",
	"database.refreshing",
	"database.search_placeholder",
	"database.show_more_backups",
	"database.size_unavailable",
	"database.wordpress_password_help",
	"website.status_paused",
	"website.status_running",
	"proxy.domains",
	"proxy.settings",
	"proxy.switch",
	"proxy.grant",
	"proxy.app",
	"proxy.recent",
	"proxy.proposed",
	"proxy.authorize",
	"proxy.configure",
	"proxy.destination",
	"proxy.upload",
	"proxy.unlimited",
	"proxy.health_label",
	"proxy.changed_target",
	"proxy.review",
	"proxy.modify",
	"proxy.ssl",
	"proxy.expired",
	"proxy.source",
	"proxy.automatic",
	"proxy.custom",
	"proxy.expiration",
	"proxy.ssl_manage",
	"proxy.unchecked",
	"proxy.healthy",
	"proxy.unhealthy",
	"proxy.unset",
	"proxy.title",
	"log_analysis.requests",
	"log_analysis.unique_ips",
	"log_analysis.status_codes",
	"proxy.history_failed",
	"proxy.log_ask",
	"proxy.log_mode",
	"proxy.log_off",
	"proxy.log_basic",
	"proxy.log_detail",
	"proxy.log_help",
	"proxy.log_note",
	"proxy.log_ip",
	"proxy.log_upstream",
	"proxy.log_latency",
	"proxy.log_connect",
	"proxy.log_duration",
	"proxy.log_minutes",
	"proxy.log_routes",
	"proxy.log_traffic",
	"proxy.log_clients",
	"proxy.log_slow",
	"proxy.log_agents",
	"proxy.log_recent",
	"proxy.log_partial",
	"proxy.log_missed",
	"proxy.log_privacy",
	"proxy.log_question",
	"proxy.log_empty",
	"proxy.log_cache",
	"proxy.log_bytes",
	"proxy.log_ips",
	"proxy.log_paths",
	"proxy.shared",
	"proxy.intro",
	"proxy.import",
	"proxy.discovered",
	"proxy.select",
	"proxy.selected",
	"proxy.applied",
	"proxy.manual_entry",
	"proxy.alias_optional",
	"proxy.tls_required",
	"proxy.tls_first",
	"proxy.connection",
	"proxy.preview",
	"proxy.adopt",
	"proxy.ignore",
	"proxy.cdn_default",
	"proxy.cdn_enable",
	"proxy.cdn_warning",
	"proxy.cdn_pick",
	"proxy.cdn_none",
	"proxy.cdn_inactive",

	"proxy.candidate_remove",
	"proxy.candidate_confirm",
	"proxy.control_mode",
	"proxy.control_executable",
	"proxy.control_container",
	"proxy.control_project",
	"proxy.control_target",
	"proxy.control_path",
	"proxy.control_preview",
	"proxy.control_service_tip",
	"proxy.control_docker_tip",
	"proxy.control_pm_tip",
	"proxy.control_runtime",
	"proxy.control_permission",
	"proxy.control_test",
	"proxy.control_invalid",
	"proxy.control_recheck",
	"proxy.control_suggestion",
	"proxy.control_title",
	"proxy.control_tip",
	"proxy.control_manual",
	"proxy.control_setup",
	"proxy.control_user",
	"proxy.control_dir",
	"proxy.control_file",
	"proxy.control_allow",
	"proxy.control_risk",
	"proxy.control_revoke",
	"proxy.control_impact",
	"proxy.control_changed",
	"proxy.control_unsafe",
	"proxy.control_busy",
	"proxy.control_status",
	"proxy.control_start",
	"proxy.control_stop",
	"proxy.control_restart",
	"proxy.control_pending",
	"proxy.control_completed",
	"proxy.control_running",
	"proxy.control_stopped",
	"proxy.control_degraded",
	"proxy.control_failed",
	"proxy.control_app_busy",
	"proxy.control_unknown",
	"proxy.control_timeout",
	"proxy.control_lost",
	"proxy.control_unbind",
	"proxy.control_json",
	"proxy.control_source",
	"proxy.control_last",
	"proxy.candidate_changed",
	"proxy.candidate_error",
	"proxy.candidate_removed",
	"proxy.domain",
	"proxy.alias",
	"proxy.target",
	"proxy.hint",
	"proxy.tls",
	"proxy.advanced",
	"proxy.strip",
	"proxy.add",
	"proxy.body",
	"proxy.request",
	"proxy.response",
	"proxy.connect",
	"proxy.read",
	"proxy.send",
	"proxy.health",
	"proxy.status",
	"proxy.boolean",
	"proxy.check",
	"proxy.save",
	"proxy.updated",
	"proxy.entry",
	"proxy.pending",
	"proxy.pause",
	"proxy.enable",
	"proxy.delete",
	"proxy.remove",
	"proxy.auto",
	"proxy.manual",
	"proxy.note",
	"proxy.date",
	"proxy.handoff",
	"proxy.no_address",
	"proxy.ai",
	"proxy.access_snapshot",
	"proxy.invalid",
	"proxy.read_error",
	"proxy.busy",
	"proxy.confirm",
	"proxy.remove_warning",
	"proxy.cert_warning",
	"proxy.previous",
	"proxy.next",
	"proxy.test_hint",
	"proxy.disabled",
	"proxy.active",
	"proxy.working",
	"proxy.copy",
	"proxy.secure",
	"proxy.http",
	"proxy.limit",
	"proxy.saved",
	"proxy.transfer",
	"proxy.drop",

	"website.status_migrated",
	"website.status_deleting",
	"website.restore_migrated",
	"website.restore_migrated_detail",
	"website.restore_migrated_confirm",
	"website.restore_migrated_success",
	"website.generic_php_site",
	"website.fpm_unknown",
	"website.auto_detect",
	"website.detecting",
	"website.backup_auto",
	"website.backup_manual",
	"website.backup_list",
	"website.save_other_cdn_settings",
	"website.save_settings",
	"website.wp_optimization",
	"website.fastcgi_cache_title",
	"website.restore",
	"website.processing",
	"website.sync_db_info",
	"website.clear_database",
	"website.clearing",
	"website.backing_up",
	"website.manual_backup",
	"website.restoring",
	"website.upload_restore",
	"website.unknown",
	"website.save_apply",
	"website.enable_lock",
	"website.unlock",
	"website.file_locked",
	"website.file_unlocked",
	"website.installing",
	"website.install_companion_plugin",
	"website.updating",
	"website.update_companion_plugin",
	"website.rebuild_plugin_config",
	"website.rebuilding_plugin_config",
	"website.rebuild_plugin_config_confirm",
	"website.ssl_enabled",
	"website.ssl_not_enabled",
	"website.ssl_pending",
	"website.online_monitoring",
	"website.anomaly_monitoring",
	"website.monitoring_enabled",
	"website.monitoring_disabled",
	"website.not_applicable",
	"website.access_log_full",
	"website.access_log_error_only",
	"website.access_log_off",
	"website.enabled",
	"website.disabled",
	"website.never_expires",
	"website.delete_confirm",
	"website.pause_confirm",
	"website.delete_success",
	"website.delete_has_backups_warning",
	"website.delete_backup_check_failed_warning",
	"website.backup_conflict_db_count",
	"website.backup_conflict_file_count",
	"website.backup_conflict_auto_enabled",
	"website.backup_conflict_cron_jobs",
	"website.site_pause",
	"website.site_enable",
	"website.reinstall",
	"website.reinstalling",
	"website.reinstalling_with_domain",
	"website.reinstall_completed",
	"wp_fleet.backup",
	"wp_fleet.cache",
	"wp_fleet.empty",
	"wp_fleet.expires_at",
	"wp_fleet.filter_php",
	"wp_fleet.filter_wordpress",
	"wp_fleet.health_critical",
	"wp_fleet.health_healthy",
	"wp_fleet.health_unknown",
	"wp_fleet.health_warning",
	"wp_fleet.inventory_complete",
	"wp_fleet.inventory_failed",
	"wp_fleet.inventory_queued",
	"wp_fleet.inventory_running",
	"wp_fleet.inventory_stale",
	"wp_fleet.inventory_unknown",
	"wp_fleet.issue_inventory_failed",
	"wp_fleet.issue_inventory_stale",
	"wp_fleet.issue_inventory_uncollected",
	"wp_fleet.issue_site_error",
	"wp_fleet.issue_ssl_expired",
	"wp_fleet.issue_ssl_expiring",
	"wp_fleet.issue_ssl_expiry_unknown",
	"wp_fleet.issue_ssl_setup_failed",
	"wp_fleet.issue_updates_available",
	"wp_fleet.more_issues",
	"wp_fleet.never",
	"wp_fleet.no_matches",
	"wp_fleet.overview_failed",
	"wp_fleet.plugin_updates",
	"wp_fleet.search_too_long",
	"wp_fleet.showing_sites",
	"wp_fleet.showing_stale_overview",
	"wp_fleet.ssl_disabled",
	"wp_fleet.ssl_expired",
	"wp_fleet.ssl_expiring",
	"wp_fleet.ssl_expiry_unknown",
	"wp_fleet.ssl_pending_error",
	"wp_fleet.ssl_valid",
	"wp_fleet.status_active",
	"wp_fleet.status_creating",
	"wp_fleet.status_deleting",
	"wp_fleet.status_error",
	"wp_fleet.status_paused",
	"wp_fleet.theme_updates",
	"wp_fleet.loading",
	"wp_fleet.retry_load",
	"wp_fleet.bulk_refresh",
	"wp_fleet.bulk_refresh_running",
	"wp_fleet.bulk_refresh_progress",
	"wp_fleet.bulk_refresh_complete",
	"wp_fleet.bulk_refresh_failed",
	"wp_fleet.update_checks_disabled_warning",
	"wp_fleet.update_checks_disabled",
	"wp_fleet.update_checks_enabled",
	"wp_fleet.update_checks_enabled_saved",
	"wp_fleet.update_checks_disabled_saved",
	"wp_fleet.update_checks_save_failed",
	"ai_diagnostics.analyzing",
	"ai_diagnostics.chat_role_ai",
	"ai_diagnostics.chat_role_user",
	"ai_diagnostics.collapse_details",
	"ai_diagnostics.confidence_prefix",
	"ai_diagnostics.diagnosing",
	"ai_diagnostics.diagnosis_completed",
	"ai_diagnostics.diagnosis_failed",
	"ai_diagnostics.diagnosis_running",
	"ai_diagnostics.expand_details",
	"ai_diagnostics.followup_failed",
	"ai_diagnostics.followup_running",
	"ai_diagnostics.history_summary",
	"ai_diagnostics.reply_ready",
	"ai_diagnostics.report_title",
	"ai_diagnostics.select_site_for_history",
	"ai_diagnostics.risk_high",
	"ai_diagnostics.risk_low",
	"ai_diagnostics.risk_medium",
	"ai_diagnostics.risk_text_high",
	"ai_diagnostics.risk_text_low",
	"ai_diagnostics.risk_text_medium",
	"ai_diagnostics.risk_unknown",
	"ai_diagnostics.select_site_to_start",
	"ai_diagnostics.send_to_ai",
	"ai_diagnostics.start_diagnosis_button",
	"ai_diagnostics.status_completed",
	"ai_diagnostics.status_failed",
	"ai_diagnostics.status_running",
	"ai_diagnostics.status_waiting",
	"ai_diagnostics.symptom_cache_issue",
	"ai_diagnostics.symptom_db_connection",
	"ai_diagnostics.symptom_performance",
	"ai_diagnostics.symptom_site_500",
	"ai_diagnostics.symptom_ssl_failure",
	"ai_diagnostics.symptom_wp_admin_down",
	"ai_diagnostics.symptom_log_analysis",
	"ai_diagnostics.symptom_alert_diagnosis", "ai_diagnostics.alert_select", "ai_diagnostics.alert_select_placeholder", "ai_diagnostics.alert_candidates_loading", "ai_diagnostics.alert_candidates_load_failed", "ai_diagnostics.alert_notification_time", "ai_diagnostics.alert_attribution_window", "ai_diagnostics.alert_log_window", "ai_diagnostics.alert_candidates_empty", "ai_diagnostics.alert_relation_attribution", "ai_diagnostics.alert_relation_clue", "ai_diagnostics.alert_diagnosis_hint", "ai_diagnostics.alert_deeper_help",
	"ai_diagnostics.log_context_description",
	"ai_diagnostics.data_read_count",
	"ai_diagnostics.tool_runtime_config",
	"ai_diagnostics.tool_security_config",
	"ai_diagnostics.tool_log_overview",
	"ai_diagnostics.tool_log_status",
	"ai_diagnostics.tool_log_path",
	"ai_diagnostics.tool_log_bot",
	"ai_diagnostics.tool_log_ip",
	"ai_diagnostics.tool_log_category",
	"ai_diagnostics.tool_alert_context",
	"ai_diagnostics.waiting",
	"ai_diagnostics.waiting_ai_request",
	"ai_diagnostics.waiting_analysis",
	"ai_diagnostics.waiting_collect",
	"ai_diagnostics.waiting_long",
	"log_analysis.analysis_failed",
	"log_analysis.analysis_finished",
	"log_analysis.analysis_running",
	"log_analysis.interrupted_by_restart",
	"log_analysis.load_failed",
	"log_analysis.risk_high",
	"log_analysis.risk_low",
	"log_analysis.risk_medium",
	"log_analysis.start_failed",
	"log_analysis.traffic_explanation",
	"log_analysis.category_security_rejected",
	"log_analysis.category_identified_automation",
	"log_analysis.category_http_error",
	"log_analysis.category_wordpress_endpoint",
	"log_analysis.category_static_asset",
	"log_analysis.category_page_like",
	"log_analysis.category_other",
	"log_analysis.detail_ai",
	"log_analysis.detail_ai_failed",
	"log_analysis.detail_ai_running",
	"log_analysis.ai_session_wait_help",
	"log_analysis.continue_diagnosis",
	"log_analysis.detail_load_failed",
	"log_analysis.currently_banned",
	"log_analysis.not_currently_banned",
	"log_analysis.banned_in_range",
	"log_analysis.security_event_sensitive_file_scan",
	"log_analysis.security_event_sqli_probe",
	"log_analysis.security_event_fake_search_bot",
	"log_analysis.security_event_suspicious_php",
	"log_analysis.security_event_client_ip_spoof",
	"security.cdn_mode_cloudflare_auto",
	"security.cdn_mode_compatible_missing_origin_ips",
	"security.cdn_mode_compatible_no_origin_ips",
	"security.confirm_delete_cdn_group",
	"security.fetch_cdn_groups_failed",
	"security.got_it",
	"security.help_title",
	"security.last_update_label",
	"security.refresh_triggered",
	"security.googlebot_last_success",
	"security.googlebot_last_error",
	"security.googlebot_source_official",
	"security.googlebot_source_relay",
	"security.googlebot_source_manual",
	"security.googlebot_source_unknown",
	"security.telemetry_disable_confirm",
	"security.telemetry_disabled",
	"security.sqli_protection",
	"security.sqli_protection_help",
	"security.sqli_block_enabled",
	"security.sqli_autoban_enabled",
	"security.sqli_proxy_boundary",
	"security.sqli_ban_threshold",
	"security.sqli_ban_window",
	"security.telemetry_enabled",
	"security.cdn_mode_strict_trusted_ips",
	"common.saved",
	"extension.reset_confirm",
	"extension.restored_default",
	"extension.saved",
	"extension.save_failed",
	"extension.delete_failed",
	"extension.reset_failed",
	"extension.invalid_entry",
	"files.chunk_upload_failed",
	"files.clipboard_copy",
	"files.clipboard_cut",
	"files.clipboard_label",
	"files.compress_completed",
	"files.compress_directory_title",
	"files.compress_file_title",
	"files.compression_busy",
	"files.confirm_delete_items",
	"files.confirm_extract",
	"files.confirm_fix_permissions",
	"files.confirm_overwrite_existing",
	"files.copied_to_clipboard",
	"files.current_selection",
	"files.cut_to_clipboard",
	"files.decompression_busy",
	"files.delete_completed",
	"files.delete_failed",
	"files.deleted_item",
	"files.existing_items_conflict",
	"files.extract_completed",
	"files.extract_overwrite_conflict",
	"files.file_type_dir",
	"files.file_type_file",
	"files.item_count",
	"files.mkdir_success",
	"files.pagination_summary",
	"files.paste_target_required",
	"files.permissions_fixed",
	"files.prompt_archive_name",
	"files.remote_import_completed",
	"files.remote_import_failed",
	"files.remote_import_in_progress",
	"files.remote_import_preparing",
	"files.remote_import_start",
	"files.remote_import_url_placeholder",
	"files.rename_success",
	"files.search_failed",
	"files.search_result_path",
	"files.search_results_for",
	"files.search_truncated_match_limit",
	"files.search_truncated_scan_limit",
	"files.skip_existing_prompt",
	"files.unknown_size",
	"files.upload",
	"files.upload_completed",
	"files.upload_failed_with_error",
	"files.upload_init_failed",
	"files.upload_merge_failed",
	"files.uploading",
	"firewall.added_to_blacklist",
	"firewall.analyzing",
	"firewall.ban",
	"firewall.ban_level_10m",
	"firewall.ban_level_24h",
	"firewall.ban_level_30d",
	"firewall.ban_level_empty",
	"firewall.ban_level_permanent",
	"firewall.ban_level_rate_limit",
	"firewall.ban_success",
	"firewall.banning",
	"firewall.clear_rescan",
	"firewall.confirm_clear_history",
	"firewall.confirm_permanent_ban",
	"firewall.confirm_unban",
	"firewall.copy_failed_manual",
	"firewall.copy_line_count",
	"firewall.copy_line_ip",
	"firewall.copy_line_last_seen",
	"firewall.copy_line_note",
	"firewall.copy_line_path",
	"firewall.copy_line_risk",
	"firewall.copy_line_site",
	"firewall.copy_line_source",
	"firewall.copy_line_status",
	"firewall.copy_line_type",
	"firewall.enter_ip",
	"firewall.expected_unban_at",
	"firewall.event_runtime_php_access",
	"firewall.event_suspicious_php_file",
	"firewall.event_integrity_added",
	"firewall.event_integrity_modified",
	"firewall.event_integrity_deleted",
	"firewall.event_integrity_link",
	"firewall.event_integrity_unavailable",
	"firewall.source_integrity",
	"firewall.file_event_copied",
	"firewall.file_security_summary",
	"firewall.found",
	"firewall.incremental_refresh",
	"firewall.ip_filled_notice",
	"firewall.load_wp_report_failed",
	"firewall.load_more_history",
	"firewall.permanent",
	"firewall.fail2ban_managed",
	"firewall.fail2ban_managed_help",
	"firewall.current_bans_partial_read",
	"firewall.ban_sync_anomalies",
	"firewall.ban_sync_anomalies_help",
	"firewall.ban_rule_missing",
	"firewall.ban_status_unverified",
	"firewall.metadata_unknown",
	"firewall.refresh_analysis",
	"firewall.refresh_file_security_failed",
	"firewall.refreshing",
	"firewall.report_copied",
	"firewall.risk_high",
	"firewall.risk_low",
	"firewall.risk_medium",
	"firewall.scanning",
	"firewall.source_404",
	"firewall.source_login",
	"firewall.source_sqli",
	"firewall.source_manual",
	"firewall.source_nftables",
	"firewall.source_nginx",
	"firewall.source_panel",
	"firewall.source_scan",
	"firewall.source_scanner",
	"firewall.source_ssh",
	"firewall.source_web_protect",
	"firewall.status_current_risk",
	"firewall.status_handled",
	"firewall.total_records",
	"firewall.type_fake_search_bot",
	"firewall.type_sensitive_file_scan",
	"firewall.type_sqli_probe",
	"firewall.type_sqli_blocked",
	"firewall.rule_summary_sqli",
	"firewall.rule_sqli_title",
	"firewall.rule_sqli_detail",
	"firewall.rule_sqli_boundary",
	"firewall.type_suspicious_php",
	"firewall.unbanned",
	"firewall.unknown",
	"firewall.view_source_rule",
	"name",
	"overwrite",
	"site_id",
	"size",
	"skip",
	"symptom",
	"textarea",
	"time",
	"type",
	"website.at_least_one_url",
	"website.backup_completed",
	"website.backup_settings_saved",
	"website.cache_cleared",
	"website.cdn_compatible_no_origin_ips",
	"website.cdn_header_mismatch",
	"website.cdn_realip_saved",
	"website.cdn_select_non_cloudflare_help",
	"website.cdn_select_non_cloudflare_required",
	"website.cdn_strict_origin_ips",
	"website.confirm_change",
	"website.confirm_clear_cache",
	"website.confirm_clear_database",
	"website.confirm_clear_logs",
	"website.confirm_continue",
	"website.confirm_delete_backup",
	"website.confirm_delete_ssl",
	"website.confirm_restore_backup",
	"website.confirm_restore_upload",
	"website.confirm_update",
	"website.confirm_update_site_urls",
	"website.database_cleared",
	"website.deleted",
	"website.detect_failed",
	"website.detect_multiple_prefixes",
	"website.detect_prefix_found",
	"website.detect_prefix_missing",
	"website.document_root_saved",
	"website.domain_required",
	"website.domain_change_resources_warning",
	"website.sync_wp_site_urls",
	"website.sync_wp_site_urls_help",
	"website.sync_wp_site_urls_enter_domain",
	"website.wp_site_urls_domain_mismatch",
	"website.wp_site_urls_read_failed",
	"website.expiry_saved",
	"website.file_lock_disable_confirm",
	"website.file_lock_disabled",
	"website.file_lock_apply_confirm",
	"website.file_lock_apply_failed",
	"website.file_lock_apply_mode",
	"website.file_lock_check_impact",
	"website.file_lock_checking",
	"website.file_lock_enable_confirm",
	"website.file_lock_enabled",
	"website.file_lock_executable_warning",
	"website.file_editing_saved",
	"website.file_lock_legacy",
	"website.file_lock_mode_standard",
	"website.file_lock_mode_strict",
	"website.file_lock_preview_truncated",
	"website.file_lock_path_advanced_cache",
	"website.file_lock_path_cache",
	"website.file_lock_path_db_dropin",
	"website.file_lock_path_languages",
	"website.file_lock_path_mu_plugins",
	"website.file_lock_path_object_cache",
	"website.file_lock_path_php_ini",
	"website.file_lock_path_plugins",
	"website.file_lock_path_sunrise",
	"website.file_lock_path_themes",
	"website.file_lock_path_uploads",
	"website.file_lock_path_user_ini",
	"website.file_lock_path_wflogs",
	"website.file_lock_path_wordfence_waf",
	"website.file_lock_path_wp_config",
	"website.file_lock_readonly_dirs",
	"website.file_lock_sensitive_files",
	"website.file_lock_standard",
	"website.file_lock_standard_help",
	"website.file_lock_strict",
	"website.file_lock_strict_help",
	"website.file_lock_symlink_warning",
	"website.file_lock_writable_dirs",
	"website.save_file_editing",
	"website.save_password_reset",
	"website.password_reset_saved",
	"website.installed",
	"website.load_current_url_failed",
	"website.load_failed_with_error",
	"website.load_log_files_failed",
	"website.load_logs_failed",
	"website.log_empty_or_missing",
	"website.log_type_access",
	"website.log_type_error",
	"website.log_type_security",
	"website.logs_cleared",
	"website.monitoring_saved",
	"website.new_password_placeholder",
	"website.operation_failed_with_error",
	"website.optimization_saved",
	"website.password_updated",
	"website.processing_update",
	"website.reading",
	"website.save_failed",
	"website.save_failed_with_error",
	"website.site_urls_updated",
	"website.wp_admin_confirm",
	"website.wp_admin_load_failed",
	"website.wp_admin_password_generated",
	"website.wp_admin_password_mismatch",
	"website.wp_admin_password_short",
	"website.wp_admin_required",
	"website.wp_admin_update_failed",
	"website.wp_admin_updated",
	"website.ssl_deleted",
	"website.ssl_export_saved",
	"website.ssl_manual_required",
	"website.sync_wp_config_base",
	"website.sync_wp_config_prefix",
	"website.unchanged",
	"website.update_failed",
	"website.update_failed_with_error",
	"website.updated",

	"2006-01-02",
	"20060102",
	"20060102_150405",
	"2d",
	"Cache-Control",
	"Content-Disposition",
	"Content-Type",
	"ai_diagnostics.already_running",
	"ai_diagnostics.already_running_followup",
	"ai_diagnostics.api_key_required",
	"ai_diagnostics.build_context_failed",
	"ai_diagnostics.collect_context_failed",
	"ai_diagnostics.create_session_failed",
	"ai_diagnostics.followup_required",
	"ai_diagnostics.followup_too_long",
	"ai_diagnostics.followup_wait",
	"ai_diagnostics.invalid_session_id",
	"ai_diagnostics.invalid_symptom",
	"ai_diagnostics.invalid_alert", "ai_diagnostics.alert_required", "ai_diagnostics.alert_candidates_failed",
	"ai_diagnostics.load_context_failed",
	"ai_diagnostics.load_messages_failed",
	"ai_diagnostics.load_sessions_failed",
	"ai_diagnostics.not_enabled",
	"ai_diagnostics.result_ready",
	"ai_diagnostics.save_followup_failed",
	"ai_diagnostics.save_reply_failed",
	"ai_diagnostics.save_result_failed",
	"ai_diagnostics.session_interrupted",
	"ai_diagnostics.session_not_found",
	"ai_diagnostics.user_error_bad_response",
	"ai_diagnostics.user_error_empty_response",
	"ai_diagnostics.user_error_network",
	"ai_diagnostics.user_error_rate_limited",
	"ai_diagnostics.user_error_timeout",
	"ai_diagnostics.user_error_unauthorized",
	"ai_settings.invalid_provider",
	"ai_settings.load_failed",
	"ai_settings.save_failed",
	"auth.invalid_credentials",
	"auth.missing_csrf",
	"auth.not_logged_in",
	"auth.provide_credentials",
	"common.invalid_params",
	"extension.deleted",
	"extension.query_failed",
	"files.path_out_of_bounds",
	"files.remote_import_chmod_failed",
	"files.remote_import_completed_fix_permissions",
	"files.remote_import_create_file_failed",
	"files.remote_import_disk_full",
	"files.remote_import_disk_space_low",
	"files.remote_import_downloading",
	"files.remote_import_failed_with_error",
	"files.remote_import_filename_required",
	"files.remote_import_host_invalid",
	"files.remote_import_host_local",
	"files.remote_import_host_private",
	"files.remote_import_host_resolve_failed",
	"files.remote_import_https_only",
	"files.remote_import_read_failed",
	"files.remote_import_rename_failed",
	"files.remote_import_request_failed",
	"files.remote_import_save_failed",
	"files.remote_import_status_code",
	"files.remote_import_task_missing",
	"files.remote_import_too_large",
	"files.remote_import_too_many_redirects",
	"files.remote_import_url_invalid",
	"files.remote_import_url_no_userinfo",
	"files.remote_import_url_required",
	"files.remote_import_waiting",
	"files.select_website_first",
	"files.target_directory_missing",
	"files.target_is_directory",
	"session_username",
	"ai_development.disable_confirm",
	"ai_development.disabled",
	"ai_development.disabled_status",
	"ai_development.enable_button",
	"ai_development.enable_confirm",
	"ai_development.enable_busy_force_confirm",
	"ai_development.restart_hint",
	"ai_development.ssh_pubkey_repair_confirm",
	"ai_development.ssh_pubkey_repair_rotate_confirm",
	"ai_development.enable_failed_after_ssh_repair",
	"ai_development.enabled",
	"ai_development.enabled_downloaded",
	"ai_development.processing",
	"ai_development.stage_installing_wp_cli",
	"ai_development.stage_installing_nodejs",
	"ai_development.stage_configuring_access",
	"ai_development.stage_rotating_package",
	"ai_development.enabled_ready_download",
	"ai_development.first_prompt",
	"ai_development.first_prompt_php",
	"ai_development.first_prompt_copied",
	"ai_development.download_package",
	"ai_development.regenerate_package",
	"ai_development.package_downloaded",
	"ai_development.redownload_rotates_confirm",
	"ai_development.rotate_confirm",
	"ai_development.rotated_downloaded",
	"software.action_success",
	"software.clear_failed",
	"software.client_max_body_size_hint",
	"software.client_max_body_size_label",
	"software.config_not_found",
	"software.config_updated_reloaded",
	"software.create_php_config_failed",
	"software.innodb_buffer_pool_size_hint",
	"software.innodb_buffer_pool_size_label",
	"software.installed",
	"software.php_custom_config_pool_override",
	"software.php_custom_config_save",
	"software.php_custom_config_saved",
	"software.php_extension_install_confirm",
	"software.php_extension_installed",
	"software.php_extension_loaded",
	"software.php_extension_not_loaded",
	"software.php_extension_package_missing",
	"software.php_installed_extensions_count",
	"software.php_installed_extensions_title",
	"software.php_available_extensions_title",
	"software.development_tool_install_confirm",
	"software.development_tool_installed",
	"software.install",
	"software.installing",
	"software.nodejs_development_help",
	"software.recommended",
	"software.wp_cli_development_help",
	"software.invalid_action",
	"software.log_cleared",
	"software.log_empty_or_unreadable",
	"software.max_execution_time_hint",
	"software.max_execution_time_label",
	"software.max_input_time_hint",
	"software.max_input_time_label",
	"software.max_input_vars_hint",
	"software.max_input_vars_label",
	"software.maxmemory_hint",
	"software.maxmemory_label",
	"software.memory_limit_hint",
	"software.memory_limit_label",
	"software.nginx_value_no_semicolon",
	"software.operation_failed_with_error",
	"software.php_installed_extensions",
	"software.php_int_invalid",
	"software.php_pool_rebuild_failed",
	"software.php_size_invalid",
	"software.post_max_size_hint",
	"software.post_max_size_label",
	"software.read_config_failed",
	"software.running",
	"software.stopped",
	"software.syntax_check_failed_with_rollback",
	"software.unknown_software",
	"software.unsupported_config_item",
	"software.upload_max_filesize_hint",
	"software.upload_max_filesize_label",
	"software.value_no_newline",
	"software.write_config_failed",
	"website.invalid_site_id",
	"website.not_found",
	"website.restore_failed",
	"website.restore_file_invalid",
	"website.restore_long_running_help",
	"website.restore_running_elapsed",
	"website.restore_sql_progress",
	"website.restore_sql_read",
	"website.restore_sql_last_advance",
	"website.restore_task_unavailable",
	"website.restore_started",
	"website.restore_still_running",
	"website.restore_success",
	"website.restore_success_elapsed",
	"website.restore_task_failed",
	"website.restore_uploading",
	"website.restore_waiting",
	"wp_inventory.active",
	"wp_inventory.active_plugins",
	"wp_inventory.core_update_available",
	"wp_inventory.core_update_none",
	"wp_inventory.current_theme_badge",
	"wp_inventory.error_bootstrap",
	"wp_inventory.error_code",
	"wp_inventory.error_generic",
	"wp_inventory.error_inventory_limit",
	"wp_inventory.error_memory_limit",
	"wp_inventory.error_output_limit",
	"wp_inventory.error_policy",
	"wp_inventory.error_policy_mismatch",
	"wp_inventory.error_protocol",
	"wp_inventory.error_site_changed",
	"wp_inventory.error_start_failed",
	"wp_inventory.error_terminated",
	"wp_inventory.error_timeout",
	"wp_inventory.error_unknown",
	"wp_inventory.error_worker",
	"wp_inventory.how_it_works_title",
	"wp_inventory.inactive",
	"wp_inventory.load_failed",
	"wp_inventory.loading",
	"wp_inventory.network_active",
	"wp_inventory.never",
	"wp_inventory.next",
	"wp_inventory.page_summary",
	"wp_inventory.previous",
	"wp_inventory.refresh",
	"wp_inventory.refresh_created",
	"wp_inventory.refresh_existing",
	"wp_inventory.refresh_failed",
	"wp_inventory.refreshing",
	"wp_inventory.retry",
	"wp_inventory.retry_hint",
	"wp_inventory.retry_useless",
	"wp_inventory.stale_notice",
	"wp_inventory.status_complete",
	"wp_inventory.status_failed_empty",
	"wp_inventory.status_failed_stale",
	"wp_inventory.status_queued",
	"wp_inventory.status_running",
	"wp_inventory.status_unexpected",
	"wp_inventory.status_unknown",
	"wp_inventory.status_unknown_updates",
	"wp_inventory.status_unknown_updates_label",
	"wp_inventory.status_up_to_date",
	"wp_inventory.status_updates_available",
	"wp_inventory.task_read_failed",
	"wp_inventory.tech_details",
	"wp_inventory.type_core",
	"wp_inventory.type_plugin",
	"wp_inventory.type_theme",
	"wp_inventory.wordpress_only",
	"wp_inventory.yes",
	"wp_inventory.no",
	"wp_core_update.preparing",
	"wp_core_update.recheck",
	"wp_core_update.confirm_message",
	"wp_core_update.preview_failed",
	"wp_core_update.preview_invalid",
	"wp_core_update.stage_backups_ready",
	"wp_core_update.stage_claimed",
	"wp_core_update.stage_complete",
	"wp_core_update.stage_health_check",
	"wp_core_update.stage_queued",
	"wp_core_update.stage_restoring_file_lock",
	"wp_core_update.stage_rollback",
	"wp_core_update.stage_unknown",
	"wp_core_update.stage_unlocking",
	"wp_core_update.stage_updating_core",
	"wp_core_update.stage_value",
	"wp_core_update.start_update",
	"wp_core_update.cancel_preparation",
	"wp_core_update.recent_backup_found",
	"wp_core_update.status_failed",
	"wp_core_update.status_interrupted_unknown",
	"wp_core_update.status_queued",
	"wp_core_update.status_running",
	"wp_core_update.status_success",
	"wp_core_update.status_unknown",
	"wp_core_update.submit_failed",
	"wp_core_update.submitted",
	"wp_core_update.submission_recovered",
	"wp_core_update.submitting",
	"wp_core_update.task_invalid",
	"wp_core_update.task_read_failed",
	"wp_core_update.up_to_date",
	"wp_plugin_update.action",
	"wp_plugin_update.checking",
	"wp_plugin_update.confirm",
	"wp_plugin_update.confirm_warning",
	"wp_plugin_update.cancel_preparation",
	"wp_plugin_update.description",
	"wp_plugin_update.not_found",
	"wp_plugin_update.not_in_repository",
	"wp_plugin_update.license_invalid",
	"wp_plugin_update.plugin",
	"wp_plugin_update.preview_failed",
	"wp_plugin_update.preview_invalid",
	"wp_plugin_update.recent_backup_found",
	"wp_plugin_update.backup_scope_value",
	"wp_plugin_update.rescan_after_success",
	"wp_plugin_update.stage_backups_ready",
	"wp_plugin_update.stage_claimed",
	"wp_plugin_update.stage_complete",
	"wp_plugin_update.stage_health_check",
	"wp_plugin_update.stage_queued",
	"wp_plugin_update.stage_reactivating",
	"wp_plugin_update.stage_restoring_file_lock",
	"wp_plugin_update.stage_rollback",
	"wp_plugin_update.stage_unknown",
	"wp_plugin_update.stage_unlocking",
	"wp_plugin_update.stage_updating_component",
	"wp_plugin_update.stage_value",
	"wp_plugin_update.status_failed",
	"wp_plugin_update.status_interrupted_unknown",
	"wp_plugin_update.status_preparing",
	"wp_plugin_update.status_queued",
	"wp_plugin_update.status_running",
	"wp_plugin_update.status_success",
	"wp_plugin_update.status_unknown",
	"wp_plugin_update.submit_failed",
	"wp_plugin_update.submitted",
	"wp_plugin_update.submission_recovered",
	"wp_plugin_update.submitting",
	"wp_plugin_update.task_invalid",
	"wp_plugin_update.task_read_failed",
	"wp_plugin_update.tracking",
	"wp_plugin_update.title",
	"wp_plugin_batch.button",
	"wp_plugin_batch.button_tracking",
	"wp_plugin_batch.theme_not_supported",
	"wp_plugin_batch.ignore_button",
	"wp_plugin_batch.ignore_confirm",
	"wp_plugin_batch.ignore_failed",
	"wp_plugin_batch.ignore_success",
	"wp_plugin_batch.item_dispatch_failed",
	"wp_plugin_batch.item_failed_awaiting_decision",
	"wp_plugin_batch.item_failed_generic",
	"wp_plugin_batch.item_failed_rollback_failed",
	"wp_plugin_batch.item_failed_rolled_back",
	"wp_plugin_batch.item_interrupted",
	"wp_plugin_batch.item_interrupted_acknowledged",
	"wp_plugin_batch.item_pending",
	"wp_plugin_batch.item_success",
	"wp_plugin_batch.item_updating",
	"wp_plugin_batch.load_failed",
	"wp_plugin_batch.rollback_button",
	"wp_plugin_batch.rollback_confirm",
	"wp_plugin_batch.rollback_reuse_confirm",
	"wp_plugin_batch.rollback_failed",
	"wp_plugin_batch.rollback_submitting",
	"wp_plugin_batch.rollback_success",
	"wp_plugin_batch.selected_count",
	"wp_plugin_batch.start",
	"wp_plugin_batch.start_failed",
	"wp_plugin_batch.start_invalid",
	"wp_plugin_batch.starting",
	"wp_plugin_batch.status_completed",
	"wp_plugin_batch.status_running",
	"wp_plugin_batch.task_invalid",
	"wp_theme_update.action",
	"wp_theme_update.backup_scope_value",
	"wp_theme_update.checking",
	"wp_theme_update.confirm",
	"wp_theme_update.confirm_warning",
	"wp_theme_update.current_theme_warning",
	"wp_theme_update.description",
	"wp_theme_update.not_found",
	"wp_theme_update.not_in_repository",
	"wp_theme_update.license_invalid",
	"wp_theme_update.preview_failed",
	"wp_theme_update.preview_invalid",
	"wp_theme_update.rescan_after_success",
	"wp_theme_update.stage_backups_ready",
	"wp_theme_update.stage_claimed",
	"wp_theme_update.stage_complete",
	"wp_theme_update.stage_health_check",
	"wp_theme_update.stage_queued",
	"wp_theme_update.stage_reactivating",
	"wp_theme_update.stage_restoring_file_lock",
	"wp_theme_update.stage_rollback",
	"wp_theme_update.stage_unknown",
	"wp_theme_update.stage_unlocking",
	"wp_theme_update.stage_updating_component",
	"wp_theme_update.status_failed",
	"wp_theme_update.status_interrupted_unknown",
	"wp_theme_update.status_preparing",
	"wp_theme_update.status_queued",
	"wp_theme_update.status_running",
	"wp_theme_update.status_success",
	"wp_theme_update.status_unknown",
	"wp_theme_update.submit_failed",
	"wp_theme_update.submitted",
	"wp_theme_update.submission_recovered",
	"wp_theme_update.submitting",
	"wp_theme_update.task_invalid",
	"wp_theme_update.task_read_failed",
	"wp_theme_update.theme",
	"wp_theme_update.title",
	"wp_theme_update.tracking",
	"wp_update_backup.kind_database",
	"wp_update_backup.kind_core_files",
	"wp_update_backup.kind_plugin_files",
	"wp_update_backup.kind_theme_files",
	"wp_update_backup.load_failed",
	"wp_update_backup.restore",
	"wp_update_backup.restore_failed",
	"wp_update_backup.restoring",
	"wp_update_backup.restore_confirm",
	"wp_update_backup.restore_batch_confirm",
	"wp_update_backup.batch_shared",
	"wp_update_backup.restore_started",
	"wp_update_backup.restore_success",
	"wp_update_backup.restore_task_failed",
	"wp_update_backup.restore_status_failed",
	"wp_update_log.load_failed",
	"wp_update_log.copy",
	"wp_update_log.copied",
	"wp_update_log.copy_failed",
	"wp_update_log.copy_title",
	"wp_update_log.copy_site",
	"wp_update_log.copy_task",
	"wp_update_log.copy_type",
	"wp_update_log.copy_component",
	"wp_update_log.copy_version",
	"wp_update_log.copy_status",
	"wp_update_log.copy_rollback",
	"wp_update_log.copy_started",
	"wp_update_log.copy_finished",
	"wp_update_log.copy_events_divider",
	"wp_update_log.kind_update",
	"wp_update_log.kind_rollback",
	"wp_update_log.requires_attention",
	"wp_update_log.rollback_failed",
	"wp_update_log.status_success",
	"wp_update_log.status_failed",
	"wp_update_log.status_running",
	"wp_update_log.status_queued",
	"wp_update_log.status_preparing",
	"wp_update_log.status_interrupted_unknown",
	"wp_update_log.no_events",
	"wp_update_log.event_result_info",
	"wp_update_log.event_result_success",
	"wp_update_log.event_result_failed",
	"wp_update_log.event_result_interrupted",
	"wp_update_log.event_result_manual",
}

func SetupRouter(cfg *config.Config, tmplFS embed.FS, staticFS embed.FS, version string, configPath string, imports ...*executor.PortableImports) *gin.Engine {
	panelVersion = version
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.SetTrustedProxies(nil)

	r.Use(middleware.CustomRecovery())
	r.Use(middleware.SecurityHeaders())

	// /healthz 必须在 ScanDefense 之前注册，否则本机健康检查会被扫描防御误封
	r.GET("/healthz", func(c *gin.Context) {
		ip := net.ParseIP(c.ClientIP())
		if ip == nil || !ip.IsLoopback() {
			c.Status(http.StatusNotFound)
			return
		}
		db := database.GetDB()
		if db == nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		var schemaVersion string
		if err := db.QueryRow("SELECT version FROM schema_version ORDER BY updated_at DESC, rowid DESC LIMIT 1").Scan(&schemaVersion); err != nil || schemaVersion == "" {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		for _, table := range []string{"admin_users", "websites", "security_settings"} {
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM " + table + " LIMIT 1").Scan(&count); err != nil {
				c.Status(http.StatusServiceUnavailable)
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "version": version, "capability_sync": executor.PanelCapabilitySyncStatus(version)})
	})

	db := database.GetDB()
	r.Use(middleware.ScanDefense(db, cfg.Panel.RandomSuffix))

	siteMigrationPairing, err := executor.NewSiteMigrationPairingService(db, version, cfg.Panel.TLSCertPath)
	if err != nil {
		panic(err)
	}
	siteMigrationSource, err := executor.NewSiteMigrationSourceService(db, siteMigrationPairing)
	if err != nil {
		panic(err)
	}
	siteMigrationRoot := cfg.Panel.DataDir
	if siteMigrationRoot == "" {
		siteMigrationRoot = os.TempDir()
	}
	siteMigrationPlanner, err := executor.NewSiteMigrationBatchPlanner(db, siteMigrationRoot)
	if err != nil {
		panic(err)
	}
	var siteMigrationWorkflow *executor.SiteMigrationWorkflowService
	var siteMigrationControl *executor.SiteMigrationControlService
	if siteMigrationPreparation, preparationErr := executor.NewSiteMigrationSourcePreparationService(db, cfg, siteMigrationPairing); preparationErr == nil {
		siteMigrationWorkflow, err = executor.NewSiteMigrationWorkflowService(db, cfg, siteMigrationPairing, siteMigrationPreparation)
		if err == nil {
			siteMigrationControl, err = executor.NewSiteMigrationControlService(db, cfg, siteMigrationPairing, siteMigrationWorkflow, filepath.Join(siteMigrationRoot, "site-migration", "target"))
		}
		if err != nil {
			log.Printf("网站搬家操作服务未启用: %v", err)
		}
	} else {
		log.Printf("网站搬家操作服务未启用: %v", preparationErr)
	}
	siteMigrationHandler := &handlers.SiteMigrationHandler{Service: siteMigrationPairing, Source: siteMigrationSource, Planner: siteMigrationPlanner, Workflow: siteMigrationWorkflow, Control: siteMigrationControl, DB: db, Version: version}
	migrationMachine := r.Group("/api/site-migration/v1")
	migrationMachine.Use(middleware.SiteMigrationFailureLimit())
	migrationMachine.POST("/pair/redeem", siteMigrationHandler.Redeem)
	migrationMachine.POST("/pair/challenge", siteMigrationHandler.Challenge)
	migrationMachine.POST("/peer/revoke", siteMigrationHandler.MachineRevokePeer)
	migrationMachine.POST("/preflight", siteMigrationHandler.MachinePreflight)
	migrationMachine.POST("/target/batches", siteMigrationHandler.MachineCreateTargetBatch)
	migrationMachine.POST("/target/batches/queue", siteMigrationHandler.MachineQueueTargetBatch)
	migrationMachine.POST("/source/manifest", siteMigrationHandler.SourceManifest)
	migrationMachine.POST("/source/chunk", siteMigrationHandler.SourceChunk)
	migrationMachine.POST("/source/file-shard", siteMigrationHandler.SourceFileShard)
	migrationMachine.POST("/source/database", siteMigrationHandler.SourceDatabase)
	migrationMachine.POST("/source/database-chunk", siteMigrationHandler.SourceDatabaseChunk)
	migrationMachine.POST("/source/certificates", siteMigrationHandler.SourceCertificates)
	migrationMachine.POST("/source/certificate-chunk", siteMigrationHandler.SourceCertificateChunk)
	migrationMachine.POST("/source/settings", siteMigrationHandler.SourceSettings)
	migrationMachine.POST("/target/status", siteMigrationHandler.MachineTargetStatus)
	migrationMachine.POST("/target/retry", siteMigrationHandler.MachineTargetRetry)
	migrationMachine.POST("/target/delete-task", siteMigrationHandler.MachineDeleteTargetTask)
	migrationMachine.POST("/source/delete-task", siteMigrationHandler.MachineDeleteSourceTask)

	attemptTracker := middleware.NewLoginAttemptTracker(
		db,
		cfg.Security.MaxLoginAttempts,
		cfg.Security.AttemptWindowMinutes,
		cfg.Security.BanDurationHours,
	)

	basicAuthChecker := &middleware.BasicAuthChecker{
		RecordAttempt: attemptTracker.RecordAttempt,
		IsBanned:      attemptTracker.IsBanned,
	}

	staticPrefix := "/" + cfg.Panel.RandomSuffix + "/assets"
	staticFileSystem, _ := fs.Sub(staticFS, "static")
	r.StaticFS(staticPrefix, http.FS(staticFileSystem))

	r.GET("/", func(c *gin.Context) {
		c.String(http.StatusNotFound, "Not Found")
	})
	r.GET("/favicon.ico", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	suffix := cfg.Panel.RandomSuffix
	prefix := "/" + suffix

	panelGroup := r.Group(prefix)
	panelGroup.Use(middleware.RandomPath(suffix))
	panelGroup.Use(middleware.BasicAuth(basicAuthChecker))

	// 面板根路径重定向到登录页（解决用户访问面板地址不带 /login 的问题）
	panelGroup.GET("", func(c *gin.Context) {
		if c.Request.URL.Path == "/"+suffix {
			c.Redirect(http.StatusFound, "/"+suffix+"/login")
			return
		}
		c.Next()
	})

	panelGroup.GET("/login", func(c *gin.Context) {
		i18n.MaybeSetLanguageCookie(c.Writer, c.Request)
		lang := i18n.LangFromRequest(c.Request)
		middleware.SetCSRFToken(c)
		csrfToken := middleware.GetCSRFToken(c)
		c.HTML(http.StatusOK, "login.html", gin.H{
			"Title":        i18n.T(lang, "auth.login"),
			"PanelTitle":   handlers.GetPanelTitle(),
			"PanelVersion": version,
			"AssetVersion": version,
			"RandomSuffix": suffix,
			"Active":       "login",
			"AssetPrefix":  prefix + "/assets",
			"CSRFToken":    csrfToken,
			"Lang":         lang,
			"MessagesJSON": i18n.MessagesJSON(lang, i18nKeys),
		})
	})

	panelGroup.POST("/api/auth/login", middleware.CSRF(), func(c *gin.Context) {
		authHandler := &handlers.AuthHandler{DB: db, Prefix: suffix, Tracker: attemptTracker}
		authHandler.Login(c)
	})

	cacheHelper := &handlers.CacheHelperHandler{}
	pluginImageOptimizer := &handlers.ImageOptimizerHandler{}
	managedMailHandler := &handlers.ManagedMailHandler{}

	pluginGroup := r.Group(prefix)
	pluginGroup.Use(middleware.RandomPath(suffix))
	pluginGroup.GET("/api/sites/find", cacheHelper.FindByDomain)
	pluginGroup.POST("/api/sites/companion/update", cacheHelper.UpdateCompanionPlugin)
	maintenanceHandler := &handlers.MaintenanceHandler{}
	pluginGroup.GET("/api/sites/maintenance", maintenanceHandler.Plugin)
	pluginGroup.POST("/api/sites/maintenance/:action", maintenanceHandler.Plugin)
	pluginGroup.GET("/api/sites/ssl/export", cacheHelper.ExportSSLCertificate)
	pluginGroup.DELETE("/api/sites/clear-cache", cacheHelper.ClearByDomain)
	pluginGroup.PUT("/api/sites/cache-settings", cacheHelper.UpdateCacheSettings)
	pluginGroup.PUT("/api/sites/optimizer-settings", cacheHelper.UpdateOptimizerSettings)
	pluginGroup.POST("/api/sites/image-optimizer/start", pluginImageOptimizer.PluginStart)
	pluginGroup.GET("/api/sites/image-optimizer/status", pluginImageOptimizer.PluginStatus)
	pluginGroup.POST("/api/sites/image-optimizer/stop", pluginImageOptimizer.PluginStop)
	pluginGroup.GET("/api/sites/managed-mail/status", managedMailHandler.PluginStatus)
	pluginGroup.POST("/api/sites/managed-mail/confirm", managedMailHandler.PluginConfirm)
	pluginGroup.POST("/api/sites/managed-mail/settings", managedMailHandler.PluginSettings)
	pluginGroup.POST("/api/sites/managed-mail/conflict", managedMailHandler.PluginConflict)
	pluginGroup.POST("/api/sites/managed-mail/send", managedMailHandler.PluginSend)

	protected := panelGroup.Group("")
	protected.Use(middleware.SessionRequired())
	protected.Use(func(c *gin.Context) {
		middleware.SetCSRFToken(c)
		c.Next()
	})
	protected.Use(middleware.CSRF())
	portable := executor.NewPortableImports(db, cfg)
	if len(imports) > 0 && imports[0] != nil {
		portable = imports[0]
	}
	portableHandler := handlers.PortableImportHandler{Service: portable}
	protected.GET("/api/portable-imports", portableHandler.List)
	protected.POST("/api/portable-imports", portableHandler.Begin)
	protected.POST("/api/portable-imports/remote-preview", portableHandler.RemotePreview)
	protected.POST("/api/portable-imports/:id/remote-submit", portableHandler.RemoteSubmit)
	protected.GET("/api/portable-imports/:id", portableHandler.Detail)
	protected.GET("/api/portable-imports/alias-suggestion", portableHandler.AliasSuggestion)
	protected.PUT("/api/portable-imports/:id/files/:name", portableHandler.Upload)
	protected.PUT("/api/portable-imports/:id/aliases", portableHandler.SaveUploadAliases)
	protected.POST("/api/portable-imports/:id/submit", portableHandler.Submit)
	protected.POST("/api/portable-imports/:id/retry", portableHandler.Retry)
	protected.POST("/api/portable-imports/:id/retry-plan", portableHandler.RetryPlan)
	protected.DELETE("/api/portable-imports/:id/record", portableHandler.DeleteTask)

	protected.GET("/api/websites/:id/maintenance", maintenanceHandler.Panel)
	protected.PUT("/api/websites/:id/maintenance", maintenanceHandler.Panel)
	protected.POST("/api/websites/:id/maintenance/relock", maintenanceHandler.Panel)
	protected.POST("/api/websites/:id/maintenance/password", maintenanceHandler.Password)
	protected.GET("/api/websites/:id/managed-mail", managedMailHandler.PanelPolicy)
	protected.PUT("/api/websites/:id/managed-mail", managedMailHandler.PanelPolicy)
	anomalyHandler := &handlers.WPAnomalyHandler{Monitor: executor.DefaultWPAnomalyMonitor(cfg)}
	protected.GET("/api/websites/:id/anomaly-monitor", anomalyHandler.Handle)
	protected.PUT("/api/websites/:id/anomaly-monitor", anomalyHandler.Handle)
	protected.POST("/api/websites/:id/anomaly-monitor/check", anomalyHandler.Handle)

	// Adminer has its own CSRF tokens. Keep it behind both panel authentication
	// layers, but do not apply the panel API CSRF header requirement to its HTML forms.
	adminerTool := panelGroup.Group("")
	adminerTool.Use(middleware.SessionRequired())
	adminerHandler := &handlers.AdminerHandler{}
	adminerTool.Any("/tools/adminer/:id", adminerHandler.Proxy)
	adminerTool.Any("/tools/adminer/:id/*path", adminerHandler.Proxy)

	authHandler := &handlers.AuthHandler{DB: db, Prefix: suffix, Tracker: attemptTracker}
	protected.POST("/api/auth/logout", authHandler.Logout)
	protected.GET("/api/auth/check", authHandler.Check)
	protected.GET("/api/auth/csrf-token", authHandler.CSRFToken)
	protected.POST("/api/site-migration/pairing-package", siteMigrationHandler.GeneratePackage)
	protected.POST("/api/site-migration/peers/connect", siteMigrationHandler.Connect)
	protected.GET("/api/site-migration/peers", siteMigrationHandler.ListPeers)
	protected.GET("/api/site-migration/tasks", siteMigrationHandler.ListTasks)
	protected.DELETE("/api/site-migration/peers/:id", siteMigrationHandler.RevokePeer)
	protected.POST("/api/site-migration/peers/:id/preflight", siteMigrationHandler.RemotePreflight)
	protected.POST("/api/site-migration/start", siteMigrationHandler.Start)
	protected.POST("/api/site-migration/estimate", siteMigrationHandler.Estimate)
	protected.POST("/api/site-migration/tasks/:id/retry", siteMigrationHandler.Retry)
	protected.POST("/api/site-migration/tasks/:id/complete", siteMigrationHandler.CompleteSource)
	protected.POST("/api/site-migration/tasks/:id/restore", siteMigrationHandler.RestoreSource)
	protected.DELETE("/api/site-migration/tasks/:id", siteMigrationHandler.DeleteTask)

	websiteHandler := &handlers.WebsiteHandler{DB: db}
	wpInventoryHandler := &handlers.WPInventoryHandler{DB: db}
	wpFleetOverviewHandler := &handlers.WPFleetOverviewHandler{DB: db}
	wpCoreUpdateHandler := newWPCoreUpdateHandler(db, cfg.Panel.BackupDir)
	wpPluginUpdateHandler := newWPPluginUpdateHandler(db, cfg.Panel.BackupDir)
	wpPluginBatchHandler := newWPPluginBatchHandler(db, cfg.Panel.BackupDir, cfg.Paths.WWWRoot)
	wpThemeUpdateHandler := newWPThemeUpdateHandler(db, cfg.Panel.BackupDir)
	wpUpdateBackupHandler := &handlers.WPUpdateBackupHandler{BackupDir: cfg.Panel.BackupDir}
	wpUpdateLogHandler := &handlers.WPUpdateLogHandler{}
	protected.GET("/api/proxy/sites", handlers.ProxyList)
	protected.GET("/api/proxy/sites/:id", handlers.ProxyShow)
	protected.GET("/api/proxy/sites/:id/management", handlers.ProxyManagement)
	protected.POST("/api/proxy/sites/:id/management", handlers.ProxyManagement)
	protected.GET("/api/proxy/sites/:id/access-info", handlers.ProxyAccess)

	protected.GET("/api/proxy/sites/:id/logs", handlers.ProxyViewLogs)
	protected.GET("/api/proxy/sites/:id/log-files", handlers.ProxyListLogFiles)
	protected.GET("/api/proxy/sites/:id/logs/download", handlers.ProxyDownloadLogFile)
	protected.DELETE("/api/proxy/sites/:id/logs", handlers.ProxyClearLogs)
	protected.GET("/api/proxy/registrations", handlers.ProxyRegistrations)
	protected.DELETE("/api/proxy/registrations/:id", handlers.ProxyRemoveRegistration)
	protected.POST("/api/proxy/preview", handlers.ProxyPreview)
	protected.POST("/api/proxy/check", handlers.ProxyCheck)
	protected.POST("/api/proxy/sites", handlers.ProxyWrite)
	protected.PUT("/api/proxy/sites/:id", handlers.ProxyWrite)
	protected.DELETE("/api/proxy/sites/:id", handlers.ProxyWrite)
	protected.POST("/api/proxy/sites/:id/certificate", handlers.ProxyWrite)
	protected.GET("/api/websites", websiteHandler.List)
	protected.GET("/api/wp-fleet/overview", wpFleetOverviewHandler.Overview)
	protected.POST("/api/wp-fleet/inventory-refresh", wpFleetOverviewHandler.RefreshAll)
	protected.POST("/api/websites", websiteHandler.Create)
	protected.POST("/api/websites/ssl-preflight", websiteHandler.SSLPreflight)
	protected.POST("/api/websites/dns-guide", websiteHandler.DNSGuide)
	protected.GET("/api/websites/:id", websiteHandler.Get)
	protected.GET("/api/websites/:id/fpm-queue", websiteHandler.FPMQueue)
	protected.GET("/api/websites/:id/wp-inventory", wpInventoryHandler.Summary)
	protected.POST("/api/websites/:id/wp-inventory/refresh", wpInventoryHandler.Refresh)
	protected.GET("/api/websites/:id/wp-inventory/tasks/:task_id", wpInventoryHandler.Task)
	protected.GET("/api/websites/:id/wp-inventory/components", wpInventoryHandler.Components)
	protected.GET("/api/websites/:id/wp-inventory/updates", wpInventoryHandler.Updates)
	protected.GET("/api/websites/:id/wp-core-update/preview", wpCoreUpdateHandler.Preview)
	protected.POST("/api/websites/:id/wp-core-update/confirm", wpCoreUpdateHandler.Confirm)
	protected.GET("/api/websites/:id/wp-core-update/tasks/latest", wpCoreUpdateHandler.LatestTask)
	protected.GET("/api/websites/:id/wp-core-update/tasks/:task_id", wpCoreUpdateHandler.Task)
	protected.GET("/api/websites/:id/wp-plugin-update/preview", wpPluginUpdateHandler.Preview)
	protected.POST("/api/websites/:id/wp-plugin-update/confirm", wpPluginUpdateHandler.Confirm)
	protected.GET("/api/websites/:id/wp-plugin-update/tasks/latest", wpPluginUpdateHandler.LatestTask)
	protected.GET("/api/websites/:id/wp-plugin-update/tasks/:task_id", wpPluginUpdateHandler.Task)
	protected.POST("/api/websites/:id/wp-plugin-batch", wpPluginBatchHandler.Create)
	protected.GET("/api/websites/:id/wp-plugin-batch", wpPluginBatchHandler.List)
	protected.GET("/api/websites/:id/wp-plugin-batch/:batch_id", wpPluginBatchHandler.Get)
	protected.POST("/api/websites/:id/wp-plugin-batch/tasks/:task_id/rollback", wpPluginBatchHandler.Rollback)
	protected.POST("/api/websites/:id/wp-plugin-batch/tasks/:task_id/ignore", wpPluginBatchHandler.Ignore)
	protected.GET("/api/websites/:id/wp-theme-update/preview", wpThemeUpdateHandler.Preview)
	protected.POST("/api/websites/:id/wp-theme-update/confirm", wpThemeUpdateHandler.Confirm)
	protected.GET("/api/websites/:id/wp-theme-update/tasks/latest", wpThemeUpdateHandler.LatestTask)
	protected.GET("/api/websites/:id/wp-theme-update/tasks/:task_id", wpThemeUpdateHandler.Task)
	protected.GET("/api/websites/:id/wp-update-backups", wpUpdateBackupHandler.List)
	protected.POST("/api/websites/:id/wp-update-backups/:backup_id/restore", wpUpdateBackupHandler.Restore)
	protected.GET("/api/websites/:id/wp-update-logs", wpUpdateLogHandler.List)
	protected.DELETE("/api/websites/:id", websiteHandler.Delete)
	protected.GET("/api/websites/:id/backup-usage", websiteHandler.BackupUsage)
	protected.PATCH("/api/websites/:id/status", websiteHandler.ToggleStatus)
	protected.POST("/api/websites/:id/ssl", websiteHandler.EnableSSL)
	protected.GET("/api/websites/:id/ssl/download", websiteHandler.DownloadSSLPackage)
	protected.PUT("/api/websites/:id/ssl/export", websiteHandler.SetSSLExport)
	protected.DELETE("/api/websites/:id/ssl", websiteHandler.RemoveSSL)
	protected.PUT("/api/websites/:id/db-password", websiteHandler.ChangeDBPassword)
	protected.POST("/api/websites/:id/fix-wp-config", websiteHandler.FixWPConfig)
	protected.GET("/api/websites/:id/detect-table-prefix", websiteHandler.DetectDBTablePrefix)
	protected.GET("/api/websites/:id/wp-site-urls", websiteHandler.GetWPSiteURLs)
	protected.PUT("/api/websites/:id/wp-site-urls", websiteHandler.UpdateWPSiteURLs)
	protected.GET("/api/websites/:id/wp-administrators", websiteHandler.ListWPAdministrators)
	protected.PUT("/api/websites/:id/wp-administrators", websiteHandler.UpdateWPAdministrator)
	protected.GET("/api/websites/:id/logs", websiteHandler.ViewLogs)
	protected.GET("/api/websites/:id/log-files", websiteHandler.ListLogFiles)
	protected.GET("/api/websites/:id/logs/download", websiteHandler.DownloadLogFile)
	protected.DELETE("/api/websites/:id/logs", websiteHandler.ClearLogs)
	protected.PUT("/api/websites/:id/domains", websiteHandler.UpdateDomains)
	protected.PUT("/api/websites/:id/cache", websiteHandler.UpdateCache)
	protected.DELETE("/api/websites/:id/cache", websiteHandler.ClearCache)
	protected.PUT("/api/websites/:id/wp-optimizations", websiteHandler.SaveWPOptimizations)
	protected.PUT("/api/websites/:id/wp-update-checks", websiteHandler.SetWPUpdateChecks)
	protected.PUT("/api/websites/:id/file-editor", websiteHandler.SetFileEditingProtection)
	protected.PUT("/api/websites/:id/password-reset", websiteHandler.SetPasswordResetMode)
	protected.PUT("/api/websites/:id/file-lock", websiteHandler.SetFileLock)
	protected.GET("/api/websites/:id/file-lock/preview", websiteHandler.PreviewFileLock)
	protected.PUT("/api/websites/:id/monitoring", websiteHandler.SaveMonitoring)
	protected.POST("/api/websites/:id/install-plugin", websiteHandler.InstallPlugin)
	protected.GET("/api/websites/:id/install-plugin/status", websiteHandler.InstallPluginStatus)
	protected.POST("/api/websites/:id/reinstall-wp", websiteHandler.ReinstallWordPress)
	aiDevelopmentHandler := &handlers.AIDevelopmentAccessHandler{}
	protected.GET("/api/websites/:id/ai-development-access", aiDevelopmentHandler.Status)
	protected.POST("/api/websites/:id/ai-development-access", aiDevelopmentHandler.Enable)
	protected.POST("/api/websites/:id/ai-development-access/rotate", aiDevelopmentHandler.Rotate)
	protected.DELETE("/api/websites/:id/ai-development-access", aiDevelopmentHandler.Disable)
	protected.GET("/api/websites/:id/nginx-custom", websiteHandler.GetNginxCustom)
	protected.PUT("/api/websites/:id/nginx-custom", websiteHandler.SaveNginxCustom)
	protected.PUT("/api/websites/:id/access-log", websiteHandler.SetAccessLogMode)
	protected.PUT("/api/websites/:id/document-root", websiteHandler.SetDocumentRoot)
	protected.PUT("/api/websites/:id/cdn-realip", websiteHandler.SetCDNRealIP)
	protected.PUT("/api/websites/:id/log-retention", websiteHandler.SetLogRetention)
	protected.PUT("/api/websites/:id/expiry", websiteHandler.UpdateExpiry)
	backupHandler := &handlers.BackupHandler{}
	protected.GET("/api/websites/:id/backups", backupHandler.List)
	protected.POST("/api/websites/:id/backups", backupHandler.Create)
	protected.DELETE("/api/websites/:id/backups/:bid", backupHandler.Delete)
	protected.GET("/api/websites/:id/backups/:bid/download", backupHandler.Download)
	protected.POST("/api/websites/:id/backups/:bid/restore", backupHandler.Restore)
	protected.DELETE("/api/websites/:id/file-backups/:bid", backupHandler.DeleteFileBackup)
	protected.GET("/api/websites/:id/file-backups/:bid/download", backupHandler.DownloadFileBackup)
	protected.POST("/api/websites/:id/backups/upload-restore", backupHandler.UploadRestore)
	protected.GET("/api/websites/:id/backups/restore-tasks/:task_id", backupHandler.RestoreStatus)
	protected.GET("/api/websites/:id/backups/settings", backupHandler.GetSettings)
	protected.PUT("/api/websites/:id/backups/settings", backupHandler.UpdateSettings)
	protected.POST("/api/websites/:id/backups/clear-database", backupHandler.ClearDatabase)
	databaseManagerHandler := &handlers.DatabaseManagerHandler{}
	protected.GET("/api/databases", databaseManagerHandler.List)
	protected.GET("/api/websites/:id/adminer/status", adminerHandler.Status)
	protected.POST("/api/websites/:id/adminer/enable", adminerHandler.Enable)
	protected.POST("/api/websites/:id/adminer/disable", adminerHandler.Disable)
	protected.GET("/api/backups/overview", handlers.GetBackupOverview)
	protected.GET("/api/backups/policy", handlers.GetBackupPolicy)
	protected.PUT("/api/backups/policy", handlers.SaveBackupPolicy)
	protected.POST("/api/backups/reconcile-status", handlers.ReconcileBackupStatus)

	dashboardHandler := &handlers.DashboardHandler{}
	protected.GET("/api/dashboard/stats", dashboardHandler.GetStats)
	protected.GET("/api/dashboard/metrics", dashboardHandler.GetMetrics)
	protected.GET("/api/dashboard/site-resources", dashboardHandler.GetSiteResources)
	protected.GET("/api/announcement", handlers.GetAnnouncement)

	firewallHandler := &handlers.FirewallHandler{}
	protected.GET("/api/firewall/bans", firewallHandler.ListBans)
	protected.GET("/api/firewall/wp-security-report", firewallHandler.WPSecurityReport)
	protected.GET("/api/firewall/file-security-events", firewallHandler.ListFileSecurityEvents)
	protected.POST("/api/firewall/file-security-events/refresh", firewallHandler.RefreshFileSecurityEvents)
	protected.POST("/api/firewall/bans", firewallHandler.ManualBan)
	protected.DELETE("/api/firewall/bans/:id", firewallHandler.Unban)
	protected.POST("/api/firewall/bans/:id/permanent", firewallHandler.PermanentBan)

	securityHandler := &handlers.SecurityHandler{}
	protected.GET("/api/security/settings", securityHandler.GetSettings)
	protected.PUT("/api/security/settings", securityHandler.UpdateSettings)
	protected.POST("/api/security/whitelist/refresh", securityHandler.RefreshWhitelist)
	protected.PUT("/api/security/whitelist/googlebot", securityHandler.ImportGooglebotRanges)
	protected.GET("/api/security/cdn-realip-groups", securityHandler.ListCDNRealIPGroups)
	protected.POST("/api/security/cdn-realip-groups", securityHandler.CreateCDNRealIPGroup)
	protected.PUT("/api/security/cdn-realip-groups/:id", securityHandler.UpdateCDNRealIPGroup)
	protected.DELETE("/api/security/cdn-realip-groups/:id", securityHandler.DeleteCDNRealIPGroup)

	alertHandler := &handlers.AlertHandler{}
	protected.GET("/api/alert/settings", alertHandler.GetSettings)
	protected.PUT("/api/alert/settings", alertHandler.SaveSettings)
	protected.POST("/api/alert/smtp-config/export", alertHandler.ExportSMTPConfig)
	protected.POST("/api/alert/smtp-config/import", alertHandler.ImportSMTPConfig)
	protected.POST("/api/alert/test-smtp", alertHandler.TestSMTP)
	protected.POST("/api/alert/diagnose-smtp", alertHandler.DiagnoseSMTP)
	protected.POST("/api/alert/test-webhook", alertHandler.TestWebhook)
	protected.GET("/api/alert/log", alertHandler.GetLog)

	cronHandler := &handlers.CronHandler{}
	protected.GET("/api/cron", cronHandler.List)
	protected.POST("/api/cron", cronHandler.Create)
	protected.PUT("/api/cron/:id", cronHandler.Update)
	protected.DELETE("/api/cron/:id", cronHandler.Delete)
	protected.POST("/api/cron/:id/run", cronHandler.Run)
	protected.GET("/api/cron/system", cronHandler.SystemList)
	protected.GET("/api/cron/logs", cronHandler.ViewLogs)

	fileHandler := &handlers.FileHandler{}
	protected.GET("/api/files/list", fileHandler.List)
	protected.GET("/api/files/search", fileHandler.Search)
	protected.GET("/api/files/size", fileHandler.DirectorySize)
	protected.POST("/api/files/upload", fileHandler.Upload)
	protected.POST("/api/files/upload/init", fileHandler.UploadInit)
	protected.POST("/api/files/upload/chunk", fileHandler.UploadChunk)
	protected.POST("/api/files/upload/complete", fileHandler.UploadComplete)
	protected.POST("/api/files/remote-import", fileHandler.RemoteImport)
	protected.GET("/api/files/remote-import/:id", fileHandler.RemoteImportStatus)
	protected.GET("/api/files/download", fileHandler.Download)
	protected.DELETE("/api/files/delete", fileHandler.Delete)
	protected.PUT("/api/files/rename", fileHandler.Rename)
	protected.GET("/api/files/permissions", fileHandler.Permissions)
	protected.POST("/api/files/batch-zip", fileHandler.BatchCompress)
	protected.POST("/api/files/move", fileHandler.Move)
	protected.POST("/api/files/copy", fileHandler.Copy)
	protected.POST("/api/files/zip", fileHandler.Compress)
	protected.POST("/api/files/unzip", fileHandler.Decompress)
	protected.POST("/api/files/mkdir", fileHandler.CreateDir)
	protected.POST("/api/files/fix-permissions", fileHandler.FixPermissions)

	wpPackageService, err := executor.SharedWPPackageService(cfg)
	if err != nil {
		log.Printf("WordPress package service disabled: code=%s", executor.ArchiveErrorCode(err))
	}
	settingsHandler := &handlers.SettingsHandler{WPPackageService: wpPackageService, ConfigPath: configPath}
	aiHandler := &handlers.AIHandler{}
	logAnalysisHandler := &handlers.LogAnalysisHandler{}
	protected.GET("/api/settings", settingsHandler.GetSettings)
	protected.PUT("/api/settings", settingsHandler.UpdateSettings)
	protected.POST("/api/settings/root-password", settingsHandler.UpdateRootPassword)
	protected.POST("/api/settings/reboot", settingsHandler.Reboot)
	protected.GET("/api/settings/logs", settingsHandler.GetOperationLogs)
	protected.GET("/api/settings/wp-package", settingsHandler.GetWPPackage)
	protected.POST("/api/settings/wp-package/upload", settingsHandler.UploadWPPackage)
	protected.POST("/api/settings/wp-package/download", settingsHandler.DownloadWPPackage)
	protected.DELETE("/api/settings/wp-package", settingsHandler.DeleteWPPackage)
	protected.GET("/api/settings/remote-backup", handlers.GetRemoteBackup)
	protected.PUT("/api/settings/remote-backup", handlers.SaveRemoteBackup)
	protected.POST("/api/settings/remote-backup/test", handlers.TestRemoteBackup)
	protected.GET("/api/settings/db-backup", settingsHandler.GetDBBackups)
	protected.POST("/api/settings/db-backup", settingsHandler.CreateDBBackup)
	protected.POST("/api/settings/db-backup/restore", settingsHandler.RestoreDBBackup)
	protected.GET("/api/settings/db-backup/restore-status", settingsHandler.GetDBRestoreStatus)
	protected.DELETE("/api/settings/db-backup", settingsHandler.DeleteDBBackup)
	protected.GET("/api/settings/db-backup/:filename/download", settingsHandler.DownloadDBBackup)
	protected.GET("/api/proxy/test", settingsHandler.TestProxy)
	protected.GET("/api/ai/settings", aiHandler.GetSettings)
	protected.PUT("/api/ai/settings", aiHandler.SaveSettings)
	protected.POST("/api/ai/test", aiHandler.Test)
	protected.POST("/api/websites/:id/ai/diagnose", aiHandler.Diagnose)
	protected.GET("/api/websites/:id/ai/alert-candidates", aiHandler.ListAlertCandidates)
	protected.GET("/api/websites/:id/ai/sessions", aiHandler.ListSessions)
	protected.GET("/api/websites/:id/ai/sessions/:session_id", aiHandler.GetSession)
	protected.GET("/api/websites/:id/ai/sessions/:session_id/messages", aiHandler.ListMessages)
	protected.POST("/api/websites/:id/ai/sessions/:session_id/messages", aiHandler.SendMessage)
	protected.POST("/api/log-analysis", logAnalysisHandler.Start)
	protected.GET("/api/log-analysis", logAnalysisHandler.List)
	protected.GET("/api/log-analysis/:id", logAnalysisHandler.Get)
	protected.GET("/api/log-analysis/:id/details", logAnalysisHandler.Details)
	protected.POST("/api/log-analysis/:id/diagnostic-session", logAnalysisHandler.CreateDiagnosticSession)

	extensionHandler := &handlers.ExtensionHandler{}
	protected.GET("/api/extensions", extensionHandler.List)
	protected.PUT("/api/extensions", extensionHandler.Save)
	protected.DELETE("/api/extensions/:id", extensionHandler.Delete)
	protected.POST("/api/extensions/reset", extensionHandler.Reset)

	protected.GET("/", func(c *gin.Context) {
		c.HTML(http.StatusOK, "dashboard.html", pageData(suffix, "dashboard", "dashboard_content", c))
	})
	protected.GET("/websites", func(c *gin.Context) {
		data := pageData(suffix, "websites", "websites_content", c)
		data["WPAdminEmail"] = executor.WPInstallDefaultEmail()
		data["WPInstallLanguages"] = executor.WPInstallLanguages
		c.HTML(http.StatusOK, "websites.html", data)
	})
	protected.GET("/wordpress-overview", func(c *gin.Context) {
		c.HTML(http.StatusOK, "wordpress_overview.html", pageData(suffix, "wordpress_overview", "wordpress_overview_content", c))
	})
	protected.GET("/websites/new", func(c *gin.Context) {
		data := pageData(suffix, "websites", "websites_new_content", c)
		data["WPAdminEmail"] = executor.WPInstallDefaultEmail()
		data["WPInstallLanguages"] = executor.WPInstallLanguages
		c.HTML(http.StatusOK, "website_new.html", data)
	})
	proxyPage := func(c *gin.Context) {
		data := pageData(suffix, "websites", "website_proxy_content", c)
		data["HTTPDefaultConflict"] = executor.NginxHTTPDefaultConflict()
		data["ProxyCapabilities"] = executor.ProxyCapabilitySummary()
		c.HTML(http.StatusOK, "website_proxy.html", data)
	}
	protected.GET("/websites/new/proxy", proxyPage)
	protected.GET("/websites/proxy/:id", proxyPage)
	protected.GET("/websites/new/backup", func(c *gin.Context) {
		c.HTML(http.StatusOK, "website_portable_import.html", pageData(suffix, "websites", "website_portable_import_content", c))
	})

	protected.GET("/websites/migration", func(c *gin.Context) {
		c.HTML(http.StatusOK, "site_migration.html", pageData(suffix, "websites", "site_migration_content", c))
	})
	protected.GET("/websites/:id", func(c *gin.Context) {
		c.HTML(http.StatusOK, "website_detail.html", pageData(suffix, "websites", "websites_detail_content", c))
	})
	protected.GET("/websites/:id/wordpress", func(c *gin.Context) {
		c.HTML(http.StatusOK, "wordpress_site_detail.html", pageData(suffix, "wordpress_overview", "wordpress_site_detail_content", c))
	})
	protected.GET("/databases", func(c *gin.Context) {
		c.HTML(http.StatusOK, "databases.html", pageData(suffix, "databases", "databases_content", c))
	})
	protected.GET("/databases/:id", func(c *gin.Context) {
		c.HTML(http.StatusOK, "database_detail.html", pageData(suffix, "databases", "database_detail_content", c))
	})
	protected.GET("/ai-diagnostics", func(c *gin.Context) {
		c.HTML(http.StatusOK, "ai_diagnostics.html", pageData(suffix, "ai-diagnostics", "ai_diagnostics_content", c))
	})
	protected.GET("/log-analysis", func(c *gin.Context) {
		c.HTML(http.StatusOK, "log_analysis.html", pageData(suffix, "log-analysis", "log_analysis_content", c))
	})
	protected.GET("/cron", func(c *gin.Context) {
		c.HTML(http.StatusOK, "cron.html", pageData(suffix, "cron", "cron_content", c))
	})
	protected.GET("/backups", func(c *gin.Context) {
		c.HTML(http.StatusOK, "backups.html", pageData(suffix, "backups", "backups_content", c))
	})
	protected.GET("/backups/remote-settings", func(c *gin.Context) {
		data := pageData(suffix, "backups", "remote_backup_settings_content", c)
		data["Title"] = i18n.T(i18n.LangFromRequest(c.Request), "backups.remote_settings")
		c.HTML(http.StatusOK, "remote_backup_settings.html", data)
	})
	protected.GET("/firewall", func(c *gin.Context) {
		c.HTML(http.StatusOK, "firewall.html", pageData(suffix, "firewall", "firewall_content", c))
	})
	protected.GET("/files", func(c *gin.Context) {
		c.HTML(http.StatusOK, "files.html", pageData(suffix, "files", "files_content", c))
	})
	protected.GET("/security", func(c *gin.Context) {
		c.HTML(http.StatusOK, "security.html", pageData(suffix, "security", "security_content", c))
	})
	protected.GET("/alert", func(c *gin.Context) {
		c.HTML(http.StatusOK, "alert.html", pageData(suffix, "alert", "alert_content", c))
	})
	protected.GET("/extensions", func(c *gin.Context) {
		c.HTML(http.StatusOK, "extension.html", pageData(suffix, "extensions", "extensions_content", c))
	})
	protected.GET("/settings", func(c *gin.Context) {
		c.HTML(http.StatusOK, "settings.html", pageData(suffix, "settings", "settings_content", c))
	})
	protected.GET("/help", func(c *gin.Context) {
		c.HTML(http.StatusOK, "help.html", pageData(suffix, "help", "help_content", c))
	})

	softwareHandler := &handlers.SoftwareHandler{}
	protected.GET("/software", func(c *gin.Context) {
		c.HTML(http.StatusOK, "software.html", pageData(suffix, "software", "software_content", c))
	})
	protected.GET("/api/software", softwareHandler.List)
	protected.GET("/api/software/php/custom-config", softwareHandler.GetPHPCustomConfig)
	protected.PUT("/api/software/php/custom-config", softwareHandler.SavePHPCustomConfig)
	protected.GET("/api/software/php/extensions", softwareHandler.ListPHPExtensions)
	protected.POST("/api/software/php/extensions/install", softwareHandler.InstallPHPExtension)
	protected.GET("/api/software/development-tools", softwareHandler.DevelopmentTools)
	protected.POST("/api/software/development-tools/install", softwareHandler.InstallDevelopmentTool)
	protected.GET("/api/software/recommend", softwareHandler.Recommend)
	protected.POST("/api/software/opcache/clear", softwareHandler.ClearOpcache)
	protected.GET("/api/software/guard", softwareHandler.GetGuardStatus)
	protected.POST("/api/software/guard/action", softwareHandler.GuardAction)
	protected.PUT("/api/software/config", softwareHandler.SaveConfig)
	protected.GET("/api/software/log", softwareHandler.ViewLog)
	protected.DELETE("/api/software/log", softwareHandler.ClearLog)
	updateHandler := &handlers.UpdateHandler{CurrentVersion: version, ConfigPath: configPath, Config: cfg}
	protected.GET("/api/update/check", updateHandler.Check)
	protected.GET("/api/update/status", updateHandler.Status)
	protected.POST("/api/update/do", updateHandler.Update)
	sysUpdateHandler := &handlers.SystemUpdateHandler{Config: cfg}
	protected.GET("/api/system/updates", sysUpdateHandler.Check)
	protected.POST("/api/system/updates/refresh", sysUpdateHandler.Refresh)
	protected.GET("/api/system/updates/status", sysUpdateHandler.Status)
	protected.GET("/api/system/updates/logs", sysUpdateHandler.Logs)
	protected.GET("/api/system/updates/logs/:id", sysUpdateHandler.Log)
	protected.POST("/api/system/updates/do", sysUpdateHandler.Update)
	protected.POST("/api/system/maintenance/retry", sysUpdateHandler.RetryMaintenance)

	tmpl := template.Must(template.New("").Funcs(i18n.FuncMap()).ParseFS(tmplFS, "templates/*.html"))
	r.SetHTMLTemplate(tmpl)

	return r
}

func newWPCoreUpdateHandler(db *sql.DB, backupDir string) *handlers.WPCoreUpdateHandler {
	handler := &handlers.WPCoreUpdateHandler{}
	service, err := executor.NewWPCoreUpdateService(db, backupDir)
	if err != nil {
		log.Println("WordPress 核心更新 API 未启用")
		return handler
	}
	handler.Service = service
	return handler
}

func newWPPluginUpdateHandler(db *sql.DB, backupDir string) *handlers.WPPluginUpdateHandler {
	handler := &handlers.WPPluginUpdateHandler{}
	service, err := executor.NewWPPluginUpdateService(db, backupDir)
	if err != nil {
		log.Println("WordPress 插件更新 API 未启用")
		return handler
	}
	handler.Service = service
	return handler
}

func newWPPluginBatchHandler(db *sql.DB, backupDir, wwwRoot string) *handlers.WPPluginBatchHandler {
	handler := &handlers.WPPluginBatchHandler{}
	service, err := executor.NewWPPluginBatchService(db, backupDir, wwwRoot)
	if err != nil {
		log.Println("WordPress 插件批量更新 API 未启用")
		return handler
	}
	handler.Service = service
	return handler
}

func newWPThemeUpdateHandler(db *sql.DB, backupDir string) *handlers.WPThemeUpdateHandler {
	handler := &handlers.WPThemeUpdateHandler{}
	service, err := executor.NewWPThemeUpdateService(db, backupDir)
	if err != nil {
		log.Println("WordPress 主题更新 API 未启用")
		return handler
	}
	handler.Service = service
	return handler
}

var pageTitleKeys = map[string]string{
	"dashboard":          "nav.dashboard",
	"websites":           "nav.websites",
	"wordpress_overview": "nav.wordpress_overview",
	"databases":          "nav.databases",
	"ai-diagnostics":     "nav.ai_diagnostics",
	"log-analysis":       "nav.log_analysis",
	"cron":               "nav.cron",
	"backups":            "nav.backups",
	"firewall":           "nav.firewall",
	"security":           "nav.security",
	"files":              "nav.files",
	"software":           "nav.software",
	"alert":              "nav.alert",
	"extensions":         "nav.extensions",
	"settings":           "nav.settings",
	"help":               "nav.help",
}

func pageData(suffix string, active string, contentTpl string, c *gin.Context) gin.H {
	i18n.MaybeSetLanguageCookie(c.Writer, c.Request)
	lang := i18n.LangFromRequest(c.Request)
	csrfToken := middleware.GetCSRFToken(c)
	title := i18n.T(lang, pageTitleKeys[active])
	return gin.H{
		"Title":           title,
		"PanelTitle":      handlers.GetPanelTitle(),
		"PanelVersion":    panelVersion,
		"AssetVersion":    panelVersion,
		"ContentTemplate": contentTpl,
		"RandomSuffix":    suffix,
		"Active":          active,
		"AssetPrefix":     "/" + suffix + "/assets",
		"CSRFToken":       csrfToken,
		"Lang":            lang,
		"MessagesJSON":    i18n.MessagesJSON(lang, i18nKeys),
	}
}
