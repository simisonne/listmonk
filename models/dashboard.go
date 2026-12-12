package models

import "time"

// DashboardEvent is one row of the recent events feed shown on the
// dashboard: campaign sends, opens, clicks, public list opt-ins and
// site activity (melodies, beats, the portfolio, the weekly loops page).
// Only the fields relevant to the event type are set.
type DashboardEvent struct {
	Type           string    `db:"type" json:"type"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
	CampaignID     *int      `db:"campaign_id" json:"campaign_id"`
	CampaignName   *string   `db:"campaign_name" json:"campaign_name"`
	CampaignColor  *string   `db:"campaign_color" json:"campaign_color"`
	SubscriberID   *int      `db:"subscriber_id" json:"subscriber_id"`
	Email          *string   `db:"email" json:"email"`
	SubscriberName *string   `db:"subscriber_name" json:"subscriber_name"`
	ListName       *string   `db:"list_name" json:"list_name"`
	URL            *string   `db:"url" json:"url"`
	Track          *string   `db:"track" json:"track"`
	OpenCount      *int      `db:"open_count" json:"open_count"`
	Device         *string   `db:"device" json:"device"`
	Browser        *string   `db:"browser" json:"browser"`
	Location       *string   `db:"location" json:"location"`
	Ref            *string   `db:"ref" json:"ref"`
	Path           *string   `db:"path" json:"path"`
	IP             *string   `db:"ip" json:"ip"`
	// Site is the site= tag a play / download line carries (beats, melodies,
	// loops). No SQL branch returns this column, which sqlx tolerates: only a
	// returned column with no struct field is an error.
	Site *string `db:"site" json:"site"`
	// Target is the button a site_click line names (instagram, weekly_loops,
	// drive). Like Site, no SQL branch returns this column.
	Target *string `db:"target" json:"target"`
	// Artist is the artist= token a search, comparison or request line
	// carries, already turned back into a readable name. ArtistB is the
	// second half of a comparison. No SQL branch returns either.
	Artist  *string `db:"artist" json:"artist"`
	ArtistB *string `db:"artist_b" json:"artist_b"`
	// LoginID and LoginPassword are what was typed into a rejected login form,
	// decoded back to the original text. No SQL branch returns them.
	LoginID       *string `db:"login_id" json:"login_id"`
	LoginPassword *string `db:"login_pw" json:"login_pw"`
	// Hidden marks a site event whose location is one of the hidden ones
	// (Regensburg, or the private network token) that the dashboard feed drops
	// entirely. Only the Website page gets these rows, flagged so it can show
	// or hide them without another round trip.
	Hidden bool `db:"hidden" json:"hidden"`
}
