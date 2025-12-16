package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-rod/rod/lib/proto"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"

	"github.com/user/linkedin-automation/internal/browser"
	"github.com/user/linkedin-automation/internal/config"
	"github.com/user/linkedin-automation/internal/detector"
	"github.com/user/linkedin-automation/internal/humanize"
	"github.com/user/linkedin-automation/internal/linkedin"
	"github.com/user/linkedin-automation/internal/scheduler"
	"github.com/user/linkedin-automation/internal/storage"
	"github.com/user/linkedin-automation/internal/telemetry"
)

var (
	cfgFile  string
	verbose  bool
	headless bool
)

type App struct {
	cfg        *config.Config
	logger     zerolog.Logger
	db         *storage.DB
	repo       *storage.Repository
	launcher   *browser.Launcher
	crypto     *storage.Crypto
	stealth    *browser.StealthInjector
	hijacker   *browser.RequestHijacker
	mouse      *humanize.MouseController
	keyboard   *humanize.KeyboardController
	scroll     *humanize.ScrollController
	timing     *humanize.TimingController
	entropy    *humanize.EntropyInjector
	analyzer   *detector.Analyzer
	responder  *detector.ResponseHandler
	tzSched    *scheduler.TimezoneScheduler
	velocity   *scheduler.VelocityController
	cooldown   *scheduler.CooldownManager
	controller *scheduler.SchedulerController
	collector  *telemetry.Collector
	login      *linkedin.LoginController
	search     *linkedin.SearchController
	profile    *linkedin.ProfileController
	connection *linkedin.ConnectionController
	messaging  *linkedin.MessagingController
	captcha    *linkedin.CaptchaController
}

func main() {
	rootCmd := &cobra.Command{
		Use:   "linkedin-automation",
		Short: "LinkedIn automation tool with anti-detection",
		Long: `A sophisticated LinkedIn automation tool built with Go and Rod.
Features human-like behavior simulation, browser fingerprint masking,
and advanced anti-bot detection techniques.`,
	}

	rootCmd.PersistentFlags().StringVarP(&cfgFile, "config", "c", "config.yaml", "config file path")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	rootCmd.PersistentFlags().BoolVar(&headless, "headless", false, "run in headless mode")

	rootCmd.AddCommand(runCmd())
	rootCmd.AddCommand(connectCmd())
	rootCmd.AddCommand(messageCmd())
	rootCmd.AddCommand(statusCmd())
	rootCmd.AddCommand(loginCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runCmd() *cobra.Command {
	var (
		searchQuery  string
		maxResults   int
		noteTemplate string
	)

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run the automation workflow",
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := initApp()
			if err != nil {
				return err
			}
			defer app.Shutdown()

			return app.RunWorkflow(cmd.Context(), searchQuery, maxResults, noteTemplate)
		},
	}

	cmd.Flags().StringVarP(&searchQuery, "search", "s", "", "search query for finding profiles")
	cmd.Flags().IntVarP(&maxResults, "max", "m", 25, "maximum profiles to process")
	cmd.Flags().StringVarP(&noteTemplate, "note", "n", "", "connection note template")

	return cmd
}

func connectCmd() *cobra.Command {
	var (
		profileURL   string
		noteTemplate string
	)

	cmd := &cobra.Command{
		Use:   "connect",
		Short: "Send connection request to a profile",
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := initApp()
			if err != nil {
				return err
			}
			defer app.Shutdown()

			return app.ConnectToProfile(cmd.Context(), profileURL, noteTemplate)
		},
	}

	cmd.Flags().StringVarP(&profileURL, "url", "u", "", "LinkedIn profile URL")
	cmd.Flags().StringVarP(&noteTemplate, "note", "n", "", "connection note")
	cmd.MarkFlagRequired("url")

	return cmd
}

func messageCmd() *cobra.Command {
	var (
		profileURL string
		message    string
		followUp   bool
		days       int
	)

	cmd := &cobra.Command{
		Use:   "message",
		Short: "Send message to a connection",
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := initApp()
			if err != nil {
				return err
			}
			defer app.Shutdown()

			if followUp {
				return app.SendFollowUps(cmd.Context(), days)
			}
			return app.SendMessage(cmd.Context(), profileURL, message)
		},
	}

	cmd.Flags().StringVarP(&profileURL, "url", "u", "", "LinkedIn profile URL")
	cmd.Flags().StringVarP(&message, "text", "t", "", "message content")
	cmd.Flags().BoolVar(&followUp, "follow-up", false, "send follow-up messages")
	cmd.Flags().IntVar(&days, "days", 3, "days after connection for follow-up")

	return cmd
}

func statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show automation status and statistics",
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := initApp()
			if err != nil {
				return err
			}
			defer app.Shutdown()

			return app.ShowStatus()
		},
	}
}

func loginCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "Open browser for manual login - session will be saved for automation",
		Long: `Opens a browser window where you can manually log in to LinkedIn.
Complete any security verifications (CAPTCHA, email verification, etc).
Once logged in and on the feed page, the session will be saved automatically.
Future automation runs will use this saved session.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := initApp()
			if err != nil {
				return err
			}
			defer app.Shutdown()

			return app.ManualLogin(cmd.Context())
		},
	}
}

func initApp() (*App, error) {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	if headless {
		cfg.Browser.Headless = true
	}

	level := zerolog.InfoLevel
	if verbose {
		level = zerolog.DebugLevel
	}

	logger := zerolog.New(zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}).
		Level(level).
		With().
		Timestamp().
		Logger()

	db, err := storage.NewDB(cfg.Storage.DatabasePath)
	if err != nil {
		return nil, fmt.Errorf("init database: %w", err)
	}

	repo := storage.NewRepository(db)

	launcher := browser.NewLauncher(&cfg.Browser)
	crypto := storage.NewCrypto(cfg.Storage.EncryptionKey)
	stealth := browser.NewStealthInjector(&cfg.Browser)
	hijacker := browser.NewRequestHijackerWithConfig()

	mouse := humanize.NewMouseControllerWithConfig(cfg.Timing.MouseOvershoot)
	keyboard := humanize.NewKeyboardControllerWithConfig(
		cfg.Timing.MinTypingDelay,
		cfg.Timing.MaxTypingDelay,
		cfg.Timing.TypoChance,
		cfg.Timing.ThinkingPauseChance,
	)
	scroll := humanize.NewScrollControllerWithConfig(cfg.Timing.MinScrollDelay, cfg.Timing.MaxScrollDelay)
	timing := humanize.NewTimingController(cfg.Timing.MinActionDelay, cfg.Timing.MaxActionDelay)
	entropy := humanize.NewEntropyInjectorWithConfig(mouse, scroll, timing)

	analyzer := detector.NewAnalyzerWithConfig()
	responder := detector.NewResponseHandler(repo)

	var tzSched *scheduler.TimezoneScheduler
	if cfg.Scheduler.Enabled {
		var err error
		tzSched, err = scheduler.NewTimezoneScheduler(
			cfg.Scheduler.Timezone,
			cfg.Scheduler.WorkStartHour,
			cfg.Scheduler.WorkEndHour,
			cfg.Scheduler.WorkDays,
		)
		if err != nil {
			return nil, fmt.Errorf("init timezone scheduler: %w", err)
		}
	}
	velocity := scheduler.NewVelocityController(repo, cfg.Scheduler.RampUpWeeks, cfg.Scheduler.RampUpStartRatio)
	velocity.SetLimit("connect", cfg.Limits.ConnectionsPerDay)
	velocity.SetLimit("message", cfg.Limits.MessagesPerDay)
	velocity.SetLimit("search", cfg.Limits.SearchesPerDay)
	cooldown := scheduler.NewCooldownManager(cfg.Scheduler.CooldownMinHours, cfg.Scheduler.CooldownMaxHours)
	controller := scheduler.NewSchedulerController(tzSched, velocity, cooldown)

	collector := telemetry.NewCollector(cfg.Telemetry.MetricsPath, cfg.Telemetry.FlushInterval, cfg.Telemetry.Enabled)

	// Note: Session manager will be created after browser launch in workflows
	// loginCtrl needs a session manager, so we'll pass nil and set it later
	loginCtrl := linkedin.NewLoginController(cfg, nil, analyzer, mouse, keyboard, timing, entropy, logger)
	searchCtrl := linkedin.NewSearchController(cfg, repo, analyzer, mouse, keyboard, scroll, timing, logger)
	profileCtrl := linkedin.NewProfileController(cfg, repo, analyzer, mouse, scroll, timing, entropy, logger)
	connectionCtrl := linkedin.NewConnectionController(cfg, repo, profileCtrl, analyzer, velocity, collector, mouse, keyboard, timing, entropy, logger)
	messagingCtrl := linkedin.NewMessagingController(cfg, repo, profileCtrl, analyzer, velocity, collector, mouse, keyboard, timing, entropy, logger)
	captchaCtrl := linkedin.NewCaptchaController(cfg, analyzer, collector, logger)

	app := &App{
		cfg:        cfg,
		logger:     logger,
		db:         db,
		repo:       repo,
		launcher:   launcher,
		crypto:     crypto,
		stealth:    stealth,
		hijacker:   hijacker,
		mouse:      mouse,
		keyboard:   keyboard,
		scroll:     scroll,
		timing:     timing,
		entropy:    entropy,
		analyzer:   analyzer,
		responder:  responder,
		tzSched:    tzSched,
		velocity:   velocity,
		cooldown:   cooldown,
		controller: controller,
		collector:  collector,
		login:      loginCtrl,
		search:     searchCtrl,
		profile:    profileCtrl,
		connection: connectionCtrl,
		messaging:  messagingCtrl,
		captcha:    captchaCtrl,
	}

	return app, nil
}

func (a *App) Shutdown() {
	a.logger.Info().Msg("shutting down")

	if err := a.collector.Flush(); err != nil {
		a.logger.Warn().Err(err).Msg("failed to flush metrics")
	}

	if err := a.db.Close(); err != nil {
		a.logger.Warn().Err(err).Msg("failed to close database")
	}
}

func (a *App) RunWorkflow(ctx context.Context, searchQuery string, maxResults int, noteTemplate string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		a.logger.Info().Msg("received shutdown signal")
		cancel()
	}()

	a.collector.Start()

	rodBrowser, err := a.launcher.Launch()
	if err != nil {
		return fmt.Errorf("launch browser: %w", err)
	}
	defer rodBrowser.Close()

	page, err := rodBrowser.Page(proto.TargetCreateTarget{})
	if err != nil {
		return fmt.Errorf("create page: %w", err)
	}

	// Set page references on all controllers that need it
	a.mouse.SetPage(page)
	a.keyboard.SetPage(page)
	a.scroll.SetPage(page)
	a.entropy.SetPage(page)
	a.analyzer.SetPage(page)
	a.hijacker.SetPage(page)

	// Create session manager now that browser is available
	sessionMgr := browser.NewSessionManager(rodBrowser, a.repo, a.crypto)
	a.login.SetSession(sessionMgr)

	a.stealth.Apply(page)
	a.hijacker.Start()
	defer a.hijacker.Stop()

	if err := a.login.Login(ctx, page); err != nil {
		if err == linkedin.ErrCaptchaDetected {
			if captchaErr := a.captcha.HandleCaptcha(ctx, page); captchaErr != nil {
				return fmt.Errorf("handle captcha: %w", captchaErr)
			}
			if err := a.login.Login(ctx, page); err != nil {
				return fmt.Errorf("login after captcha: %w", err)
			}
		} else {
			return fmt.Errorf("login: %w", err)
		}
	}

	a.logger.Info().Msg("logged in successfully")

	searchParams := linkedin.SearchParams{
		Keywords: searchQuery,
		MaxPages: (maxResults / 10) + 1,
	}

	results, err := a.search.Search(ctx, page, searchParams)
	if err != nil {
		return fmt.Errorf("search: %w", err)
	}

	// Count connectable profiles
	connectable := 0
	for _, r := range results {
		if r.Connectable {
			connectable++
		}
	}
	a.logger.Info().Int("found", len(results)).Int("connectable", connectable).Msg("search completed")

	processed := 0
	for i, result := range results {
		a.logger.Debug().Int("index", i).Str("name", result.Name).Str("url", result.ProfileURL).Bool("connectable", result.Connectable).Msg("processing result")

		if processed >= maxResults {
			break
		}

		// Skip non-connectable profiles
		if !result.Connectable {
			a.logger.Debug().Str("url", result.ProfileURL).Msg("skipping non-connectable profile")
			continue
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		canPerform, reason := a.controller.CanPerformAction("connect")
		a.logger.Debug().Bool("canPerform", canPerform).Str("reason", reason).Msg("checked if can perform")
		if !canPerform {
			a.logger.Info().Str("reason", reason).Msg("cannot perform action, stopping")
			break
		}

		delay := a.controller.GetRecommendedWait("connect")
		a.logger.Debug().Dur("delay", delay).Msg("waiting before action")
		time.Sleep(delay)

		note := noteTemplate
		if note == "" {
			note = a.cfg.LinkedIn.ConnectionNote
		}

		err := a.connection.Connect(ctx, page, result.ProfileURL, note)
		if err != nil {
			a.logger.Warn().
				Err(err).
				Str("profile", result.ProfileURL).
				Msg("connection failed")

			if err == linkedin.ErrCaptchaDetected {
				if captchaErr := a.captcha.HandleCaptcha(ctx, page); captchaErr != nil {
					return fmt.Errorf("handle captcha: %w", captchaErr)
				}
			}
			continue
		}

		processed++
		a.logger.Info().
			Str("profile", result.Name).
			Int("processed", processed).
			Int("remaining", len(results)-processed).
			Msg("connection sent")
	}

	a.logger.Info().
		Int("processed", processed).
		Msg("workflow completed")

	return nil
}

func (a *App) ConnectToProfile(ctx context.Context, profileURL, note string) error {
	rodBrowser, err := a.launcher.Launch()
	if err != nil {
		return fmt.Errorf("launch browser: %w", err)
	}
	defer rodBrowser.Close()

	page, err := rodBrowser.Page(proto.TargetCreateTarget{})
	if err != nil {
		return fmt.Errorf("create page: %w", err)
	}

	a.stealth.Apply(page)

	if err := a.login.Login(ctx, page); err != nil {
		return fmt.Errorf("login: %w", err)
	}

	if note == "" {
		note = a.cfg.LinkedIn.ConnectionNote
	}

	return a.connection.Connect(ctx, page, profileURL, note)
}

func (a *App) SendMessage(ctx context.Context, profileURL, message string) error {
	rodBrowser, err := a.launcher.Launch()
	if err != nil {
		return fmt.Errorf("launch browser: %w", err)
	}
	defer rodBrowser.Close()

	page, err := rodBrowser.Page(proto.TargetCreateTarget{})
	if err != nil {
		return fmt.Errorf("create page: %w", err)
	}

	a.stealth.Apply(page)

	if err := a.login.Login(ctx, page); err != nil {
		return fmt.Errorf("login: %w", err)
	}

	return a.messaging.SendMessage(ctx, page, profileURL, message)
}

func (a *App) SendFollowUps(ctx context.Context, days int) error {
	rodBrowser, err := a.launcher.Launch()
	if err != nil {
		return fmt.Errorf("launch browser: %w", err)
	}
	defer rodBrowser.Close()

	page, err := rodBrowser.Page(proto.TargetCreateTarget{})
	if err != nil {
		return fmt.Errorf("create page: %w", err)
	}

	a.stealth.Apply(page)

	if err := a.login.Login(ctx, page); err != nil {
		return fmt.Errorf("login: %w", err)
	}

	return a.messaging.SendFollowUp(ctx, page, days)
}

func (a *App) ShowStatus() error {
	stats, err := a.repo.GetDailyStats(time.Now())
	if err != nil {
		return fmt.Errorf("get stats: %w", err)
	}

	total, pending, connected, err := a.repo.CountProfiles()
	if err != nil {
		return fmt.Errorf("count profiles: %w", err)
	}

	fmt.Println("\n=== LinkedIn Automation Status ===")
	fmt.Println()
	fmt.Printf("Database:\n")
	fmt.Printf("  Total Profiles:     %d\n", total)
	fmt.Printf("  Pending Requests:   %d\n", pending)
	fmt.Printf("  Connected:          %d\n", connected)
	fmt.Println()
	fmt.Printf("Today's Activity:\n")
	fmt.Printf("  Connections Sent: %d / %d\n", stats.ConnectionsSent, a.cfg.Limits.ConnectionsPerDay)
	fmt.Printf("  Messages Sent:    %d / %d\n", stats.MessagesSent, a.cfg.Limits.MessagesPerDay)
	fmt.Printf("  Profiles Viewed:  %d / %d\n", stats.ProfilesViewed, a.cfg.Limits.SearchesPerDay*10)
	fmt.Println()
	fmt.Printf("CAPTCHAs Encountered: %d\n", stats.CaptchasEncountered)
	fmt.Printf("Errors Occurred:      %d\n", stats.ErrorsOccurred)
	fmt.Println()

	return nil
}

func (a *App) ManualLogin(ctx context.Context) error {
	fmt.Println("\n=== Manual Login Mode ===")
	fmt.Println("A browser window will open. Please log in to LinkedIn manually.")
	fmt.Println("Complete any security verifications (CAPTCHA, email code, etc).")
	fmt.Println("Once you see your LinkedIn feed, the session will be saved.")
	fmt.Println("Press Ctrl+C when done.")
	fmt.Println()

	rodBrowser, err := a.launcher.Launch()
	if err != nil {
		return fmt.Errorf("launch browser: %w", err)
	}
	defer rodBrowser.Close()

	page, err := rodBrowser.Page(proto.TargetCreateTarget{})
	if err != nil {
		return fmt.Errorf("create page: %w", err)
	}

	// Apply stealth
	a.stealth.Apply(page)
	a.analyzer.SetPage(page)

	// Create session manager
	sessionMgr := browser.NewSessionManager(rodBrowser, a.repo, a.crypto)

	// Navigate to LinkedIn
	if err := page.Navigate("https://www.linkedin.com/login"); err != nil {
		return fmt.Errorf("navigate: %w", err)
	}

	fmt.Println("Browser opened. Please log in manually...")
	fmt.Println("Waiting for login (checking every 5 seconds)...")

	// Wait for login - check every 5 seconds
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	timeout := time.After(5 * time.Minute) // 5 minute timeout

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout:
			return fmt.Errorf("login timeout - please try again")
		case <-ticker.C:
			info, err := page.Info()
			if err != nil {
				continue
			}
			url := info.URL

			// Check if on feed or other logged-in pages
			if strings.Contains(url, "/feed") || strings.Contains(url, "/mynetwork") ||
				strings.Contains(url, "/messaging") || strings.Contains(url, "/in/") {
				fmt.Println("\n✓ Login detected! Saving session...")
				if err := sessionMgr.SaveSession(""); err != nil {
					fmt.Printf("Warning: Could not save session: %v\n", err)
				} else {
					fmt.Println("✓ Session saved successfully!")
					fmt.Println("\nYou can now use 'run' command for automation.")
				}
				return nil
			}

			fmt.Printf("  Current URL: %s (waiting for feed page...)\n", url)
		}
	}
}
