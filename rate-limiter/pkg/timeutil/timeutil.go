package timeutil

import (
	"sync"
	"time"
)

type Clock interface {
	Now() time.Time
	Since(t time.Time) time.Duration
	After(d time.Duration) <-chan time.Time
	Sleep(d time.Duration)
}

type RealClock struct{}

func NewRealClock() *RealClock {
	return &RealClock{}
}

func (c *RealClock) Now() time.Time {
	return time.Now()
}

func (c *RealClock) Since(t time.Time) time.Duration {
	return time.Since(t)
}

func (c *RealClock) After(d time.Duration) <-chan time.Time {
	return time.After(d)
}

func (c *RealClock) Sleep(d time.Duration) {
	time.Sleep(d)
}

type MockClock struct {
	mu    sync.RWMutex
	time  time.Time
	sleep time.Duration
}

func NewMockClock() *MockClock {
	return &MockClock{
		time:  time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		sleep: 0,
	}
}

func (c *MockClock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.time
}

func (c *MockClock) Since(t time.Time) time.Duration {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.time.Sub(t)
}

func (c *MockClock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	c.mu.Lock()
	future := c.time.Add(d)
	c.mu.Unlock()
	ch <- future
	return ch
}

func (c *MockClock) Sleep(d time.Duration) {
	c.mu.Lock()
	c.time = c.time.Add(d)
	c.sleep += d
	c.mu.Unlock()
}

func (c *MockClock) SetTime(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.time = t
}

func (c *MockClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.time = c.time.Add(d)
}

func FormatRFC3339(t time.Time) string {
	return t.Format(time.RFC3339)
}

func ParseRFC3339(s string) (time.Time, error) {
	return time.Parse(time.RFC3339, s)
}

func DurationBetween(a, b time.Time) time.Duration {
	return b.Sub(a)
}

func NowTimestamp() int64 {
	return time.Now().Unix()
}

func NowTimestampMilli() int64 {
	return time.Now().UnixMilli()
}

func AddSeconds(t time.Time, seconds int) time.Time {
	return t.Add(time.Duration(seconds) * time.Second)
}

func AddMinutes(t time.Time, minutes int) time.Time {
	return t.Add(time.Duration(minutes) * time.Minute)
}

func AddHours(t time.Time, hours int) time.Time {
	return t.Add(time.Duration(hours) * time.Hour)
}

func DiffInSeconds(a, b time.Time) int64 {
	return int64(b.Sub(a).Seconds())
}

func DiffInMinutes(a, b time.Time) float64 {
	return b.Sub(a).Minutes()
}

func IsExpired(t time.Time, timeout time.Duration) bool {
	return time.Since(t) > timeout
}

func TruncateToSecond(t time.Time) time.Time {
	return t.Truncate(time.Second)
}

func TruncateToMinute(t time.Time) time.Time {
	return t.Truncate(time.Minute)
}

func StartOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func EndOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, t.Location())
}

func DaysBetween(a, b time.Time) int {
	aStart := StartOfDay(a)
	bStart := StartOfDay(b)
	return int(bStart.Sub(aStart).Hours() / 24)
}