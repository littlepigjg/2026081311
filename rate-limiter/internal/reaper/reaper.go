package reaper

import (
	"context"
	"fmt"
	"sync"
	"time"

	"rate-limiter/internal/config"
	"rate-limiter/internal/limiter"
	"rate-limiter/pkg/logger"
)

type Reaper struct {
	limiter     *limiter.Limiter
	config      *config.Config
	logger      *logger.Logger
	stopCh      chan struct{}
	wg          sync.WaitGroup
	running     bool
	mu          sync.Mutex
	lastReaped  time.Time
	totalReaped int
}

func NewReaper(l *limiter.Limiter, cfg *config.Config) *Reaper {
	return &Reaper{
		limiter: l,
		config:  cfg,
		logger:  logger.Default(),
		stopCh:  make(chan struct{}),
	}
}

func (r *Reaper) Start(ctx context.Context) error {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return fmt.Errorf("reaper is already running")
	}
	r.running = true
	r.mu.Unlock()

	r.wg.Add(1)
	go r.run(ctx)

	r.logger.Info("Reaper started, interval=%v, ttl=%v",
		r.config.ReaperInterval, r.config.CounterTTL)
	return nil
}

func (r *Reaper) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.running {
		return
	}
	r.running = false
	close(r.stopCh)
	r.wg.Wait()
	r.logger.Info("Reaper stopped")
}

func (r *Reaper) run(ctx context.Context) {
	defer r.wg.Done()

	ticker := time.NewTicker(r.config.ReaperInterval)
	defer ticker.Stop()

	r.reapOnce()

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("Reaper context cancelled, stopping")
			return
		case <-r.stopCh:
			r.logger.Info("Reaper received stop signal")
			return
		case <-ticker.C:
			r.reapOnce()
		}
	}
}

func (r *Reaper) reapOnce() {
	start := time.Now()
	initialCount := r.limiter.CounterCount()

	reaped := r.limiter.PurgeExpiredCounters()

	elapsed := time.Since(start)
	r.totalReaped += reaped
	r.lastReaped = start

	r.logger.Debug("Reaper run: initial=%d, reaped=%d, remaining=%d, elapsed=%v",
		initialCount, reaped, r.limiter.CounterCount(), elapsed)

	if reaped > 0 {
		r.logger.Info("Reaper cleaned up %d expired counters (took %v)", reaped, elapsed)
	}
}

func (r *Reaper) Status() ReaperStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return ReaperStatus{
		Running:     r.running,
		LastReaped:  r.lastReaped,
		TotalReaped: r.totalReaped,
		Interval:    r.config.ReaperInterval,
		TTL:         r.config.CounterTTL,
	}
}

type ReaperStatus struct {
	Running     bool          `json:"running"`
	LastReaped  time.Time     `json:"last_reaped"`
	TotalReaped int           `json:"total_reaped"`
	Interval    time.Duration `json:"interval"`
	TTL         time.Duration `json:"ttl"`
}

type ReaperMetrics struct {
	RunCount    int           `json:"run_count"`
	LastReaped  time.Time     `json:"last_reaped"`
	TotalReaped int           `json:"total_reaped"`
	AvgDuration time.Duration `json:"avg_duration"`
	Running     bool          `json:"running"`
}

func (r *Reaper) GetMetrics() ReaperMetrics {
	status := r.Status()
	return ReaperMetrics{
		RunCount:    0,
		LastReaped:  status.LastReaped,
		TotalReaped: status.TotalReaped,
		AvgDuration: 0,
		Running:     status.Running,
	}
}

func NewReaperWithDeps(l *limiter.Limiter, cfg *config.Config, log *logger.Logger) *Reaper {
	r := NewReaper(l, cfg)
	if log != nil {
		r.logger = log
	}
	return r
}

func (r *Reaper) ReapNow() int {
	return r.limiter.PurgeExpiredCounters()
}