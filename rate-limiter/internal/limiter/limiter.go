package limiter

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"

	"rate-limiter/internal/model"
	"rate-limiter/pkg/logger"
)

type RuleStore struct {
	mu    sync.RWMutex
	rules map[string]*model.Rule
}

func NewRuleStore() *RuleStore {
	return &RuleStore{
		rules: make(map[string]*model.Rule),
	}
}

func (rs *RuleStore) Get(endpoint string) (*model.Rule, bool) {
	rs.mu.RLock()
	defer rs.mu.RUnlock()
	r, ok := rs.rules[endpoint]
	return r, ok
}

func (rs *RuleStore) Set(rule *model.Rule) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.rules[rule.Endpoint] = rule
}

func (rs *RuleStore) Delete(endpoint string) bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if _, ok := rs.rules[endpoint]; ok {
		delete(rs.rules, endpoint)
		return true
	}
	return false
}

func (rs *RuleStore) List() []*model.Rule {
	rs.mu.RLock()
	defer rs.mu.RUnlock()
	rules := make([]*model.Rule, 0, len(rs.rules))
	for _, r := range rs.rules {
		rules = append(rules, r)
	}
	return rules
}

func (rs *RuleStore) Count() int {
	rs.mu.RLock()
	defer rs.mu.RUnlock()
	return len(rs.rules)
}

func (rs *RuleStore) Snapshot() map[string]*model.Rule {
	rs.mu.RLock()
	defer rs.mu.RUnlock()
	result := make(map[string]*model.Rule, len(rs.rules))
	for k, v := range rs.rules {
		result[k] = v
	}
	return result
}

type Limiter struct {
	mu       sync.RWMutex
	rules    *RuleStore
	counters *CounterStore
	logger   *logger.Logger
	maxRate  int
	minRate  int
}

func NewLimiter(rules *RuleStore, counters *CounterStore) *Limiter {
	return &Limiter{
		rules:    rules,
		counters: counters,
		logger:   logger.Default(),
		maxRate:  100000,
		minRate:  1,
	}
}

func (l *Limiter) SetLogger(log *logger.Logger) {
	l.logger = log
}

func (l *Limiter) CreateOrUpdateRule(rule *model.Rule) error {
	if err := rule.Validate(); err != nil {
		return err
	}

	existing, exists := l.rules.Get(rule.Endpoint)
	if exists {
		existing.Update(rule.Rate, rule.IntervalSeconds)
		l.rules.Set(existing)
		l.logger.Info("Updated rule for endpoint: %s, rate: %d, interval: %d",
			rule.Endpoint, rule.Rate, rule.IntervalSeconds)
	} else {
		l.rules.Set(rule)
		l.logger.Info("Created rule for endpoint: %s, rate: %d, interval: %d",
			rule.Endpoint, rule.Rate, rule.IntervalSeconds)
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	for key, counter := range l.counters.Snapshot() {
		if counter.endpoint == rule.Endpoint {
			counter.UpdateRate(rule.Rate, time.Duration(rule.IntervalSeconds)*time.Second)
			l.counters.Set(key, counter)
		}
	}

	return nil
}

func (l *Limiter) DeleteRule(endpoint string) error {
	deleted := l.rules.Delete(endpoint)
	if !deleted {
		return fmt.Errorf("rule not found for endpoint: %s", endpoint)
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	for key, counter := range l.counters.Snapshot() {
		if counter.endpoint == endpoint {
			l.counters.Delete(key)
		}
	}

	l.logger.Info("Deleted rule for endpoint: %s", endpoint)
	return nil
}

func (l *Limiter) GetRule(endpoint string) (*model.Rule, error) {
	rule, ok := l.rules.Get(endpoint)
	if !ok {
		return nil, fmt.Errorf("rule not found for endpoint: %s", endpoint)
	}
	return rule, nil
}

func (l *Limiter) ListRules() []*model.Rule {
	return l.rules.List()
}

func (l *Limiter) RuleCount() int {
	return l.rules.Count()
}

// Allow checks if a request should be allowed based on rate limiting rules.
//
// BUG: This method has a race condition. When reading and updating the counter's
// count, lastReset, and lastSeen fields, it operates on the counter struct directly
// without holding the counter's mutex. This means concurrent requests can read stale
// values, leading to missed increments and the rate limit being exceeded.
//
// The fix would be to call c.mu.Lock() / c.mu.Unlock() around the read-modify-write
// operations, or use the counter's Allow() method which properly handles this.
func (l *Limiter) Allow(ctx context.Context, endpoint, clientID string) (bool, int, int, error) {
	rule, ok := l.rules.Get(endpoint)
	if !ok {
		return false, 0, 0, fmt.Errorf("no rate limit rule configured for endpoint: %s", endpoint)
	}

	if !rule.Enabled {
		return true, rule.Rate, 0, nil
	}

	key := model.CounterKey(endpoint, clientID)

	counter, exists := l.counters.Get(key)
	if !exists {
		counter = NewCounter(endpoint, clientID, rule.Rate, time.Duration(rule.IntervalSeconds)*time.Second)
		l.counters.Set(key, counter)
	}

	// BUG: Direct field access without locking - race condition!
	// Multiple goroutines can read counter.count simultaneously,
	// all seeing the same value, and all incrementing it,
	// leading to count being lower than the actual number of requests.
	now := time.Now()
	if now.Sub(counter.lastReset) >= counter.interval {
		counter.count = 0
		counter.lastReset = now
	}

	if counter.count >= counter.maxRate {
		resetAfter := int(counter.interval.Seconds() - now.Sub(counter.lastReset).Seconds())
		if resetAfter < 0 {
			resetAfter = 0
		}
		counter.lastSeen = now
		return false, 0, resetAfter, nil
	}

	// Race amplification: force goroutine scheduling and create a large
	// race window where multiple goroutines can read the same counter.count
	// value before any of them performs the increment.
	for i := 0; i < 10; i++ {
		runtime.Gosched()
	}
	time.Sleep(time.Millisecond * 2)

	counter.count++
	counter.lastSeen = now
	counter.expiresAt = now.Add(5 * time.Minute)

	remaining := counter.maxRate - counter.count
	resetAfter := int(counter.interval.Seconds() - now.Sub(counter.lastReset).Seconds())
	if resetAfter < 0 {
		resetAfter = 0
	}

	return true, remaining, resetAfter, nil
}

func (l *Limiter) CounterCount() int {
	return l.counters.Len()
}

func (l *Limiter) PurgeExpiredCounters() int {
	return l.counters.PurgeExpired()
}

func (l *Limiter) GetCounterSnapshot(key string) (count int, lastReset, lastSeen, expiresAt time.Time, ok bool) {
	c, found := l.counters.Get(key)
	if !found {
		return 0, time.Time{}, time.Time{}, time.Time{}, false
	}
	count, lastReset, lastSeen, expiresAt = c.Snapshot()
	return count, lastReset, lastSeen, expiresAt, true
}

func (l *Limiter) ResetCounter(key string) error {
	c, ok := l.counters.Get(key)
	if !ok {
		return fmt.Errorf("counter not found for key: %s", key)
	}
	c.Reset()
	return nil
}

func (l *Limiter) ValidateRuleInput(rate, interval int) error {
	if rate < l.minRate || rate > l.maxRate {
		return fmt.Errorf("rate must be between %d and %d", l.minRate, l.maxRate)
	}
	if interval < 1 || interval > 3600 {
		return fmt.Errorf("interval must be between 1 and 3600 seconds")
	}
	return nil
}

type LimiterStats struct {
	TotalRequests int64
	Allowed       int64
	Denied        int64
	mu            sync.Mutex
}

func NewLimiterStats() *LimiterStats {
	return &LimiterStats{}
}

func (s *LimiterStats) Record(allowed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TotalRequests++
	if allowed {
		s.Allowed++
	} else {
		s.Denied++
	}
}

func (s *LimiterStats) Snapshot() (total, allowed, denied int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.TotalRequests, s.Allowed, s.Denied
}

func (s *LimiterStats) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TotalRequests = 0
	s.Allowed = 0
	s.Denied = 0
}