package detector

type Severity int

const (
	SeverityLow Severity = iota
	SeverityMedium
	SeverityHigh
	SeverityCritical
)

func (s Severity) String() string {
	switch s {
	case SeverityLow:
		return "low"
	case SeverityMedium:
		return "medium"
	case SeverityHigh:
		return "high"
	case SeverityCritical:
		return "critical"
	default:
		return "unknown"
	}
}

type SignalType string

const (
	SignalHTTP429         SignalType = "HTTP429"
	SignalHTTP403         SignalType = "HTTP403"
	SignalHTTP401         SignalType = "HTTP401"
	SignalCAPTCHA         SignalType = "CAPTCHA"
	SignalActionBlocked   SignalType = "ACTION_BLOCKED"
	SignalCheckpoint      SignalType = "CHECKPOINT"
	SignalChallenge       SignalType = "CHALLENGE"
	SignalAuthWall        SignalType = "AUTHWALL"
	SignalSessionExpired  SignalType = "SESSION_EXPIRED"
	SignalUnusualActivity SignalType = "UNUSUAL_ACTIVITY"
	SignalTempRestriction SignalType = "TEMP_RESTRICTION"
	SignalConnectionLimit SignalType = "CONNECTION_LIMIT"
	SignalMessageLimit    SignalType = "MESSAGE_LIMIT"
	SignalSearchLimit     SignalType = "SEARCH_LIMIT"
	SignalRetryAfter      SignalType = "RETRY_AFTER"
)

type Signal struct {
	Type        SignalType
	Severity    Severity
	Message     string
	Details     map[string]interface{}
	PageURL     string
	Timestamp   int64
	Recoverable bool
}

func NewSignal(signalType SignalType, message string) *Signal {
	return &Signal{
		Type:        signalType,
		Severity:    getSeverityForType(signalType),
		Message:     message,
		Details:     make(map[string]interface{}),
		Recoverable: isRecoverable(signalType),
	}
}

func (s *Signal) WithDetail(key string, value interface{}) *Signal {
	s.Details[key] = value
	return s
}

func (s *Signal) WithPageURL(url string) *Signal {
	s.PageURL = url
	return s
}

func (s *Signal) WithTimestamp(ts int64) *Signal {
	s.Timestamp = ts
	return s
}

func getSeverityForType(t SignalType) Severity {
	switch t {
	case SignalHTTP429, SignalRetryAfter:
		return SeverityMedium
	case SignalHTTP403, SignalActionBlocked, SignalTempRestriction:
		return SeverityHigh
	case SignalHTTP401, SignalSessionExpired:
		return SeverityMedium
	case SignalCAPTCHA, SignalCheckpoint, SignalChallenge:
		return SeverityHigh
	case SignalAuthWall:
		return SeverityCritical
	case SignalUnusualActivity:
		return SeverityHigh
	case SignalConnectionLimit, SignalMessageLimit, SignalSearchLimit:
		return SeverityMedium
	default:
		return SeverityLow
	}
}

func isRecoverable(t SignalType) bool {
	switch t {
	case SignalHTTP429, SignalRetryAfter, SignalConnectionLimit, SignalMessageLimit, SignalSearchLimit:
		return true
	case SignalHTTP401, SignalSessionExpired:
		return true
	case SignalCAPTCHA:
		return true
	case SignalCheckpoint, SignalChallenge:
		return true
	case SignalHTTP403, SignalActionBlocked, SignalTempRestriction:
		return false
	case SignalAuthWall, SignalUnusualActivity:
		return false
	default:
		return true
	}
}

type ResponseAction string

const (
	ActionRetry    ResponseAction = "RETRY"
	ActionCoolDown ResponseAction = "COOLDOWN"
	ActionAbort    ResponseAction = "ABORT"
	ActionManual   ResponseAction = "MANUAL"
	ActionRelogin  ResponseAction = "RELOGIN"
	ActionContinue ResponseAction = "CONTINUE"
)

type SignalResponse struct {
	Action         ResponseAction
	WaitDuration   int64
	MaxRetries     int
	Message        string
	RequiresManual bool
}

func GetResponseForSignal(signal *Signal) *SignalResponse {
	switch signal.Type {
	case SignalHTTP429, SignalRetryAfter:
		return &SignalResponse{
			Action:       ActionCoolDown,
			WaitDuration: 3600,
			MaxRetries:   3,
			Message:      "Rate limited - entering cooldown",
		}

	case SignalHTTP403, SignalActionBlocked:
		return &SignalResponse{
			Action:       ActionAbort,
			WaitDuration: 28800,
			MaxRetries:   0,
			Message:      "Action blocked - stopping operations",
		}

	case SignalHTTP401, SignalSessionExpired:
		return &SignalResponse{
			Action:       ActionRelogin,
			WaitDuration: 0,
			MaxRetries:   2,
			Message:      "Session expired - relogin required",
		}

	case SignalCAPTCHA:
		return &SignalResponse{
			Action:         ActionManual,
			WaitDuration:   120,
			MaxRetries:     1,
			Message:        "CAPTCHA detected - manual intervention needed",
			RequiresManual: true,
		}

	case SignalCheckpoint, SignalChallenge:
		return &SignalResponse{
			Action:         ActionManual,
			WaitDuration:   300,
			MaxRetries:     1,
			Message:        "Security checkpoint - manual verification needed",
			RequiresManual: true,
		}

	case SignalAuthWall:
		return &SignalResponse{
			Action:       ActionAbort,
			WaitDuration: 0,
			MaxRetries:   0,
			Message:      "Account restricted - cannot continue",
		}

	case SignalUnusualActivity:
		return &SignalResponse{
			Action:       ActionCoolDown,
			WaitDuration: 14400,
			MaxRetries:   0,
			Message:      "Unusual activity flagged - extended cooldown",
		}

	case SignalTempRestriction:
		return &SignalResponse{
			Action:       ActionCoolDown,
			WaitDuration: 86400,
			MaxRetries:   0,
			Message:      "Temporary restriction - 24h cooldown",
		}

	case SignalConnectionLimit, SignalMessageLimit, SignalSearchLimit:
		return &SignalResponse{
			Action:       ActionCoolDown,
			WaitDuration: 3600,
			MaxRetries:   0,
			Message:      "Daily limit reached - waiting",
		}

	default:
		return &SignalResponse{
			Action:       ActionRetry,
			WaitDuration: 60,
			MaxRetries:   3,
			Message:      "Unknown signal - retrying",
		}
	}
}

type SignalHistory struct {
	signals []*Signal
	maxSize int
}

func NewSignalHistory(maxSize int) *SignalHistory {
	return &SignalHistory{
		signals: make([]*Signal, 0, maxSize),
		maxSize: maxSize,
	}
}

func (h *SignalHistory) Add(signal *Signal) {
	if len(h.signals) >= h.maxSize {
		h.signals = h.signals[1:]
	}
	h.signals = append(h.signals, signal)
}

func (h *SignalHistory) GetRecent(n int) []*Signal {
	if n > len(h.signals) {
		n = len(h.signals)
	}
	return h.signals[len(h.signals)-n:]
}

func (h *SignalHistory) CountByType(t SignalType) int {
	count := 0
	for _, s := range h.signals {
		if s.Type == t {
			count++
		}
	}
	return count
}

func (h *SignalHistory) CountBySeverity(sev Severity) int {
	count := 0
	for _, s := range h.signals {
		if s.Severity >= sev {
			count++
		}
	}
	return count
}

func (h *SignalHistory) ShouldEscalate() bool {
	recentHighSeverity := 0
	recent := h.GetRecent(10)

	for _, s := range recent {
		if s.Severity >= SeverityHigh {
			recentHighSeverity++
		}
	}

	return recentHighSeverity >= 3
}

func (h *SignalHistory) Clear() {
	h.signals = h.signals[:0]
}
