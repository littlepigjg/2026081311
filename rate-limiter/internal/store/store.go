package store

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"rate-limiter/internal/model"
	"rate-limiter/pkg/logger"
)

type RuleStore struct {
	mu     sync.RWMutex
	rules  map[string]*model.Rule
	logger *logger.Logger
	path   string
}

func NewRuleStore(path string) *RuleStore {
	return &RuleStore{
		rules:  make(map[string]*model.Rule),
		logger: logger.Default(),
		path:   path,
	}
}

func (s *RuleStore) Get(endpoint string) (*model.Rule, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.rules[endpoint]
	return r, ok
}

func (s *RuleStore) Set(rule *model.Rule) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rules[rule.Endpoint] = rule
	s.logger.Debug("Rule stored: endpoint=%s, rate=%d, interval=%d",
		rule.Endpoint, rule.Rate, rule.IntervalSeconds)
}

func (s *RuleStore) Delete(endpoint string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rules[endpoint]; ok {
		delete(s.rules, endpoint)
		s.logger.Debug("Rule deleted: endpoint=%s", endpoint)
		return true
	}
	return false
}

func (s *RuleStore) List() []*model.Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rules := make([]*model.Rule, 0, len(s.rules))
	for _, r := range s.rules {
		rules = append(rules, r)
	}
	return rules
}

func (s *RuleStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.rules)
}

func (s *RuleStore) Snapshot() map[string]*model.Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[string]*model.Rule, len(s.rules))
	for k, v := range s.rules {
		result[k] = v
	}
	return result
}

func (s *RuleStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rules = make(map[string]*model.Rule)
}

func (s *RuleStore) SaveToFile() error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	s.logger.Info("Saving %d rules to %s", len(s.rules), s.path)

	data := make([]*model.Rule, 0, len(s.rules))
	for _, r := range s.rules {
		data = append(data, r)
	}

	payload := &StorePayload{
		Version:   "1.0",
		SavedAt:   time.Now(),
		RuleCount: len(data),
		Rules:     data,
	}

	jsonData, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		s.logger.Error("Failed to marshal rules: %v", err)
		return err
	}

	if err := os.WriteFile(s.path, jsonData, 0644); err != nil {
		s.logger.Error("Failed to write rules file: %v", err)
		return err
	}

	s.logger.Info("Successfully saved %d rules to %s", len(data), s.path)
	return nil
}

func (s *RuleStore) LoadFromFile() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.logger.Info("Loading rules from %s", s.path)

	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.logger.Info("Rules file not found, starting with empty rules")
			return nil
		}
		s.logger.Error("Failed to read rules file: %v", err)
		return err
	}

	var payload StorePayload
	if err := json.Unmarshal(data, &payload); err != nil {
		s.logger.Error("Failed to unmarshal rules file: %v", err)
		return err
	}

	s.rules = make(map[string]*model.Rule)
	for _, r := range payload.Rules {
		if r.Endpoint != "" {
			s.rules[r.Endpoint] = r
		}
	}

	s.logger.Info("Successfully loaded %d rules from %s", len(s.rules), s.path)
	return nil
}

func (s *RuleStore) SetLogger(log *logger.Logger) {
	s.logger = log
}

type StorePayload struct {
	Version   string         `json:"version"`
	SavedAt   time.Time      `json:"saved_at"`
	RuleCount int            `json:"rule_count"`
	Rules     []*model.Rule  `json:"rules"`
}

type RuleFileEntry struct {
	Endpoint        string    `json:"endpoint"`
	Rate            int       `json:"rate"`
	IntervalSeconds int       `json:"interval_seconds"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at,omitempty"`
	Enabled         bool      `json:"enabled"`
}

func NewStorePayload(rules []*model.Rule) *StorePayload {
	return &StorePayload{
		Version:   "1.0",
		SavedAt:   time.Now(),
		RuleCount: len(rules),
		Rules:     rules,
	}
}

func (s *RuleStore) ExportToJSON() (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rules := make([]*model.Rule, 0, len(s.rules))
	for _, r := range s.rules {
		rules = append(rules, r)
	}

	payload := NewStorePayload(rules)
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *RuleStore) ImportFromJSON(jsonStr string) error {
	var payload StorePayload
	if err := json.Unmarshal([]byte(jsonStr), &payload); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.rules = make(map[string]*model.Rule)
	for _, r := range payload.Rules {
		if r.Endpoint != "" {
			s.rules[r.Endpoint] = r
		}
	}
	return nil
}