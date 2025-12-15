package humanize

import (
	"math"
	"math/rand"
	"time"
)

type TimingController struct {
	minActionDelay int
	maxActionDelay int
}

func NewTimingController(minDelay, maxDelay int) *TimingController {
	return &TimingController{
		minActionDelay: minDelay,
		maxActionDelay: maxDelay,
	}
}

func (t *TimingController) RandomDelay() time.Duration {
	delay := t.minActionDelay + rand.Intn(t.maxActionDelay-t.minActionDelay)
	return time.Duration(delay) * time.Millisecond
}

func (t *TimingController) Wait() {
	time.Sleep(t.RandomDelay())
}

func (t *TimingController) WaitBetween(minMs, maxMs int) {
	delay := minMs + rand.Intn(maxMs-minMs)
	time.Sleep(time.Duration(delay) * time.Millisecond)
}

func (t *TimingController) ThinkingPause() {
	pause := 500 + rand.Intn(2000)
	time.Sleep(time.Duration(pause) * time.Millisecond)
}

func (t *TimingController) ShortPause() {
	pause := 100 + rand.Intn(300)
	time.Sleep(time.Duration(pause) * time.Millisecond)
}

func (t *TimingController) LongPause() {
	pause := 2000 + rand.Intn(4000)
	time.Sleep(time.Duration(pause) * time.Millisecond)
}

func (t *TimingController) ReadingPause(textLength int) {
	wordsPerMinute := 200 + rand.Intn(100)
	words := textLength / 5
	readTimeMs := (words * 60000) / wordsPerMinute

	jitter := int(float64(readTimeMs) * 0.2)
	readTimeMs += rand.Intn(jitter*2) - jitter

	if readTimeMs < 500 {
		readTimeMs = 500
	}
	if readTimeMs > 10000 {
		readTimeMs = 10000
	}

	time.Sleep(time.Duration(readTimeMs) * time.Millisecond)
}

func (t *TimingController) PageTransitionWait() {
	wait := 1500 + rand.Intn(2000)
	time.Sleep(time.Duration(wait) * time.Millisecond)
}

func (t *TimingController) ActionCooldown() {
	cooldown := 3000 + rand.Intn(5000)
	time.Sleep(time.Duration(cooldown) * time.Millisecond)
}

type BackoffConfig struct {
	BaseDelay    time.Duration
	MaxDelay     time.Duration
	MaxAttempts  int
	JitterFactor float64
}

func DefaultBackoffConfig() BackoffConfig {
	return BackoffConfig{
		BaseDelay:    1 * time.Second,
		MaxDelay:     5 * time.Minute,
		MaxAttempts:  5,
		JitterFactor: 0.3,
	}
}

func (t *TimingController) ExponentialBackoff(attempt int, config BackoffConfig) time.Duration {
	if attempt <= 0 {
		attempt = 1
	}
	if attempt > config.MaxAttempts {
		attempt = config.MaxAttempts
	}

	delay := float64(config.BaseDelay) * math.Pow(2, float64(attempt-1))

	jitter := delay * config.JitterFactor * (rand.Float64()*2 - 1)
	delay += jitter

	if delay > float64(config.MaxDelay) {
		delay = float64(config.MaxDelay)
	}

	return time.Duration(delay)
}

func (t *TimingController) WaitWithBackoff(attempt int, config BackoffConfig) {
	delay := t.ExponentialBackoff(attempt, config)
	time.Sleep(delay)
}

func (t *TimingController) JitteredDelay(base time.Duration, jitterPercent float64) time.Duration {
	jitter := float64(base) * jitterPercent * (rand.Float64()*2 - 1)
	return base + time.Duration(jitter)
}

func (t *TimingController) GaussianDelay(mean, stdDev time.Duration) time.Duration {
	u1 := rand.Float64()
	u2 := rand.Float64()
	z := math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)

	delay := float64(mean) + z*float64(stdDev)
	if delay < 0 {
		delay = float64(mean) * 0.5
	}

	return time.Duration(delay)
}

func (t *TimingController) BurstDelay(burstSize, currentInBurst int) time.Duration {
	if currentInBurst >= burstSize {
		return t.LongPauseDuration()
	}
	return t.ShortPauseDuration()
}

func (t *TimingController) ShortPauseDuration() time.Duration {
	return time.Duration(100+rand.Intn(300)) * time.Millisecond
}

func (t *TimingController) LongPauseDuration() time.Duration {
	return time.Duration(2000+rand.Intn(4000)) * time.Millisecond
}

func (t *TimingController) HumanReactionTime() time.Duration {
	base := 200 + rand.Intn(150)
	return time.Duration(base) * time.Millisecond
}

func (t *TimingController) FormFieldDelay() time.Duration {
	delay := 300 + rand.Intn(500)
	return time.Duration(delay) * time.Millisecond
}

func (t *TimingController) ButtonClickDelay() time.Duration {
	delay := 150 + rand.Intn(350)
	return time.Duration(delay) * time.Millisecond
}

type CognitiveLoadSimulator struct {
	baseLoad float64
}

func NewCognitiveLoadSimulator() *CognitiveLoadSimulator {
	return &CognitiveLoadSimulator{
		baseLoad: 0.5,
	}
}

func (c *CognitiveLoadSimulator) AdjustDelay(baseDelay time.Duration, complexity float64) time.Duration {
	loadFactor := c.baseLoad + complexity
	if loadFactor > 2.0 {
		loadFactor = 2.0
	}
	return time.Duration(float64(baseDelay) * loadFactor)
}

func (c *CognitiveLoadSimulator) DecisionDelay(options int) time.Duration {
	hicksLaw := 200 + int(150*math.Log2(float64(options+1)))
	jitter := rand.Intn(100)
	return time.Duration(hicksLaw+jitter) * time.Millisecond
}
