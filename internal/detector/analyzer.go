package detector

import (
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/rs/zerolog/log"
)

type Analyzer struct {
	page    *rod.Page
	history *SignalHistory
}

func NewAnalyzer(page *rod.Page) *Analyzer {
	return &Analyzer{
		page:    page,
		history: NewSignalHistory(100),
	}
}

func NewAnalyzerWithConfig() *Analyzer {
	return &Analyzer{
		page:    nil,
		history: NewSignalHistory(100),
	}
}

func (a *Analyzer) SetPage(page *rod.Page) {
	a.page = page
}

func (a *Analyzer) AnalyzePage() (*Signal, error) {
	url, urlSignals := a.checkURL()
	if len(urlSignals) > 0 {
		signal := a.createSignalFromURLPatterns(urlSignals, url)
		a.history.Add(signal)
		return signal, nil
	}

	if hasCaptcha, err := a.checkForCaptcha(); err == nil && hasCaptcha {
		signal := NewSignal(SignalCAPTCHA, "CAPTCHA detected on page").
			WithPageURL(url).
			WithTimestamp(time.Now().Unix())
		a.history.Add(signal)
		return signal, nil
	}

	if blocked, text := a.checkForBlockedMessage(); blocked {
		signal := a.createBlockedSignal(text, url)
		a.history.Add(signal)
		return signal, nil
	}

	if limited, limitType := a.checkForLimitMessage(); limited {
		signal := NewSignal(limitType, "Limit reached").
			WithPageURL(url).
			WithTimestamp(time.Now().Unix())
		a.history.Add(signal)
		return signal, nil
	}

	return nil, nil
}

func (a *Analyzer) checkURL() (string, []string) {
	info := a.page.MustInfo()
	url := info.URL

	var patterns []string

	urlPatterns := map[string]string{
		"/checkpoint/":           "checkpoint",
		"/challenge/":            "challenge",
		"/authwall":              "authwall",
		"/login":                 "login",
		"/security-verification": "security",
		"/uas/login":             "login",
		"/m/login":               "login",
	}

	for pattern, signal := range urlPatterns {
		if strings.Contains(url, pattern) {
			patterns = append(patterns, signal)
		}
	}

	return url, patterns
}

func (a *Analyzer) createSignalFromURLPatterns(patterns []string, url string) *Signal {
	var signalType SignalType
	var message string

	for _, p := range patterns {
		switch p {
		case "checkpoint":
			signalType = SignalCheckpoint
			message = "Security checkpoint detected"
		case "challenge":
			signalType = SignalChallenge
			message = "Challenge page detected"
		case "authwall":
			signalType = SignalAuthWall
			message = "Authentication wall detected"
		case "login":
			signalType = SignalSessionExpired
			message = "Redirected to login - session expired"
		case "security":
			signalType = SignalCheckpoint
			message = "Security verification required"
		}
	}

	if signalType == "" {
		signalType = SignalCheckpoint
		message = "Unknown security page"
	}

	return NewSignal(signalType, message).
		WithPageURL(url).
		WithDetail("patterns", patterns).
		WithTimestamp(time.Now().Unix())
}

func (a *Analyzer) checkForCaptcha() (bool, error) {
	captchaSelectors := []string{
		"#captcha",
		".captcha-container",
		"iframe[src*='recaptcha']",
		"iframe[src*='captcha']",
		".g-recaptcha",
		"[data-captcha]",
		"#recaptcha",
		".recaptcha-checkbox",
	}

	for _, selector := range captchaSelectors {
		has, _, err := a.page.Has(selector)
		if err != nil {
			continue
		}
		if has {
			log.Debug().Str("selector", selector).Msg("CAPTCHA element found")
			return true, nil
		}
	}

	return false, nil
}

func (a *Analyzer) checkForBlockedMessage() (bool, string) {
	blockedPatterns := []struct {
		text   string
		signal SignalType
	}{
		{"action blocked", SignalActionBlocked},
		{"you've been restricted", SignalTempRestriction},
		{"temporarily restricted", SignalTempRestriction},
		{"unusual activity", SignalUnusualActivity},
		{"security verification", SignalCheckpoint},
		{"we've noticed some unusual activity", SignalUnusualActivity},
		{"your account has been restricted", SignalTempRestriction},
		{"we restrict certain actions", SignalActionBlocked},
		{"please verify your identity", SignalCheckpoint},
		{"something went wrong", SignalUnusualActivity},
	}

	bodyText := a.getBodyText()
	bodyLower := strings.ToLower(bodyText)

	for _, pattern := range blockedPatterns {
		if strings.Contains(bodyLower, pattern.text) {
			return true, pattern.text
		}
	}

	return false, ""
}

func (a *Analyzer) createBlockedSignal(matchedText, url string) *Signal {
	signalType := SignalActionBlocked

	if strings.Contains(matchedText, "restricted") {
		signalType = SignalTempRestriction
	} else if strings.Contains(matchedText, "unusual") {
		signalType = SignalUnusualActivity
	} else if strings.Contains(matchedText, "verify") {
		signalType = SignalCheckpoint
	}

	return NewSignal(signalType, "Blocked message detected: "+matchedText).
		WithPageURL(url).
		WithDetail("matched_text", matchedText).
		WithTimestamp(time.Now().Unix())
}

func (a *Analyzer) checkForLimitMessage() (bool, SignalType) {
	limitPatterns := map[string]SignalType{
		"weekly invitation limit":  SignalConnectionLimit,
		"connection limit":         SignalConnectionLimit,
		"you've reached the limit": SignalConnectionLimit,
		"message limit":            SignalMessageLimit,
		"search limit":             SignalSearchLimit,
		"too many searches":        SignalSearchLimit,
	}

	bodyText := a.getBodyText()
	bodyLower := strings.ToLower(bodyText)

	for pattern, signalType := range limitPatterns {
		if strings.Contains(bodyLower, pattern) {
			return true, signalType
		}
	}

	return false, ""
}

func (a *Analyzer) getBodyText() string {
	el, err := a.page.Element("body")
	if err != nil {
		return ""
	}
	text, err := el.Text()
	if err != nil {
		return ""
	}
	return text
}

func (a *Analyzer) CheckElementExists(selector string) bool {
	has, _, _ := a.page.Has(selector)
	return has
}

func (a *Analyzer) CheckForError() (bool, string) {
	errorSelectors := []string{
		".error-container",
		".artdeco-inline-feedback--error",
		"[data-error]",
		".error-message",
	}

	for _, selector := range errorSelectors {
		el, err := a.page.Element(selector)
		if err != nil || el == nil {
			continue
		}
		text, _ := el.Text()
		if text != "" {
			return true, text
		}
	}

	return false, ""
}

func (a *Analyzer) GetHistory() *SignalHistory {
	return a.history
}

func (a *Analyzer) ShouldAbort() bool {
	return a.history.ShouldEscalate()
}

func (a *Analyzer) WaitForNavigation(timeout time.Duration) error {
	return a.page.WaitIdle(timeout)
}

func (a *Analyzer) IsOnLinkedIn() bool {
	info := a.page.MustInfo()
	return strings.Contains(info.URL, "linkedin.com")
}

func (a *Analyzer) IsLoggedIn() bool {
	// First check URL - if on feed, we're logged in
	info, err := a.page.Info()
	if err != nil {
		return false
	}
	url := info.URL
	if strings.Contains(url, "/feed") || strings.Contains(url, "/mynetwork") || strings.Contains(url, "/messaging") {
		return true
	}

	// Then check for logged-in UI elements
	loggedInIndicators := []string{
		".global-nav__me",
		".global-nav__me-photo",
		".feed-identity-module",
		"[data-control-name='identity_welcome_message']",
		".scaffold-layout",
		".search-global-typeahead",
		"nav.global-nav",
		".feed-shared-actor",
		"[data-test-id='nav-profile']",
	}

	for _, selector := range loggedInIndicators {
		has, _, _ := a.page.Has(selector)
		if has {
			log.Debug().Str("selector", selector).Msg("Found logged-in indicator")
			return true
		}
	}

	return false
}
