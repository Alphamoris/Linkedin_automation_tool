package linkedin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/rs/zerolog"

	"github.com/user/linkedin-automation/internal/config"
	"github.com/user/linkedin-automation/internal/detector"
	"github.com/user/linkedin-automation/internal/humanize"
	"github.com/user/linkedin-automation/internal/storage"
)

var (
	ErrNoResults   = errors.New("no search results found")
	ErrRateLimited = errors.New("search rate limited")
)

type SearchParams struct {
	Keywords string
	Title    string
	Company  string
	Location string
	Industry string
	MaxPages int
}

type SearchResult struct {
	ProfileURL  string
	Name        string
	Headline    string
	Location    string
	Connectable bool // Whether the profile has a Connect button
}

type SearchController struct {
	cfg      *config.Config
	repo     *storage.Repository
	analyzer *detector.Analyzer
	mouse    *humanize.MouseController
	keyboard *humanize.KeyboardController
	scroll   *humanize.ScrollController
	timing   *humanize.TimingController
	logger   zerolog.Logger
	seenURLs map[string]bool
}

func NewSearchController(
	cfg *config.Config,
	repo *storage.Repository,
	analyzer *detector.Analyzer,
	mouse *humanize.MouseController,
	keyboard *humanize.KeyboardController,
	scroll *humanize.ScrollController,
	timing *humanize.TimingController,
	logger zerolog.Logger,
) *SearchController {
	return &SearchController{
		cfg:      cfg,
		repo:     repo,
		analyzer: analyzer,
		mouse:    mouse,
		keyboard: keyboard,
		scroll:   scroll,
		timing:   timing,
		logger:   logger.With().Str("component", "search").Logger(),
		seenURLs: make(map[string]bool),
	}
}

func (s *SearchController) Search(ctx context.Context, page *rod.Page, params SearchParams) ([]SearchResult, error) {
	s.logger.Info().
		Str("keywords", params.Keywords).
		Str("title", params.Title).
		Int("maxPages", params.MaxPages).
		Msg("starting search")

	searchURL := s.buildSearchURL(params)
	if err := page.Navigate(searchURL); err != nil {
		return nil, fmt.Errorf("navigate to search: %w", err)
	}

	page.WaitLoad()
	s.timing.WaitBetween(2000, 4000)

	if signal, err := s.analyzer.AnalyzePage(); err == nil && signal != nil {
		if signal.Type == detector.SignalHTTP429 {
			return nil, ErrRateLimited
		}
	}

	var allResults []SearchResult
	maxPages := params.MaxPages
	if maxPages <= 0 {
		maxPages = 5
	}

	for pageNum := 1; pageNum <= maxPages; pageNum++ {
		select {
		case <-ctx.Done():
			return allResults, ctx.Err()
		default:
		}

		s.logger.Debug().Int("page", pageNum).Msg("processing search results page")

		results, err := s.extractPageResults(page)
		if err != nil {
			s.logger.Warn().Err(err).Int("page", pageNum).Msg("failed to extract results")
			break
		}

		for _, r := range results {
			if !s.isDuplicate(r.ProfileURL) {
				allResults = append(allResults, r)
				s.seenURLs[r.ProfileURL] = true
			}
		}

		if pageNum < maxPages && !s.goToNextPage(ctx, page) {
			break
		}

		s.timing.WaitBetween(2000, 5000)
	}

	s.logger.Info().Int("total", len(allResults)).Msg("search completed")
	return allResults, nil
}

func (s *SearchController) buildSearchURL(params SearchParams) string {
	base := "https://www.linkedin.com/search/results/people/?"
	q := url.Values{}

	if params.Keywords != "" {
		q.Set("keywords", params.Keywords)
	}

	filters := []string{}

	if params.Title != "" {
		filters = append(filters, fmt.Sprintf("title->%s", params.Title))
	}
	if params.Company != "" {
		filters = append(filters, fmt.Sprintf("currentCompany->%s", params.Company))
	}
	if params.Location != "" {
		filters = append(filters, fmt.Sprintf("geoUrn->%s", params.Location))
	}
	if params.Industry != "" {
		filters = append(filters, fmt.Sprintf("industry->%s", params.Industry))
	}

	if len(filters) > 0 {
		q.Set("origin", "FACETED_SEARCH")
	} else {
		q.Set("origin", "GLOBAL_SEARCH_HEADER")
	}

	return base + q.Encode()
}

func (s *SearchController) extractPageResults(page *rod.Page) ([]SearchResult, error) {
	// Scroll to load results
	s.scroll.ScrollDown(300)
	s.timing.WaitBetween(500, 1000)
	s.scroll.ScrollDown(300)
	s.timing.WaitBetween(1000, 2000)

	var resultElements []*rod.Element

	// Try each selector
	for _, sel := range S.SearchResultsPeople() {
		s.logger.Debug().Str("selector", sel).Msg("trying search result selector")
		elements, err := page.Timeout(3 * time.Second).Elements(sel)
		if err == nil && len(elements) > 0 {
			s.logger.Debug().Int("count", len(elements)).Str("selector", sel).Msg("found elements")
			resultElements = elements
			break
		}
	}

	// Fallback: find all links to profiles
	if len(resultElements) == 0 {
		s.logger.Debug().Msg("trying fallback: finding all profile links")
		links, err := page.Timeout(3 * time.Second).Elements("a[href*='/in/']")
		if err == nil && len(links) > 0 {
			var results []SearchResult
			for _, link := range links {
				href, _ := link.Attribute("href")
				if href != nil && strings.Contains(*href, "/in/") {
					text, _ := link.Text()
					result := SearchResult{
						ProfileURL: s.normalizeProfileURL(*href),
						Name:       strings.TrimSpace(text),
					}
					if result.ProfileURL != "" && result.Name != "" && len(result.Name) < 100 {
						results = append(results, result)
					}
				}
			}
			if len(results) > 0 {
				s.logger.Info().Int("count", len(results)).Msg("found profiles via fallback")
				return results, nil
			}
		}
	}

	if len(resultElements) == 0 {
		// Log page content for debugging
		html, _ := page.HTML()
		if len(html) > 500 {
			s.logger.Debug().Str("html_preview", html[:500]).Msg("page content preview")
		}
		return nil, ErrNoResults
	}

	var results []SearchResult
	for _, el := range resultElements {
		result := s.extractResultFromElement(el)
		if result.ProfileURL != "" {
			results = append(results, result)
		}
	}

	return results, nil
}

func (s *SearchController) extractResultFromElement(el *rod.Element) SearchResult {
	result := SearchResult{}

	// Try to find profile link within the element
	for _, sel := range S.ProfileLink() {
		link, err := el.Element(sel)
		if err == nil && link != nil {
			href, err := link.Attribute("href")
			if err == nil && href != nil {
				result.ProfileURL = s.normalizeProfileURL(*href)
				s.logger.Debug().Str("url", result.ProfileURL).Msg("found profile link")
			}

			text, err := link.Text()
			if err == nil {
				result.Name = strings.TrimSpace(text)
			}
			break
		}
	}

	// Fallback: find any link with /in/ in it
	if result.ProfileURL == "" {
		links, err := el.Elements("a[href*='/in/']")
		if err == nil {
			for _, link := range links {
				href, _ := link.Attribute("href")
				if href != nil && strings.Contains(*href, "/in/") {
					result.ProfileURL = s.normalizeProfileURL(*href)
					text, _ := link.Text()
					if text != "" && len(text) < 100 {
						result.Name = strings.TrimSpace(text)
					}
					s.logger.Debug().Str("url", result.ProfileURL).Str("name", result.Name).Msg("found via fallback in element")
					break
				}
			}
		}
	}

	headlineSelectors := []string{
		".entity-result__primary-subtitle",
		".entity-result__summary",
	}
	for _, sel := range headlineSelectors {
		headline, err := el.Element(sel)
		if err == nil && headline != nil {
			text, err := headline.Text()
			if err == nil {
				result.Headline = strings.TrimSpace(text)
				break
			}
		}
	}

	locationSelectors := []string{
		".entity-result__secondary-subtitle",
	}
	for _, sel := range locationSelectors {
		loc, err := el.Element(sel)
		if err == nil && loc != nil {
			text, err := loc.Text()
			if err == nil {
				result.Location = strings.TrimSpace(text)
				break
			}
		}
	}

	// Check if profile is connectable (has Connect button in the result)
	result.Connectable = s.hasConnectButton(el)

	return result
}

var profileURLRegex = regexp.MustCompile(`/in/([^/?]+)`)

func (s *SearchController) hasConnectButton(el *rod.Element) bool {
	// Check for Connect button in search result
	connectSelectors := []string{
		"button[aria-label*='connect' i]",
		"button[aria-label*='Connect']",
		"button:has-text('Connect')",
		"button span:has-text('Connect')",
	}

	for _, sel := range connectSelectors {
		btn, err := el.Element(sel)
		if err == nil && btn != nil {
			text, _ := btn.Text()
			if strings.Contains(strings.ToLower(text), "connect") {
				return true
			}
		}
	}

	// Also check if there's a "Pending" or "Message" button (means not connectable)
	pendingSelectors := []string{
		"button[aria-label*='Pending']",
		"button:has-text('Pending')",
		"button:has-text('Message')",
	}
	for _, sel := range pendingSelectors {
		btn, err := el.Element(sel)
		if err == nil && btn != nil {
			return false // Has Pending or Message, so not connectable
		}
	}

	// Default to true if we can't determine (will be checked when visiting profile)
	return true
}

func (s *SearchController) normalizeProfileURL(rawURL string) string {
	matches := profileURLRegex.FindStringSubmatch(rawURL)
	if len(matches) >= 2 {
		return fmt.Sprintf("https://www.linkedin.com/in/%s/", matches[1])
	}
	return ""
}

func (s *SearchController) isDuplicate(profileURL string) bool {
	if s.seenURLs[profileURL] {
		return true
	}

	profile, err := s.repo.GetProfileByURL(profileURL)
	if err == nil && profile != nil {
		return true
	}

	return false
}

func (s *SearchController) goToNextPage(ctx context.Context, page *rod.Page) bool {
	s.scroll.ScrollToBottom()
	s.timing.WaitBetween(500, 1000)

	for _, sel := range S.NextPageButton() {
		btn, err := page.Timeout(3 * time.Second).Element(sel)
		if err != nil {
			continue
		}

		disabled, _ := btn.Attribute("disabled")
		if disabled != nil {
			return false
		}

		visible, _ := btn.Visible()
		if !visible {
			continue
		}

		box, err := btn.Shape()
		if err != nil {
			btn.Click(proto.InputMouseButtonLeft, 1)
		} else if len(box.Quads) > 0 {
			s.mouse.ClickElement(btn)
		}

		page.WaitLoad()
		s.timing.WaitBetween(1500, 3000)
		return true
	}

	return false
}

func (s *SearchController) SearchByURL(ctx context.Context, page *rod.Page, searchURL string) ([]SearchResult, error) {
	if err := page.Navigate(searchURL); err != nil {
		return nil, fmt.Errorf("navigate to search URL: %w", err)
	}

	page.WaitLoad()
	s.timing.WaitBetween(2000, 4000)

	return s.extractPageResults(page)
}

func (s *SearchController) ClearSeenURLs() {
	s.seenURLs = make(map[string]bool)
}

func (s *SearchController) GetSeenCount() int {
	return len(s.seenURLs)
}
