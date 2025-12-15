package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	LinkedIn  LinkedInConfig  `mapstructure:"linkedin"`
	Browser   BrowserConfig   `mapstructure:"browser"`
	Limits    LimitsConfig    `mapstructure:"limits"`
	Timing    TimingConfig    `mapstructure:"timing"`
	Captcha   CaptchaConfig   `mapstructure:"captcha"`
	Storage   StorageConfig   `mapstructure:"storage"`
	Scheduler SchedulerConfig `mapstructure:"scheduler"`
	Telemetry TelemetryConfig `mapstructure:"telemetry"`
}

type LinkedInConfig struct {
	Email            string `mapstructure:"email"`
	Password         string `mapstructure:"password"`
	FollowUpTemplate string `mapstructure:"follow_up_template"`
	NoteTemplate     string `mapstructure:"note_template"`
	ConnectionNote   string `mapstructure:"connection_note"`
}

type BrowserConfig struct {
	Headless      bool   `mapstructure:"headless"`
	UserDataDir   string `mapstructure:"user_data_dir"`
	Proxy         string `mapstructure:"proxy"`
	DisableWebRTC bool   `mapstructure:"disable_webrtc"`
	SlowMotion    int    `mapstructure:"slow_motion_ms"`
	Timeout       int    `mapstructure:"timeout_seconds"`
	ScreenWidth   int    `mapstructure:"screen_width"`
	ScreenHeight  int    `mapstructure:"screen_height"`
	UserAgent     string `mapstructure:"user_agent"`
	ChromePath    string `mapstructure:"chrome_path"`
	DebugMode     bool   `mapstructure:"debug_mode"`
}

type LimitsConfig struct {
	ConnectionsPerDay  int `mapstructure:"connections_per_day"`
	ConnectionsPerHour int `mapstructure:"connections_per_hour"`
	MessagesPerDay     int `mapstructure:"messages_per_day"`
	MessagesPerHour    int `mapstructure:"messages_per_hour"`
	ProfileViewsPerDay int `mapstructure:"profile_views_per_day"`
	SearchesPerDay     int `mapstructure:"searches_per_day"`
	MaxDailyActions    int `mapstructure:"max_daily_actions"`
}

type TimingConfig struct {
	MinActionDelay      int     `mapstructure:"min_action_delay_ms"`
	MaxActionDelay      int     `mapstructure:"max_action_delay_ms"`
	MinTypingDelay      int     `mapstructure:"min_typing_delay_ms"`
	MaxTypingDelay      int     `mapstructure:"max_typing_delay_ms"`
	MinScrollDelay      int     `mapstructure:"min_scroll_delay_ms"`
	MaxScrollDelay      int     `mapstructure:"max_scroll_delay_ms"`
	PageLoadWait        int     `mapstructure:"page_load_wait_ms"`
	ThinkingPauseChance float64 `mapstructure:"thinking_pause_chance"`
	TypoChance          float64 `mapstructure:"typo_chance"`
	MouseOvershoot      float64 `mapstructure:"mouse_overshoot_factor"`
}

type CaptchaConfig struct {
	Mode       string `mapstructure:"mode"`
	APIKey     string `mapstructure:"api_key"`
	ServiceURL string `mapstructure:"service_url"`
	Timeout    int    `mapstructure:"timeout_seconds"`
}

type StorageConfig struct {
	DatabasePath   string `mapstructure:"database_path"`
	EncryptionKey  string `mapstructure:"encryption_key"`
	CookiesPath    string `mapstructure:"cookies_path"`
	BackupEnabled  bool   `mapstructure:"backup_enabled"`
	BackupInterval int    `mapstructure:"backup_interval_hours"`
}

type SchedulerConfig struct {
	Enabled          bool    `mapstructure:"enabled"`
	Timezone         string  `mapstructure:"timezone"`
	WorkStartHour    int     `mapstructure:"work_start_hour"`
	WorkEndHour      int     `mapstructure:"work_end_hour"`
	WorkDays         []int   `mapstructure:"work_days"`
	RampUpWeeks      int     `mapstructure:"ramp_up_weeks"`
	RampUpStartRatio float64 `mapstructure:"ramp_up_start_ratio"`
	CooldownMinHours int     `mapstructure:"cooldown_min_hours"`
	CooldownMaxHours int     `mapstructure:"cooldown_max_hours"`
}

type TelemetryConfig struct {
	Enabled       bool   `mapstructure:"enabled"`
	MetricsPath   string `mapstructure:"metrics_path"`
	FlushInterval int    `mapstructure:"flush_interval_seconds"`
	RetentionDays int    `mapstructure:"retention_days"`
}

func Load(configPath string) (*Config, error) {
	v := viper.New()

	setDefaults(v)

	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath("./configs")
		v.AddConfigPath(".")
	}

	v.SetEnvPrefix("LINKEDIN")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("reading config: %w", err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshaling config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validating config: %w", err)
	}

	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("browser.headless", false)
	v.SetDefault("browser.user_data_dir", "./data/chrome-profile")
	v.SetDefault("browser.disable_webrtc", true)
	v.SetDefault("browser.slow_motion_ms", 0)
	v.SetDefault("browser.timeout_seconds", 30)
	v.SetDefault("browser.screen_width", 1920)
	v.SetDefault("browser.screen_height", 1080)
	v.SetDefault("browser.debug_mode", false)

	v.SetDefault("limits.connections_per_day", 20)
	v.SetDefault("limits.connections_per_hour", 5)
	v.SetDefault("limits.messages_per_day", 50)
	v.SetDefault("limits.messages_per_hour", 10)
	v.SetDefault("limits.profile_views_per_day", 80)
	v.SetDefault("limits.searches_per_day", 30)
	v.SetDefault("limits.max_daily_actions", 200)

	v.SetDefault("timing.min_action_delay_ms", 800)
	v.SetDefault("timing.max_action_delay_ms", 3000)
	v.SetDefault("timing.min_typing_delay_ms", 50)
	v.SetDefault("timing.max_typing_delay_ms", 150)
	v.SetDefault("timing.min_scroll_delay_ms", 100)
	v.SetDefault("timing.max_scroll_delay_ms", 500)
	v.SetDefault("timing.page_load_wait_ms", 2000)
	v.SetDefault("timing.thinking_pause_chance", 0.05)
	v.SetDefault("timing.typo_chance", 0.02)
	v.SetDefault("timing.mouse_overshoot_factor", 0.1)

	v.SetDefault("captcha.mode", "manual")
	v.SetDefault("captcha.timeout_seconds", 120)

	v.SetDefault("storage.database_path", "./data/linkedin.db")
	v.SetDefault("storage.cookies_path", "./data/cookies.enc")
	v.SetDefault("storage.backup_enabled", true)
	v.SetDefault("storage.backup_interval_hours", 24)

	v.SetDefault("scheduler.enabled", true)
	v.SetDefault("scheduler.timezone", "America/New_York")
	v.SetDefault("scheduler.work_start_hour", 9)
	v.SetDefault("scheduler.work_end_hour", 18)
	v.SetDefault("scheduler.work_days", []int{1, 2, 3, 4, 5})
	v.SetDefault("scheduler.ramp_up_weeks", 3)
	v.SetDefault("scheduler.ramp_up_start_ratio", 0.3)
	v.SetDefault("scheduler.cooldown_min_hours", 2)
	v.SetDefault("scheduler.cooldown_max_hours", 8)

	v.SetDefault("telemetry.enabled", true)
	v.SetDefault("telemetry.metrics_path", "./data/metrics.json")
	v.SetDefault("telemetry.flush_interval_seconds", 60)
	v.SetDefault("telemetry.retention_days", 30)
}

func (c *Config) Validate() error {
	if c.LinkedIn.Email == "" {
		return fmt.Errorf("linkedin.email is required")
	}
	if c.LinkedIn.Password == "" {
		return fmt.Errorf("linkedin.password is required")
	}

	if c.Limits.ConnectionsPerDay < 1 || c.Limits.ConnectionsPerDay > 100 {
		return fmt.Errorf("connections_per_day must be between 1 and 100")
	}

	if c.Timing.MinActionDelay >= c.Timing.MaxActionDelay {
		return fmt.Errorf("min_action_delay must be less than max_action_delay")
	}

	validModes := map[string]bool{"api": true, "manual": true, "abort": true}
	if !validModes[c.Captcha.Mode] {
		return fmt.Errorf("captcha.mode must be one of: api, manual, abort")
	}

	if c.Scheduler.WorkStartHour >= c.Scheduler.WorkEndHour {
		return fmt.Errorf("work_start_hour must be less than work_end_hour")
	}

	return nil
}

func (c *Config) GetActionDelay() time.Duration {
	return time.Duration(c.Timing.MinActionDelay) * time.Millisecond
}

func (c *Config) GetMaxActionDelay() time.Duration {
	return time.Duration(c.Timing.MaxActionDelay) * time.Millisecond
}

func (c *Config) GetBrowserTimeout() time.Duration {
	return time.Duration(c.Browser.Timeout) * time.Second
}
