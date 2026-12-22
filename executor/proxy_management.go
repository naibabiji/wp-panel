package executor

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
)

var errAppRecheck = errors.New("recheck")
var errAppRuntime = errors.New("runtime")
var errAppUnsafe = errors.New("unsafe")
var errAppBusy = errors.New("busy")
var errAppChanged = errors.New("changed")

type AppRequest struct {
	Revision     int64           `json:"revision"`
	Approval     string          `json:"approval"`
	Action       string          `json:"action"`
	Proposal     *managementHint `json:"proposal,omitempty"`
	Registration string          `json:"registration,omitempty"`
}
type appGrant struct {
	Site, Approval string
	Spec           managementHint
	Identity       appIdentity
}
type appJob struct {
	ID     string    `json:"id"`
	Action string    `json:"action"`
	Result string    `json:"result"`
	At     time.Time `json:"at"`
}
type AppControl struct {
	Approval string          `json:"approval"`
	Spec     *managementHint `json:"spec,omitempty"`
	Domains  []string        `json:"domains"`
	Last     *appJob         `json:"last,omitempty"`
}

var jobs = struct {
	sync.Mutex
	last map[string]appJob
}{last: make(map[string]appJob)}

func currentApproval(id string) (string, error) {
	var a string
	e := database.GetDB().QueryRow("SELECT approval FROM app_bindings WHERE site_id=?", id).Scan(&a)
	if errors.Is(e, sql.ErrNoRows) {
		return "", nil
	}
	return a, e
}
func grantFile(id string) (string, error) {
	if u, e := uuid.Parse(id); e != nil || u.String() != id {
		return "", errAppUnsafe
	}
	return operationLockPath("app-approval-" + id + ".json")
}

// SQL triggers invalidate grants in the transaction changing their target.
// Remove only the matching local copy, never a subsequent approval.
func forgetDetachedGrant(id, approval string) {
	if approval == "" {
		return
	}
	if a, e := currentApproval(id); e == nil && a != approval {
		if path, e := grantFile(approval); e == nil {
			os.Remove(path)
		}
	}
}
func afterRegistrationRemoval(reg string) func() {
	rows, e := database.GetDB().Query("SELECT site_id,approval FROM app_bindings WHERE registration_id=?", reg)
	if e != nil {
		return func() {}
	}
	defer rows.Close()
	grants := map[string]string{}
	for rows.Next() {
		var s, a string
		if rows.Scan(&s, &a) == nil {
			grants[s] = a
		}
	}
	return func() {
		for s, a := range grants {
			forgetDetachedGrant(s, a)
		}
	}
}

func readGrant(id, approval string) (appGrant, error) {
	var g appGrant
	path, e := grantFile(approval)
	if e != nil {
		return g, errAppChanged
	}
	raw, e := os.ReadFile(path)
	if e != nil || json.Unmarshal(raw, &g) != nil || g.Site != id || g.Approval != approval {
		return appGrant{}, errAppChanged
	}
	return g, nil
}
func sameAppControl(a, b managementHint) bool {
	if a.Directory != "" {
		return a.Directory == b.Directory
	}
	return a.mode() == b.mode() && a.Unit == b.Unit && (a.mode() != "pm2" || a.User == b.User)
}
func AppControls(id string) (AppControl, error) {
	var c AppControl
	s, e := GetProxySite(id)
	if e != nil {
		return c, e
	}
	sites, e := ListProxySites()
	if e != nil {
		return c, e
	}
	c.Domains = append(s.names(), RelatedProxyDomains(sites, s.Config, id)...)
	c.Approval, e = currentApproval(id)
	if e != nil || c.Approval == "" {
		return c, e
	}
	if g, err := readGrant(id, c.Approval); err == nil {
		c.Spec = &g.Spec
		for _, other := range sites {
			if other.ID == id || slices.Contains(c.Domains, other.Primary) {
				continue
			}
			if a, _ := currentApproval(other.ID); a != "" {
				if o, err := readGrant(other.ID, a); err == nil && sameAppControl(o.Spec, g.Spec) {
					c.Domains = append(c.Domains, other.names()...)
				}
			}
		}
	}
	jobs.Lock()
	defer jobs.Unlock()
	if j, ok := jobs.last[c.Approval]; ok {
		c.Last = &j
	}
	return c, nil
}

func matchingCandidate(s ProxySite, r AppRequest, m managementHint, uid uint32) bool {
	if r.Registration == "" {
		return true
	}
	list, e := ProxyRegistrations()
	if e != nil {
		return false
	}
	return slices.ContainsFunc(list, func(x ProxyRegistration) bool {
		a, b := x.Preview.Config.Application, s.Config.Application
		if x.ID != r.Registration || x.Preview.Proposal == nil || a == nil || b == nil || x.UID != 0 && x.UID != uid {
			return false
		}
		proposal := *x.Preview.Proposal
		proposal.User = m.User
		// The editor omits arguments for programs that take none.
		if len(proposal.Arguments) == 0 && len(m.Arguments) == 0 {
			proposal.Arguments = m.Arguments
		}
		return a.ID == b.ID && a.Instance == b.Instance && slices.Equal(x.Preview.Config.Routes, s.Config.Routes) && reflect.DeepEqual(proposal, m)
	})
}
func approveApp(s ProxySite, r AppRequest) error {
	if r.Proposal == nil || r.Approval != "" {
		return errAppChanged
	}
	m := *r.Proposal
	if !m.valid() || m.User == "" {
		return errAppUnsafe
	}
	// Validate the source before any target lookup and again under the registration
	// lock at commit. Never hold the registration lock during an external query.
	if r.Registration != "" {
		uid, e := approvalUID(m.User)
		if e != nil || !matchingCandidate(s, r, m, uid) {
			return errAppChanged
		}
	}
	p, e := inspectApp(m)
	if e != nil {
		return e
	}
	defer p.close()
	registrationMu.Lock()
	defer registrationMu.Unlock()
	if !matchingCandidate(s, r, m, p.identity.UID) {
		return errAppChanged
	}
	g := appGrant{s.ID, uuid.NewString(), m, p.identity}
	path, e := grantFile(g.Approval)
	if e != nil {
		return errAppUnsafe
	}
	raw, e := json.Marshal(g)
	if e != nil {
		return errAppUnsafe
	}
	tmp, e := os.CreateTemp(config.AppConfig.Panel.DataDir, ".approval-*")
	if e != nil {
		return errAppUnsafe
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(raw)
	if tmp.Close() != nil || e != nil || os.Rename(tmp.Name(), path) != nil {
		return errAppUnsafe
	}
	if _, e = database.GetDB().Exec("INSERT INTO app_bindings(site_id,approval,registration_id) VALUES(?,?,?)", s.ID, g.Approval, r.Registration); e != nil {
		os.Remove(path)
		return errAppChanged
	}
	RecordOperationLog("app_approve", s.ID, "success", g.Approval)
	return nil
}

// Only the approval operation accepts a program. Other requests select an
// action by name and pin both the current site and approval revisions.
func ManageApp(id string, r AppRequest) (*appJob, error) {
	gate, e := acquireMaintenanceLifecycleFile(config.AppConfig)
	if e != nil {
		return nil, errAppBusy
	}
	defer gate.Close()
	lock, e := lockProxySite(id)
	if e != nil {
		return nil, errAppBusy
	}
	defer lock.Close()
	s, e := GetProxySite(id)
	if e != nil || s.State == "deleting" || s.Revision != r.Revision {
		return nil, errAppChanged
	}
	a, e := currentApproval(id)
	if e != nil || a != r.Approval {
		return nil, errAppChanged
	}
	if r.Action == "approve" {
		return nil, approveApp(s, r)
	}
	if r.Proposal != nil || r.Registration != "" || a == "" {
		return nil, errAppChanged
	}
	if r.Action == "revoke" {
		if _, e = database.GetDB().Exec("DELETE FROM app_bindings WHERE site_id=? AND approval=?", id, a); e != nil {
			return nil, errAppChanged
		}
		if path, e := grantFile(a); e == nil {
			os.Remove(path)
		}
		RecordOperationLog("app_revoke", id, "success", a)
		return nil, nil
	}
	g, e := readGrant(id, a)
	if e != nil || len(g.Spec.Actions[r.Action]) == 0 {
		return nil, errAppChanged
	}
	path, e := operationLockPath("app-control.lock")
	if e != nil {
		return nil, errAppUnsafe
	}
	slot, ok := tryOperationFileLock(path)
	if !ok {
		return nil, errAppBusy
	}
	p, e := inspectApp(g.Spec)
	if e != nil || !reflect.DeepEqual(p.identity, g.Identity) {
		if p != nil {
			p.close()
		}
		slot.Close()
		if e == nil {
			e = errAppUnsafe
			if g.Spec.Directory == "" {
				e = errAppRecheck
			}
		}
		RecordOperationLog("app_"+r.Action, id, "failed", e.Error())
		return nil, e
	}
	j := appJob{uuid.NewString(), r.Action, "pending", time.Now().UTC()}
	jobs.Lock()
	if len(jobs.last) >= 512 {
		clear(jobs.last)
	}
	jobs.last[a] = j
	jobs.Unlock()
	RecordOperationLog("app_"+j.Action, id, "started", a+" "+j.ID)
	go runApprovedApp(slot, p, g, j)
	return &j, nil
}
func runApprovedApp(slot *os.File, p *appProgram, g appGrant, j appJob) {
	defer slot.Close()
	defer p.close()
	j.Result = "changed"
	if a, e := currentApproval(g.Site); e == nil && a == g.Approval {
		limit := map[string]time.Duration{"status": 15, "stop": 120, "start": 300, "restart": 300}[j.Action] * time.Second
		j.Result = p.run(g.Spec, j.Action, limit)
	}
	status := "success"
	if !slices.Contains([]string{"running", "stopped", "degraded", "completed"}, j.Result) {
		status = "failed"
	}
	RecordOperationLog("app_"+j.Action, g.Site, status, g.Approval+" "+j.ID+" "+j.Result)
	jobs.Lock()
	jobs.last[g.Approval] = j
	jobs.Unlock()
}
