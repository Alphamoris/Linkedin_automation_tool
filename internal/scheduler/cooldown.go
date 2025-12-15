package scheduler

import (
	"math/rand"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
)

type CooldownManager struct {
	mu            sync.RWMutex
	cooldownEnd   time.Time
	minHours      int
	maxHours      int
	triggerCount  int
	lastTriggered time.Time
}

func NewCooldownManager(minHours, maxHours int) *CooldownManager {
	return &CooldownManager{
		minHours: minHours,
		maxHours: maxHours,
	}
}

func (c *CooldownManager) TriggerCooldown(reason string) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()

	hours := c.minHours + rand.Intn(c.maxHours-c.minHours+1)
	minutes := rand.Intn(60)
	duration := time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute

	c.triggerCount++
	if c.triggerCount > 3 {
		duration = duration * time.Duration(c.triggerCount-2)
		if duration > 24*time.Hour {
			duration = 24 * time.Hour
		}
	}

	c.cooldownEnd = time.Now().Add(duration)
	c.lastTriggered = time.Now()

	log.Warn().
		Str("reason", reason).
		Time("cooldownEnd", c.cooldownEnd).
		Int("triggerCount", c.triggerCount).
		Msg("Cooldown triggered")

	return duration
}

func (c *CooldownManager) IsInCooldown() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return time.Now().Before(c.cooldownEnd)
}

func (c *CooldownManager) GetRemainingTime() time.Duration {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if time.Now().After(c.cooldownEnd) {
		return 0
	}
	return time.Until(c.cooldownEnd)
}

func (c *CooldownManager) ExtendCooldown(additional time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if time.Now().Before(c.cooldownEnd) {
		c.cooldownEnd = c.cooldownEnd.Add(additional)
		log.Info().
			Time("newCooldownEnd", c.cooldownEnd).
			Msg("Cooldown extended")
	}
}

func (c *CooldownManager) ClearCooldown() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cooldownEnd = time.Time{}
	c.triggerCount = 0
	log.Info().Msg("Cooldown cleared")
}

func (c *CooldownManager) WaitForCooldown() {
	remaining := c.GetRemainingTime()
	if remaining > 0 {
		log.Info().
			Dur("waiting", remaining).
			Msg("Waiting for cooldown to end")
		time.Sleep(remaining)
	}
}

func (c *CooldownManager) GetTriggerCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.triggerCount
}

func (c *CooldownManager) ResetTriggerCount() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if time.Since(c.lastTriggered) > 24*time.Hour {
		c.triggerCount = 0
	}
}

func (c *CooldownManager) ShouldEscalate() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.triggerCount >= 5
}

type SchedulerController struct {
	timezone    *TimezoneScheduler
	velocity    *VelocityController
	cooldown    *CooldownManager
	spacing     *ActionSpacing
	mu          sync.RWMutex
	paused      bool
	pauseReason string
}

func NewSchedulerController(
	timezone *TimezoneScheduler,
	velocity *VelocityController,
	cooldown *CooldownManager,
) *SchedulerController {
	return &SchedulerController{
		timezone: timezone,
		velocity: velocity,
		cooldown: cooldown,
		spacing:  NewActionSpacing(30 * time.Second),
	}
}

func (s *SchedulerController) CanProceed() (bool, string) {
	s.mu.RLock()
	if s.paused {
		s.mu.RUnlock()
		return false, s.pauseReason
	}
	s.mu.RUnlock()

	if s.cooldown.IsInCooldown() {
		remaining := s.cooldown.GetRemainingTime()
		return false, "In cooldown: " + remaining.String() + " remaining"
	}

	if s.timezone != nil {
		if ok, reason := s.timezone.ShouldOperate(); !ok {
			return false, reason
		}
	}

	return true, ""
}

func (s *SchedulerController) CanPerformAction(actionType string) (bool, string) {
	canProceed, reason := s.CanProceed()
	if !canProceed {
		return false, reason
	}

	s.spacing.WaitIfNeeded(actionType)

	if s.velocity != nil {
		can, remaining, err := s.velocity.CanPerformAction(actionType)
		if err != nil {
			return false, "Error checking velocity: " + err.Error()
		}
		if !can {
			return false, "Daily limit reached for " + actionType
		}
		if remaining < 3 {
			log.Info().
				Str("actionType", actionType).
				Int("remaining", remaining).
				Msg("Approaching daily limit")
		}
	}

	return true, ""
}

func (s *SchedulerController) RecordAction(actionType string) error {
	s.spacing.RecordAction(actionType)

	if s.velocity != nil {
		return s.velocity.RecordAction(actionType)
	}
	return nil
}

func (s *SchedulerController) GetRecommendedWait(actionType string) time.Duration {
	if s.timezone == nil || s.velocity == nil {
		return time.Minute
	}

	remaining := s.timezone.GetRemainingWorkMinutes()
	return s.velocity.GetRecommendedDelay(actionType, remaining)
}

func (s *SchedulerController) Pause(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.paused = true
	s.pauseReason = reason
	log.Info().Str("reason", reason).Msg("Scheduler paused")
}

func (s *SchedulerController) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.paused = false
	s.pauseReason = ""
	log.Info().Msg("Scheduler resumed")
}

func (s *SchedulerController) IsPaused() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.paused
}

func (s *SchedulerController) WaitUntilCanProceed() {
	for {
		canProceed, reason := s.CanProceed()
		if canProceed {
			return
		}

		log.Debug().Str("reason", reason).Msg("Waiting to proceed")

		if s.cooldown.IsInCooldown() {
			s.cooldown.WaitForCooldown()
			continue
		}

		if s.timezone != nil && !s.timezone.IsWorkingHours() {
			waitTime := s.timezone.TimeUntilWorkStart()
			if waitTime > 0 {
				log.Info().
					Dur("waiting", waitTime).
					Msg("Waiting for work hours")
				time.Sleep(waitTime)
			}
			continue
		}

		time.Sleep(time.Minute)
	}
}

func (s *SchedulerController) TriggerCooldown(reason string) {
	s.cooldown.TriggerCooldown(reason)
}

func (s *SchedulerController) GetStatus() map[string]interface{} {
	status := make(map[string]interface{})

	status["paused"] = s.IsPaused()
	status["in_cooldown"] = s.cooldown.IsInCooldown()
	status["cooldown_remaining"] = s.cooldown.GetRemainingTime().String()
	status["cooldown_triggers"] = s.cooldown.GetTriggerCount()

	if s.timezone != nil {
		status["is_working_hours"] = s.timezone.IsWorkingHours()
		status["timezone"] = s.timezone.GetTimezone()
		status["work_progress"] = s.timezone.GetWorkProgress()
	}

	if s.velocity != nil {
		status["ramp_up_progress"] = s.velocity.GetRampUpProgress()
		status["days_to_full_capacity"] = s.velocity.GetDaysUntilFullCapacity()
	}

	return status
}
