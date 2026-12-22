package executor

import (
	"net"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/naibabiji/wp-panel/config"
)

func TestFPMQueueSnapshot(t *testing.T) {
	const sample = `u_str LISTEN 56156 65535 /run/php/example.sock 248 * 0
u_str LISTEN 0 65535 /run/php/idle.sock 100 * 0
u_str LISTEN 99 65535 /run/php/low.sock 5 * 0
u_str LISTEN 8 10 /run/php/small.sock 9 * 0
u_str LISTEN 11 10 /run/php/over.sock 9 * 0
u_str LISTEN x 65535 /run/php/invalid.sock 123 * 0
u_str LISTEN 1 0 /run/php/empty.sock 123 * 0
u_str ESTAB 0 0 /run/php/example.sock 121 * 0
u_dgr LISTEN 8 10 /run/php/ignored.sock 122 * 0`
	cfg := new(config.Config)
	cfg.Paths.PHPFPMSock = "/run/php"
	queues := parseFPMQueues(sample)
	if len(queues) != 5 {
		t.Fatal(queues)
	}
	q := queues[phpSocketPath(cfg, "/etc/php/pool.d/example.conf", "renamed.example")]
	if !q.Available || !q.Congested || q.Pending != 56156 || q.Capacity != 65535 {
		t.Fatal(q)
	}
	if queues["/run/php/missing.sock"].Available || !queues["/run/php/idle.sock"].Available || queues["/run/php/low.sock"].Congested || !queues["/run/php/small.sock"].Congested || !queues["/run/php/over.sock"].Congested {
		t.Fatal(queues)
	}
}

func TestFPMQueueSustainedAndRecovery(t *testing.T) {
	var state fpmQueueStreak
	now := time.Unix(100000, 0)
	busy := FPMQueue{Available: true, Congested: true}
	idle := FPMQueue{Available: true}
	for i, q := range []FPMQueue{busy, {}, busy, busy, busy, busy, {}, idle, idle} {
		fire, recovery := state.observe(q, now.Add(time.Duration(i)*time.Minute))
		if fire || recovery {
			state.firing = fire
		}
		if fire != (i == 4) || recovery != (i == 7) {
			t.Fatalf("sample %d fire=%v recovery=%v", i, fire, recovery)
		}
	}
}

func TestFPMQueuePanelEvents(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "retry"}[fail], func(t *testing.T) {
			db := openAlertTestDB(t)
			old := config.AppConfig
			t.Cleanup(func() { config.AppConfig = old })
			config.AppConfig = new(config.Config)
			config.AppConfig.Paths.PHPFPMSock = "/run/php"
			mustExec(t, db, `CREATE TABLE websites(id INTEGER,domain TEXT,php_pool_path TEXT,status TEXT);
 INSERT INTO websites VALUES(1,'one.example','one.conf','active'),(2,'two.example','two.conf','active'),(3,'off.example','off.conf','paused');
 CREATE TABLE alert_log(id INTEGER PRIMARY KEY,alert_type TEXT,level TEXT,message TEXT,resolved INTEGER,created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`)
			m := new(alertManager)
			q := parseFPMQueues("u_str LISTEN 56156 65535 /run/php/one.sock 248 * 0\nu_str LISTEN 200 300 /run/php/off.sock 248 * 0")
			reject := func() {
				mustExec(t, db, "CREATE TRIGGER reject_alert BEFORE INSERT ON alert_log BEGIN SELECT RAISE(ABORT,'test'); END")
			}
			if fail {
				reject()
			}
			for i := 0; i < 5; i++ {
				if fail && i == 4 {
					if m.fpmQueues[1].firing || m.fpmQueues[1].pending == "" {
						t.Fatal("failed alert acknowledged")
					}
					mustExec(t, db, "DROP TRIGGER reject_alert")
				}
				m.checkFPMQueues(q, time.Unix(int64(i*60), 0))
			}
			m.checkFPMQueues(nil, time.Unix(300, 0))
			q["/run/php/one.sock"] = FPMQueue{Available: true, Capacity: 65535}
			if fail {
				reject()
			}
			m.checkFPMQueues(q, time.Unix(360, 0))
			if fail {
				if !m.fpmQueues[1].firing {
					t.Fatal("failed recovery acknowledged")
				}
				mustExec(t, db, "DROP TRIGGER reject_alert")
			}
			m.checkFPMQueues(q, time.Unix(420, 0))
			var levels string
			if err := db.QueryRow("SELECT group_concat(level) FROM (SELECT level FROM alert_log ORDER BY id)").Scan(&levels); err != nil || levels != "critical,info" {
				t.Fatalf("levels=%s err=%v", levels, err)
			}
			var n int
			if err := db.QueryRow("SELECT count(*) FROM alert_log WHERE alert_type='alert_fpm_queue' AND message LIKE 'one.example%'").Scan(&n); err != nil || n != 2 {
				t.Fatalf("events=%d err=%v", n, err)
			}
		})
	}
}

func TestFPMQueueRealUnixListener(t *testing.T) {
	if _, err := exec.LookPath("ss"); err != nil {
		t.Skip("ss unavailable")
	}
	path := filepath.Join(t.TempDir(), "pool.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("unix listener unavailable: %v", err)
	}
	defer ln.Close()
	c, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	queues := readFPMQueues(t.Context())
	if queues == nil {
		t.Skip("socket statistics unavailable")
	}
	if got := queues[path]; !got.Available || got.Pending != 1 || got.Capacity < 1 {
		t.Fatalf("snapshot: %+v", got)
	}
}
