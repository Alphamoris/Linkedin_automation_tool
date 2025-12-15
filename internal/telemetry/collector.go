package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
)

type Collector struct {
	mu            sync.RWMutex
	metrics       map[string]interface{}
	rates         map[string]*RateCounter
	successRates  map[string]*SuccessRateTracker
	durations     map[string]*DurationTracker
	flushInterval time.Duration
	metricsPath   string
	stopChan      chan struct{}
	enabled       bool
}

func NewCollector(metricsPath string, flushIntervalSec int, enabled bool) *Collector {
	c := &Collector{
		metrics:       make(map[string]interface{}),
		rates:         make(map[string]*RateCounter),
		successRates:  make(map[string]*SuccessRateTracker),
		durations:     make(map[string]*DurationTracker),
		flushInterval: time.Duration(flushIntervalSec) * time.Second,
		metricsPath:   metricsPath,
		stopChan:      make(chan struct{}),
		enabled:       enabled,
	}

	c.initializeMetrics()
	return c
}

func (c *Collector) initializeMetrics() {
	c.rates["actions_total"] = NewRateCounter("actions_total")
	c.rates["connections_sent"] = NewRateCounter("connections_sent")
	c.rates["messages_sent"] = NewRateCounter("messages_sent")
	c.rates["profiles_viewed"] = NewRateCounter("profiles_viewed")
	c.rates["searches_performed"] = NewRateCounter("searches_performed")
	c.rates["detections"] = NewRateCounter("detections")
	c.rates["captchas"] = NewRateCounter("captchas")
	c.rates["errors"] = NewRateCounter("errors")

	c.successRates["login"] = NewSuccessRateTracker("login")
	c.successRates["connection"] = NewSuccessRateTracker("connection")
	c.successRates["message"] = NewSuccessRateTracker("message")
	c.successRates["search"] = NewSuccessRateTracker("search")

	c.durations["page_load"] = NewDurationTracker("page_load")
	c.durations["action"] = NewDurationTracker("action")
	c.durations["login"] = NewDurationTracker("login")
}

func (c *Collector) Start() {
	if !c.enabled {
		return
	}

	go func() {
		ticker := time.NewTicker(c.flushInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				if err := c.Flush(); err != nil {
					log.Warn().Err(err).Msg("Failed to flush metrics")
				}
			case <-c.stopChan:
				c.Flush()
				return
			}
		}
	}()

	log.Info().
		Str("path", c.metricsPath).
		Dur("interval", c.flushInterval).
		Msg("Metrics collector started")
}

func (c *Collector) Stop() {
	close(c.stopChan)
}

func (c *Collector) RecordAction(actionType string) {
	if !c.enabled {
		return
	}

	c.rates["actions_total"].Inc()

	switch actionType {
	case "connection_send":
		c.rates["connections_sent"].Inc()
	case "message_send":
		c.rates["messages_sent"].Inc()
	case "profile_view":
		c.rates["profiles_viewed"].Inc()
	case "search":
		c.rates["searches_performed"].Inc()
	}
}

func (c *Collector) RecordSuccess(operation string) {
	if !c.enabled {
		return
	}

	c.mu.Lock()
	tracker, exists := c.successRates[operation]
	c.mu.Unlock()

	if exists {
		tracker.RecordSuccess()
	}
}

func (c *Collector) RecordFailure(operation string) {
	if !c.enabled {
		return
	}

	c.rates["errors"].Inc()

	c.mu.Lock()
	tracker, exists := c.successRates[operation]
	c.mu.Unlock()

	if exists {
		tracker.RecordFailure()
	}
}

func (c *Collector) RecordDetection(signalType string) {
	if !c.enabled {
		return
	}
	c.rates["detections"].Inc()
}

func (c *Collector) RecordCaptcha() {
	if !c.enabled {
		return
	}
	c.rates["captchas"].Inc()
}

func (c *Collector) RecordDuration(operation string, duration time.Duration) {
	if !c.enabled {
		return
	}

	c.mu.RLock()
	tracker, exists := c.durations[operation]
	c.mu.RUnlock()

	if exists {
		tracker.Record(duration)
	}
}

func (c *Collector) StartTimer(operation string) *Timer {
	c.mu.RLock()
	tracker, exists := c.durations[operation]
	c.mu.RUnlock()

	if !exists || !c.enabled {
		return &Timer{tracker: NewDurationTracker("noop"), start: time.Now()}
	}

	return tracker.Start()
}

func (c *Collector) GetSnapshot() map[string]interface{} {
	c.mu.RLock()
	defer c.mu.RUnlock()

	snapshot := make(map[string]interface{})
	snapshot["timestamp"] = time.Now().Unix()

	rates := make(map[string]interface{})
	for name, counter := range c.rates {
		rates[name] = map[string]int64{
			"hourly": counter.GetHourly(),
			"daily":  counter.GetDaily(),
		}
	}
	snapshot["rates"] = rates

	successRates := make(map[string]interface{})
	for name, tracker := range c.successRates {
		success, failure, total := tracker.GetStats()
		successRates[name] = map[string]interface{}{
			"success":      success,
			"failure":      failure,
			"total":        total,
			"success_rate": tracker.GetSuccessRate(),
		}
	}
	snapshot["success_rates"] = successRates

	durations := make(map[string]interface{})
	for name, tracker := range c.durations {
		durations[name] = map[string]interface{}{
			"count":  tracker.Count(),
			"avg_ms": tracker.Average().Milliseconds(),
			"min_ms": tracker.Min().Milliseconds(),
			"max_ms": tracker.Max().Milliseconds(),
		}
	}
	snapshot["durations"] = durations

	return snapshot
}

func (c *Collector) Flush() error {
	if !c.enabled {
		return nil
	}

	snapshot := c.GetSnapshot()

	dir := filepath.Dir(c.metricsPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(c.metricsPath, data, 0644)
}

func (c *Collector) GetHourlyRate(metric string) int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if counter, exists := c.rates[metric]; exists {
		return counter.GetHourly()
	}
	return 0
}

func (c *Collector) GetDailyRate(metric string) int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if counter, exists := c.rates[metric]; exists {
		return counter.GetDaily()
	}
	return 0
}

func (c *Collector) GetSuccessRate(operation string) float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if tracker, exists := c.successRates[operation]; exists {
		return tracker.GetSuccessRate()
	}
	return 0
}

func (c *Collector) Prune(hoursToKeep int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, counter := range c.rates {
		counter.Prune(hoursToKeep)
	}

	log.Debug().Int("hoursKept", hoursToKeep).Msg("Metrics pruned")
}

type VelocityAnalyzer struct {
	collector *Collector
}

func NewVelocityAnalyzer(collector *Collector) *VelocityAnalyzer {
	return &VelocityAnalyzer{collector: collector}
}

func (v *VelocityAnalyzer) GetTrend(metric string) string {
	hourly := v.collector.GetHourlyRate(metric)
	daily := v.collector.GetDailyRate(metric)

	if daily == 0 {
		return "stable"
	}

	hourlyPortion := float64(hourly) / float64(daily)
	currentHour := float64(time.Now().Hour() + 1)
	expectedPortion := currentHour / 24.0

	if hourlyPortion > expectedPortion*1.5 {
		return "increasing"
	} else if hourlyPortion < expectedPortion*0.5 {
		return "decreasing"
	}
	return "stable"
}

func (v *VelocityAnalyzer) IsOverLimit(metric string, hourlyLimit, dailyLimit int64) bool {
	hourly := v.collector.GetHourlyRate(metric)
	daily := v.collector.GetDailyRate(metric)

	return hourly >= hourlyLimit || daily >= dailyLimit
}
