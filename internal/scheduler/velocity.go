package scheduler

import (
	"math"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/user/linkedin-automation/internal/storage"
)

type VelocityController struct {
	repo        *storage.Repository
	rampUpWeeks int
	startRatio  float64
	limits      map[string]int
	accountAge  time.Time
}

func NewVelocityController(repo *storage.Repository, rampUpWeeks int, startRatio float64) *VelocityController {
	return &VelocityController{
		repo:        repo,
		rampUpWeeks: rampUpWeeks,
		startRatio:  startRatio,
		limits:      make(map[string]int),
		accountAge:  time.Now(),
	}
}

func (v *VelocityController) SetLimit(actionType string, dailyLimit int) {
	v.limits[actionType] = dailyLimit
}

func (v *VelocityController) SetAccountAge(age time.Time) {
	v.accountAge = age
}

func (v *VelocityController) GetEffectiveLimit(actionType string) int {
	baseLimit, exists := v.limits[actionType]
	if !exists {
		return 0
	}

	rampUpFactor := v.calculateRampUpFactor()
	effectiveLimit := int(float64(baseLimit) * rampUpFactor)

	if effectiveLimit < 1 {
		effectiveLimit = 1
	}

	return effectiveLimit
}

func (v *VelocityController) calculateRampUpFactor() float64 {
	weeksSinceStart := time.Since(v.accountAge).Hours() / (24 * 7)

	if weeksSinceStart >= float64(v.rampUpWeeks) {
		return 1.0
	}

	progress := weeksSinceStart / float64(v.rampUpWeeks)
	factor := v.startRatio + (1.0-v.startRatio)*easeInOutQuad(progress)

	return factor
}

func easeInOutQuad(t float64) float64 {
	if t < 0.5 {
		return 2 * t * t
	}
	return 1 - math.Pow(-2*t+2, 2)/2
}

func (v *VelocityController) CanPerformAction(actionType string) (bool, int, error) {
	effectiveLimit := v.GetEffectiveLimit(actionType)
	if effectiveLimit == 0 {
		return true, 0, nil
	}

	currentCount, err := v.repo.GetTodayActionCount(actionType)
	if err != nil {
		return false, 0, err
	}

	remaining := effectiveLimit - currentCount
	canPerform := remaining > 0

	if !canPerform {
		log.Info().
			Str("actionType", actionType).
			Int("limit", effectiveLimit).
			Int("current", currentCount).
			Msg("Daily limit reached")
	}

	return canPerform, remaining, nil
}

func (v *VelocityController) RecordAction(actionType string) error {
	hourBucket := time.Now().Format("2006-01-02-15")
	return v.repo.RecordVelocity(actionType, hourBucket)
}

func (v *VelocityController) GetHourlyVelocity(actionType string) (int, error) {
	hourBucket := time.Now().Format("2006-01-02-15")
	return v.repo.GetVelocityForHour(actionType, hourBucket)
}

func (v *VelocityController) GetRecommendedDelay(actionType string, workMinutesRemaining int) time.Duration {
	canPerform, remaining, err := v.CanPerformAction(actionType)
	if err != nil || !canPerform || remaining == 0 {
		return 0
	}

	if workMinutesRemaining <= 0 {
		workMinutesRemaining = 480
	}

	idealSpacingMinutes := float64(workMinutesRemaining) / float64(remaining)

	jitter := idealSpacingMinutes * 0.3
	actualSpacing := idealSpacingMinutes + (jitter * (2*randFloat() - 1))

	// Cap at 10 seconds for testing/demo mode
	if actualSpacing > 0.17 {
		actualSpacing = 0.17 // ~10 seconds
	}

	if actualSpacing < 0.08 {
		actualSpacing = 0.08 // ~5 seconds
	}

	return time.Duration(actualSpacing * float64(time.Minute))
}

func randFloat() float64 {
	return float64(time.Now().UnixNano()%1000) / 1000.0
}

func (v *VelocityController) GetRampUpProgress() float64 {
	weeksSinceStart := time.Since(v.accountAge).Hours() / (24 * 7)
	progress := weeksSinceStart / float64(v.rampUpWeeks)
	if progress > 1.0 {
		progress = 1.0
	}
	return progress
}

func (v *VelocityController) GetDaysUntilFullCapacity() int {
	weeksSinceStart := time.Since(v.accountAge).Hours() / (24 * 7)
	remainingWeeks := float64(v.rampUpWeeks) - weeksSinceStart
	if remainingWeeks <= 0 {
		return 0
	}
	return int(remainingWeeks * 7)
}

type ActionSpacing struct {
	lastAction map[string]time.Time
	minGap     time.Duration
}

func NewActionSpacing(minGap time.Duration) *ActionSpacing {
	return &ActionSpacing{
		lastAction: make(map[string]time.Time),
		minGap:     minGap,
	}
}

func (s *ActionSpacing) WaitIfNeeded(actionType string) {
	last, exists := s.lastAction[actionType]
	if !exists {
		return
	}

	elapsed := time.Since(last)
	if elapsed < s.minGap {
		waitTime := s.minGap - elapsed
		log.Debug().
			Str("actionType", actionType).
			Dur("waiting", waitTime).
			Msg("Enforcing minimum action gap")
		time.Sleep(waitTime)
	}
}

func (s *ActionSpacing) RecordAction(actionType string) {
	s.lastAction[actionType] = time.Now()
}

func (s *ActionSpacing) GetTimeSinceLastAction(actionType string) time.Duration {
	last, exists := s.lastAction[actionType]
	if !exists {
		return time.Hour * 24
	}
	return time.Since(last)
}

type DailyQuotaDistributor struct {
	velocity  *VelocityController
	scheduler *TimezoneScheduler
}

func NewDailyQuotaDistributor(v *VelocityController, s *TimezoneScheduler) *DailyQuotaDistributor {
	return &DailyQuotaDistributor{
		velocity:  v,
		scheduler: s,
	}
}

func (d *DailyQuotaDistributor) GetActionsThisWindow(actionType string) int {
	totalLimit := d.velocity.GetEffectiveLimit(actionType)
	if totalLimit == 0 {
		return 0
	}

	progress := d.scheduler.GetWorkProgress()

	expectedByNow := int(float64(totalLimit) * progress)

	currentCount, _ := d.velocity.repo.GetTodayActionCount(actionType)

	if currentCount >= expectedByNow {
		return 0
	}

	return expectedByNow - currentCount
}

func (d *DailyQuotaDistributor) IsAheadOfSchedule(actionType string) bool {
	totalLimit := d.velocity.GetEffectiveLimit(actionType)
	progress := d.scheduler.GetWorkProgress()
	expectedByNow := int(float64(totalLimit) * progress)

	currentCount, _ := d.velocity.repo.GetTodayActionCount(actionType)

	return currentCount > expectedByNow
}

func (d *DailyQuotaDistributor) IsBehindSchedule(actionType string) bool {
	totalLimit := d.velocity.GetEffectiveLimit(actionType)
	progress := d.scheduler.GetWorkProgress()
	expectedByNow := int(float64(totalLimit) * progress)

	currentCount, _ := d.velocity.repo.GetTodayActionCount(actionType)

	return currentCount < expectedByNow-2
}
