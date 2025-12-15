package linkedin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/rs/zerolog"

	"github.com/user/linkedin-automation/internal/config"
	"github.com/user/linkedin-automation/internal/detector"
	"github.com/user/linkedin-automation/internal/humanize"
	"github.com/user/linkedin-automation/internal/scheduler"
	"github.com/user/linkedin-automation/internal/storage"
	"github.com/user/linkedin-automation/internal/telemetry"
)

var (
	ErrMessageLimitReached = errors.New("daily message limit reached")
	ErrNotConnected        = errors.New("not connected to this profile")
	ErrMessageFailed       = errors.New("message failed to send")
)

type MessageTemplate struct {
	Subject string
	Body    string
}

type MessagingController struct {
	cfg       *config.Config
	repo      *storage.Repository
	profile   *ProfileController
	analyzer  *detector.Analyzer
	velocity  *scheduler.VelocityController
	collector *telemetry.Collector
	mouse     *humanize.MouseController
	keyboard  *humanize.KeyboardController
	timing    *humanize.TimingController
	entropy   *humanize.EntropyInjector
	logger    zerolog.Logger
}

func NewMessagingController(
	cfg *config.Config,
	repo *storage.Repository,
	profile *ProfileController,
	analyzer *detector.Analyzer,
	velocity *scheduler.VelocityController,
	collector *telemetry.Collector,
	mouse *humanize.MouseController,
	keyboard *humanize.KeyboardController,
	timing *humanize.TimingController,
	entropy *humanize.EntropyInjector,
	logger zerolog.Logger,
) *MessagingController {
	return &MessagingController{
		cfg:       cfg,
		repo:      repo,
		profile:   profile,
		analyzer:  analyzer,
		velocity:  velocity,
		collector: collector,
		mouse:     mouse,
		keyboard:  keyboard,
		timing:    timing,
		entropy:   entropy,
		logger:    logger.With().Str("component", "messaging").Logger(),
	}
}

func (m *MessagingController) SendMessage(ctx context.Context, page *rod.Page, profileURL string, message string) error {
	canPerform, _, err := m.velocity.CanPerformAction("message")
	if err != nil || !canPerform {
		return ErrMessageLimitReached
	}

	profileData, err := m.profile.Visit(ctx, page, profileURL)
	if err != nil {
		return fmt.Errorf("visit profile: %w", err)
	}

	if !profileData.Connected {
		return ErrNotConnected
	}

	m.timing.WaitBetween(1000, 2000)

	messageBtn, err := m.findElement(page, S.MessageButton())
	if err != nil {
		return fmt.Errorf("message button not found: %w", err)
	}

	if err := m.clickWithHumanization(page, messageBtn); err != nil {
		return fmt.Errorf("click message button: %w", err)
	}

	m.timing.WaitBetween(1000, 2000)

	personalizedMessage := m.personalizeMessage(message, profileData)

	if err := m.typeAndSendMessage(page, personalizedMessage); err != nil {
		m.collector.RecordFailure("message")
		return err
	}

	m.collector.RecordSuccess("message")
	m.velocity.RecordAction("message")

	m.logMessage(profileURL, personalizedMessage)

	m.logger.Info().Str("profile", profileURL).Msg("message sent")
	return nil
}

func (m *MessagingController) typeAndSendMessage(page *rod.Page, message string) error {
	textarea, err := m.waitForMessageTextarea(page)
	if err != nil {
		return fmt.Errorf("message textarea not found: %w", err)
	}

	if err := m.clickWithHumanization(page, textarea); err != nil {
		return err
	}

	m.timing.WaitBetween(300, 600)

	if err := m.keyboard.TypeWithVariation(textarea, message); err != nil {
		return fmt.Errorf("type message: %w", err)
	}

	m.timing.WaitBetween(500, 1000)

	sendBtn, err := m.findElement(page, S.SendMessageButton())
	if err != nil {
		return fmt.Errorf("send button not found: %w", err)
	}

	if err := m.clickWithHumanization(page, sendBtn); err != nil {
		return fmt.Errorf("click send: %w", err)
	}

	m.timing.WaitBetween(1000, 2000)

	if signal, err := m.analyzer.AnalyzePage(); err == nil && signal != nil {
		if signal.Type == detector.SignalActionBlocked {
			return ErrMessageFailed
		}
	}

	return nil
}

func (m *MessagingController) waitForMessageTextarea(page *rod.Page) (*rod.Element, error) {
	timeout := time.After(10 * time.Second)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-timeout:
			return nil, errors.New("timeout waiting for message textarea")
		case <-ticker.C:
			for _, sel := range S.MessageTextarea() {
				el, err := page.Timeout(100 * time.Millisecond).Element(sel)
				if err == nil && el != nil {
					visible, _ := el.Visible()
					if visible {
						return el, nil
					}
				}
			}
		}
	}
}

func (m *MessagingController) personalizeMessage(template string, data *ProfileData) string {
	message := template

	firstName := data.Name
	if spaceIdx := strings.Index(data.Name, " "); spaceIdx > 0 {
		firstName = data.Name[:spaceIdx]
	}

	replacements := map[string]string{
		"{{name}}":      data.Name,
		"{{firstName}}": firstName,
		"{{company}}":   data.Company,
		"{{title}}":     data.Headline,
		"{{location}}":  data.Location,
	}

	for placeholder, value := range replacements {
		message = strings.ReplaceAll(message, placeholder, value)
	}

	return message
}

func (m *MessagingController) logMessage(profileURL, content string) {
	var profileID int64
	if profile, err := m.repo.GetProfileByURL(profileURL); err == nil && profile != nil {
		profileID = profile.ID
	}

	msg := &storage.Message{
		ProfileID: profileID,
		Direction: storage.MessageDirectionOutgoing,
		Content:   content,
		Status:    storage.MessageStatusSent,
		SentAt:    time.Now(),
	}

	m.repo.LogMessage(msg)
}

func (m *MessagingController) SendFollowUp(ctx context.Context, page *rod.Page, days int) error {
	profiles, err := m.repo.GetProfilesForFollowUp(days)
	if err != nil {
		return fmt.Errorf("get profiles for follow-up: %w", err)
	}

	m.logger.Info().Int("count", len(profiles)).Msg("profiles eligible for follow-up")

	for _, profile := range profiles {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		canPerform, _, _ := m.velocity.CanPerformAction("message")
		if !canPerform {
			m.logger.Info().Msg("message limit reached, stopping follow-up")
			break
		}

		if profile.ConnectionStatus != storage.ConnectionStatusAccepted {
			continue
		}

		followUpMessage := m.cfg.LinkedIn.FollowUpTemplate
		if followUpMessage == "" {
			continue
		}

		if err := m.SendMessage(ctx, page, profile.LinkedInURL, followUpMessage); err != nil {
			m.logger.Warn().
				Err(err).
				Str("profile", profile.LinkedInURL).
				Msg("follow-up message failed")
			continue
		}

		m.timing.WaitBetween(5000, 10000)
	}

	return nil
}

func (m *MessagingController) GetNewConnections(ctx context.Context, page *rod.Page) ([]string, error) {
	if err := page.Navigate("https://www.linkedin.com/mynetwork/invite-connect/connections/"); err != nil {
		return nil, fmt.Errorf("navigate to connections: %w", err)
	}

	page.WaitLoad()
	m.timing.WaitBetween(2000, 4000)

	var newConnections []string

	connectionItems, err := page.Timeout(5 * time.Second).Elements(".mn-connection-card")
	if err != nil {
		return newConnections, nil
	}

	for _, item := range connectionItems {
		link, err := item.Element("a[href*='/in/']")
		if err != nil {
			continue
		}

		href, err := link.Attribute("href")
		if err != nil || href == nil {
			continue
		}

		profileURL := m.normalizeProfileURL(*href)
		if profileURL == "" {
			continue
		}

		existingProfile, err := m.repo.GetProfileByURL(profileURL)
		if err != nil || existingProfile == nil {
			continue
		}

		if existingProfile.ConnectionStatus == storage.ConnectionStatusSent {
			if err := m.repo.UpdateProfileStatus(existingProfile.ID, storage.ConnectionStatusAccepted); err == nil {
				newConnections = append(newConnections, profileURL)
			}
		}
	}

	return newConnections, nil
}

func (m *MessagingController) normalizeProfileURL(rawURL string) string {
	matches := profileURLRegex.FindStringSubmatch(rawURL)
	if len(matches) >= 2 {
		return fmt.Sprintf("https://www.linkedin.com/in/%s/", matches[1])
	}
	return ""
}

func (m *MessagingController) GetDailyCount() (int, error) {
	stats, err := m.repo.GetDailyStats(time.Now())
	if err != nil {
		return 0, err
	}
	return stats.MessagesSent, nil
}

func (m *MessagingController) GetRemainingQuota() int {
	effectiveLimit := m.velocity.GetEffectiveLimit("message")
	count, err := m.repo.GetTodayActionCount(storage.ActionTypeMessageSend)
	if err != nil {
		return effectiveLimit
	}
	remaining := effectiveLimit - count
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (m *MessagingController) findElement(page *rod.Page, selectors []string) (*rod.Element, error) {
	for _, sel := range selectors {
		el, err := page.Timeout(3 * time.Second).Element(sel)
		if err == nil && el != nil {
			visible, _ := el.Visible()
			if visible {
				return el, nil
			}
		}
	}
	return nil, errors.New("element not found")
}

func (m *MessagingController) clickWithHumanization(page *rod.Page, el *rod.Element) error {
	m.entropy.MaybeInjectEntropy()
	return m.mouse.ClickElement(el)
}

func (m *MessagingController) CloseMessageWindow(page *rod.Page) error {
	closeSelectors := []string{
		".msg-overlay-bubble-header__control--close",
		"button[aria-label='Close']",
		".msg-overlay-bubble-header button:last-child",
	}

	for _, sel := range closeSelectors {
		btn, err := page.Timeout(1 * time.Second).Element(sel)
		if err == nil && btn != nil {
			return btn.Click(proto.InputMouseButtonLeft, 1)
		}
	}

	return nil
}
