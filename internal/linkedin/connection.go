package linkedin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/rs/zerolog"

	"github.com/user/linkedin-automation/internal/config"
	"github.com/user/linkedin-automation/internal/detector"
	"github.com/user/linkedin-automation/internal/humanize"
	"github.com/user/linkedin-automation/internal/scheduler"
	"github.com/user/linkedin-automation/internal/storage"
	"github.com/user/linkedin-automation/internal/telemetry"
)

const MaxNoteLength = 300

var (
	ErrDailyLimitReached = errors.New("daily connection limit reached")
	ErrAlreadyConnected  = errors.New("already connected to this profile")
	ErrAlreadyPending    = errors.New("connection request already pending")
	ErrConnectFailed     = errors.New("connection request failed")
	ErrNoteTooLong       = errors.New("connection note exceeds 300 characters")
)

type ConnectionController struct {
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

func NewConnectionController(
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
) *ConnectionController {
	return &ConnectionController{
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
		logger:    logger.With().Str("component", "connection").Logger(),
	}
}

func (c *ConnectionController) Connect(ctx context.Context, page *rod.Page, profileURL string, note string) error {
	c.logger.Debug().Str("url", profileURL).Msg("starting connection request")

	canPerform, _, err := c.velocity.CanPerformAction("connect")
	if err != nil || !canPerform {
		c.logger.Debug().Msg("daily limit reached")
		return ErrDailyLimitReached
	}

	if len(note) > MaxNoteLength {
		return ErrNoteTooLong
	}

	c.logger.Debug().Msg("visiting profile")
	profileData, err := c.profile.Visit(ctx, page, profileURL)
	if err != nil {
		c.logger.Error().Err(err).Msg("failed to visit profile")
		return fmt.Errorf("visit profile: %w", err)
	}
	c.logger.Debug().Str("name", profileData.Name).Bool("connected", profileData.Connected).Bool("pending", profileData.Pending).Msg("profile visited")

	if profileData.Connected {
		c.logger.Debug().Msg("already connected")
		return ErrAlreadyConnected
	}

	if profileData.Pending {
		c.logger.Debug().Msg("already pending")
		return ErrAlreadyPending
	}

	c.timing.WaitBetween(1000, 2000)

	c.logger.Debug().Msg("looking for connect button")
	connectBtn, err := c.profile.GetConnectionButton(page)
	if err != nil {
		c.logger.Warn().Err(err).Msg("connect button not found")
		return ErrConnectFailed
	}
	c.logger.Debug().Msg("connect button found, clicking")

	if err := c.clickWithHumanization(page, connectBtn); err != nil {
		return fmt.Errorf("click connect: %w", err)
	}

	// Wait longer for modal to appear
	c.timing.WaitBetween(1500, 2500)

	// Wait for modal dialog to be visible
	c.logger.Debug().Msg("waiting for connection modal")
	modalCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	page.Context(modalCtx).MustElement("div[role='dialog']")
	c.timing.WaitBetween(500, 800)

	if note != "" {
		if err := c.addConnectionNote(page, note, profileData); err != nil {
			c.logger.Warn().Err(err).Msg("failed to add note, sending without note")
		}
	}

	if err := c.sendConnectionRequest(page); err != nil {
		c.collector.RecordFailure("connect")
		return err
	}

	c.collector.RecordSuccess("connect")
	c.velocity.RecordAction("connect")

	// Increment daily stats for status tracking
	dateStr := time.Now().Format("2006-01-02")
	if err := c.repo.IncrementDailyStat(dateStr, "connections_sent"); err != nil {
		c.logger.Warn().Err(err).Msg("failed to increment daily stat")
	}

	if profile, err := c.repo.GetProfileByURL(profileData.URL); err == nil && profile != nil {
		if err := c.repo.UpdateProfileStatus(profile.ID, storage.ConnectionStatusSent); err != nil {
			c.logger.Warn().Err(err).Msg("failed to update profile status")
		}
	}

	c.logAction(profileURL, note)

	c.logger.Info().Str("profile", profileURL).Msg("connection request sent")
	return nil
}

func (c *ConnectionController) addConnectionNote(page *rod.Page, note string, profileData *ProfileData) error {
	addNoteBtn, err := c.findElement(page, S.AddNoteButton())
	if err != nil {
		return fmt.Errorf("add note button not found: %w", err)
	}

	if err := c.clickWithHumanization(page, addNoteBtn); err != nil {
		return fmt.Errorf("click add note: %w", err)
	}

	c.timing.WaitBetween(300, 600)

	textarea, err := c.findElement(page, S.NoteTextarea())
	if err != nil {
		return fmt.Errorf("note textarea not found: %w", err)
	}

	personalizedNote := c.personalizeNote(note, profileData)
	if len(personalizedNote) > MaxNoteLength {
		personalizedNote = personalizedNote[:MaxNoteLength]
	}

	if err := c.clickWithHumanization(page, textarea); err != nil {
		return err
	}

	c.timing.WaitBetween(200, 400)

	return c.keyboard.TypeWithVariation(textarea, personalizedNote)
}

func (c *ConnectionController) personalizeNote(template string, data *ProfileData) string {
	note := template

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
		note = strings.ReplaceAll(note, placeholder, value)
	}

	return note
}

func (c *ConnectionController) sendConnectionRequest(page *rod.Page) error {
	c.timing.WaitBetween(800, 1500)

	c.logger.Debug().Msg("looking for send button in modal")

	// Try multiple times with increasing wait
	var sendBtn *rod.Element
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		sendBtn, err = c.findElement(page, S.SendInviteButton())
		if err == nil && sendBtn != nil {
			c.logger.Debug().Int("attempt", attempt+1).Msg("send button found")
			break
		}
		c.logger.Debug().Int("attempt", attempt+1).Msg("send button not found, retrying")
		c.timing.WaitBetween(1000, 1500)
	}

	if err != nil {
		return fmt.Errorf("send button not found: %w", err)
	}

	if err := c.clickWithHumanization(page, sendBtn); err != nil {
		return fmt.Errorf("click send: %w", err)
	}

	c.timing.WaitBetween(1000, 2000)

	if signal, err := c.analyzer.AnalyzePage(); err == nil && signal != nil {
		if signal.Type == detector.SignalActionBlocked {
			return ErrConnectFailed
		}
	}

	return nil
}

func (c *ConnectionController) logAction(profileURL, note string) {
	var profileID *int64
	if profile, err := c.repo.GetProfileByURL(profileURL); err == nil && profile != nil {
		profileID = &profile.ID
	}

	action := &storage.Action{
		ProfileID:  profileID,
		ActionType: storage.ActionTypeConnectionSend,
		Status:     storage.ActionStatusCompleted,
		Details:    note,
	}

	c.repo.LogAction(action)
}

func (c *ConnectionController) GetDailyCount() (int, error) {
	stats, err := c.repo.GetDailyStats(time.Now())
	if err != nil {
		return 0, err
	}
	return stats.ConnectionsSent, nil
}

func (c *ConnectionController) GetRemainingQuota() int {
	effectiveLimit := c.velocity.GetEffectiveLimit("connect")
	count, err := c.repo.GetTodayActionCount(storage.ActionTypeConnectionSend)
	if err != nil {
		return effectiveLimit
	}
	remaining := effectiveLimit - count
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (c *ConnectionController) findElement(page *rod.Page, selectors []string) (*rod.Element, error) {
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

func (c *ConnectionController) clickWithHumanization(page *rod.Page, el *rod.Element) error {
	c.entropy.MaybeInjectEntropy()
	return c.mouse.ClickElement(el)
}

func (c *ConnectionController) WithdrawPending(ctx context.Context, page *rod.Page, profileURL string) error {
	if err := page.Navigate(profileURL); err != nil {
		return fmt.Errorf("navigate to profile: %w", err)
	}

	page.WaitLoad()
	c.timing.WaitBetween(1500, 3000)

	pendingBtn, err := c.findElement(page, S.PendingButton())
	if err != nil {
		return errors.New("pending button not found")
	}

	if err := c.clickWithHumanization(page, pendingBtn); err != nil {
		return fmt.Errorf("click pending: %w", err)
	}

	c.timing.WaitBetween(300, 600)

	withdrawBtn, err := c.findElement(page, S.WithdrawButton())
	if err != nil {
		return errors.New("withdraw button not found")
	}

	if err := c.clickWithHumanization(page, withdrawBtn); err != nil {
		return fmt.Errorf("click withdraw: %w", err)
	}

	c.timing.WaitBetween(500, 1000)

	if profile, err := c.repo.GetProfileByURL(profileURL); err == nil && profile != nil {
		if err := c.repo.UpdateProfileStatus(profile.ID, storage.ConnectionStatusPending); err != nil {
			c.logger.Warn().Err(err).Msg("failed to update profile status")
		}
	}

	c.logger.Info().Str("profile", profileURL).Msg("connection request withdrawn")
	return nil
}
