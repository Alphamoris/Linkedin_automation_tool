package browser

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/rs/zerolog/log"
	"github.com/user/linkedin-automation/internal/storage"
)

type SessionManager struct {
	browser   *rod.Browser
	repo      *storage.Repository
	crypto    *storage.Crypto
	sessionID string
}

func NewSessionManager(browser *rod.Browser, repo *storage.Repository, crypto *storage.Crypto) *SessionManager {
	return &SessionManager{
		browser:   browser,
		repo:      repo,
		crypto:    crypto,
		sessionID: fmt.Sprintf("session_%d", time.Now().UnixNano()),
	}
}

func (s *SessionManager) SaveSession(userAgent string) error {
	cookies, err := s.browser.GetCookies()
	if err != nil {
		return fmt.Errorf("getting cookies: %w", err)
	}

	cookiesJSON, err := json.Marshal(cookies)
	if err != nil {
		return fmt.Errorf("marshaling cookies: %w", err)
	}

	encryptedCookies, err := s.crypto.Encrypt(cookiesJSON)
	if err != nil {
		return fmt.Errorf("encrypting cookies: %w", err)
	}

	session := &storage.Session{
		SessionID:   s.sessionID,
		CookiesData: encryptedCookies,
		UserAgent:   userAgent,
		IsValid:     true,
		LastUsedAt:  time.Now(),
		ExpiresAt:   time.Now().Add(30 * 24 * time.Hour),
	}

	if err := s.repo.SaveSession(session); err != nil {
		return fmt.Errorf("saving session: %w", err)
	}

	log.Info().Str("sessionID", s.sessionID).Msg("Session saved")
	return nil
}

func (s *SessionManager) LoadSession() (bool, error) {
	session, err := s.repo.GetLatestValidSession()
	if err != nil {
		return false, fmt.Errorf("getting session: %w", err)
	}

	if session == nil {
		log.Info().Msg("No valid session found")
		return false, nil
	}

	decryptedCookies, err := s.crypto.Decrypt(session.CookiesData)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to decrypt session, invalidating")
		s.repo.InvalidateSession(session.SessionID)
		return false, nil
	}

	var cookies []*proto.NetworkCookie
	if err := json.Unmarshal(decryptedCookies, &cookies); err != nil {
		log.Warn().Err(err).Msg("Failed to unmarshal cookies, invalidating")
		s.repo.InvalidateSession(session.SessionID)
		return false, nil
	}

	if err := s.browser.SetCookies(s.convertCookies(cookies)); err != nil {
		return false, fmt.Errorf("setting cookies: %w", err)
	}

	s.sessionID = session.SessionID
	log.Info().Str("sessionID", s.sessionID).Msg("Session restored")
	return true, nil
}

func (s *SessionManager) convertCookies(cookies []*proto.NetworkCookie) []*proto.NetworkCookieParam {
	params := make([]*proto.NetworkCookieParam, len(cookies))
	for i, c := range cookies {
		params[i] = &proto.NetworkCookieParam{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
			SameSite: c.SameSite,
			Expires:  proto.TimeSinceEpoch(c.Expires),
		}
	}
	return params
}

func (s *SessionManager) InvalidateSession() error {
	if err := s.repo.InvalidateSession(s.sessionID); err != nil {
		return fmt.Errorf("invalidating session: %w", err)
	}
	log.Info().Str("sessionID", s.sessionID).Msg("Session invalidated")
	return nil
}

func (s *SessionManager) UpdateLastUsed() error {
	session := &storage.Session{
		SessionID:  s.sessionID,
		IsValid:    true,
		LastUsedAt: time.Now(),
		ExpiresAt:  time.Now().Add(30 * 24 * time.Hour),
	}
	return s.repo.SaveSession(session)
}

func (s *SessionManager) ValidateSession(page *rod.Page) (bool, error) {
	if err := page.Navigate("https://www.linkedin.com/feed/"); err != nil {
		return false, err
	}

	if err := page.WaitIdle(10 * time.Second); err != nil {
		return false, err
	}

	currentURL := page.MustInfo().URL

	if currentURL == "https://www.linkedin.com/feed/" ||
		currentURL == "https://www.linkedin.com/feed" {
		log.Info().Msg("Session is valid - already logged in")
		return true, nil
	}

	if containsAny(currentURL, []string{"/login", "/checkpoint", "/authwall"}) {
		log.Info().Str("url", currentURL).Msg("Session invalid - login required")
		return false, nil
	}

	return false, nil
}

func containsAny(s string, substrs []string) bool {
	for _, sub := range substrs {
		if len(s) >= len(sub) {
			for i := 0; i <= len(s)-len(sub); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
		}
	}
	return false
}

func (s *SessionManager) ClearBrowserData() error {
	pages, err := s.browser.Pages()
	if err != nil {
		return err
	}

	for _, page := range pages {
		page.MustEval(`() => {
			localStorage.clear();
			sessionStorage.clear();
		}`)
	}

	return nil
}

func (s *SessionManager) GetSessionID() string {
	return s.sessionID
}

func (s *SessionManager) RefreshSession(page *rod.Page, userAgent string) error {
	if err := page.Navigate("https://www.linkedin.com/feed/"); err != nil {
		return err
	}

	if err := page.WaitIdle(10 * time.Second); err != nil {
		return err
	}

	return s.SaveSession(userAgent)
}
