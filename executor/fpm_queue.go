package executor

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/naibabiji/wp-panel/config"
)

// FPMQueue reports pending accepts, not active requests or unique visitors.
type FPMQueue struct {
	Available bool `json:"available"`
	Pending   int  `json:"pending"`
	Capacity  int  `json:"capacity"`
	Congested bool `json:"congested"`
	Workers   *int `json:"workers"`
}

func parseFPMQueues(output string) map[string]FPMQueue {
	queues := make(map[string]FPMQueue)
	for line := range strings.SplitSeq(output, "\n") {
		f := strings.Fields(line)
		if len(f) != 8 || f[0] != "u_str" || f[1] != "LISTEN" || !strings.HasSuffix(f[4], ".sock") {
			continue
		}
		pending, e1 := strconv.Atoi(f[2])
		capacity, e2 := strconv.Atoi(f[3])
		if e1 != nil || e2 != nil || pending < 0 || capacity <= 0 {
			continue
		}
		// A very large kernel backlog can hide thousands of pending accepts.
		queues[f[4]] = FPMQueue{Available: true, Pending: pending, Capacity: capacity, Congested: pending >= 100 || float64(pending) >= 0.8*float64(capacity)}
	}
	return queues
}

func readFPMQueues(ctx context.Context) map[string]FPMQueue {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ss", "-H", "-xln").Output()
	if err != nil {
		return nil
	}
	return parseFPMQueues(string(out))
}

func SiteFPMQueue(ctx context.Context, poolPath, domain, user string) FPMQueue {
	cfg := config.AppConfig
	if cfg == nil || cfg.Paths.PHPFPMSock == "" {
		return FPMQueue{}
	}
	q := readFPMQueues(ctx)[phpSocketPath(cfg, poolPath, domain)]
	if !q.Available || !aiDevelopmentUserPattern.MatchString(user) {
		return q
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	// Only count pool workers, excluding SSH, WP-CLI and the FPM master.
	out, err := exec.CommandContext(ctx, "ps", "-u", user, "-ww", "-o", "comm=,args=").Output()
	if err == nil {
		n := 0
		for line := range strings.SplitSeq(string(out), "\n") {
			comm, args, _ := strings.Cut(strings.TrimSpace(line), " ")
			if strings.HasPrefix(comm, "php-fpm") && strings.TrimSpace(args) == "php-fpm: pool "+phpPoolName(poolPath, domain) {
				n++
			}
		}
		q.Workers = &n
	} else if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 && len(exit.Stderr) == 0 {
		q.Workers = new(int)
	}
	return q
}

// Keep streaks separate so two different sites cannot trigger a single alert.
// A failed sample breaks a pending streak but cannot establish recovery.
type fpmQueueStreak struct {
	count   int
	last    time.Time
	firing  bool
	pending string // One uncommitted transition per site, retried before the next sample.
}

func (s *fpmQueueStreak) observe(q FPMQueue, now time.Time) (fire, recover bool) {
	if !q.Available {
		s.count = 0
		return false, false
	}
	if !q.Congested {
		s.count = 0
		return false, s.firing
	}
	if now.Sub(s.last) > 90*time.Second {
		s.count = 0
	}
	s.last = now
	s.count++
	if s.count >= 3 && !s.firing {
		return true, false
	}
	return false, false
}
