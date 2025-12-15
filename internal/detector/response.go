package detector

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/user/linkedin-automation/internal/storage"
)

type ResponseHandler struct {
	repo         *storage.Repository
	currentState ResponseState
	cooldownEnd  time.Time
	retryCount   map[SignalType]int
}

type ResponseState string

const (
	StateNormal   ResponseState = "NORMAL"
	StateCooldown ResponseState = "COOLDOWN"
	StateAborted  ResponseState = "ABORTED"
	StateManual   ResponseState = "MANUAL"
)

func NewResponseHandler(repo *storage.Repository) *ResponseHandler {
	return &ResponseHandler{
		repo:         repo,
		currentState: StateNormal,
		retryCount:   make(map[SignalType]int),
	}
}

func (h *ResponseHandler) HandleSignal(signal *Signal) (*SignalResponse, error) {
	response := GetResponseForSignal(signal)

	h.logDetectionEvent(signal, response)

	switch response.Action {
	case ActionRetry:
		return h.handleRetry(signal, response)
	case ActionCoolDown:
		return h.handleCooldown(signal, response)
	case ActionAbort:
		return h.handleAbort(signal, response)
	case ActionManual:
		return h.handleManual(signal, response)
	case ActionRelogin:
		return h.handleRelogin(signal, response)
	default:
		return response, nil
	}
}

func (h *ResponseHandler) handleRetry(signal *Signal, response *SignalResponse) (*SignalResponse, error) {
	h.retryCount[signal.Type]++

	if h.retryCount[signal.Type] > response.MaxRetries {
		log.Warn().
			Str("signalType", string(signal.Type)).
			Int("retries", h.retryCount[signal.Type]).
			Msg("Max retries exceeded, escalating to cooldown")

		response.Action = ActionCoolDown
		response.WaitDuration = 1800
		return h.handleCooldown(signal, response)
	}

	backoff := h.calculateBackoff(h.retryCount[signal.Type])
	response.WaitDuration = int64(backoff.Seconds())

	log.Info().
		Str("signalType", string(signal.Type)).
		Int("attempt", h.retryCount[signal.Type]).
		Dur("backoff", backoff).
		Msg("Retry scheduled")

	return response, nil
}

func (h *ResponseHandler) handleCooldown(signal *Signal, response *SignalResponse) (*SignalResponse, error) {
	jitter := float64(response.WaitDuration) * 0.2 * rand.Float64()
	totalWait := time.Duration(float64(response.WaitDuration)+jitter) * time.Second

	h.currentState = StateCooldown
	h.cooldownEnd = time.Now().Add(totalWait)

	log.Warn().
		Str("signalType", string(signal.Type)).
		Time("cooldownEnd", h.cooldownEnd).
		Dur("duration", totalWait).
		Msg("Entering cooldown mode")

	h.incrementCooldownStat()

	return response, nil
}

func (h *ResponseHandler) handleAbort(signal *Signal, response *SignalResponse) (*SignalResponse, error) {
	h.currentState = StateAborted

	log.Error().
		Str("signalType", string(signal.Type)).
		Str("message", signal.Message).
		Msg("Aborting operations - critical detection")

	return response, fmt.Errorf("operations aborted: %s", signal.Message)
}

func (h *ResponseHandler) handleManual(signal *Signal, response *SignalResponse) (*SignalResponse, error) {
	h.currentState = StateManual

	log.Warn().
		Str("signalType", string(signal.Type)).
		Msg("Manual intervention required")

	return response, nil
}

func (h *ResponseHandler) handleRelogin(signal *Signal, response *SignalResponse) (*SignalResponse, error) {
	h.retryCount[signal.Type]++

	if h.retryCount[signal.Type] > response.MaxRetries {
		response.Action = ActionAbort
		return h.handleAbort(signal, response)
	}

	log.Info().Msg("Session expired - relogin required")
	return response, nil
}

func (h *ResponseHandler) calculateBackoff(attempt int) time.Duration {
	baseDelay := 1.0
	maxDelay := 300.0

	delay := baseDelay * math.Pow(2, float64(attempt-1))

	jitter := delay * 0.3 * (rand.Float64()*2 - 1)
	delay += jitter

	if delay > maxDelay {
		delay = maxDelay
	}

	return time.Duration(delay) * time.Second
}

func (h *ResponseHandler) logDetectionEvent(signal *Signal, response *SignalResponse) {
	if h.repo == nil {
		return
	}

	event := &storage.DetectionEvent{
		SignalType: string(signal.Type),
		Severity:   signal.Severity.String(),
		Details:    signal.Message,
		PageURL:    signal.PageURL,
		Response:   string(response.Action),
	}

	if err := h.repo.LogDetectionEvent(event); err != nil {
		log.Warn().Err(err).Msg("Failed to log detection event")
	}
}

func (h *ResponseHandler) incrementCooldownStat() {
	if h.repo == nil {
		return
	}

	date := time.Now().Format("2006-01-02")
	h.repo.IncrementDailyStat(date, "cooldowns_triggered")
}

func (h *ResponseHandler) GetState() ResponseState {
	if h.currentState == StateCooldown && time.Now().After(h.cooldownEnd) {
		h.currentState = StateNormal
		h.resetRetryCounters()
	}
	return h.currentState
}

func (h *ResponseHandler) IsInCooldown() bool {
	return h.GetState() == StateCooldown
}

func (h *ResponseHandler) GetCooldownRemaining() time.Duration {
	if !h.IsInCooldown() {
		return 0
	}
	return time.Until(h.cooldownEnd)
}

func (h *ResponseHandler) CanProceed() bool {
	state := h.GetState()
	return state == StateNormal
}

func (h *ResponseHandler) ResetState() {
	h.currentState = StateNormal
	h.cooldownEnd = time.Time{}
	h.resetRetryCounters()
}

func (h *ResponseHandler) resetRetryCounters() {
	h.retryCount = make(map[SignalType]int)
}

func (h *ResponseHandler) ForceNormal() {
	h.currentState = StateNormal
	log.Info().Msg("Forced state reset to normal")
}

func (h *ResponseHandler) ExtendCooldown(duration time.Duration) {
	if h.currentState == StateCooldown {
		h.cooldownEnd = h.cooldownEnd.Add(duration)
		log.Info().
			Time("newCooldownEnd", h.cooldownEnd).
			Msg("Cooldown extended")
	}
}

type RecoveryStrategy struct {
	handler *ResponseHandler
}

func NewRecoveryStrategy(handler *ResponseHandler) *RecoveryStrategy {
	return &RecoveryStrategy{handler: handler}
}

func (r *RecoveryStrategy) ExecuteWithRecovery(fn func() error, maxAttempts int) error {
	var lastErr error

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if !r.handler.CanProceed() {
			remaining := r.handler.GetCooldownRemaining()
			if remaining > 0 {
				log.Info().
					Dur("remaining", remaining).
					Msg("Waiting for cooldown to end")
				time.Sleep(remaining)
			}
		}

		err := fn()
		if err == nil {
			r.handler.resetRetryCounters()
			return nil
		}

		lastErr = err
		backoff := r.handler.calculateBackoff(attempt)

		log.Warn().
			Err(err).
			Int("attempt", attempt).
			Dur("backoff", backoff).
			Msg("Operation failed, retrying")

		time.Sleep(backoff)
	}

	return fmt.Errorf("max attempts exceeded: %w", lastErr)
}
