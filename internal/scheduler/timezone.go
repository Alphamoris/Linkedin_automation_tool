package scheduler

import (
	"time"

	"github.com/rs/zerolog/log"
)

type TimezoneScheduler struct {
	timezone      *time.Location
	workStartHour int
	workEndHour   int
	workDays      []int
	variance      int
}

func NewTimezoneScheduler(tz string, startHour, endHour int, workDays []int) (*TimezoneScheduler, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
		log.Warn().Str("timezone", tz).Msg("Invalid timezone, defaulting to UTC")
	}

	return &TimezoneScheduler{
		timezone:      loc,
		workStartHour: startHour,
		workEndHour:   endHour,
		workDays:      workDays,
		variance:      30,
	}, nil
}

func (s *TimezoneScheduler) IsWorkingHours() bool {
	now := time.Now().In(s.timezone)

	if !s.isWorkDay(now) {
		return false
	}

	hour := now.Hour()
	minute := now.Minute()
	currentMinutes := hour*60 + minute

	startMinutes := s.workStartHour*60 + s.getVariance()
	endMinutes := s.workEndHour*60 - s.getVariance()

	return currentMinutes >= startMinutes && currentMinutes <= endMinutes
}

func (s *TimezoneScheduler) isWorkDay(t time.Time) bool {
	weekday := int(t.Weekday())
	for _, day := range s.workDays {
		if day == weekday {
			return true
		}
	}
	return false
}

func (s *TimezoneScheduler) getVariance() int {
	return s.variance
}

func (s *TimezoneScheduler) TimeUntilWorkStart() time.Duration {
	now := time.Now().In(s.timezone)

	if s.IsWorkingHours() {
		return 0
	}

	nextStart := s.getNextWorkStart(now)
	return time.Until(nextStart)
}

func (s *TimezoneScheduler) getNextWorkStart(from time.Time) time.Time {
	candidate := time.Date(
		from.Year(), from.Month(), from.Day(),
		s.workStartHour, 0, 0, 0, s.timezone,
	)

	if from.Hour() >= s.workEndHour || !s.isWorkDay(from) {
		candidate = candidate.AddDate(0, 0, 1)
	}

	for !s.isWorkDay(candidate) {
		candidate = candidate.AddDate(0, 0, 1)
	}

	return candidate
}

func (s *TimezoneScheduler) TimeUntilWorkEnd() time.Duration {
	if !s.IsWorkingHours() {
		return 0
	}

	now := time.Now().In(s.timezone)
	endTime := time.Date(
		now.Year(), now.Month(), now.Day(),
		s.workEndHour, 0, 0, 0, s.timezone,
	)

	return time.Until(endTime)
}

func (s *TimezoneScheduler) GetCurrentTime() time.Time {
	return time.Now().In(s.timezone)
}

func (s *TimezoneScheduler) GetTimezone() string {
	return s.timezone.String()
}

func (s *TimezoneScheduler) ShouldOperate() (bool, string) {
	if !s.IsWorkingHours() {
		waitTime := s.TimeUntilWorkStart()
		return false, waitTime.String() + " until work hours"
	}
	return true, ""
}

func (s *TimezoneScheduler) GetWorkWindow() (start, end time.Time) {
	now := time.Now().In(s.timezone)
	start = time.Date(now.Year(), now.Month(), now.Day(), s.workStartHour, 0, 0, 0, s.timezone)
	end = time.Date(now.Year(), now.Month(), now.Day(), s.workEndHour, 0, 0, 0, s.timezone)
	return
}

func (s *TimezoneScheduler) GetRemainingWorkMinutes() int {
	if !s.IsWorkingHours() {
		return 0
	}

	remaining := s.TimeUntilWorkEnd()
	return int(remaining.Minutes())
}

func (s *TimezoneScheduler) GetElapsedWorkMinutes() int {
	if !s.IsWorkingHours() {
		return 0
	}

	now := time.Now().In(s.timezone)
	workStart := time.Date(now.Year(), now.Month(), now.Day(), s.workStartHour, 0, 0, 0, s.timezone)
	elapsed := now.Sub(workStart)
	return int(elapsed.Minutes())
}

func (s *TimezoneScheduler) GetWorkProgress() float64 {
	if !s.IsWorkingHours() {
		return 0
	}

	totalMinutes := (s.workEndHour - s.workStartHour) * 60
	elapsed := s.GetElapsedWorkMinutes()

	return float64(elapsed) / float64(totalMinutes)
}

type LocationMatcher struct {
	accountTimezone string
	scheduler       *TimezoneScheduler
}

func NewLocationMatcher(accountLocation string) *LocationMatcher {
	tz := inferTimezone(accountLocation)
	scheduler, _ := NewTimezoneScheduler(tz, 9, 18, []int{1, 2, 3, 4, 5})

	return &LocationMatcher{
		accountTimezone: tz,
		scheduler:       scheduler,
	}
}

func inferTimezone(location string) string {
	locationMap := map[string]string{
		"new york":      "America/New_York",
		"san francisco": "America/Los_Angeles",
		"los angeles":   "America/Los_Angeles",
		"chicago":       "America/Chicago",
		"london":        "Europe/London",
		"paris":         "Europe/Paris",
		"berlin":        "Europe/Berlin",
		"tokyo":         "Asia/Tokyo",
		"singapore":     "Asia/Singapore",
		"sydney":        "Australia/Sydney",
		"mumbai":        "Asia/Kolkata",
		"bangalore":     "Asia/Kolkata",
		"delhi":         "Asia/Kolkata",
		"dubai":         "Asia/Dubai",
		"toronto":       "America/Toronto",
		"seattle":       "America/Los_Angeles",
		"austin":        "America/Chicago",
		"boston":        "America/New_York",
	}

	lower := lowerCase(location)
	for city, tz := range locationMap {
		if contains(lower, city) {
			return tz
		}
	}

	return "America/New_York"
}

func lowerCase(s string) string {
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			result[i] = c + 32
		} else {
			result[i] = c
		}
	}
	return string(result)
}

func contains(s, substr string) bool {
	if len(substr) > len(s) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func (m *LocationMatcher) GetScheduler() *TimezoneScheduler {
	return m.scheduler
}

func (m *LocationMatcher) GetAccountTimezone() string {
	return m.accountTimezone
}
