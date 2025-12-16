package linkedin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-rod/rod"
	"github.com/rs/zerolog"

	"github.com/user/linkedin-automation/internal/browser"
	"github.com/user/linkedin-automation/internal/config"
	"github.com/user/linkedin-automation/internal/detector"
	"github.com/user/linkedin-automation/internal/humanize"
)

var (
	ErrLoginFailed        = errors.New("login failed")
	ErrCaptchaDetected    = errors.New("captcha detected during login")
	ErrCheckpoint         = errors.New("security checkpoint encountered")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionExpired     = errors.New("session expired")
)

type LoginController struct {
	cfg      *config.Config
	session  *browser.SessionManager
	analyzer *detector.Analyzer
	mouse    *humanize.MouseController
	keyboard *humanize.KeyboardController
	timing   *humanize.TimingController
	entropy  *humanize.EntropyInjector
	logger   zerolog.Logger
}

func NewLoginController(
	cfg *config.Config,
	session *browser.SessionManager,
	analyzer *detector.Analyzer,
	mouse *humanize.MouseController,
	keyboard *humanize.KeyboardController,
	timing *humanize.TimingController,
	entropy *humanize.EntropyInjector,
	logger zerolog.Logger,
) *LoginController {
	return &LoginController{
		cfg:      cfg,
		session:  session,
		analyzer: analyzer,
		mouse:    mouse,
		keyboard: keyboard,
		timing:   timing,
		entropy:  entropy,
		logger:   logger.With().Str("component", "login").Logger(),
	}
}

func (l *LoginController) SetSession(session *browser.SessionManager) {
	l.session = session
}

func (l *LoginController) Login(ctx context.Context, page *rod.Page) error {
	l.logger.Info().Msg("attempting login")

	if l.trySessionRestore(ctx, page) {
		l.logger.Info().Msg("session restored successfully")
		return nil
	}

	return l.performFreshLogin(ctx, page)
}

func (l *LoginController) trySessionRestore(ctx context.Context, page *rod.Page) bool {
	restored, err := l.session.LoadSession()
	if err != nil || !restored {
		return false
	}

	if err := page.Navigate("https://www.linkedin.com/feed/"); err != nil {
		return false
	}

	page.WaitLoad()
	l.timing.WaitBetween(1000, 2000)

	if l.analyzer.IsLoggedIn() {
		return true
	}

	return false
}

func (l *LoginController) performFreshLogin(ctx context.Context, page *rod.Page) error {
	if err := page.Navigate("https://www.linkedin.com/login"); err != nil {
		return fmt.Errorf("navigate to login: %w", err)
	}

	page.WaitLoad()
	l.timing.WaitBetween(1500, 3000)

	// Check for checkpoint - if found, wait for manual resolution
	if l.isCheckpointPage(page) {
		l.logger.Warn().Msg("checkpoint detected - waiting for manual resolution (60s)")
		if err := l.waitForCheckpointResolution(ctx, page, 60*time.Second); err != nil {
			return ErrCheckpoint
		}
	}

	if signal, err := l.analyzer.AnalyzePage(); err == nil && signal != nil && signal.Type == detector.SignalCAPTCHA {
		l.logger.Warn().Msg("CAPTCHA detected - waiting for manual resolution (60s)")
		time.Sleep(60 * time.Second)
	}

	emailInput, err := l.findElement(page, S.LoginEmail())
	if err != nil {
		return fmt.Errorf("find email input: %w", err)
	}

	if err := l.enterCredentials(emailInput, l.cfg.LinkedIn.Email); err != nil {
		return fmt.Errorf("enter email: %w", err)
	}

	l.timing.WaitBetween(500, 1000)

	passwordInput, err := l.findElement(page, S.LoginPassword())
	if err != nil {
		return fmt.Errorf("find password input: %w", err)
	}

	if err := l.enterCredentials(passwordInput, l.cfg.LinkedIn.Password); err != nil {
		return fmt.Errorf("enter password: %w", err)
	}

	l.timing.WaitBetween(300, 800)

	submitBtn, err := l.findElement(page, S.LoginButton())
	if err != nil {
		return fmt.Errorf("find submit button: %w", err)
	}

	if err := l.clickWithHumanization(page, submitBtn); err != nil {
		return fmt.Errorf("click submit: %w", err)
	}

	return l.waitForLoginResult(ctx, page)
}

func (l *LoginController) findElement(page *rod.Page, selectors []string) (*rod.Element, error) {
	for _, sel := range selectors {
		el, err := page.Timeout(30 * time.Second).Element(sel)
		if err == nil && el != nil {
			return el, nil
		}
	}
	return nil, errors.New("element not found with any selector")
}

func (l *LoginController) enterCredentials(el *rod.Element, value string) error {
	if err := l.clickElement(el); err != nil {
		return err
	}

	l.timing.WaitBetween(100, 300)

	el.SelectAllText()
	l.timing.WaitBetween(50, 150)

	return l.keyboard.TypeWithVariation(el, value)
}

func (l *LoginController) clickElement(el *rod.Element) error {
	return l.mouse.ClickElement(el)
}

func (l *LoginController) clickWithHumanization(page *rod.Page, el *rod.Element) error {
	l.entropy.MaybeInjectEntropy()

	if err := l.clickElement(el); err != nil {
		return err
	}

	return nil
}

func (l *LoginController) waitForLoginResult(ctx context.Context, page *rod.Page) error {
	timeout := time.After(120 * time.Second)  // Extended timeout for checkpoint resolution
	ticker := time.NewTicker(2 * time.Second) // Check every 2 seconds
	defer ticker.Stop()

	checkpointWaiting := false
	logCount := 0

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout:
			return ErrLoginFailed
		case <-ticker.C:
			// Get current URL safely
			info, err := page.Info()
			if err != nil {
				l.logger.Debug().Err(err).Msg("Failed to get page info, page may be closed")
				continue
			}
			url := info.URL

			// Log current URL every 10 seconds for debugging
			logCount++
			if logCount%5 == 0 {
				l.logger.Debug().Str("url", url).Msg("Waiting for login result...")
			}

			// CHECK LOGIN STATUS FIRST - before checking signals
			if l.analyzer.IsLoggedIn() {
				l.logger.Info().Msg("login successful")
				if err := l.session.SaveSession(""); err != nil {
					l.logger.Warn().Err(err).Msg("failed to save session")
				}
				return nil
			}

			// Then check for signals
			signal, _ := l.analyzer.AnalyzePage()
			if signal != nil {
				switch signal.Type {
				case detector.SignalCAPTCHA:
					if !checkpointWaiting {
						l.logger.Warn().Msg("CAPTCHA detected - please solve it manually")
						checkpointWaiting = true
					}
					continue // Wait for manual resolution
				case detector.SignalCheckpoint:
					if !checkpointWaiting {
						l.logger.Warn().Str("url", url).Msg("Security checkpoint detected - please complete it manually")
						checkpointWaiting = true
					}
					continue // Wait for manual resolution
				case detector.SignalAuthWall:
					if l.hasLoginError(page) {
						return ErrInvalidCredentials
					}
					continue
				}
			}
		}
	}
}

func (l *LoginController) hasLoginError(page *rod.Page) bool {
	for _, sel := range S.ErrorMessage() {
		el, err := page.Timeout(100 * time.Millisecond).Element(sel)
		if err == nil && el != nil {
			visible, _ := el.Visible()
			if visible {
				return true
			}
		}
	}
	return false
}

func (l *LoginController) isCheckpointPage(page *rod.Page) bool {
	url := page.MustInfo().URL
	return contains(url, "checkpoint") || contains(url, "challenge")
}

func (l *LoginController) waitForCheckpointResolution(ctx context.Context, page *rod.Page, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		url := page.MustInfo().URL
		if !l.isCheckpointPage(page) && (contains(url, "feed") || contains(url, "login")) {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return errors.New("checkpoint resolution timeout")
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func (l *LoginController) IsLoggedIn(page *rod.Page) bool {
	return l.analyzer.IsLoggedIn()
}

func (l *LoginController) Logout(page *rod.Page) error {
	l.logger.Info().Msg("logging out")

	if err := page.Navigate("https://www.linkedin.com/m/logout/"); err != nil {
		return fmt.Errorf("navigate to logout: %w", err)
	}

	page.WaitLoad()
	return nil
}
