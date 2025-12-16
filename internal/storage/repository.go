package storage

import (
	"database/sql"
	"fmt"
	"time"
)

type Repository struct {
	db *DB
}

func NewRepository(db *DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateProfile(p *Profile) error {
	result, err := r.db.conn.Exec(`
		INSERT INTO profiles (linkedin_url, linkedin_id, name, headline, company, location, connection_status, notes, tags)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(linkedin_url) DO UPDATE SET
			name = COALESCE(excluded.name, name),
			headline = COALESCE(excluded.headline, headline),
			company = COALESCE(excluded.company, company),
			location = COALESCE(excluded.location, location),
			updated_at = CURRENT_TIMESTAMP
	`, p.LinkedInURL, p.LinkedInID, p.Name, p.Headline, p.Company, p.Location, p.ConnectionStatus, p.Notes, p.Tags)
	if err != nil {
		return fmt.Errorf("inserting profile: %w", err)
	}
	id, _ := result.LastInsertId()
	p.ID = id
	return nil
}

func (r *Repository) GetProfileByURL(url string) (*Profile, error) {
	var p Profile
	var connSent, connAt, lastContact sql.NullTime
	err := r.db.conn.QueryRow(`
		SELECT id, linkedin_url, linkedin_id, name, headline, company, location, 
		       connection_status, connection_sent_at, connected_at, last_contacted_at,
		       notes, tags, created_at, updated_at
		FROM profiles WHERE linkedin_url = ?
	`, url).Scan(&p.ID, &p.LinkedInURL, &p.LinkedInID, &p.Name, &p.Headline, &p.Company,
		&p.Location, &p.ConnectionStatus, &connSent, &connAt, &lastContact,
		&p.Notes, &p.Tags, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("querying profile: %w", err)
	}
	if connSent.Valid {
		p.ConnectionSentAt = &connSent.Time
	}
	if connAt.Valid {
		p.ConnectedAt = &connAt.Time
	}
	if lastContact.Valid {
		p.LastContactedAt = &lastContact.Time
	}
	return &p, nil
}

func (r *Repository) UpdateProfileStatus(id int64, status string) error {
	var extraUpdate string
	switch status {
	case ConnectionStatusSent:
		extraUpdate = ", connection_sent_at = CURRENT_TIMESTAMP"
	case ConnectionStatusAccepted:
		extraUpdate = ", connected_at = CURRENT_TIMESTAMP"
	}
	_, err := r.db.conn.Exec(fmt.Sprintf(`
		UPDATE profiles SET connection_status = ?%s WHERE id = ?
	`, extraUpdate), status, id)
	return err
}

func (r *Repository) GetPendingProfiles(limit int) ([]*Profile, error) {
	rows, err := r.db.conn.Query(`
		SELECT id, linkedin_url, linkedin_id, name, headline, company, location, connection_status
		FROM profiles 
		WHERE connection_status = 'pending'
		ORDER BY created_at ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var profiles []*Profile
	for rows.Next() {
		var p Profile
		if err := rows.Scan(&p.ID, &p.LinkedInURL, &p.LinkedInID, &p.Name, &p.Headline, &p.Company, &p.Location, &p.ConnectionStatus); err != nil {
			return nil, err
		}
		profiles = append(profiles, &p)
	}
	return profiles, rows.Err()
}

func (r *Repository) GetNewlyConnected(since time.Time) ([]*Profile, error) {
	rows, err := r.db.conn.Query(`
		SELECT id, linkedin_url, linkedin_id, name, headline, company, location, 
		       connection_status, connected_at, last_contacted_at
		FROM profiles 
		WHERE connection_status = 'accepted' 
		  AND connected_at > ?
		  AND (last_contacted_at IS NULL OR last_contacted_at < connected_at)
		ORDER BY connected_at ASC
	`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var profiles []*Profile
	for rows.Next() {
		var p Profile
		var connAt, lastContact sql.NullTime
		if err := rows.Scan(&p.ID, &p.LinkedInURL, &p.LinkedInID, &p.Name, &p.Headline,
			&p.Company, &p.Location, &p.ConnectionStatus, &connAt, &lastContact); err != nil {
			return nil, err
		}
		if connAt.Valid {
			p.ConnectedAt = &connAt.Time
		}
		if lastContact.Valid {
			p.LastContactedAt = &lastContact.Time
		}
		profiles = append(profiles, &p)
	}
	return profiles, rows.Err()
}

func (r *Repository) LogAction(a *Action) error {
	result, err := r.db.conn.Exec(`
		INSERT INTO actions (profile_id, action_type, status, details, error_message, duration_ms)
		VALUES (?, ?, ?, ?, ?, ?)
	`, a.ProfileID, a.ActionType, a.Status, a.Details, a.ErrorMessage, a.DurationMs)
	if err != nil {
		return err
	}
	id, _ := result.LastInsertId()
	a.ID = id
	return nil
}

func (r *Repository) LogMessage(m *Message) error {
	result, err := r.db.conn.Exec(`
		INSERT INTO messages (profile_id, direction, content, template_id, status, sent_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, m.ProfileID, m.Direction, m.Content, m.TemplateID, m.Status, m.SentAt)
	if err != nil {
		return err
	}
	id, _ := result.LastInsertId()
	m.ID = id
	return nil
}

func (r *Repository) MarkProfileContacted(id int64) error {
	_, err := r.db.conn.Exec(`
		UPDATE profiles SET last_contacted_at = CURRENT_TIMESTAMP WHERE id = ?
	`, id)
	return err
}

func (r *Repository) SaveSession(s *Session) error {
	_, err := r.db.conn.Exec(`
		INSERT INTO sessions (session_id, cookies_data, user_agent, is_valid, last_used_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET
			cookies_data = excluded.cookies_data,
			user_agent = excluded.user_agent,
			is_valid = excluded.is_valid,
			last_used_at = excluded.last_used_at,
			expires_at = excluded.expires_at
	`, s.SessionID, s.CookiesData, s.UserAgent, s.IsValid, s.LastUsedAt, s.ExpiresAt)
	return err
}

func (r *Repository) GetLatestValidSession() (*Session, error) {
	var s Session
	err := r.db.conn.QueryRow(`
		SELECT id, session_id, cookies_data, user_agent, is_valid, last_used_at, expires_at, created_at
		FROM sessions 
		WHERE is_valid = 1 AND expires_at > CURRENT_TIMESTAMP
		ORDER BY last_used_at DESC
		LIMIT 1
	`).Scan(&s.ID, &s.SessionID, &s.CookiesData, &s.UserAgent, &s.IsValid, &s.LastUsedAt, &s.ExpiresAt, &s.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repository) InvalidateSession(sessionID string) error {
	_, err := r.db.conn.Exec(`UPDATE sessions SET is_valid = 0 WHERE session_id = ?`, sessionID)
	return err
}

func (r *Repository) GetOrCreateDailyStats(date string) (*DailyStats, error) {
	_, err := r.db.conn.Exec(`
		INSERT OR IGNORE INTO daily_stats (date) VALUES (?)
	`, date)
	if err != nil {
		return nil, err
	}

	var ds DailyStats
	err = r.db.conn.QueryRow(`
		SELECT id, date, connections_sent, connections_accepted, messages_sent, 
		       profiles_viewed, searches_performed, captchas_encountered, 
		       errors_occurred, cooldowns_triggered
		FROM daily_stats WHERE date = ?
	`, date).Scan(&ds.ID, &ds.Date, &ds.ConnectionsSent, &ds.ConnectionsAccepted,
		&ds.MessagesSent, &ds.ProfilesViewed, &ds.SearchesPerformed,
		&ds.CaptchasEncountered, &ds.ErrorsOccurred, &ds.CooldownsTriggered)
	return &ds, err
}

func (r *Repository) IncrementDailyStat(date, field string) error {
	query := fmt.Sprintf(`UPDATE daily_stats SET %s = %s + 1 WHERE date = ?`, field, field)
	_, err := r.db.conn.Exec(query, date)
	return err
}

func (r *Repository) RecordVelocity(actionType, hourBucket string) error {
	_, err := r.db.conn.Exec(`
		INSERT INTO velocity_records (action_type, hour_bucket, count)
		VALUES (?, ?, 1)
		ON CONFLICT(action_type, hour_bucket) DO UPDATE SET count = count + 1
	`, actionType, hourBucket)
	return err
}

func (r *Repository) GetVelocityForHour(actionType, hourBucket string) (int, error) {
	var count int
	err := r.db.conn.QueryRow(`
		SELECT COALESCE(count, 0) FROM velocity_records 
		WHERE action_type = ? AND hour_bucket = ?
	`, actionType, hourBucket).Scan(&count)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return count, err
}

func (r *Repository) GetTodayActionCount(actionType string) (int, error) {
	var count int
	err := r.db.conn.QueryRow(`
		SELECT COUNT(*) FROM actions 
		WHERE action_type = ? 
		  AND status = 'completed'
		  AND DATE(created_at) = DATE('now')
	`, actionType).Scan(&count)
	return count, err
}

func (r *Repository) LogDetectionEvent(e *DetectionEvent) error {
	_, err := r.db.conn.Exec(`
		INSERT INTO detection_events (signal_type, severity, details, page_url, response)
		VALUES (?, ?, ?, ?, ?)
	`, e.SignalType, e.Severity, e.Details, e.PageURL, e.Response)
	return err
}

func (r *Repository) GetRecentDetectionEvents(since time.Time) ([]*DetectionEvent, error) {
	rows, err := r.db.conn.Query(`
		SELECT id, signal_type, severity, details, page_url, response, created_at
		FROM detection_events
		WHERE created_at > ?
		ORDER BY created_at DESC
	`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*DetectionEvent
	for rows.Next() {
		var e DetectionEvent
		if err := rows.Scan(&e.ID, &e.SignalType, &e.Severity, &e.Details, &e.PageURL, &e.Response, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, &e)
	}
	return events, rows.Err()
}

func (r *Repository) ProfileExists(url string) (bool, error) {
	var exists int
	err := r.db.conn.QueryRow(`SELECT 1 FROM profiles WHERE linkedin_url = ? LIMIT 1`, url).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repository) GetDailyStats(date time.Time) (*DailyStats, error) {
	dateStr := date.Format("2006-01-02")
	return r.GetOrCreateDailyStats(dateStr)
}

func (r *Repository) GetProfilesForFollowUp(daysAgo int) ([]*Profile, error) {
	rows, err := r.db.conn.Query(`
		SELECT id, linkedin_url, linkedin_id, name, headline, company, location, connection_status
		FROM profiles 
		WHERE connection_status = ?
		  AND connected_at IS NOT NULL
		  AND last_contacted_at IS NULL
		  AND connected_at < datetime('now', ? || ' days')
		ORDER BY connected_at ASC
	`, ConnectionStatusAccepted, fmt.Sprintf("-%d", daysAgo))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var profiles []*Profile
	for rows.Next() {
		var p Profile
		if err := rows.Scan(&p.ID, &p.LinkedInURL, &p.LinkedInID, &p.Name, &p.Headline, &p.Company, &p.Location, &p.ConnectionStatus); err != nil {
			return nil, err
		}
		profiles = append(profiles, &p)
	}
	return profiles, rows.Err()
}

// CountProfiles returns the total count and count by connection status
func (r *Repository) CountProfiles() (total int, pending int, connected int, err error) {
	err = r.db.conn.QueryRow(`SELECT COUNT(*) FROM profiles`).Scan(&total)
	if err != nil {
		return
	}
	err = r.db.conn.QueryRow(`SELECT COUNT(*) FROM profiles WHERE connection_status = ?`, ConnectionStatusSent).Scan(&pending)
	if err != nil {
		return
	}
	err = r.db.conn.QueryRow(`SELECT COUNT(*) FROM profiles WHERE connection_status = ?`, ConnectionStatusAccepted).Scan(&connected)
	return
}
