package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"rate-limiter/internal/config"
	"rate-limiter/internal/handler"
	"rate-limiter/internal/limiter"
	"rate-limiter/internal/reaper"
	"rate-limiter/internal/stats"
	"rate-limiter/internal/store"
	"rate-limiter/pkg/logger"
)

func main() {
	runtime.GOMAXPROCS(runtime.NumCPU())

	log := logger.Default()
	log.Info("Starting Rate Limiter Service v1.0.0")

	cfg := config.Default()
	if err := cfg.Validate(); err != nil {
		log.Error("Configuration validation failed: %v", err)
		os.Exit(1)
	}

	log.Info("Configuration loaded: port=%d, reaper_interval=%v, counter_ttl=%v",
		cfg.ServerPort, cfg.ReaperInterval, cfg.CounterTTL)

	persistenceStore := store.NewRuleStore(cfg.PersistenceFile)
	if err := persistenceStore.LoadFromFile(); err != nil {
		log.Warn("Failed to load rules from file, starting with empty rules: %v", err)
	}

	ruleStore := limiter.NewRuleStore()
	counterStore := limiter.NewCounterStore()
	ruleLimiter := limiter.NewLimiter(ruleStore, counterStore)

	for _, r := range persistenceStore.Snapshot() {
		if err := ruleLimiter.CreateOrUpdateRule(r); err != nil {
			log.Error("Failed to restore rule for endpoint %s: %v", r.Endpoint, err)
		}
	}

	limiterStats := limiter.NewLimiterStats()

	h := handler.NewHandler(ruleLimiter, cfg, limiterStats)

	server := &http.Server{
		Addr:           cfg.Address(),
		Handler:        h,
		ReadTimeout:    cfg.ReadTimeout,
		WriteTimeout:   cfg.WriteTimeout,
		IdleTimeout:    cfg.IdleTimeout,
		MaxHeaderBytes: cfg.MaxHeaderBytes,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reaperInstance := reaper.NewReaper(ruleLimiter, cfg)
	if cfg.EnableReaper {
		if err := reaperInstance.Start(ctx); err != nil {
			log.Error("Failed to start reaper: %v", err)
		}
	}

	statsReporter := stats.NewReporter(ruleLimiter, limiterStats, cfg)
	if cfg.EnableStats {
		if err := statsReporter.Start(ctx); err != nil {
			log.Error("Failed to start stats reporter: %v", err)
		}
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Info("Server listening on %s", cfg.Address())
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("Server failed: %v", err)
			cancel()
		}
	}()

	sig := <-sigCh
	log.Info("Received signal: %v, initiating graceful shutdown...", sig)

	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("Server shutdown error: %v", err)
	}

	log.Info("Server stopped, saving rules to %s", cfg.PersistenceFile)
	if cfg.EnablePersistence {
		rules := ruleLimiter.ListRules()
		for _, r := range rules {
			persistenceStore.Set(r)
		}
		if err := persistenceStore.SaveToFile(); err != nil {
			log.Error("Failed to save rules: %v", err)
		}
	}

	reaperInstance.Stop()
	statsReporter.Stop()

	total, allowed, denied := limiterStats.Snapshot()
	log.Info("Final stats: total=%d, allowed=%d, denied=%d", total, allowed, denied)
	log.Info("Rate Limiter Service shut down gracefully")

	time.Sleep(100 * time.Millisecond)
}

func init() {
	logger.Info("Rate Limiter Service initializing...")
}

type serverStatus struct {
	Version   string `json:"version"`
	Status    string `json:"status"`
	Timestamp string `json:"timestamp"`
}

func printJSONStatus() {
	status := serverStatus{
		Version:   "1.0.0",
		Status:    "ready",
		Timestamp: time.Now().Format(time.RFC3339),
	}
	data, _ := json.MarshalIndent(status, "", "  ")
	fmt.Println(string(data))
}