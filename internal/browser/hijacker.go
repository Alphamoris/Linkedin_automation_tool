package browser

import (
	"net/http"
	"strings"
	"sync"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/rs/zerolog/log"
)

type DetectionSignal struct {
	Type       string
	StatusCode int
	URL        string
	Details    string
}

type RequestHijacker struct {
	page           *rod.Page
	signals        chan DetectionSignal
	mu             sync.RWMutex
	rateLimitCount int
	active         bool
}

func NewRequestHijacker(page *rod.Page) *RequestHijacker {
	return &RequestHijacker{
		page:    page,
		signals: make(chan DetectionSignal, 100),
	}
}

func NewRequestHijackerWithConfig() *RequestHijacker {
	return &RequestHijacker{
		page:    nil,
		signals: make(chan DetectionSignal, 100),
	}
}

func (h *RequestHijacker) SetPage(page *rod.Page) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.page = page
}

func (h *RequestHijacker) Start() error {
	h.mu.Lock()
	h.active = true
	h.mu.Unlock()

	router := h.page.HijackRequests()

	router.MustAdd("*voyager/api*", func(ctx *rod.Hijack) {
		ctx.MustLoadResponse()
		h.analyzeVoyagerResponse(ctx)
	})

	router.MustAdd("*checkpoint*", func(ctx *rod.Hijack) {
		ctx.MustLoadResponse()
		h.handleCheckpoint(ctx)
	})

	router.MustAdd("*challenge*", func(ctx *rod.Hijack) {
		ctx.MustLoadResponse()
		h.handleChallenge(ctx)
	})

	go router.Run()

	log.Debug().Msg("Request hijacker started")
	return nil
}

func (h *RequestHijacker) analyzeVoyagerResponse(ctx *rod.Hijack) {
	statusCode := ctx.Response.Payload().ResponseCode

	switch statusCode {
	case http.StatusTooManyRequests:
		h.mu.Lock()
		h.rateLimitCount++
		h.mu.Unlock()

		h.emitSignal(DetectionSignal{
			Type:       "HTTP429",
			StatusCode: statusCode,
			URL:        ctx.Request.URL().String(),
			Details:    "Rate limited by LinkedIn API",
		})

	case http.StatusForbidden:
		h.emitSignal(DetectionSignal{
			Type:       "HTTP403",
			StatusCode: statusCode,
			URL:        ctx.Request.URL().String(),
			Details:    "Access forbidden - possible detection",
		})

	case http.StatusUnauthorized:
		h.emitSignal(DetectionSignal{
			Type:       "HTTP401",
			StatusCode: statusCode,
			URL:        ctx.Request.URL().String(),
			Details:    "Session expired or invalid",
		})
	}

	h.analyzeResponseHeaders(ctx)
}

func (h *RequestHijacker) analyzeResponseHeaders(ctx *rod.Hijack) {
	headers := ctx.Response.Headers()

	if retryAfter := headers.Get("Retry-After"); retryAfter != "" {
		h.emitSignal(DetectionSignal{
			Type:       "RetryAfter",
			StatusCode: ctx.Response.Payload().ResponseCode,
			URL:        ctx.Request.URL().String(),
			Details:    "Retry-After header present: " + retryAfter,
		})
	}

	if xThrottle := headers.Get("X-Li-Fabric"); xThrottle != "" {
		log.Debug().Str("fabric", xThrottle).Msg("LinkedIn fabric header detected")
	}
}

func (h *RequestHijacker) handleCheckpoint(ctx *rod.Hijack) {
	h.emitSignal(DetectionSignal{
		Type:       "Checkpoint",
		StatusCode: ctx.Response.Payload().ResponseCode,
		URL:        ctx.Request.URL().String(),
		Details:    "Security checkpoint triggered",
	})
}

func (h *RequestHijacker) handleChallenge(ctx *rod.Hijack) {
	h.emitSignal(DetectionSignal{
		Type:       "Challenge",
		StatusCode: ctx.Response.Payload().ResponseCode,
		URL:        ctx.Request.URL().String(),
		Details:    "Challenge page detected",
	})
}

func (h *RequestHijacker) emitSignal(signal DetectionSignal) {
	select {
	case h.signals <- signal:
		log.Warn().
			Str("type", signal.Type).
			Int("statusCode", signal.StatusCode).
			Str("url", signal.URL).
			Msg("Detection signal emitted")
	default:
		log.Warn().Msg("Signal channel full, dropping signal")
	}
}

func (h *RequestHijacker) GetSignals() <-chan DetectionSignal {
	return h.signals
}

func (h *RequestHijacker) GetRateLimitCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.rateLimitCount
}

func (h *RequestHijacker) ResetRateLimitCount() {
	h.mu.Lock()
	h.rateLimitCount = 0
	h.mu.Unlock()
}

func (h *RequestHijacker) IsActive() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.active
}

func (h *RequestHijacker) Stop() {
	h.mu.Lock()
	h.active = false
	h.mu.Unlock()
	close(h.signals)
}

type ResponseAnalyzer struct {
	page *rod.Page
}

func NewResponseAnalyzer(page *rod.Page) *ResponseAnalyzer {
	return &ResponseAnalyzer{page: page}
}

func (a *ResponseAnalyzer) CheckForCaptcha() (bool, error) {
	captchaSelectors := []string{
		"#captcha",
		".captcha-container",
		"iframe[src*='recaptcha']",
		"iframe[src*='captcha']",
		".g-recaptcha",
		"[data-captcha]",
	}

	for _, selector := range captchaSelectors {
		el, err := a.page.Element(selector)
		if err == nil && el != nil {
			visible, _ := el.Visible()
			if visible {
				return true, nil
			}
		}
	}

	return false, nil
}

func (a *ResponseAnalyzer) CheckForActionBlocked() (bool, string, error) {
	blockedTexts := []string{
		"action blocked",
		"you've been restricted",
		"temporarily restricted",
		"unusual activity",
		"security verification",
		"we've noticed some unusual activity",
	}

	bodyText, err := a.page.MustElement("body").Text()
	if err != nil {
		return false, "", err
	}

	bodyLower := strings.ToLower(bodyText)
	for _, text := range blockedTexts {
		if strings.Contains(bodyLower, text) {
			return true, text, nil
		}
	}

	return false, "", nil
}

func (a *ResponseAnalyzer) CheckCurrentURL() (string, []string) {
	info := a.page.MustInfo()
	url := info.URL

	var signals []string

	if strings.Contains(url, "/checkpoint/") {
		signals = append(signals, "checkpoint")
	}
	if strings.Contains(url, "/authwall") {
		signals = append(signals, "authwall")
	}
	if strings.Contains(url, "/challenge/") {
		signals = append(signals, "challenge")
	}
	if strings.Contains(url, "/login") {
		signals = append(signals, "login_redirect")
	}

	return url, signals
}

func (a *ResponseAnalyzer) MonitorConsoleErrors() chan string {
	errors := make(chan string, 50)

	go a.page.EachEvent(func(e *proto.RuntimeConsoleAPICalled) {
		if e.Type == proto.RuntimeConsoleAPICalledTypeError {
			for _, arg := range e.Args {
				if arg.Value.Str() != "" {
					select {
					case errors <- arg.Value.Str():
					default:
					}
				}
			}
		}
	})()

	return errors
}
