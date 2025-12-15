package storage

import "time"

type Profile struct {
	ID               int64      `json:"id"`
	LinkedInURL      string     `json:"linkedin_url"`
	LinkedInID       string     `json:"linkedin_id"`
	Name             string     `json:"name"`
	Headline         string     `json:"headline"`
	Company          string     `json:"company"`
	Location         string     `json:"location"`
	ConnectionStatus string     `json:"connection_status"`
	ConnectionSentAt *time.Time `json:"connection_sent_at"`
	ConnectedAt      *time.Time `json:"connected_at"`
	LastContactedAt  *time.Time `json:"last_contacted_at"`
	Notes            string     `json:"notes"`
	Tags             string     `json:"tags"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type Action struct {
	ID           int64     `json:"id"`
	ProfileID    *int64    `json:"profile_id"`
	ActionType   string    `json:"action_type"`
	Status       string    `json:"status"`
	Details      string    `json:"details"`
	ErrorMessage string    `json:"error_message"`
	DurationMs   int64     `json:"duration_ms"`
	CreatedAt    time.Time `json:"created_at"`
}

type Message struct {
	ID         int64     `json:"id"`
	ProfileID  int64     `json:"profile_id"`
	Direction  string    `json:"direction"`
	Content    string    `json:"content"`
	TemplateID string    `json:"template_id"`
	Status     string    `json:"status"`
	SentAt     time.Time `json:"sent_at"`
	CreatedAt  time.Time `json:"created_at"`
}

type Session struct {
	ID          int64     `json:"id"`
	SessionID   string    `json:"session_id"`
	CookiesData []byte    `json:"cookies_data"`
	UserAgent   string    `json:"user_agent"`
	IsValid     bool      `json:"is_valid"`
	LastUsedAt  time.Time `json:"last_used_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	CreatedAt   time.Time `json:"created_at"`
}

type DailyStats struct {
	ID                  int64     `json:"id"`
	Date                string    `json:"date"`
	ConnectionsSent     int       `json:"connections_sent"`
	ConnectionsAccepted int       `json:"connections_accepted"`
	MessagesSent        int       `json:"messages_sent"`
	ProfilesViewed      int       `json:"profiles_viewed"`
	SearchesPerformed   int       `json:"searches_performed"`
	CaptchasEncountered int       `json:"captchas_encountered"`
	ErrorsOccurred      int       `json:"errors_occurred"`
	CooldownsTriggered  int       `json:"cooldowns_triggered"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type VelocityRecord struct {
	ID         int64     `json:"id"`
	ActionType string    `json:"action_type"`
	HourBucket string    `json:"hour_bucket"`
	Count      int       `json:"count"`
	CreatedAt  time.Time `json:"created_at"`
}

type DetectionEvent struct {
	ID         int64     `json:"id"`
	SignalType string    `json:"signal_type"`
	Severity   string    `json:"severity"`
	Details    string    `json:"details"`
	PageURL    string    `json:"page_url"`
	Response   string    `json:"response"`
	CreatedAt  time.Time `json:"created_at"`
}

const (
	ConnectionStatusPending   = "pending"
	ConnectionStatusSent      = "sent"
	ConnectionStatusAccepted  = "accepted"
	ConnectionStatusDeclined  = "declined"
	ConnectionStatusWithdrawn = "withdrawn"

	ActionTypeLogin          = "login"
	ActionTypeSearch         = "search"
	ActionTypeProfileView    = "profile_view"
	ActionTypeConnectionSend = "connection_send"
	ActionTypeMessageSend    = "message_send"
	ActionTypeScroll         = "scroll"
	ActionTypeNavigation     = "navigation"

	ActionStatusStarted   = "started"
	ActionStatusCompleted = "completed"
	ActionStatusFailed    = "failed"
	ActionStatusSkipped   = "skipped"

	MessageDirectionOutgoing = "outgoing"
	MessageDirectionIncoming = "incoming"

	MessageStatusDraft     = "draft"
	MessageStatusSent      = "sent"
	MessageStatusDelivered = "delivered"
	MessageStatusFailed    = "failed"
)
