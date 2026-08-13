package model

import (
	"encoding/json"
	"time"
)

type Rule struct {
	Endpoint        string    `json:"endpoint"`
	Rate            int       `json:"rate"`
	IntervalSeconds int       `json:"interval"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at,omitempty"`
	Description     string    `json:"description,omitempty"`
	Enabled         bool      `json:"enabled"`
}

type RuleRequest struct {
	Endpoint        string `json:"endpoint"`
	Rate            int    `json:"rate"`
	IntervalSeconds int    `json:"interval_seconds"`
	Description     string `json:"description,omitempty"`
}

type CheckRequest struct {
	Endpoint string `json:"endpoint"`
	ClientID string `json:"client_id,omitempty"`
}

type CheckResponse struct {
	Allowed           bool  `json:"allowed"`
	Remaining         int   `json:"remaining"`
	ResetAfterSeconds int   `json:"reset_after_seconds"`
	ClientID          string `json:"client_id,omitempty"`
	Endpoint          string `json:"endpoint"`
	Timestamp         int64 `json:"timestamp"`
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Details string `json:"details,omitempty"`
}

type HealthResponse struct {
	Status    string    `json:"status"`
	Version   string    `json:"version"`
	Uptime    string    `json:"uptime"`
	Timestamp time.Time `json:"timestamp"`
	Active    int       `json:"active_counters"`
	Rules     int       `json:"active_rules"`
}

type RuleListResponse struct {
	Rules      []*Rule `json:"rules"`
	TotalCount int    `json:"total_count"`
}

type CounterSnapshot struct {
	Key       string    `json:"key"`
	Count     int       `json:"count"`
	LastReset time.Time `json:"last_reset"`
	LastSeen  time.Time `json:"last_seen"`
	ExpiresAt time.Time `json:"expires_at"`
}

type StatsResponse struct {
	ActiveCounters int              `json:"active_counters"`
	ActiveRules    int              `json:"active_rules"`
	TotalRequests  int64            `json:"total_requests"`
	AllowedCount   int64            `json:"allowed_count"`
	DeniedCount    int64            `json:"denied_count"`
	Uptime         string           `json:"uptime"`
	Timestamp      time.Time        `json:"timestamp"`
	RuleDetails    map[string]int   `json:"rule_details,omitempty"`
}

func NewRule(endpoint string, rate, intervalSeconds int) *Rule {
	now := time.Now()
	return &Rule{
		Endpoint:        endpoint,
		Rate:            rate,
		IntervalSeconds: intervalSeconds,
		CreatedAt:       now,
		Enabled:         true,
	}
}

func (r *Rule) Update(rate, intervalSeconds int) {
	r.Rate = rate
	r.IntervalSeconds = intervalSeconds
	r.UpdatedAt = time.Now()
}

func (r *Rule) Validate() error {
	if r.Endpoint == "" {
		return &ModelError{Field: "endpoint", Message: "endpoint must not be empty"}
	}
	if r.Rate <= 0 {
		return &ModelError{Field: "rate", Message: "rate must be positive"}
	}
	if r.IntervalSeconds <= 0 {
		return &ModelError{Field: "interval", Message: "interval must be positive"}
	}
	if r.IntervalSeconds > 3600 {
		return &ModelError{Field: "interval", Message: "interval must not exceed 3600 seconds"}
	}
	return nil
}

func (r *Rule) ToJSON() (string, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func ParseRuleRequest(data []byte) (*RuleRequest, error) {
	var req RuleRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return nil, &ModelError{Field: "body", Message: "invalid JSON: " + err.Error()}
	}
	if req.Endpoint == "" {
		return nil, &ModelError{Field: "endpoint", Message: "endpoint is required"}
	}
	if req.Rate <= 0 {
		return nil, &ModelError{Field: "rate", Message: "rate must be positive"}
	}
	if req.IntervalSeconds <= 0 {
		return nil, &ModelError{Field: "interval_seconds", Message: "interval_seconds must be positive"}
	}
	return &req, nil
}

func ParseCheckRequest(data []byte) (*CheckRequest, error) {
	var req CheckRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return nil, &ModelError{Field: "body", Message: "invalid JSON: " + err.Error()}
	}
	if req.Endpoint == "" {
		return nil, &ModelError{Field: "endpoint", Message: "endpoint is required"}
	}
	return &req, nil
}

func NewCheckResponse(allowed bool, remaining, resetAfter int, endpoint, clientID string) *CheckResponse {
	return &CheckResponse{
		Allowed:           allowed,
		Remaining:         remaining,
		ResetAfterSeconds: resetAfter,
		ClientID:          clientID,
		Endpoint:          endpoint,
		Timestamp:         time.Now().Unix(),
	}
}

func NewErrorResponse(errMsg, code, details string) *ErrorResponse {
	return &ErrorResponse{
		Error:   errMsg,
		Code:    code,
		Details: details,
	}
}

func NewHealthResponse(version string, uptime time.Duration, active, rules int) *HealthResponse {
	return &HealthResponse{
		Status:    "ok",
		Version:   version,
		Uptime:    formatDuration(uptime),
		Timestamp: time.Now(),
		Active:    active,
		Rules:     rules,
	}
}

func NewStatsResponse(activeCounters, activeRules int, totalRequests, allowed, denied int64, uptime time.Duration) *StatsResponse {
	return &StatsResponse{
		ActiveCounters: activeCounters,
		ActiveRules:    activeRules,
		TotalRequests:  totalRequests,
		AllowedCount:   allowed,
		DeniedCount:    denied,
		Uptime:         formatDuration(uptime),
		Timestamp:      time.Now(),
	}
}

func formatDuration(d time.Duration) string {
	if d < time.Second {
		return d.String()
	}
	seconds := int(d.Seconds())
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	secs := seconds % 60
	if hours > 0 {
		return itoa(hours) + "h" + itoa(minutes) + "m" + itoa(secs) + "s"
	}
	if minutes > 0 {
		return itoa(minutes) + "m" + itoa(secs) + "s"
	}
	return itoa(secs) + "s"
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

type ModelError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *ModelError) Error() string {
	return "model error: " + e.Field + " - " + e.Message
}

func (r *Rule) Key() string {
	return r.Endpoint
}

func CounterKey(endpoint, clientID string) string {
	if clientID == "" {
		return endpoint + "::global"
	}
	return endpoint + "::" + clientID
}