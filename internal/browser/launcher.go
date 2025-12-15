package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/go-rod/stealth"
	"github.com/rs/zerolog/log"
	"github.com/user/linkedin-automation/internal/config"
)

type Launcher struct {
	cfg      *config.BrowserConfig
	browser  *rod.Browser
	launcher *launcher.Launcher
}

func NewLauncher(cfg *config.BrowserConfig) *Launcher {
	return &Launcher{cfg: cfg}
}

func (l *Launcher) Launch() (*rod.Browser, error) {
	if err := l.ensureDataDir(); err != nil {
		return nil, err
	}

	l.launcher = launcher.New().
		Leakless(false). // Disable leakless to avoid Windows Defender false positive
		Headless(l.cfg.Headless).
		UserDataDir(l.cfg.UserDataDir).
		Set("disable-blink-features", "AutomationControlled").
		Set("disable-infobars").
		Set("disable-dev-shm-usage").
		Set("no-first-run").
		Set("no-default-browser-check")

	if l.cfg.DisableWebRTC {
		l.launcher = l.launcher.
			Set("disable-features", "WebRTC").
			Set("disable-webrtc-hw-encoding").
			Set("disable-webrtc-hw-decoding")
	}

	if l.cfg.Proxy != "" {
		l.launcher = l.launcher.Proxy(l.cfg.Proxy)
	}

	if l.cfg.ChromePath != "" {
		l.launcher = l.launcher.Bin(l.cfg.ChromePath)
	}

	l.launcher = l.launcher.
		Set("window-size", fmt.Sprintf("%d,%d", l.cfg.ScreenWidth, l.cfg.ScreenHeight))

	url, err := l.launcher.Launch()
	if err != nil {
		return nil, fmt.Errorf("launching browser: %w", err)
	}

	l.browser = rod.New().ControlURL(url)

	if l.cfg.SlowMotion > 0 {
		l.browser = l.browser.SlowMotion(time.Duration(l.cfg.SlowMotion) * time.Millisecond)
	}

	if l.cfg.DebugMode {
		l.browser = l.browser.Trace(true)
	}

	if err := l.browser.Connect(); err != nil {
		return nil, fmt.Errorf("connecting to browser: %w", err)
	}

	log.Info().
		Str("userDataDir", l.cfg.UserDataDir).
		Bool("headless", l.cfg.Headless).
		Msg("Browser launched")

	return l.browser, nil
}

func (l *Launcher) ensureDataDir() error {
	return os.MkdirAll(l.cfg.UserDataDir, 0755)
}

func (l *Launcher) NewStealthPage() (*rod.Page, error) {
	page, err := stealth.Page(l.browser)
	if err != nil {
		return nil, fmt.Errorf("creating stealth page: %w", err)
	}

	if err := l.applyCustomStealth(page); err != nil {
		log.Warn().Err(err).Msg("Failed to apply custom stealth")
	}

	if l.cfg.UserAgent != "" {
		if err := page.SetUserAgent(&proto.NetworkSetUserAgentOverride{UserAgent: l.cfg.UserAgent}); err != nil {
			return nil, fmt.Errorf("setting user agent: %w", err)
		}
	}

	if err := page.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width:  l.cfg.ScreenWidth,
		Height: l.cfg.ScreenHeight,
	}); err != nil {
		return nil, fmt.Errorf("setting viewport: %w", err)
	}

	return page, nil
}

func (l *Launcher) applyCustomStealth(page *rod.Page) error {
	stealthInjector := NewStealthInjector(l.cfg)
	return stealthInjector.Apply(page)
}

func (l *Launcher) Close() error {
	if l.browser != nil {
		return l.browser.Close()
	}
	return nil
}

func (l *Launcher) Browser() *rod.Browser {
	return l.browser
}

func (l *Launcher) GetProfilePath() string {
	return l.cfg.UserDataDir
}

func (l *Launcher) CleanProfile() error {
	cacheDir := filepath.Join(l.cfg.UserDataDir, "Default", "Cache")
	if err := os.RemoveAll(cacheDir); err != nil {
		log.Warn().Err(err).Msg("Failed to clean cache directory")
	}

	codeCache := filepath.Join(l.cfg.UserDataDir, "Default", "Code Cache")
	if err := os.RemoveAll(codeCache); err != nil {
		log.Warn().Err(err).Msg("Failed to clean code cache")
	}

	return nil
}

type BrowserPool struct {
	launchers []*Launcher
	cfg       *config.BrowserConfig
	size      int
}

func NewBrowserPool(cfg *config.BrowserConfig, size int) *BrowserPool {
	return &BrowserPool{
		cfg:  cfg,
		size: size,
	}
}

func (p *BrowserPool) Get() (*Launcher, error) {
	if len(p.launchers) < p.size {
		l := NewLauncher(p.cfg)
		if _, err := l.Launch(); err != nil {
			return nil, err
		}
		p.launchers = append(p.launchers, l)
		return l, nil
	}

	return p.launchers[0], nil
}

func (p *BrowserPool) CloseAll() error {
	var lastErr error
	for _, l := range p.launchers {
		if err := l.Close(); err != nil {
			lastErr = err
		}
	}
	return lastErr
}
