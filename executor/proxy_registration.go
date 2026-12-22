package executor

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/naibabiji/wp-panel/database"
)

const registrationSocket = "/run/wp-panel-app.sock"

type ProxyRegistration struct {
	ID       string       `json:"id"`
	UID      uint32       `json:"uid"`
	Revision int64        `json:"revision"`
	Preview  ProxyPreview `json:"preview"`
	Updated  time.Time    `json:"updated_at"`
}

func ProxyRegistrations() ([]ProxyRegistration, error) {
	rows, err := database.GetDB().Query("SELECT id,peer_uid,revision,manifest_json,updated_at FROM app_registrations WHERE withdrawn_at IS NULL ORDER BY updated_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ProxyRegistration{}
	for rows.Next() {
		var r ProxyRegistration
		var raw []byte
		if err = rows.Scan(&r.ID, &r.UID, &r.Revision, &raw, &r.Updated); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &r.Preview); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// RemoveProxyRegistration deletes only the candidate the administrator saw.
// A fresh registration after removal receives a new ID.
func RemoveProxyRegistration(id string, revision int64) (bool, error) {
	registrationMu.Lock()
	defer registrationMu.Unlock()
	defer afterRegistrationRemoval(id)()
	res, err := database.GetDB().Exec("DELETE FROM app_registrations WHERE id=? AND revision=? AND withdrawn_at IS NULL", id, revision)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

type registrationResult struct {
	Success  bool   `json:"success"`
	Code     string `json:"code,omitempty"`
	ID       string `json:"id,omitempty"`
	Revision int64  `json:"revision,omitempty"`
}

var registrationMu sync.Mutex

func registerApp(uid uint32, action string, raw []byte) registrationResult {
	fail := func(code string) registrationResult { return registrationResult{Code: code} }
	if len(raw) > appLimit {
		return fail("INVALID_MANIFEST")
	}
	registrationMu.Lock()
	defer registrationMu.Unlock()
	db := database.GetDB()
	if db == nil {
		return fail("PANEL_UNAVAILABLE")
	}
	r := registrationResult{Success: true}
	if action == "unregister" {
		var in struct {
			App      string `json:"app_id"`
			Instance string `json:"instance_id"`
			Revision int64  `json:"revision"`
		}
		if DecodeProxyJSON(raw, &in) != nil || in.Revision < 1 {
			return fail("INVALID_MANIFEST")
		}
		var regID string
		if db.QueryRow("SELECT id FROM app_registrations WHERE peer_uid=? AND app_id=? AND instance_id=? AND revision=?", uid, in.App, in.Instance, in.Revision).Scan(&regID) != nil {
			return fail("REGISTRATION_CONFLICT")
		}
		defer afterRegistrationRemoval(regID)()
		err := db.QueryRow(`UPDATE app_registrations SET manifest_json='{}', withdrawn_at=coalesce(withdrawn_at,CURRENT_TIMESTAMP)
 WHERE peer_uid=? AND app_id=? AND instance_id=? AND revision=? RETURNING id,revision`, uid, in.App, in.Instance, in.Revision).Scan(&r.ID, &r.Revision)
		if err != nil {
			return fail("REGISTRATION_CONFLICT")
		}
		return r
	}
	if action != "register" {
		return fail("INVALID_MANIFEST")
	}
	preview, err := ParseProxyManifest(raw)
	if err != nil {
		if err.Error() == "UNSUPPORTED_VERSION" {
			return fail(err.Error())
		}
		return fail("INVALID_MANIFEST")
	}
	a := preview.Config.Application
	if a.Instance == "" {
		return fail("INVALID_MANIFEST")
	}
	data, err := json.Marshal(preview)
	if err != nil {
		return fail("INVALID_MANIFEST")
	}
	// A withdrawn row retains only the receipt for idempotent unregister.
	// Reclaim it when space is needed. Reactivation consumes an active slot.
	var rows, total, owned, existing int
	if err = db.QueryRow(`SELECT count(*), count(*) FILTER (WHERE withdrawn_at IS NULL),
 count(*) FILTER (WHERE withdrawn_at IS NULL AND peer_uid=?),
 count(*) FILTER (WHERE withdrawn_at IS NULL AND peer_uid=? AND app_id=? AND instance_id=?)
 FROM app_registrations`, uid, uid, a.ID, a.Instance).Scan(&rows, &total, &owned, &existing); err != nil {
		return fail("PANEL_UNAVAILABLE")
	}
	const maxRegistrations = 512
	if existing == 0 {
		if total >= maxRegistrations || owned >= 128 {
			return fail("REGISTRATION_LIMIT")
		}
		if rows >= maxRegistrations {
			if _, err = db.Exec(`DELETE FROM app_registrations WHERE id=(
 SELECT id FROM app_registrations WHERE withdrawn_at IS NOT NULL ORDER BY withdrawn_at,rowid LIMIT 1)`); err != nil {
				return fail("PANEL_UNAVAILABLE")
			}
		}
	}
	// Seed new revisions with a JS-safe nonce. A recycled receipt must not
	// allow an old unregister request to match a fresh registration.
	err = db.QueryRow(`INSERT INTO app_registrations(id,peer_uid,app_id,instance_id,manifest_json,revision)
 VALUES(?,?,?,?,?,1+(random() & 4503599627370495)) ON CONFLICT(peer_uid,app_id,instance_id) DO UPDATE SET
 revision=revision+(manifest_json<>excluded.manifest_json OR withdrawn_at IS NOT NULL),
 manifest_json=excluded.manifest_json,updated_at=CURRENT_TIMESTAMP,withdrawn_at=NULL
 RETURNING id,revision`, "reg-"+uuid.NewString(), uid, a.ID, a.Instance, string(data)).Scan(&r.ID, &r.Revision)
	if err != nil {
		return fail("PANEL_UNAVAILABLE")
	}
	return r
}

// The only local interface available to installers. It does not expose the
// panel API, site state or a privileged client credential.
func startRegistration(path string) (net.Listener, error) {
	if st, err := os.Lstat(path); err == nil {
		if st.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("registration path occupied")
		}
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err == nil {
			conn.Close()
			return nil, errors.New("registration already running")
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, err
		}
		if err = os.Remove(path); err != nil {
			return nil, err
		}
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(path, 0666); err != nil {
		ln.Close()
		return nil, err
	}
	slots := make(chan struct{}, 4)
	go func() {
		for {
			c, err := ln.AcceptUnix()
			if err != nil {
				return
			}
			select {
			case slots <- struct{}{}:
				go func() {
					defer func() { c.Close(); <-slots }()
					c.SetDeadline(time.Now().Add(3 * time.Second))
					uid, err := registrationUID(c)
					if err != nil {
						return
					}
					data, err := io.ReadAll(io.LimitReader(c, appLimit+2))
					if err != nil || len(data) < 2 {
						return
					}
					action := map[byte]string{1: "register", 2: "unregister"}[data[0]]
					_ = json.NewEncoder(c).Encode(registerApp(uid, action, data[1:]))
				}()
			default:
				c.Close()
			}
		}
	}()
	return ln, nil
}

func StartRegistration() (net.Listener, error) { return startRegistration(registrationSocket) }

func RegistrationCLI(args []string) int {
	r := registrationResult{Code: "PANEL_UNAVAILABLE"}
	defer func() { _ = json.NewEncoder(os.Stdout).Encode(r) }()
	if len(args) != 2 || args[1] != "--stdin" || (args[0] != "register" && args[0] != "unregister") {
		r.Code = "INVALID_ARGUMENT"
		return 2
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, appLimit+1))
	if err != nil || len(raw) > appLimit {
		r.Code = "INVALID_MANIFEST"
		return 2
	}
	c, err := net.DialTimeout("unix", registrationSocket, time.Second)
	if err != nil {
		return 1
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	op := byte(1)
	if args[0] == "unregister" {
		op = 2
	}
	if _, err = c.Write(append([]byte{op}, raw...)); err != nil {
		return 1
	}
	if c.(*net.UnixConn).CloseWrite() != nil {
		return 1
	}
	var reply registrationResult
	if json.NewDecoder(io.LimitReader(c, 2048)).Decode(&reply) != nil {
		return 1
	}
	r = reply
	if !r.Success {
		return 1
	}
	return 0
}
