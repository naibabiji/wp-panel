package database

// Proxy entries own only the public endpoint. Never cascade from websites or
// create placeholder system users, document roots or PHP/database resources.
var proxySchemaStatements = []string{
	appRegistrationSchema,
	`CREATE TABLE IF NOT EXISTS proxy_sites (
    id TEXT PRIMARY KEY NOT NULL CHECK(id GLOB 'proxy-*' AND length(id)>6),
    note TEXT NOT NULL DEFAULT '',
    expires_at DATETIME,
    state TEXT NOT NULL DEFAULT 'paused' CHECK(state IN ('active','paused','deleting')),
    revision INTEGER NOT NULL DEFAULT 1 CHECK(revision>0),
    config_json TEXT NOT NULL CHECK(json_valid(config_json) AND json_type(config_json)='object'),
    previous_routes_json TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(previous_routes_json) AND json_type(previous_routes_json)='array'),
    cert_directory TEXT NOT NULL DEFAULT '',
    ssl_source TEXT NOT NULL DEFAULT '',
    ssl_expiry DATETIME,
    ssl_error TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
 )`,
	`CREATE TABLE IF NOT EXISTS proxy_names (
    name TEXT PRIMARY KEY NOT NULL COLLATE NOCASE CHECK(length(name)>0 AND name=lower(trim(name)) COLLATE BINARY),
    site_id TEXT NOT NULL REFERENCES proxy_sites(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK(role IN ('primary','alias'))
 )`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ux_proxy_names_primary ON proxy_names(site_id) WHERE role='primary'`,
	`CREATE INDEX IF NOT EXISTS idx_proxy_names_site ON proxy_names(site_id)`,

	// SQLite serializes the final ownership checks with writes across processes.
	// Early checks in the executors avoid provisioning resources before a conflict.
	`CREATE TRIGGER IF NOT EXISTS proxy_name_claim BEFORE INSERT ON proxy_names
 WHEN EXISTS (SELECT 1 FROM websites WHERE lower(trim(domain))=NEW.name
 OR instr(char(10)||lower(replace(replace(coalesce(aliases,''),' ',''),char(13),''))||char(10),char(10)||NEW.name||char(10))>0)
 OR EXISTS (SELECT 1 FROM site_migration_locks l JOIN site_migration_sites s ON s.id=l.migration_site_id
 WHERE l.status='active' AND (l.domain=NEW.name OR EXISTS
 (SELECT 1 FROM json_each(s.settings_snapshot,'$.source_aliases') WHERE value=NEW.name)))
 BEGIN SELECT RAISE(ABORT,'domain_conflict'); END`,
	`CREATE TRIGGER IF NOT EXISTS proxy_name_immutable BEFORE UPDATE ON proxy_names
 BEGIN SELECT RAISE(ABORT,'replace proxy names in a transaction'); END`,
	`CREATE TRIGGER IF NOT EXISTS website_proxy_create BEFORE INSERT ON websites ` + websiteProxyConflict,
	`CREATE TRIGGER IF NOT EXISTS website_proxy_rename BEFORE UPDATE OF domain,aliases ON websites ` + websiteProxyConflict,
	`CREATE TRIGGER IF NOT EXISTS migration_proxy_claim BEFORE INSERT ON site_migration_locks ` + migrationProxyConflict,
	`CREATE TRIGGER IF NOT EXISTS migration_proxy_reclaim BEFORE UPDATE OF domain,status ON site_migration_locks ` + migrationProxyConflict,
}

const websiteProxyConflict = `WHEN EXISTS (SELECT 1 FROM proxy_names WHERE name=trim(NEW.domain)
 OR instr(char(10)||lower(replace(replace(coalesce(NEW.aliases,''),' ',''),char(13),''))||char(10),char(10)||name||char(10))>0)
 BEGIN SELECT RAISE(ABORT,'domain_conflict'); END`

const migrationProxyConflict = `WHEN NEW.status='active' AND EXISTS
 (SELECT 1 FROM proxy_names WHERE name=NEW.domain OR name IN
 (SELECT j.value FROM site_migration_sites s,json_each(s.settings_snapshot,'$.source_aliases') j
 WHERE s.id=NEW.migration_site_id))
 BEGIN SELECT RAISE(ABORT,'domain_conflict'); END`

const appRegistrationSchema = `CREATE TABLE IF NOT EXISTS app_registrations (
 id TEXT PRIMARY KEY NOT NULL,
 peer_uid INTEGER NOT NULL,
 app_id TEXT NOT NULL,
 instance_id TEXT NOT NULL,
 revision INTEGER NOT NULL DEFAULT 1,
 manifest_json TEXT NOT NULL,
 updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 withdrawn_at DATETIME,
 UNIQUE(peer_uid,app_id,instance_id)
)`

// A grant identifies a local approval. The database alone cannot supply a script.
var appBindingSchema = []string{
	`CREATE TABLE IF NOT EXISTS app_bindings (
 site_id TEXT PRIMARY KEY REFERENCES proxy_sites(id) ON DELETE CASCADE,
 approval TEXT NOT NULL UNIQUE,
 registration_id TEXT NOT NULL DEFAULT '',
 approved_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
)`,
	`CREATE TRIGGER IF NOT EXISTS app_target_changed AFTER UPDATE OF config_json,state ON proxy_sites
 WHEN NEW.state='deleting'
 OR json_extract(OLD.config_json,'$.routes') IS NOT json_extract(NEW.config_json,'$.routes')
 OR json_extract(OLD.config_json,'$.application.id') IS NOT json_extract(NEW.config_json,'$.application.id')
 OR json_extract(OLD.config_json,'$.application.instance_id') IS NOT json_extract(NEW.config_json,'$.application.instance_id')
 BEGIN DELETE FROM app_bindings WHERE site_id=NEW.id; END`,
	`CREATE TRIGGER IF NOT EXISTS app_withdraw AFTER UPDATE OF withdrawn_at ON app_registrations
 WHEN NEW.withdrawn_at IS NOT NULL
 BEGIN DELETE FROM app_bindings WHERE registration_id=NEW.id; END`,
	`CREATE TRIGGER IF NOT EXISTS app_removed AFTER DELETE ON app_registrations
 BEGIN DELETE FROM app_bindings WHERE registration_id=OLD.id; END`,
}
