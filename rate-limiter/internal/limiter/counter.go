package limiter

import (
	"sync"
	"time"
)

type Counter struct {
	mu        sync.Mutex
	count     int
	maxRate   int
	interval  time.Duration
	lastReset time.Time
	lastSeen  time.Time
	expiresAt time.Time
	endpoint  string
	clientID  string
}

func NewCounter(endpoint, clientID string, maxRate int, interval time.Duration) *Counter {
	now := time.Now()
	return &Counter{
		count:     0,
		maxRate:   maxRate,
		interval:  interval,
		lastReset: now,
		lastSeen:  now,
		expiresAt: now.Add(5 * time.Minute),
		endpoint:  endpoint,
		clientID:  clientID,
	}
}

func (c *Counter) Allow() (bool, int, int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	if now.Sub(c.lastReset) >= c.interval {
		c.count = 0
		c.lastReset = now
	}

	if c.count >= c.maxRate {
		resetAfter := int(c.interval.Seconds() - now.Sub(c.lastReset).Seconds())
		if resetAfter < 0 {
			resetAfter = 0
		}
		c.lastSeen = now
		return false, 0, resetAfter
	}

	c.count++
	c.lastSeen = now
	c.expiresAt = now.Add(5 * time.Minute)

	remaining := c.maxRate - c.count
	resetAfter := int(c.interval.Seconds() - now.Sub(c.lastReset).Seconds())
	if resetAfter < 0 {
		resetAfter = 0
	}
	return true, remaining, resetAfter
}

func (c *Counter) Count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.count
}

func (c *Counter) LastSeen() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastSeen
}

func (c *Counter) IsExpired() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().After(c.expiresAt)
}

func (c *Counter) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.count = 0
	c.lastReset = time.Now()
}

func (c *Counter) UpdateRate(maxRate int, interval time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.maxRate = maxRate
	c.interval = interval
}

func (c *Counter) Endpoint() string {
	return c.endpoint
}

func (c *Counter) ClientID() string {
	return c.clientID
}

func (c *Counter) Snapshot() (count int, lastReset, lastSeen, expiresAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.count, c.lastReset, c.lastSeen, c.expiresAt
}

type CounterStore struct {
	mu       sync.RWMutex
	counters map[string]*Counter
}

func NewCounterStore() *CounterStore {
	return &CounterStore{
		counters: make(map[string]*Counter),
	}
}

func (s *CounterStore) Get(key string) (*Counter, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.counters[key]
	return c, ok
}

func (s *CounterStore) Set(key string, counter *Counter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counters[key] = counter
}

func (s *CounterStore) Delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.counters, key)
}

func (s *CounterStore) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.counters)
}

func (s *CounterStore) Range(fn func(key string, counter *Counter) bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for k, v := range s.counters {
		if !fn(k, v) {
			break
		}
	}
}

func (s *CounterStore) Snapshot() map[string]*Counter {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[string]*Counter, len(s.counters))
	for k, v := range s.counters {
		result[k] = v
	}
	return result
}

func (s *CounterStore) PurgeExpired() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	now := time.Now()
	for k, v := range s.counters {
		if now.After(v.expiresAt) {
			delete(s.counters, k)
			count++
		}
	}
	return count
}