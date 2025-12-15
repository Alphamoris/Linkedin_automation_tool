# LinkedIn Automation Tool

A sophisticated LinkedIn automation tool built with Go and the Rod browser automation library. Features human-like behavior simulation, browser fingerprint masking, and advanced anti-bot detection techniques.

## Features

### Core Capabilities
- **Automated Connection Requests** - Search for profiles and send personalized connection requests
- **Follow-up Messaging** - Automatically message new connections with customizable templates
- **Profile Extraction** - Extract and store profile data for analysis
- **Session Persistence** - Encrypted cookie storage for session reuse

### Anti-Detection Techniques

This tool implements 10+ stealth techniques to avoid detection:

1. **Human-like Mouse Movement** - Bézier curves with overshoot and micro-corrections
2. **Variable Typing Patterns** - Random delays with typo injection and corrections
3. **Randomized Scroll Behavior** - Acceleration curves, scroll-back, reading patterns
4. **Browser Fingerprint Masking** - Canvas noise, WebGL vendor spoofing, plugin emulation
5. **WebRTC IP Leak Prevention** - Disabled WebRTC to prevent IP exposure
6. **Stealth Plugin Integration** - Based on puppeteer-extra-plugin-stealth
7. **Request Interception** - Monitor API responses for rate limit signals
8. **Behavioral Entropy Injection** - Random refreshes, back navigation, accidental actions
9. **Timezone-aware Scheduling** - Work hours enforcement, weekend handling
10. **Velocity-based Rate Limiting** - Ramp-up periods, exponential backoff with jitter

### Technical Highlights
- SQLite database with WAL mode for concurrent access
- AES-256-GCM encrypted session storage
- Prometheus-style metrics collection
- Exponential backoff with jitter for rate limit handling
- Modular architecture with clean separation of concerns

## Project Structure

```
.
├── cmd/
│   └── automation/
│       └── main.go              # CLI entry point
├── configs/
│   └── config.example.yaml      # Configuration template
├── internal/
│   ├── browser/
│   │   ├── launcher.go          # Browser lifecycle management
│   │   ├── stealth.go           # Fingerprint masking scripts
│   │   ├── session.go           # Encrypted session persistence
│   │   └── hijacker.go          # Request interception
│   ├── config/
│   │   └── config.go            # Viper-based configuration
│   ├── detector/
│   │   ├── signals.go           # Detection signal types
│   │   ├── analyzer.go          # Page analysis for blocks
│   │   └── response.go          # Response strategies
│   ├── humanize/
│   │   ├── mouse.go             # Bezier curve mouse movement
│   │   ├── keyboard.go          # Variable typing with typos
│   │   ├── scroll.go            # Natural scroll patterns
│   │   ├── timing.go            # Delay calculations
│   │   └── entropy.go           # Random behavior injection
│   ├── linkedin/
│   │   ├── login.go             # Authentication handling
│   │   ├── search.go            # Profile search
│   │   ├── profile.go           # Profile data extraction
│   │   ├── connection.go        # Connection requests
│   │   ├── messaging.go         # Follow-up messages
│   │   ├── captcha.go           # CAPTCHA handling
│   │   └── selectors.go         # DOM selectors
│   ├── scheduler/
│   │   ├── timezone.go          # Work hours scheduling
│   │   ├── velocity.go          # Rate limiting
│   │   └── cooldown.go          # Cooldown management
│   ├── storage/
│   │   ├── models.go            # Data models
│   │   ├── sqlite.go            # Database setup
│   │   ├── repository.go        # CRUD operations
│   │   └── crypto.go            # AES encryption
│   └── telemetry/
│       ├── metrics.go           # Metric types
│       └── collector.go         # Metrics collection
├── data/                        # Runtime data (gitignored)
├── go.mod
├── .env.example
└── README.md
```

## Installation

### Prerequisites
- Go 1.21 or later
- Chrome/Chromium browser

### Build

```bash
# Clone the repository
git clone https://github.com/user/linkedin-automation.git
cd linkedin-automation

# Install dependencies
go mod download

# Build the binary
go build -o linkedin-automation ./cmd/automation
```

## Configuration

1. Copy the example configuration:
```bash
cp configs/config.example.yaml config.yaml
cp .env.example .env
```

2. Edit `config.yaml` or set environment variables:

```yaml
linkedin:
  email: "your.email@example.com"
  password: "your_password"
  connection_note: "Hi {{firstName}}, I'd love to connect!"

limits:
  daily_connections: 25
  daily_messages: 50
  hourly_connections: 5
```

### Environment Variables

All configuration can be overridden with environment variables prefixed with `LINKEDIN_`:

```bash
export LINKEDIN_EMAIL=your.email@example.com
export LINKEDIN_PASSWORD=your_password
export LINKEDIN_LIMITS_DAILY_CONNECTIONS=20
```

### Template Variables

Connection notes and messages support these placeholders:
- `{{name}}` - Full name
- `{{firstName}}` - First name only
- `{{company}}` - Current company
- `{{title}}` - Job title
- `{{location}}` - Location

## Usage

### Run Workflow

Search for profiles and send connection requests:

```bash
./linkedin-automation run --search "Software Engineer" --max 25 --note "Hi {{firstName}}!"
```

### Send Single Connection

```bash
./linkedin-automation connect --url "https://www.linkedin.com/in/username/" --note "Custom note"
```

### Send Message

```bash
./linkedin-automation message --url "https://www.linkedin.com/in/username/" --text "Hello!"
```

### Send Follow-ups

Message new connections from the past N days:

```bash
./linkedin-automation message --follow-up --days 3
```

### Check Status

```bash
./linkedin-automation status
```

### Flags

```
Global Flags:
  -c, --config string   config file path (default "config.yaml")
  -v, --verbose         verbose output
      --headless        run in headless mode
```

## CAPTCHA Handling

The tool supports two CAPTCHA solving methods:

### 2Captcha Integration

```yaml
captcha:
  use_2captcha: true
  api_key: "your_2captcha_api_key"
  timeout: 120
```

### Manual Intervention

If 2Captcha is disabled or fails, the tool will:
1. Pause automation
2. Send a desktop notification
3. Wait for manual CAPTCHA solving (configurable timeout)
4. Resume automation

## Rate Limiting Strategy

The tool implements a multi-layered rate limiting approach:

1. **Daily Limits** - Absolute daily caps for each action type
2. **Hourly Limits** - Rolling hourly limits to spread activity
3. **Ramp-up Period** - Gradual increase from 30% to 100% over 7 days
4. **Cooldown Escalation** - Progressive cooldowns after detection signals
5. **Work Hours** - Actions only during configured business hours

## Safety Recommendations

1. **Start Slow** - Begin with low daily limits and increase gradually
2. **Use Real Data** - Maintain a consistent browser profile
3. **Monitor Activity** - Check logs and metrics regularly
4. **Respect Limits** - Don't override safety limits
5. **Handle Blocks** - If blocked, wait 24-48 hours before resuming

## License

MIT License - See LICENSE file for details.

## Disclaimer

This tool is for educational purposes only. Use of automation tools may violate LinkedIn's Terms of Service. Use at your own risk and responsibility.
