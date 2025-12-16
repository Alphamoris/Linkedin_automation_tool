package linkedin

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/rs/zerolog"

	"github.com/user/linkedin-automation/internal/config"
	"github.com/user/linkedin-automation/internal/detector"
	"github.com/user/linkedin-automation/internal/humanize"
	"github.com/user/linkedin-automation/internal/storage"
)

var (
	ErrProfileNotFound = errors.New("profile not found")
	ErrProfileBlocked  = errors.New("profile access blocked")
)

type ProfileData struct {
	URL       string
	Name      string
	Headline  string
	Company   string
	Location  string
	About     string
	Connected bool
	Pending   bool
}

type ProfileController struct {
	cfg      *config.Config
	repo     *storage.Repository
	analyzer *detector.Analyzer
	mouse    *humanize.MouseController
	scroll   *humanize.ScrollController
	timing   *humanize.TimingController
	entropy  *humanize.EntropyInjector
	logger   zerolog.Logger
}

func NewProfileController(
	cfg *config.Config,
	repo *storage.Repository,
	analyzer *detector.Analyzer,
	mouse *humanize.MouseController,
	scroll *humanize.ScrollController,
	timing *humanize.TimingController,
	entropy *humanize.EntropyInjector,
	logger zerolog.Logger,
) *ProfileController {
	return &ProfileController{
		cfg:      cfg,
		repo:     repo,
		analyzer: analyzer,
		mouse:    mouse,
		scroll:   scroll,
		timing:   timing,
		entropy:  entropy,
		logger:   logger.With().Str("component", "profile").Logger(),
	}
}

func (p *ProfileController) Visit(ctx context.Context, page *rod.Page, profileURL string) (*ProfileData, error) {
	p.logger.Debug().Str("url", profileURL).Msg("visiting profile")

	if err := page.Navigate(profileURL); err != nil {
		return nil, fmt.Errorf("navigate to profile: %w", err)
	}

	page.WaitLoad()
	p.logger.Debug().Msg("page loaded, waiting for content")
	p.timing.WaitBetween(2000, 4000)

	if signal, err := p.analyzer.AnalyzePage(); err == nil && signal != nil {
		p.logger.Debug().Str("signal", string(signal.Type)).Msg("detected signal on page")
		switch signal.Type {
		case detector.SignalActionBlocked:
			return nil, ErrProfileBlocked
		case detector.SignalHTTP429:
			return nil, ErrRateLimited
		}
	}

	p.logger.Debug().Msg("simulating profile viewing")
	p.simulateProfileViewing(page)

	p.logger.Debug().Msg("extracting profile data")
	data, err := p.extractProfileData(page)
	if err != nil {
		p.logger.Error().Err(err).Msg("failed to extract profile data")
		return nil, err
	}
	p.logger.Debug().Str("name", data.Name).Str("headline", data.Headline).Msg("extracted profile data")

	data.URL = profileURL
	data.Connected = p.isConnected(page)
	data.Pending = p.isPending(page)

	if err := p.saveToDatabase(data); err != nil {
		p.logger.Warn().Err(err).Msg("failed to save profile to database")
	}

	return data, nil
}

func (p *ProfileController) simulateProfileViewing(page *rod.Page) {
	p.timing.WaitBetween(500, 1500)

	p.scroll.ReadingScroll(800)

	p.entropy.MaybeInjectEntropy()
}

func (p *ProfileController) extractProfileData(page *rod.Page) (*ProfileData, error) {
	data := &ProfileData{}

	data.Name = p.extractText(page, S.ProfileName())
	if data.Name == "" {
		// Try to get name from page title as fallback
		info, err := page.Info()
		if err == nil && info.Title != "" {
			parts := strings.Split(info.Title, " | ")
			if len(parts) > 0 && parts[0] != "" && parts[0] != "LinkedIn" {
				data.Name = strings.TrimSpace(parts[0])
			}
		}
	}
	if data.Name == "" {
		p.logger.Warn().Msg("Could not extract profile name, continuing anyway")
		data.Name = "Unknown"
	}

	data.Headline = p.extractText(page, S.ProfileHeadline())
	data.Company = p.extractCompany(page)
	data.Location = p.extractText(page, S.ProfileLocation())
	data.About = p.extractAbout(page)

	return data, nil
}

func (p *ProfileController) extractText(page *rod.Page, selectors []string) string {
	for _, sel := range selectors {
		el, err := page.Timeout(2 * time.Second).Element(sel)
		if err != nil {
			continue
		}

		visible, _ := el.Visible()
		if !visible {
			continue
		}

		text, err := el.Text()
		if err == nil && text != "" {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

func (p *ProfileController) extractCompany(page *rod.Page) string {
	for _, sel := range S.ProfileCompany() {
		el, err := page.Timeout(2 * time.Second).Element(sel)
		if err != nil {
			continue
		}

		text, err := el.Text()
		if err == nil && text != "" {
			company := strings.TrimSpace(text)
			company = strings.Split(company, "\n")[0]
			return company
		}
	}

	experienceSelectors := []string{
		"#experience ~ .pvs-list__outer-container li:first-child .t-bold span",
		".experience-section li:first-child .pv-entity__secondary-title",
	}
	for _, sel := range experienceSelectors {
		el, err := page.Timeout(1 * time.Second).Element(sel)
		if err == nil && el != nil {
			text, _ := el.Text()
			if text != "" {
				return strings.TrimSpace(text)
			}
		}
	}

	return ""
}

func (p *ProfileController) extractAbout(page *rod.Page) string {
	aboutSelectors := []string{
		"#about ~ .pvs-list__outer-container .inline-show-more-text",
		".pv-about__summary-text",
		"section.pv-about-section p",
	}

	for _, sel := range aboutSelectors {
		el, err := page.Timeout(1 * time.Second).Element(sel)
		if err != nil {
			continue
		}

		text, err := el.Text()
		if err == nil && text != "" {
			about := strings.TrimSpace(text)
			if len(about) > 500 {
				about = about[:500] + "..."
			}
			return about
		}
	}

	return ""
}

func (p *ProfileController) isConnected(page *rod.Page) bool {
	messageBtn, err := page.Timeout(1 * time.Second).Element("button:has-text('Message')")
	if err == nil && messageBtn != nil {
		visible, _ := messageBtn.Visible()
		if visible {
			for _, sel := range S.ConnectButton() {
				connectBtn, err := page.Timeout(500 * time.Millisecond).Element(sel)
				if err == nil && connectBtn != nil {
					return false
				}
			}
			return true
		}
	}
	return false
}

func (p *ProfileController) isPending(page *rod.Page) bool {
	for _, sel := range S.PendingButton() {
		btn, err := page.Timeout(1 * time.Second).Element(sel)
		if err == nil && btn != nil {
			visible, _ := btn.Visible()
			if visible {
				return true
			}
		}
	}
	return false
}

func (p *ProfileController) saveToDatabase(data *ProfileData) error {
	status := storage.ConnectionStatusPending
	if data.Connected {
		status = storage.ConnectionStatusAccepted
	} else if data.Pending {
		status = storage.ConnectionStatusSent
	}

	profile := &storage.Profile{
		LinkedInURL:      data.URL,
		Name:             data.Name,
		Headline:         data.Headline,
		Company:          data.Company,
		Location:         data.Location,
		ConnectionStatus: status,
	}

	return p.repo.CreateProfile(profile)
}

func (p *ProfileController) GetConnectionButton(page *rod.Page) (*rod.Element, error) {
	for _, sel := range S.ConnectButton() {
		btn, err := page.Timeout(2 * time.Second).Element(sel)
		if err != nil {
			continue
		}

		visible, _ := btn.Visible()
		if !visible {
			continue
		}

		text, _ := btn.Text()
		if strings.Contains(strings.ToLower(text), "connect") {
			return btn, nil
		}
	}

	moreBtn, err := p.findElement(page, S.MoreActionsButton())
	if err == nil && moreBtn != nil {
		p.clickElement(page, moreBtn)
		p.timing.WaitBetween(300, 600)

		for _, sel := range S.DropdownConnect() {
			dropdownItem, err := page.Timeout(2 * time.Second).Element(sel)
			if err == nil && dropdownItem != nil {
				return dropdownItem, nil
			}
		}
	}

	return nil, errors.New("connect button not found")
}

func (p *ProfileController) findElement(page *rod.Page, selectors []string) (*rod.Element, error) {
	for _, sel := range selectors {
		el, err := page.Timeout(2 * time.Second).Element(sel)
		if err == nil && el != nil {
			return el, nil
		}
	}
	return nil, errors.New("element not found")
}

func (p *ProfileController) clickElement(page *rod.Page, el *rod.Element) error {
	return p.mouse.ClickElement(el)
}

var profileUsernameRegex = regexp.MustCompile(`/in/([^/?]+)`)

func (p *ProfileController) ExtractUsername(profileURL string) string {
	matches := profileUsernameRegex.FindStringSubmatch(profileURL)
	if len(matches) >= 2 {
		return matches[1]
	}
	return ""
}

func (p *ProfileController) GetProfileFromDB(profileURL string) (*storage.Profile, error) {
	return p.repo.GetProfileByURL(profileURL)
}
