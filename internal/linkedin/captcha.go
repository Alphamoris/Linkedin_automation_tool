package linkedin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gen2brain/beeep"
	"github.com/go-rod/rod"
	"github.com/rs/zerolog"

	"github.com/user/linkedin-automation/internal/config"
	"github.com/user/linkedin-automation/internal/detector"
	"github.com/user/linkedin-automation/internal/telemetry"
)

var (
	ErrCaptchaSolveFailed = errors.New("captcha solve failed")
	ErrCaptchaTimeout     = errors.New("captcha solve timeout")
	ErrNoCaptchaFound     = errors.New("no captcha found on page")
)

type CaptchaController struct {
	cfg       *config.Config
	analyzer  *detector.Analyzer
	collector *telemetry.Collector
	logger    zerolog.Logger
	client    *http.Client
}

func NewCaptchaController(
	cfg *config.Config,
	analyzer *detector.Analyzer,
	collector *telemetry.Collector,
	logger zerolog.Logger,
) *CaptchaController {
	return &CaptchaController{
		cfg:       cfg,
		analyzer:  analyzer,
		collector: collector,
		logger:    logger.With().Str("component", "captcha").Logger(),
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *CaptchaController) HandleCaptcha(ctx context.Context, page *rod.Page) error {
	c.logger.Info().Msg("captcha detected, attempting to solve")

	captchaType := c.detectCaptchaType(page)
	if captchaType == "" {
		return ErrNoCaptchaFound
	}

	c.logger.Info().Str("type", captchaType).Msg("captcha type identified")

	if c.cfg.Captcha.Mode == "2captcha" && c.cfg.Captcha.APIKey != "" {
		if err := c.solveWith2Captcha(ctx, page, captchaType); err == nil {
			c.collector.RecordCaptcha()
			return nil
		} else {
			c.logger.Warn().Err(err).Msg("2captcha solve failed, falling back to manual")
		}
	}

	return c.solveManually(ctx, page)
}

func (c *CaptchaController) detectCaptchaType(page *rod.Page) string {
	recaptchaSelectors := []string{
		"iframe[src*='recaptcha']",
		".g-recaptcha",
		"#recaptcha",
	}

	for _, sel := range recaptchaSelectors {
		el, err := page.Timeout(1 * time.Second).Element(sel)
		if err == nil && el != nil {
			return "recaptcha"
		}
	}

	hcaptchaSelectors := []string{
		"iframe[src*='hcaptcha']",
		".h-captcha",
	}

	for _, sel := range hcaptchaSelectors {
		el, err := page.Timeout(1 * time.Second).Element(sel)
		if err == nil && el != nil {
			return "hcaptcha"
		}
	}

	funcaptchaSelectors := []string{
		"iframe[src*='funcaptcha']",
		"#FunCaptcha",
	}

	for _, sel := range funcaptchaSelectors {
		el, err := page.Timeout(1 * time.Second).Element(sel)
		if err == nil && el != nil {
			return "funcaptcha"
		}
	}

	return "unknown"
}

func (c *CaptchaController) solveWith2Captcha(ctx context.Context, page *rod.Page, captchaType string) error {
	siteKey, err := c.extractSiteKey(page, captchaType)
	if err != nil {
		return fmt.Errorf("extract sitekey: %w", err)
	}

	pageURL := page.MustInfo().URL

	c.logger.Debug().
		Str("siteKey", siteKey).
		Str("url", pageURL).
		Msg("submitting captcha to 2captcha")

	taskID, err := c.submit2CaptchaTask(captchaType, siteKey, pageURL)
	if err != nil {
		return fmt.Errorf("submit task: %w", err)
	}

	solution, err := c.poll2CaptchaSolution(ctx, taskID)
	if err != nil {
		return fmt.Errorf("get solution: %w", err)
	}

	if err := c.applyCaptchaSolution(page, captchaType, solution); err != nil {
		return fmt.Errorf("apply solution: %w", err)
	}

	c.logger.Info().Msg("captcha solved via 2captcha")
	return nil
}

func (c *CaptchaController) extractSiteKey(page *rod.Page, captchaType string) (string, error) {
	switch captchaType {
	case "recaptcha":
		el, err := page.Element(".g-recaptcha[data-sitekey]")
		if err == nil && el != nil {
			siteKey, err := el.Attribute("data-sitekey")
			if err == nil && siteKey != nil && *siteKey != "" {
				return *siteKey, nil
			}
		}

		iframe, err := page.Element("iframe[src*='recaptcha']")
		if err == nil && iframe != nil {
			src, err := iframe.Attribute("src")
			if err == nil && src != nil {
				if strings.Contains(*src, "k=") {
					parts := strings.Split(*src, "k=")
					if len(parts) > 1 {
						key := strings.Split(parts[1], "&")[0]
						return key, nil
					}
				}
			}
		}

	case "hcaptcha":
		el, err := page.Element(".h-captcha[data-sitekey]")
		if err == nil && el != nil {
			siteKey, err := el.Attribute("data-sitekey")
			if err == nil && siteKey != nil && *siteKey != "" {
				return *siteKey, nil
			}
		}
	}

	return "", errors.New("sitekey not found")
}

type twoCaptchaResponse struct {
	Status  int    `json:"status"`
	Request string `json:"request"`
}

func (c *CaptchaController) submit2CaptchaTask(captchaType, siteKey, pageURL string) (string, error) {
	apiURL := "http://2captcha.com/in.php"
	params := url.Values{}
	params.Set("key", c.cfg.Captcha.APIKey)
	params.Set("pageurl", pageURL)
	params.Set("json", "1")

	switch captchaType {
	case "recaptcha":
		params.Set("method", "userrecaptcha")
		params.Set("googlekey", siteKey)
	case "hcaptcha":
		params.Set("method", "hcaptcha")
		params.Set("sitekey", siteKey)
	default:
		return "", fmt.Errorf("unsupported captcha type: %s", captchaType)
	}

	resp, err := c.client.PostForm(apiURL, params)
	if err != nil {
		return "", fmt.Errorf("post request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var result twoCaptchaResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	if result.Status != 1 {
		return "", fmt.Errorf("2captcha error: %s", result.Request)
	}

	return result.Request, nil
}

func (c *CaptchaController) poll2CaptchaSolution(ctx context.Context, taskID string) (string, error) {
	apiURL := fmt.Sprintf(
		"http://2captcha.com/res.php?key=%s&action=get&id=%s&json=1",
		c.cfg.Captcha.APIKey,
		taskID,
	)

	timeout := time.After(time.Duration(c.cfg.Captcha.Timeout) * time.Second)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	time.Sleep(15 * time.Second)

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-timeout:
			return "", ErrCaptchaTimeout
		case <-ticker.C:
			resp, err := c.client.Get(apiURL)
			if err != nil {
				continue
			}

			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				continue
			}

			var result twoCaptchaResponse
			if err := json.Unmarshal(body, &result); err != nil {
				continue
			}

			if result.Request == "CAPCHA_NOT_READY" {
				continue
			}

			if result.Status != 1 {
				return "", fmt.Errorf("2captcha error: %s", result.Request)
			}

			return result.Request, nil
		}
	}
}

func (c *CaptchaController) applyCaptchaSolution(page *rod.Page, captchaType, solution string) error {
	switch captchaType {
	case "recaptcha":
		script := fmt.Sprintf(`
			document.getElementById('g-recaptcha-response').innerHTML = '%s';
			if (typeof ___grecaptcha_cfg !== 'undefined') {
				Object.keys(___grecaptcha_cfg.clients).forEach(function(key) {
					var client = ___grecaptcha_cfg.clients[key];
					if (client && client.callback) {
						client.callback('%s');
					}
				});
			}
		`, solution, solution)
		_, err := page.Eval(script)
		return err

	case "hcaptcha":
		script := fmt.Sprintf(`
			document.querySelector('[name="h-captcha-response"]').value = '%s';
			document.querySelector('[name="g-recaptcha-response"]').value = '%s';
		`, solution, solution)
		_, err := page.Eval(script)
		return err

	default:
		return fmt.Errorf("unsupported captcha type for solution: %s", captchaType)
	}
}

func (c *CaptchaController) solveManually(ctx context.Context, page *rod.Page) error {
	c.logger.Info().Msg("manual captcha intervention required")

	if err := c.sendDesktopNotification(); err != nil {
		c.logger.Warn().Err(err).Msg("failed to send desktop notification")
	}

	timeout := time.Duration(c.cfg.Captcha.Timeout) * time.Second
	timeoutCh := time.After(timeout)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeoutCh:
			c.collector.RecordFailure("captcha")
			return ErrCaptchaTimeout
		case <-ticker.C:
			if !c.isCaptchaPresent(page) {
				c.logger.Info().Msg("captcha solved manually")
				c.collector.RecordCaptcha()
				return nil
			}
		}
	}
}

func (c *CaptchaController) isCaptchaPresent(page *rod.Page) bool {
	for _, sel := range S.CaptchaContainer() {
		el, err := page.Timeout(500 * time.Millisecond).Element(sel)
		if err == nil && el != nil {
			visible, _ := el.Visible()
			if visible {
				return true
			}
		}
	}

	signal, _ := c.analyzer.AnalyzePage()
	return signal != nil && signal.Type == detector.SignalCAPTCHA
}

func (c *CaptchaController) sendDesktopNotification() error {
	title := "LinkedIn Automation - CAPTCHA Required"
	message := "Manual CAPTCHA intervention required. Please solve the captcha in the browser window."

	return beeep.Notify(title, message, "")
}

func (c *CaptchaController) IsCaptchaPresent(page *rod.Page) bool {
	return c.isCaptchaPresent(page)
}
