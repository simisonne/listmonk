package core

import (
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx/types"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

// GetDashboardCharts returns chart data points to render on the dashboard.
func (c *Core) GetDashboardCharts() (types.JSONText, error) {
	_ = c.refreshCache(matDashboardCharts, false)

	var out types.JSONText
	if err := c.q.GetDashboardCharts.Get(&out); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "dashboard charts", "error", pqErrMsg(err)))
	}

	return out, nil
}

// GetDashboardCounts returns stats counts to show on the dashboard.
func (c *Core) GetDashboardCounts() (types.JSONText, error) {
	_ = c.refreshCache(matDashboardCounts, false)

	var out types.JSONText
	if err := c.q.GetDashboardCounts.Get(&out); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "dashboard stats", "error", pqErrMsg(err)))
	}

	return out, nil
}

// GetPartialCampaigns returns campaigns that ended without reaching every
// recipient, ie finished or paused with sent < to_send. These are silently
// lost recipients and the dashboard shows them in a red alert until they
// are dismissed.
func (c *Core) GetPartialCampaigns() (types.JSONText, error) {
	var out types.JSONText
	if err := c.q.GetPartialCampaigns.Get(&out); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "partial campaigns", "error", pqErrMsg(err)))
	}

	return out, nil
}

// GetDashboardEvents returns the newest dashboard events (campaign sends,
// opens, clicks and public list opt-ins from the DB, merged with melodies
// site activity from the PI-Website activity log), newest first, capped
// at lim (clamped to 1-100).
func (c *Core) GetDashboardEvents(lim int) ([]models.DashboardEvent, error) {
	if lim < 1 {
		lim = 5
	}
	if lim > 100 {
		lim = 100
	}

	out := []models.DashboardEvent{}
	// Ask the DB for extra rows so interleaved melodies events cannot
	// starve any DB event type out of the merged feed.
	if err := c.q.GetDashboardEvents.Select(&out, lim*3); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "dashboard events", "error", pqErrMsg(err)))
	}

	out = append(out, readMelodiesEvents(lim)...)
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if len(out) > lim {
		out = out[:lim]
	}

	return out, nil
}

// GetSiteEvents returns the newest tracked site events (page visits, plays,
// downloads and portfolio visits) across every site that is not an email, ie
// everything the PI-Website activity log records, newest first, capped at lim
// (clamped to 1-1000). No DB rows are involved: this is the Website page's
// own view of the log.
//
// Unlike the dashboard feed, lines from Simon's own egress are NOT dropped:
// they come back with Hidden set, so the page can offer a hide / unhide
// toggle over the same single fetch. His own logins (user=simon) stay out
// either way, exactly as in the dashboard.
func (c *Core) GetSiteEvents(lim int) ([]models.DashboardEvent, error) {
	if lim < 1 {
		lim = 50
	}
	if lim > 1000 {
		lim = 1000
	}

	out := readSiteEvents(lim, siteEventOptions{includeHiddenLocations: true})
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})

	return out, nil
}

// melodiesLogLine matches PI-Website activity_log.txt lines:
// [2006-01-02 15:04:05] user=guest action=song_play song=foo.mp3 ip=1.2.3.4
var melodiesLogLine = regexp.MustCompile(`^\[(.*?)\]\s+user=(\S*)\s+action=(\S*)(.*)$`)

// melodiesActionTypes maps PI-Website log actions to dashboard event types.
// Sign ups (email_list_subscribe) are deliberately NOT here: listmonk records
// its own optin row for the same event, with the address and list name on it,
// so mapping the log line too showed every signup twice.
var melodiesActionTypes = map[string]string{
	"melodies_page": "site_visit",
	"beats_page":    "beats_visit",
	"loops_page":    "loops_visit",
	// The login gated twins of those pages: /beat and /loop.
	"beat_page":          "beat_visit",
	"loop_page":          "loop_visit",
	"song_play":          "track_played",
	"song_download":      "track_downloaded",
	"site_click":         "site_click",
	"portfolio_visit":    "portfolio_visit",
	"portfolio_referral": "portfolio_referral",
	"weekly_loops_page":  "weekly_loops_page",
	// The guest soundboards: the no login beats page and its loops twin.
	"continue_as_guest": "guest_visit",
	"guest_loops":       "guest_loops_visit",
	// The charts side, behind a login: a visitor searching an artist, one
	// comparison, an artist request or a feedback note.
	"graphs_data":        "artist_search",
	"compare":            "artist_compare",
	"request_artist":     "artist_request",
	"feedback_submitted": "feedback",
	// A rejected login, with the id and password that were typed.
	"login_failed": "login_failed",
}

// Never mapped, on purpose: blocked, ip_banned, rate_limit_ban, login,
// login_failed, login_guest, admin_*, pc_* and kipo_poll. Those are bot
// traffic, scanners and housekeeping, not visitors doing something.
// email_list_subscribe is left out too: listmonk records its own optin row
// for the same signup, so mapping it would show every one twice.

// beat_page (the login gated beats page at /beat) is deliberately NOT mapped:
// the feed shows what visitors did, not what Simon did behind the login.
// loops_page IS mapped, because /loops is the public page since 2026-12-07 and
// /loop is the gated one that logs nothing. site_click is a press on one of the
// link buttons on the loops page (Instagram, Weekly Loops, Google Drive) and
// carries a target= token.

// siteEventOptions tunes the activity log reader.
type siteEventOptions struct {
	// includeHiddenLocations keeps the lines from Simon's own egress
	// (Regensburg, and the private network token "local"). The dashboard feed
	// leaves them out, the Website page lists them behind its own toggle with
	// Hidden set on the event.
	includeHiddenLocations bool
	// hideBotsOnMusicPages drops bot rows for /loops and /melodies from the
	// dashboard feed. Link unfurlers, uptime checkers and crawlers hit those
	// two pages in volume, and "someone loops_page" for a crawl drowns out the
	// rows for people. The Website page keeps them: it is the audit list, so no
	// other caller turns this on.
	hideBotsOnMusicPages bool
}

// botHiddenSites lists the site= tokens whose bot traffic leaves the feed: the
// two public music pages. Every other page, /hire-me included, keeps its bot
// rows, so a crawler reaching the portfolio still shows.
var botHiddenSites = map[string]bool{"loops": true, "melodies": true}

// isBotDevice reports whether the log line's device or browser token is Bot.
func isBotDevice(device, browser string) bool {
	return strings.EqualFold(device, "Bot") || strings.EqualFold(browser, "Bot")
}

// hidesBotEvent reports whether a bot row belongs to /loops or /melodies. The
// page is known from the event type for the two page views, and from the site=
// token for the clicks, plays and downloads those pages log. A line with no
// site token cannot be pinned to a page, so it keeps its row.
func hidesBotEvent(typ, site, device, browser string) bool {
	if !isBotDevice(device, browser) {
		return false
	}
	if typ == "loops_visit" || typ == "site_visit" {
		return true
	}
	return botHiddenSites[strings.ToLower(strings.TrimSpace(site))]
}

// strOf reads an optional event field.
func strOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// readMelodiesEvents tails the PI-Website activity log (newest lines first)
// and returns up to lim site events with his own network's visits dropped, and
// bot traffic on the two public music pages dropped as well. A missing or
// unreadable log simply yields no events.
func readMelodiesEvents(lim int) []models.DashboardEvent {
	return readSiteEvents(lim, siteEventOptions{hideBotsOnMusicPages: true})
}

// readSiteEvents tails the PI-Website activity log (newest lines first) and
// returns up to lim site events. A missing or unreadable log simply yields no
// events.
func readSiteEvents(lim int, opt siteEventOptions) []models.DashboardEvent {
	path := os.Getenv("MELODIES_ACTIVITY_LOG")
	if path == "" {
		path = "/home/simon/shared/PI-Website/activity_log.txt"
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	out := []models.DashboardEvent{}
	scanned := 0
	// A bigger page wants a bigger window: the log also holds lines this
	// reader skips (unmapped actions and Simon's own logins), so a fixed cap
	// would shorten a 500 row page to whatever fits 2000 lines. The file is
	// already in memory, so a wider window costs only the regex pass.
	scanCap := 2000
	if lim*20 > scanCap {
		scanCap = lim * 20
	}
	for _, line := range strings.Split(string(data), "\n") {
		if len(out) >= lim || scanned >= scanCap {
			break
		}
		scanned++

		m := melodiesLogLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		// Simon's own sessions are not visitors, and the feed is a record of what
		// visitors did. Same reasoning as the hidden locations below: read time
		// only, the activity log keeps every line.
		if isHiddenSiteUser(m[2]) {
			continue
		}
		typ, ok := melodiesActionTypes[m[3]]
		if !ok {
			continue
		}

		ts, err := time.ParseInLocation("2006-01-02 15:04:05", m[1], time.Local)
		if err != nil {
			continue
		}

		ev := models.DashboardEvent{Type: typ, CreatedAt: ts}
		if typ == "track_played" || typ == "track_downloaded" {
			if t := parseMelodiesTrack(m[4]); t != "" {
				ev.Track = &t
			}
		}
		if d := parseMelodiesMetaToken(m[4], "device"); d != "" {
			ev.Device = &d
		}
		if b := parseMelodiesMetaToken(m[4], "browser"); b != "" {
			ev.Browser = &b
		}
		if l := parseMelodiesMetaToken(m[4], "loc"); l != "" {
			ev.Location = &l
			if isHiddenLocation(l) {
				if !opt.includeHiddenLocations {
					continue
				}
				ev.Hidden = true
			}
		}
		if r := parseMelodiesMetaToken(m[4], "ref"); r != "" {
			ev.Ref = &r
		}
		if p := parseMelodiesMetaToken(m[4], "path"); p != "" {
			ev.Path = &p
		}
		if ip := parseMelodiesMetaToken(m[4], "ip"); ip != "" {
			ev.IP = &ip
		}
		if s := parseMelodiesMetaToken(m[4], "site"); s != "" {
			ev.Site = &s
		}
		// Bot rows on /loops and /melodies are noise: a crawler or a link
		// unfurler that touched the page is not a visitor. Everything else,
		// the portfolio site included, keeps its bot rows.
		if opt.hideBotsOnMusicPages &&
			hidesBotEvent(typ, strOf(ev.Site), strOf(ev.Device), strOf(ev.Browser)) {
			continue
		}
		if tg := parseMelodiesMetaToken(m[4], "target"); tg != "" {
			ev.Target = &tg
		}
		if a := parseMelodiesMetaToken(m[4], "artist"); a != "" {
			name := displayArtist(a)
			ev.Artist = &name
		}
		if a := parseMelodiesMetaToken(m[4], "artist_b"); a != "" {
			name := displayArtist(a)
			ev.ArtistB = &name
		}
		if id := parseMelodiesMetaToken(m[4], "id"); id != "" {
			value := displayField(id)
			ev.LoginID = &value
		}
		// pw= may legitimately be empty (someone left the field blank), so the
		// presence of the key is what decides, not its value.
		if melodiesMetaTokenRes["pw"].MatchString(m[4]) {
			value := displayField(parseMelodiesMetaToken(m[4], "pw"))
			ev.LoginPassword = &value
		}
		// A rejected login with nothing filled in is bot traffic: a scanner
		// posting an empty form. It carries no information, so it does not get
		// a row. One filled field is enough to keep it (someone typing a
		// username and no password is still someone).
		if typ == "login_failed" {
			emptyID := ev.LoginID == nil || *ev.LoginID == ""
			emptyPW := ev.LoginPassword == nil || *ev.LoginPassword == ""
			if emptyID && emptyPW {
				continue
			}
		}
		out = append(out, ev)
	}

	return out
}

// hiddenSiteUsers lists the activity log's user= values whose lines never reach
// the feed. "simon" is the site owner: nothing he does while logged in is
// visitor activity, and on the pages that need no login his own visits are
// already thinned out by the location filter when the IP reads as his home.
// Matched case insensitively, because the log's spelling is whatever the login
// form sent.
var hiddenSiteUsers = []string{"simon"}

// isHiddenSiteUser reports whether a log line's user= token belongs to a hidden
// account. Lines written before the field existed, or with an empty value, are
// never hidden.
func isHiddenSiteUser(user string) bool {
	if user == "" {
		return false
	}
	for _, u := range hiddenSiteUsers {
		if strings.EqualFold(user, u) {
			return true
		}
	}
	return false
}

// hiddenLocationCities lists the cities whose visits are kept out of the
// dashboard feed because they always come from Simon's own machine. The
// activity log keeps every line untouched, this only filters at read time.
var hiddenLocationCities = []string{"Regensburg"}

// hiddenLocationTokens are loc= values that can never describe a real visitor.
// "local" is what the site writes for a private or loopback address, so the
// only people it can be are on the Pi's own network, meaning Simon himself.
var hiddenLocationTokens = []string{"local"}

// isHiddenLocation reports whether a loc= token such as Regensburg_DE belongs
// to a hidden city, or is one of the private network tokens. For a city only
// the part before the last underscore is compared, case insensitively. Lines
// without a location are never hidden.
func isHiddenLocation(loc string) bool {
	if loc == "" {
		return false
	}
	for _, tok := range hiddenLocationTokens {
		if strings.EqualFold(loc, tok) {
			return true
		}
	}
	city := loc
	if i := strings.LastIndex(loc, "_"); i != -1 {
		city = loc[:i]
	}
	for _, c := range hiddenLocationCities {
		if strings.EqualFold(city, c) {
			return true
		}
	}
	return false
}

// parseMelodiesTrack extracts the song= value from the trailing meta of a
// log line. Values may contain spaces and stop at the first known follower
// pair (ip, device, browser).
func parseMelodiesTrack(meta string) string {
	i := strings.Index(meta, "song=")
	if i == -1 {
		return ""
	}
	rest := meta[i+len("song="):]
	for _, stop := range []string{" ip=", " device=", " browser=", " site="} {
		if j := strings.Index(rest, stop); j != -1 {
			rest = rest[:j]
		}
	}
	return strings.TrimSpace(rest)
}

// melodiesMetaTokenRes compiles the single token fields (device, browser)
// that newer PI-Website log lines carry in their trailing meta.
var melodiesMetaTokenRes = map[string]*regexp.Regexp{
	"device":  regexp.MustCompile(`(?:^|\s)device=(\S+)`),
	"browser": regexp.MustCompile(`(?:^|\s)browser=(\S+)`),
	"loc":     regexp.MustCompile(`(?:^|\s)loc=(\S+)`),
	"ref":     regexp.MustCompile(`(?:^|\s)ref=(\S+)`),
	"path":    regexp.MustCompile(`(?:^|\s)path=(\S+)`),
	"ip":      regexp.MustCompile(`(?:^|\s)ip=(\S+)`),
	"site":    regexp.MustCompile(`(?:^|\s)site=(\S+)`),
	"target":  regexp.MustCompile(`(?:^|\s)target=(\S+)`),
	// The artist= and artist_b= tokens a search, comparison or request line
	// carries. The site writes them as ONE token (spaces become underscores)
	// because every meta value has to survive a whitespace split.
	"artist":   regexp.MustCompile(`(?:^|\s)artist=(\S+)`),
	"artist_b": regexp.MustCompile(`(?:^|\s)artist_b=(\S+)`),
	// The id and password typed into a rejected login form. Percent encoded by
	// the site so a space or a quote survives the whitespace split.
	"id": regexp.MustCompile(`(?:^|\s)id=(\S*)`),
	"pw": regexp.MustCompile(`(?:^|\s)pw=(\S*)`),
}

// displayField percent decodes a value the site wrote with quote(). A value
// with no escapes comes back unchanged.
func displayField(token string) string {
	out, err := url.QueryUnescape(token)
	if err != nil {
		return token
	}
	return out
}

// displayArtist turns a log token such as Taylor_Swift back into the name a
// human reads. The site is the only writer and it always replaces runs of
// whitespace with a single underscore.
func displayArtist(token string) string {
	return strings.TrimSpace(strings.ReplaceAll(token, "_", " "))
}

// parseMelodiesMetaToken extracts a single token value such as device=iPhone
// from the trailing meta of a log line. Lines written before the field
// existed return an empty string.
func parseMelodiesMetaToken(meta, key string) string {
	re, ok := melodiesMetaTokenRes[key]
	if !ok {
		return ""
	}
	m := re.FindStringSubmatch(meta)
	if m == nil {
		return ""
	}
	return m[1]
}
