package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"rate-limiter/internal/config"
	"rate-limiter/internal/limiter"
	"rate-limiter/internal/model"
	"rate-limiter/pkg/logger"
)

type Handler struct {
	limiter   *limiter.Limiter
	config    *config.Config
	logger    *logger.Logger
	stats     *limiter.LimiterStats
	startTime time.Time
	mux       *http.ServeMux
}

func NewHandler(l *limiter.Limiter, cfg *config.Config, stats *limiter.LimiterStats) *Handler {
	h := &Handler{
		limiter:   l,
		config:    cfg,
		logger:    logger.Default(),
		stats:     stats,
		startTime: time.Now(),
		mux:       http.NewServeMux(),
	}
	h.registerRoutes()
	return h
}

func (h *Handler) registerRoutes() {
	h.mux.HandleFunc(h.config.HealthCheckPath, h.handleHealth)
	h.mux.HandleFunc(h.config.RuleAPIPrefix+"/rule", h.handleRule)
	h.mux.HandleFunc(h.config.RuleAPIPrefix+"/rule/", h.handleRuleWithEndpoint)
	h.mux.HandleFunc(h.config.RuleAPIPrefix+"/rules", h.handleRulesList)
	h.mux.HandleFunc(h.config.CheckAPIPrefix+"/check", h.handleCheck)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, http.StatusMethodNotAllowed, "method not allowed", "METHOD_NOT_ALLOWED", "")
		return
	}

	uptime := time.Since(h.startTime)
	resp := model.NewHealthResponse(h.config.Version, uptime, h.limiter.CounterCount(), h.limiter.RuleCount())
	h.writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleRule(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		h.handleRuleCreateOrUpdate(w, r)
	default:
		h.writeError(w, http.StatusMethodNotAllowed, "method not allowed", "METHOD_NOT_ALLOWED", "")
	}
}

func (h *Handler) handleRuleWithEndpoint(w http.ResponseWriter, r *http.Request) {
	endpoint := strings.TrimPrefix(r.URL.Path, h.config.RuleAPIPrefix+"/rule/")
	endpoint = strings.TrimSuffix(endpoint, "/")

	if endpoint == "" {
		h.writeError(w, http.StatusBadRequest, "endpoint path parameter is required", "INVALID_REQUEST", "")
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.handleRuleGet(w, r, endpoint)
	case http.MethodDelete:
		h.handleRuleDelete(w, r, endpoint)
	default:
		h.writeError(w, http.StatusMethodNotAllowed, "method not allowed", "METHOD_NOT_ALLOWED", "")
	}
}

func (h *Handler) handleRuleCreateOrUpdate(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, h.config.MaxRequestBodySize))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "failed to read request body", "BODY_READ_ERROR", err.Error())
		return
	}
	defer r.Body.Close()

	if len(body) == 0 {
		h.writeError(w, http.StatusBadRequest, "request body is required", "EMPTY_BODY", "")
		return
	}

	req, err := model.ParseRuleRequest(body)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error(), "INVALID_REQUEST", "")
		return
	}

	if err := h.limiter.ValidateRuleInput(req.Rate, req.IntervalSeconds); err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error(), "INVALID_RULE", "")
		return
	}

	rule := model.NewRule(req.Endpoint, req.Rate, req.IntervalSeconds)
	rule.Description = req.Description

	if err := h.limiter.CreateOrUpdateRule(rule); err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to create/update rule", "RULE_CREATE_ERROR", err.Error())
		return
	}

	h.writeJSON(w, http.StatusOK, rule)
}

func (h *Handler) handleRuleGet(w http.ResponseWriter, r *http.Request, endpoint string) {
	rule, err := h.limiter.GetRule(endpoint)
	if err != nil {
		h.writeError(w, http.StatusNotFound, err.Error(), "RULE_NOT_FOUND", "")
		return
	}
	h.writeJSON(w, http.StatusOK, rule)
}

func (h *Handler) handleRuleDelete(w http.ResponseWriter, r *http.Request, endpoint string) {
	err := h.limiter.DeleteRule(endpoint)
	if err != nil {
		h.writeError(w, http.StatusNotFound, err.Error(), "RULE_NOT_FOUND", "")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleRulesList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, http.StatusMethodNotAllowed, "method not allowed", "METHOD_NOT_ALLOWED", "")
		return
	}

	rules := h.limiter.ListRules()
	resp := model.RuleListResponse{
		Rules:      rules,
		TotalCount: len(rules),
	}
	h.writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, http.StatusMethodNotAllowed, "method not allowed", "METHOD_NOT_ALLOWED", "")
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, h.config.MaxRequestBodySize))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "failed to read request body", "BODY_READ_ERROR", err.Error())
		return
	}
	defer r.Body.Close()

	if len(body) == 0 {
		h.writeError(w, http.StatusBadRequest, "request body is required", "EMPTY_BODY", "")
		return
	}

	req, err := model.ParseCheckRequest(body)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error(), "INVALID_REQUEST", "")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	allowed, remaining, resetAfter, err := h.limiter.Allow(ctx, req.Endpoint, req.ClientID)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error(), "CHECK_ERROR", "")
		return
	}

	h.stats.Record(allowed)

	resp := model.NewCheckResponse(allowed, remaining, resetAfter, req.Endpoint, req.ClientID)
	statusCode := http.StatusOK
	if !allowed {
		statusCode = http.StatusTooManyRequests
	}
	h.writeJSON(w, statusCode, resp)
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		h.logger.Error("Failed to encode JSON response: %v", err)
	}
}

func (h *Handler) writeError(w http.ResponseWriter, status int, errMsg, code, details string) {
	resp := model.NewErrorResponse(errMsg, code, details)
	h.writeJSON(w, status, resp)
}

func (h *Handler) LogRequest(method, path, clientIP string, status int, duration time.Duration) {
	h.logger.Debug("request: method=%s, path=%s, client=%s, status=%d, duration=%v",
		method, path, clientIP, status, duration)
}

func (h *Handler) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		clientIP := getClientIP(r)
		next.ServeHTTP(w, r)
		duration := time.Since(start)
		h.LogRequest(r.Method, r.URL.Path, clientIP, http.StatusOK, duration)
	})
}

func getClientIP(r *http.Request) string {
	forwarded := r.Header.Get("X-Forwarded-For")
	if forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}
	realIP := r.Header.Get("X-Real-IP")
	if realIP != "" {
		return realIP
	}
	host := r.RemoteAddr
	if idx := strings.LastIndex(host, ":"); idx != -1 {
		host = host[:idx]
	}
	return host
}