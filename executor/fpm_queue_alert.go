package executor

import (
	"context"
	"fmt"
	"time"

	"github.com/naibabiji/wp-panel/config"
	"github.com/naibabiji/wp-panel/database"
)

// The alert loop owns this map. One socket dump serves every active site.
func (m *alertManager) checkFPMQueues(queues map[string]FPMQueue, now time.Time) {
	db, cfg := database.GetDB(), config.AppConfig
	if db == nil || cfg == nil || cfg.Paths.PHPFPMSock == "" {
		return
	}
	rows, err := db.Query("SELECT id,domain,php_pool_path FROM websites WHERE status='active'")
	if err != nil {
		return
	}
	defer rows.Close()
	type sample struct {
		id     int
		domain string
		queue  FPMQueue
	}
	var samples []sample
	for rows.Next() {
		var s sample
		var path string
		if rows.Scan(&s.id, &s.domain, &path) != nil {
			return
		}
		s.queue = queues[phpSocketPath(cfg, path, s.domain)]
		samples = append(samples, s)
	}
	if rows.Err() != nil {
		return
	}

	// Finish reading before writing to the same SQLite database.
	next := make(map[int]fpmQueueStreak)
	for _, sample := range samples {
		state := m.fpmQueues[sample.id]
		if state.pending != "" {
			if !state.commitEvent(state.pending) {
				next[sample.id] = state
				continue
			}
		}
		q := sample.queue
		fire, recovered := state.observe(q, now)
		if fire {
			state.commitEvent(fmt.Sprintf("%s PHP-FPM 队列持续积压，等待连接 %d / %d。请先检查异常流量，再到网站详情查看队列变化。", sample.domain, q.Pending, q.Capacity))
		} else if recovered {
			state.commitEvent(fmt.Sprintf("%s PHP-FPM 队列已回落至告警阈值以下，等待连接 %d / %d。", sample.domain, q.Pending, q.Capacity))
		}
		if state.count > 0 || state.firing || state.pending != "" {
			next[sample.id] = state
		}
	}
	m.fpmQueues = next
}

// A pending event always transitions away from the last committed state.
func (s *fpmQueueStreak) commitEvent(message string) bool {
	level := "critical"
	if s.firing {
		level = "info"
	}
	if !logAlertEvent("alert_fpm_queue", level, message, "") {
		s.pending = message
		return false
	}
	s.pending = ""
	s.firing = !s.firing
	return true
}

func (m *alertManager) sampleFPMQueues() {
	m.checkFPMQueues(readFPMQueues(context.Background()), time.Now())
}
