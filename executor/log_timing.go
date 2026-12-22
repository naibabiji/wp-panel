package executor

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/naibabiji/wp-panel/models"
)

type accessRecord struct {
	Time                                                            time.Time
	Cache, Route, Method, IP, Path, UA, Connect, Response, Upstream string
	Status, Bytes                                                   int
	Duration                                                        float64
}

type timingStats struct {
	*models.LogTimingReport
	upstream, latency, connect, duration, minutes, routes, traffic, clients, slow, agents, cache map[string]int
}

func (a *timingStats) init(report *models.LogTimingReport) {
	a.LogTimingReport = report
	for _, m := range []*map[string]int{&a.upstream, &a.latency, &a.connect, &a.duration, &a.minutes, &a.routes, &a.traffic, &a.clients, &a.slow, &a.agents, &a.cache} {
		*m = make(map[string]int)
	}
}
func (a *timingStats) finish() {
	for dest, items := range map[*[]models.LogAnalysisCount]map[string]int{&a.Upstream: a.upstream, &a.Latency: a.latency, &a.Connect: a.connect, &a.Duration: a.duration, &a.Minutes: a.minutes, &a.Routes: a.routes, &a.Traffic: a.traffic, &a.Clients: a.clients, &a.Slow: a.slow, &a.Agents: a.agents, &a.Cache: a.cache} {
		*dest = sortedCounts(items, 15)
	}
}

func (a *timingStats) add(m map[string]int, k string, n int) {
	if k == "" {
		return
	}
	if len(k) > 256 {
		k = k[:256]
		a.Limited = true
	}
	if _, ok := m[k]; !ok && len(m) >= 12000 {
		a.Limited = true
		return
	}
	m[k] += n
}
func delayClass(seconds float64) string {
	switch {
	case seconds < 0.1:
		return "<100 ms"
	case seconds < 0.5:
		return "100–499 ms"
	case seconds < 1:
		return "500–999 ms"
	case seconds < 5:
		return "1–5 s"
	default:
		return "≥5 s"
	}
}
func finalAttempt(value string) string {
	i := strings.LastIndexAny(value, ",:")
	return strings.TrimSpace(value[i+1:])
}
func (a *timingStats) record(r accessRecord) {
	a.Bytes += r.Bytes
	if r.Cache != "-" {
		a.add(a.cache, r.Cache, 1)
	}
	if s, e := strconv.Atoi(finalAttempt(r.Upstream)); e == nil && s >= 100 && s <= 599 {
		a.add(a.upstream, strconv.Itoa(s), 1)
	}
	a.add(a.routes, r.Route, 1)
	a.add(a.minutes, r.Time.UTC().Format("01-02 15:04 UTC"), 1)
	if r.Duration >= 0 {
		a.Timed++
		a.add(a.duration, delayClass(r.Duration), 1)
	}
	if t, e := strconv.ParseFloat(finalAttempt(r.Connect), 64); e == nil {
		a.add(a.connect, delayClass(t), 1)
	}
	label := normalizeLogPath(r.Path)
	if label == "" && r.Route != "" {
		label = "[" + r.Route + "]"
	}
	if t, e := strconv.ParseFloat(finalAttempt(r.Response), 64); e == nil {
		a.add(a.latency, delayClass(t), 1)
		if t >= 1 {
			a.add(a.slow, label, 1)
		}
	}
	a.add(a.traffic, label, r.Bytes)
	if r.IP != "" {
		a.WithIP++

		a.add(a.clients, r.IP, r.Bytes)

		a.add(a.agents, r.UA, 1)
	}
}

var combinedTiming = regexp.MustCompile(`^ rt=([0-9.]+) uct="([^"]*)" urt="([^"]*)" us="([^"]*)" cache=(\S+)`)

var combinedLogPattern = regexp.MustCompile(`^(\S+) \S+ \S+ \[([^]]+)\] "([^"]*)" (\d{3}) (\S+) "[^"]*" "([^"]*)"`)

func (r accessRecord) requestKey() string {
	return r.Time.Format(time.RFC3339) + "|" + r.IP + "|" + r.Path + "|" + r.UA
}

func parseAccess(line string) (accessRecord, bool) {
	r := accessRecord{Duration: -1}
	if strings.HasPrefix(line, "{") {
		if json.Unmarshal([]byte(line), &r) != nil || r.Time.IsZero() || r.Status < 100 || r.Status > 599 || r.Bytes < 0 {
			return r, false
		}
		return r, true
	}
	m := combinedLogPattern.FindStringSubmatch(line)
	if m == nil {
		return r, false
	}
	stamp, err := time.Parse("02/Jan/2006:15:04:05 -0700", m[2])
	if err != nil {
		return r, false
	}
	r.Time = stamp
	r.IP = m[1]
	r.Status, _ = strconv.Atoi(m[4])
	r.Bytes, _ = strconv.Atoi(m[5])
	r.UA = m[6]
	// A rejected request may have no valid request line. Its status and
	// transferred bytes still belong in the report.
	if method, rest, ok := strings.Cut(m[3], " "); ok {
		r.Method = method
		r.Path, _, _ = strings.Cut(rest, " ")
	}
	if parts := combinedTiming.FindStringSubmatch(line[len(m[0]):]); len(parts) > 0 {
		if seconds, e := strconv.ParseFloat(parts[1], 64); e == nil {
			r.Duration = seconds
		}
		r.Connect, r.Response, r.Upstream, r.Cache = parts[2], parts[3], parts[4], parts[5]
	}
	return r, true
}
