package stats

import (
	"context"
	"fmt"
	"sync"
	"time"

	"rate-limiter/internal/config"
	"rate-limiter/internal/limiter"
	"rate-limiter/pkg/logger"
)

type Reporter struct {
	limiter    *limiter.Limiter
	stats      *limiter.LimiterStats
	config     *config.Config
	logger     *logger.Logger
	stopCh     chan struct{}
	wg         sync.WaitGroup
	running    bool
	mu         sync.Mutex
	reportCount int
	lastReport  time.Time
	startTime   time.Time
}

func NewReporter(l *limiter.Limiter, s *limiter.LimiterStats, cfg *config.Config) *Reporter {
	return &Reporter{
		limiter:  l,
		stats:    s,
		config:   cfg,
		logger:   logger.Default(),
		stopCh:   make(chan struct{}),
		startTime: time.Now(),
	}
}

func (r *Reporter) Start(ctx context.Context) error {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return fmt.Errorf("stats reporter is already running")
	}
	r.running = true
	r.mu.Unlock()

	r.wg.Add(1)
	go r.run(ctx)

	r.logger.Info("Stats reporter started, interval=%v", r.config.StatsInterval)
	return nil
}

func (r *Reporter) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.running {
		return
	}
	r.running = false
	close(r.stopCh)
	r.wg.Wait()
	r.logger.Info("Stats reporter stopped")
}

func (r *Reporter) run(ctx context.Context) {
	defer r.wg.Done()

	ticker := time.NewTicker(r.config.StatsInterval)
	defer ticker.Stop()

	r.reportOnce()

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("Stats reporter context cancelled, stopping")
			return
		case <-r.stopCh:
			r.logger.Info("Stats reporter received stop signal")
			return
		case <-ticker.C:
			r.reportOnce()
		}
	}
}

func (r *Reporter) reportOnce() {
	activeCounters := r.limiter.CounterCount()
	activeRules := r.limiter.RuleCount()
	total, allowed, denied := r.stats.Snapshot()

	elapsed := time.Since(r.startTime)
	uptimeStr := formatUptime(elapsed)

	r.reportCount++
	r.lastReport = time.Now()

	r.logger.Info("[STATS] uptime=%s | active_counters=%d | active_rules=%d | total_requests=%d | allowed=%d | denied=%d",
		uptimeStr, activeCounters, activeRules, total, allowed, denied)

	if total > 0 && total%1000 == 0 {
		r.logger.Info("[STATS] Throughput milestone: %d total requests processed", total)
	}
}

func (r *Reporter) GetCurrentStats() Snapshot {
	total, allowed, denied := r.stats.Snapshot()
	return Snapshot{
		Timestamp:      time.Now(),
		Uptime:         time.Since(r.startTime),
		ActiveCounters: r.limiter.CounterCount(),
		ActiveRules:    r.limiter.RuleCount(),
		TotalRequests:  total,
		AllowedCount:   allowed,
		DeniedCount:    denied,
		ReportCount:    r.reportCount,
		LastReport:     r.lastReport,
	}
}

type Snapshot struct {
	Timestamp      time.Time     `json:"timestamp"`
	Uptime         time.Duration `json:"uptime"`
	ActiveCounters int           `json:"active_counters"`
	ActiveRules    int           `json:"active_rules"`
	TotalRequests  int64         `json:"total_requests"`
	AllowedCount   int64         `json:"allowed_count"`
	DeniedCount    int64         `json:"denied_count"`
	ReportCount    int           `json:"report_count"`
	LastReport     time.Time     `json:"last_report"`
}

func (s Snapshot) String() string {
	return fmt.Sprintf("StatsSnapshot{active_counters=%d, active_rules=%d, total=%d, allowed=%d, denied=%d, uptime=%v}",
		s.ActiveCounters, s.ActiveRules, s.TotalRequests, s.AllowedCount, s.DeniedCount, s.Uptime)
}

func formatUptime(d time.Duration) string {
	totalSeconds := int64(d.Seconds())
	hours := totalSeconds / 3600
	minutes := (totalSeconds % 3600) / 60
	seconds := totalSeconds % 60

	if hours > 0 {
		return fmt.Sprintf("%dh%dm%ds", hours, minutes, seconds)
	}
	if minutes > 0 {
		return fmt.Sprintf("%dm%ds", minutes, seconds)
	}
	return fmt.Sprintf("%ds", seconds)
}

func NewReporterWithDeps(l *limiter.Limiter, s *limiter.LimiterStats, cfg *config.Config, log *logger.Logger) *Reporter {
	r := NewReporter(l, s, cfg)
	if log != nil {
		r.logger = log
	}
	return r
}