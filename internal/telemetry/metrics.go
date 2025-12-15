package telemetry

import (
	"sync"
	"time"
)

type MetricType string

const (
	MetricCounter   MetricType = "counter"
	MetricGauge     MetricType = "gauge"
	MetricHistogram MetricType = "histogram"
)

type Metric struct {
	Name      string            `json:"name"`
	Type      MetricType        `json:"type"`
	Value     float64           `json:"value"`
	Labels    map[string]string `json:"labels"`
	Timestamp int64             `json:"timestamp"`
}

type Counter struct {
	name   string
	labels map[string]string
	value  int64
	mu     sync.RWMutex
}

func NewCounter(name string) *Counter {
	return &Counter{
		name:   name,
		labels: make(map[string]string),
	}
}

func (c *Counter) WithLabels(labels map[string]string) *Counter {
	return &Counter{
		name:   c.name,
		labels: labels,
		value:  0,
	}
}

func (c *Counter) Inc() {
	c.mu.Lock()
	c.value++
	c.mu.Unlock()
}

func (c *Counter) Add(delta int64) {
	c.mu.Lock()
	c.value += delta
	c.mu.Unlock()
}

func (c *Counter) Value() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.value
}

func (c *Counter) Reset() {
	c.mu.Lock()
	c.value = 0
	c.mu.Unlock()
}

func (c *Counter) ToMetric() Metric {
	return Metric{
		Name:      c.name,
		Type:      MetricCounter,
		Value:     float64(c.Value()),
		Labels:    c.labels,
		Timestamp: time.Now().Unix(),
	}
}

type Gauge struct {
	name   string
	labels map[string]string
	value  float64
	mu     sync.RWMutex
}

func NewGauge(name string) *Gauge {
	return &Gauge{
		name:   name,
		labels: make(map[string]string),
	}
}

func (g *Gauge) WithLabels(labels map[string]string) *Gauge {
	return &Gauge{
		name:   g.name,
		labels: labels,
	}
}

func (g *Gauge) Set(value float64) {
	g.mu.Lock()
	g.value = value
	g.mu.Unlock()
}

func (g *Gauge) Inc() {
	g.mu.Lock()
	g.value++
	g.mu.Unlock()
}

func (g *Gauge) Dec() {
	g.mu.Lock()
	g.value--
	g.mu.Unlock()
}

func (g *Gauge) Add(delta float64) {
	g.mu.Lock()
	g.value += delta
	g.mu.Unlock()
}

func (g *Gauge) Value() float64 {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.value
}

func (g *Gauge) ToMetric() Metric {
	return Metric{
		Name:      g.name,
		Type:      MetricGauge,
		Value:     g.Value(),
		Labels:    g.labels,
		Timestamp: time.Now().Unix(),
	}
}

type RateCounter struct {
	name    string
	buckets map[string]int64
	mu      sync.RWMutex
}

func NewRateCounter(name string) *RateCounter {
	return &RateCounter{
		name:    name,
		buckets: make(map[string]int64),
	}
}

func (r *RateCounter) Inc() {
	bucket := time.Now().Format("2006-01-02-15")
	r.mu.Lock()
	r.buckets[bucket]++
	r.mu.Unlock()
}

func (r *RateCounter) GetHourly() int64 {
	bucket := time.Now().Format("2006-01-02-15")
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.buckets[bucket]
}

func (r *RateCounter) GetDaily() int64 {
	prefix := time.Now().Format("2006-01-02")
	r.mu.RLock()
	defer r.mu.RUnlock()

	var total int64
	for bucket, count := range r.buckets {
		if len(bucket) >= 10 && bucket[:10] == prefix {
			total += count
		}
	}
	return total
}

func (r *RateCounter) Prune(hoursToKeep int) {
	cutoff := time.Now().Add(-time.Duration(hoursToKeep) * time.Hour)
	cutoffBucket := cutoff.Format("2006-01-02-15")

	r.mu.Lock()
	defer r.mu.Unlock()

	for bucket := range r.buckets {
		if bucket < cutoffBucket {
			delete(r.buckets, bucket)
		}
	}
}

type SuccessRateTracker struct {
	name    string
	success *Counter
	failure *Counter
	total   *Counter
}

func NewSuccessRateTracker(name string) *SuccessRateTracker {
	return &SuccessRateTracker{
		name:    name,
		success: NewCounter(name + "_success"),
		failure: NewCounter(name + "_failure"),
		total:   NewCounter(name + "_total"),
	}
}

func (s *SuccessRateTracker) RecordSuccess() {
	s.success.Inc()
	s.total.Inc()
}

func (s *SuccessRateTracker) RecordFailure() {
	s.failure.Inc()
	s.total.Inc()
}

func (s *SuccessRateTracker) GetSuccessRate() float64 {
	total := s.total.Value()
	if total == 0 {
		return 0
	}
	return float64(s.success.Value()) / float64(total)
}

func (s *SuccessRateTracker) GetStats() (success, failure, total int64) {
	return s.success.Value(), s.failure.Value(), s.total.Value()
}

type DurationTracker struct {
	name  string
	total time.Duration
	count int64
	min   time.Duration
	max   time.Duration
	mu    sync.RWMutex
}

func NewDurationTracker(name string) *DurationTracker {
	return &DurationTracker{
		name: name,
		min:  time.Duration(1<<63 - 1),
	}
}

func (d *DurationTracker) Record(duration time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.total += duration
	d.count++

	if duration < d.min {
		d.min = duration
	}
	if duration > d.max {
		d.max = duration
	}
}

func (d *DurationTracker) Average() time.Duration {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.count == 0 {
		return 0
	}
	return d.total / time.Duration(d.count)
}

func (d *DurationTracker) Min() time.Duration {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.count == 0 {
		return 0
	}
	return d.min
}

func (d *DurationTracker) Max() time.Duration {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.max
}

func (d *DurationTracker) Count() int64 {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.count
}

type Timer struct {
	tracker *DurationTracker
	start   time.Time
}

func (d *DurationTracker) Start() *Timer {
	return &Timer{
		tracker: d,
		start:   time.Now(),
	}
}

func (t *Timer) Stop() time.Duration {
	duration := time.Since(t.start)
	t.tracker.Record(duration)
	return duration
}
