package config

import (
	"encoding/json"
	"os"
	"time"
)

type Config struct {
	ServerPort         int           `json:"server_port"`
	ReaperInterval     time.Duration `json:"reaper_interval"`
	CounterTTL         time.Duration `json:"counter_ttl"`
	StatsInterval      time.Duration `json:"stats_interval"`
	ShutdownTimeout    time.Duration `json:"shutdown_timeout"`
	PersistenceFile    string        `json:"persistence_file"`
	MaxRequestBodySize int64         `json:"max_request_body_size"`
	RateLimitMax       int           `json:"rate_limit_max"`
	RateLimitMin       int           `json:"rate_limit_min"`
	IntervalMax        int           `json:"interval_max"`
	IntervalMin        int           `json:"interval_min"`
	LogLevel           string        `json:"log_level"`
	EnablePersistence  bool          `json:"enable_persistence"`
	EnableReaper       bool          `json:"enable_reaper"`
	EnableStats        bool          `json:"enable_stats"`
	HealthCheckPath    string        `json:"health_check_path"`
	RuleAPIPrefix      string        `json:"rule_api_prefix"`
	CheckAPIPrefix     string        `json:"check_api_prefix"`
	DefaultRate        int           `json:"default_rate"`
	DefaultInterval    int           `json:"default_interval"`
	Version            string        `json:"version"`
	ReadTimeout        time.Duration `json:"read_timeout"`
	WriteTimeout       time.Duration `json:"write_timeout"`
	IdleTimeout        time.Duration `json:"idle_timeout"`
	MaxHeaderBytes     int           `json:"max_header_bytes"`
}

func Default() *Config {
	return &Config{
		ServerPort:         8080,
		ReaperInterval:     10 * time.Second,
		CounterTTL:         5 * time.Minute,
		StatsInterval:      30 * time.Second,
		ShutdownTimeout:    5 * time.Second,
		PersistenceFile:    "rules_dump.json",
		MaxRequestBodySize: 1 << 20,
		RateLimitMax:       100000,
		RateLimitMin:       1,
		IntervalMax:        3600,
		IntervalMin:        1,
		LogLevel:           "info",
		EnablePersistence:  true,
		EnableReaper:       true,
		EnableStats:        true,
		HealthCheckPath:    "/health",
		RuleAPIPrefix:      "/api/v1",
		CheckAPIPrefix:     "/api/v1",
		DefaultRate:        10,
		DefaultInterval:    1,
		Version:            "1.0.0",
		ReadTimeout:        10 * time.Second,
		WriteTimeout:       10 * time.Second,
		IdleTimeout:        60 * time.Second,
		MaxHeaderBytes:     1 << 20,
	}
}

func LoadFromFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := Default()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func LoadOrDefault(path string) *Config {
	cfg, err := LoadFromFile(path)
	if err != nil {
		return Default()
	}
	return cfg
}

func (c *Config) Validate() error {
	if c.ServerPort <= 0 || c.ServerPort > 65535 {
		return &ValidationError{Field: "ServerPort", Message: "must be between 1 and 65535"}
	}
	if c.ReaperInterval <= 0 {
		return &ValidationError{Field: "ReaperInterval", Message: "must be positive"}
	}
	if c.CounterTTL <= 0 {
		return &ValidationError{Field: "CounterTTL", Message: "must be positive"}
	}
	if c.StatsInterval <= 0 {
		return &ValidationError{Field: "StatsInterval", Message: "must be positive"}
	}
	if c.ShutdownTimeout <= 0 {
		return &ValidationError{Field: "ShutdownTimeout", Message: "must be positive"}
	}
	if c.MaxRequestBodySize <= 0 {
		return &ValidationError{Field: "MaxRequestBodySize", Message: "must be positive"}
	}
	if c.RateLimitMax < c.RateLimitMin {
		return &ValidationError{Field: "RateLimit", Message: "max must be >= min"}
	}
	if c.IntervalMax < c.IntervalMin {
		return &ValidationError{Field: "Interval", Message: "max must be >= min"}
	}
	return nil
}

func (c *Config) ToJSON() (string, error) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (c *Config) SaveToFile(path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func (c *Config) Address() string {
	return "0.0.0.0:" + itoa(c.ServerPort)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string {
	return "config validation error: " + e.Field + " - " + e.Message
}

type ConfigOption func(*Config)

func WithPort(port int) ConfigOption {
	return func(c *Config) {
		c.ServerPort = port
	}
}

func WithReaperInterval(d time.Duration) ConfigOption {
	return func(c *Config) {
		c.ReaperInterval = d
	}
}

func WithCounterTTL(d time.Duration) ConfigOption {
	return func(c *Config) {
		c.CounterTTL = d
	}
}

func WithStatsInterval(d time.Duration) ConfigOption {
	return func(c *Config) {
		c.StatsInterval = d
	}
}

func WithPersistenceFile(path string) ConfigOption {
	return func(c *Config) {
		c.PersistenceFile = path
	}
}

func WithLogLevel(level string) ConfigOption {
	return func(c *Config) {
		c.LogLevel = level
	}
}

func NewWithOptions(opts ...ConfigOption) *Config {
	cfg := Default()
	for _, opt := range opts {
		opt(cfg)
	}
	return cfg
}