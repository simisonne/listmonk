package core

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReadSiteEventsKeepsHiddenVisits covers what the Website page adds to the
// log reader: Simon's own egress (Regensburg, and the private network token) is
// kept and flagged Hidden when the caller asks for it, instead of dropped the
// way the dashboard feed drops it. His own logins stay out either way.
func TestReadSiteEventsKeepsHiddenVisits(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "activity_log.txt")
	lines := `[2026-10-20 10:00:00] user=guest action=melodies_page loc=Regensburg_DE ip=203.0.113.1
[2026-10-20 09:59:00] user=guest action=beats_page loc=Berlin_DE ip=203.0.113.2
[2026-10-20 09:58:00] user=guest action=song_play song=foo.mp3 site=loops loc=Paris_FR ip=203.0.113.3
[2026-10-20 09:57:00] user=guest action=portfolio_visit path=/hire-me/ loc=London_GB ip=203.0.113.5
[2026-10-20 09:55:00] user=guest action=weekly_loops_page loc=local ip=10.0.0.9
[2026-10-20 09:54:00] user=simon action=melodies_page loc=Berlin_DE ip=203.0.113.6
`
	if err := os.WriteFile(path, []byte(lines), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MELODIES_ACTIVITY_LOG", path)

	// Dashboard path: his own network's visits and his login are both gone.
	plain := readMelodiesEvents(50)
	if len(plain) != 3 {
		t.Fatalf("plain reader got %d events, want 3: %+v", len(plain), plain)
	}
	for _, e := range plain {
		if e.Hidden {
			t.Errorf("nothing from the dashboard feed may be flagged Hidden: %+v", e)
		}
	}

	// Website page: his own network's visits come back, flagged.
	all := readSiteEvents(50, siteEventOptions{includeHiddenLocations: true})
	if len(all) != 5 {
		t.Fatalf("inclusive reader got %d events, want 5: %+v", len(all), all)
	}

	byIP := map[string]bool{}
	for _, e := range all {
		if e.IP == nil {
			t.Fatalf("event with no ip: %+v", e)
		}
		byIP[*e.IP] = e.Hidden
	}
	if hidden, ok := byIP["203.0.113.1"]; !ok || !hidden {
		t.Error("the Regensburg visit must come back flagged Hidden")
	}
	if hidden, ok := byIP["10.0.0.9"]; !ok || !hidden {
		t.Error("the private network visit must come back flagged Hidden")
	}
	if hidden := byIP["203.0.113.2"]; hidden {
		t.Error("a real visitor location must not be flagged Hidden")
	}

	// Simon's own login never comes back, even from the inclusive reader.
	if _, ok := byIP["203.0.113.6"]; ok {
		t.Fatal("user=simon line leaked into the site events")
	}
}

// TestReadSiteEventsLoopsAndClicks covers the loops page events: a public
// /loops visit is a site visit with a location, and a link button press is its
// own type carrying the target it named.
func TestReadSiteEventsLoopsAndClicks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "activity_log.txt")
	lines := `[2026-12-09 22:10:00] user=guest action=site_click target=weekly_loops device=Desktop browser=Chrome ip=203.0.113.10 site=loops loc=Paris_FR
[2026-12-09 22:09:00] user=guest action=site_click target=drive device=Bot browser=Bot ip=203.0.113.11 site=loops loc=local
[2026-12-09 22:08:00] user=guest action=loops_page device=iPhone browser=Safari ip=203.0.113.12 loc=Berlin_DE
[2026-12-09 22:07:00] user=guest action=song_play song=a loop.mp3 device=Desktop browser=Chrome ip=203.0.113.13 site=loops loc=Paris_FR
`
	if err := os.WriteFile(path, []byte(lines), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MELODIES_ACTIVITY_LOG", path)

	evs := readMelodiesEvents(50)
	if len(evs) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(evs), evs)
	}

	if evs[0].Type != "site_click" || evs[0].Target == nil || *evs[0].Target != "weekly_loops" ||
		evs[0].Location == nil || *evs[0].Location != "Paris_FR" || evs[0].Site == nil || *evs[0].Site != "loops" {
		t.Errorf("event 0 = %+v, want site_click target weekly_loops Paris_FR site loops", evs[0])
	}
	// A click from the private network token is dropped from the feed the same
	// way every other local line is.
	if evs[1].Type != "loops_visit" || evs[1].Location == nil || *evs[1].Location != "Berlin_DE" {
		t.Errorf("event 1 = %+v, want loops_visit Berlin_DE", evs[1])
	}
	if evs[2].Type != "track_played" || evs[2].Track == nil || *evs[2].Track != "a loop.mp3" {
		t.Errorf("event 2 = %+v, want the loops play", evs[2])
	}
}

// TestReadSiteEventsVisitorActions covers the actions added for the guest pages
// and the charts side: a page visit for each guest soundboard, and an artist
// search, one comparison, an artist request and a feedback note, each carrying
// its location. Scanner noise must stay out, and so must Simon. (A rejected
// login is a wanted event of its own, covered by TestReadSiteEventsFailedLogins.)
func TestReadSiteEventsVisitorActions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "activity_log.txt")
	lines := `[2026-12-10 19:50:00] user=guest action=feedback_submitted device=Windows_PC browser=Chrome ip=203.0.113.20 loc=Honolulu_US
[2026-12-10 19:49:00] user=guest action=request_artist device=Windows_PC browser=Chrome ip=203.0.113.21 artist=Zzqq_Test_Artist loc=Honolulu_US
[2026-12-10 19:48:00] user=selftest action=compare device=Windows_PC browser=Chrome ip=203.0.113.22 artist=Taylor_Swift artist_b=Kendrick_Lamar loc=San_Francisco_US
[2026-12-10 19:47:00] user=selftest action=graphs_data device=Windows_PC browser=Chrome ip=203.0.113.23 artist=Taylor_Swift loc=Brisbane_AU
[2026-12-10 19:46:00] user=guest action=guest_loops device=Windows_PC browser=Chrome ip=203.0.113.24 loc=Berlin_DE
[2026-12-10 19:45:00] user=guest action=continue_as_guest device=Windows_PC browser=Chrome ip=203.0.113.25 loc=Paris_FR
[2026-12-10 19:44:00] user=guest action=blocked path=/xmlrpc.php ip=203.0.113.26
[2026-12-10 19:43:00] user=guest action=ip_banned ip=203.0.113.27 reason=8_blocked_requests
[2026-12-10 19:41:00] user=simon action=request_artist device=Windows_PC browser=Chrome ip=203.0.113.28 artist=Drake loc=Regensburg_DE
`
	if err := os.WriteFile(path, []byte(lines), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MELODIES_ACTIVITY_LOG", path)

	evs := readMelodiesEvents(50)
	if len(evs) != 6 {
		t.Fatalf("got %d events, want 6 (scanner noise and user=simon stay out): %+v", len(evs), evs)
	}

	want := []string{
		"feedback",
		"artist_request",
		"artist_compare",
		"artist_search",
		"guest_loops_visit",
		"guest_visit",
	}
	for i, typ := range want {
		if evs[i].Type != typ {
			t.Fatalf("event %d type = %q, want %q", i, evs[i].Type, typ)
		}
		if evs[i].Location == nil || *evs[i].Location == "" {
			t.Errorf("event %d (%s) lost its location: %+v", i, typ, evs[i])
		}
	}

	if evs[1].Artist == nil || *evs[1].Artist != "Zzqq Test Artist" {
		t.Errorf("request artist = %v, want the underscores turned back into spaces", evs[1].Artist)
	}
	if evs[2].Artist == nil || *evs[2].Artist != "Taylor Swift" ||
		evs[2].ArtistB == nil || *evs[2].ArtistB != "Kendrick Lamar" {
		t.Errorf("comparison = %v vs %v, want Taylor Swift vs Kendrick Lamar", evs[2].Artist, evs[2].ArtistB)
	}
	if evs[2].ArtistB != nil && evs[2].Type != "artist_compare" {
		t.Errorf("only a comparison carries a second artist, got %q", evs[2].Type)
	}
	if evs[3].Artist == nil || *evs[3].Artist != "Taylor Swift" ||
		evs[3].Location == nil || *evs[3].Location != "Brisbane_AU" {
		t.Errorf("search = %+v, want Taylor Swift from Brisbane_AU", evs[3])
	}
	if evs[4].Location == nil || *evs[4].Location != "Berlin_DE" {
		t.Errorf("guest loops visit = %+v, want Berlin_DE", evs[4])
	}
}

// TestArtistSearchTokenStillMatchesComparison pins the meta regex split: the
// artist= pattern must not swallow artist_b=, or a comparison reports the same
// name twice.
func TestArtistSearchTokenStillMatchesComparison(t *testing.T) {
	meta := " artist=Taylor_Swift artist_b=Kendrick_Lamar loc=Paris_FR"
	if got := parseMelodiesMetaToken(meta, "artist"); got != "Taylor_Swift" {
		t.Errorf("artist token = %q, want Taylor_Swift", got)
	}
	if got := parseMelodiesMetaToken(meta, "artist_b"); got != "Kendrick_Lamar" {
		t.Errorf("artist_b token = %q, want Kendrick_Lamar", got)
	}
	if got := displayArtist("Kendrick_Lamar"); got != "Kendrick Lamar" {
		t.Errorf("displayArtist = %q, want Kendrick Lamar", got)
	}
}

// TestReadSiteEventsFailedLogins covers a rejected login: the id and password
// come back decoded exactly as they were typed (spaces, quotes), the attempt
// carries its location, and a blank password still reports as empty instead of
// being dropped.
func TestReadSiteEventsFailedLogins(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "activity_log.txt")
	lines := `[2026-12-10 20:10:00] user= action=login_failed device=Windows_PC browser=Chrome ip=203.0.113.30 loc=Paris_FR id=Bob%20Smith pw=my%20pass%22word
[2026-12-10 20:09:00] user= action=login_failed device=Bot browser=Bot ip=203.0.113.31 loc=Amsterdam_NL id=mallory pw=
[2026-12-10 20:08:00] user= action=login_failed ip=203.0.113.32 id=old_line pw=secret
[2026-12-10 20:07:00] user= action=login_failed device=Bot browser=Bot ip=203.0.113.33 loc=Amsterdam_NL id= pw=
`
	if err := os.WriteFile(path, []byte(lines), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MELODIES_ACTIVITY_LOG", path)

	evs := readMelodiesEvents(50)
	// The fourth line posted an empty form, which is a scanner and gets no row.
	if len(evs) != 3 {
		t.Fatalf("got %d events, want 3 (a blank login attempt is dropped): %+v", len(evs), evs)
	}
	for i, e := range evs {
		if e.Type != "login_failed" {
			t.Fatalf("event %d type = %q, want login_failed", i, e.Type)
		}
	}

	if evs[0].LoginID == nil || *evs[0].LoginID != "Bob Smith" {
		t.Errorf("login id = %v, want Bob Smith (percent decoded)", evs[0].LoginID)
	}
	if evs[0].LoginPassword == nil || *evs[0].LoginPassword != `my pass"word` {
		t.Errorf("password = %v, want the typed text back", evs[0].LoginPassword)
	}
	if evs[0].Location == nil || *evs[0].Location != "Paris_FR" {
		t.Errorf("login attempt lost its location: %+v", evs[0])
	}

	if evs[1].LoginPassword == nil || *evs[1].LoginPassword != "" {
		t.Errorf("blank password = %v, want an empty string and not nil", evs[1].LoginPassword)
	}
	if evs[1].Location == nil || *evs[1].Location != "Amsterdam_NL" {
		t.Errorf("bot attempt lost its location: %+v", evs[1])
	}

	// A line written before the location fields existed still reaches the feed
	// with its credentials, it just has no place attached.
	if evs[2].Location != nil && *evs[2].Location != "" {
		t.Errorf("old line should have no location, got %q", *evs[2].Location)
	}
	if evs[2].LoginID == nil || *evs[2].LoginID != "old_line" {
		t.Errorf("old line id = %v, want old_line", evs[2].LoginID)
	}
}

// TestReadSiteEventsHidesBotsOnTheMusicPages covers the bot filter: a crawler
// or a link unfurler that touched /loops or /melodies leaves no row, while the
// same bot on /hire-me or any other page still shows. The Website table keeps
// every row, because it is the audit list.
func TestReadSiteEventsHidesBotsOnTheMusicPages(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "activity_log.txt")
	lines := `[2026-12-12 10:00:00] user=guest action=loops_page device=Bot browser=Bot ip=203.0.113.10 loc=Columbus_US
[2026-12-12 09:59:00] user=guest action=melodies_page device=Bot browser=Bot ip=203.0.113.11 loc=Quincy_US
[2026-12-12 09:58:00] user=guest action=site_click target=instagram device=Bot browser=Bot ip=203.0.113.12 site=melodies loc=Denver_US
[2026-12-12 09:57:00] user=guest action=song_play song=x.mp3 device=Bot browser=Bot ip=203.0.113.13 site=loops loc=Denver_US
[2026-12-12 09:56:00] user=guest action=portfolio_visit path=/hire-me/ device=Bot browser=Bot ip=203.0.113.14 loc=Dallas_US
[2026-12-12 09:55:00] user=guest action=loops_page device=Windows_PC browser=Chrome ip=203.0.113.15 loc=Berlin_DE
[2026-12-12 09:54:00] user=guest action=song_play song=y.mp3 device=Bot browser=Bot ip=203.0.113.16 loc=Paris_FR
[2026-12-12 09:53:00] user=guest action=beats_page device=Bot browser=Bot ip=203.0.113.17 loc=Rome_IT
[2026-12-12 09:52:00] user=guest action=guest_loops device=Bot browser=Bot ip=203.0.113.18 loc=Oslo_NO
`
	if err := os.WriteFile(path, []byte(lines), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MELODIES_ACTIVITY_LOG", path)

	feed := readMelodiesEvents(50)
	seen := map[string]string{}
	for _, e := range feed {
		if e.IP == nil {
			t.Fatalf("event with no ip: %+v", e)
		}
		seen[*e.IP] = e.Type
	}

	for ip, what := range map[string]string{
		"203.0.113.10": "a bot loops_page",
		"203.0.113.11": "a bot melodies_page",
		"203.0.113.12": "a bot click on melodies",
		"203.0.113.13": "a bot play tagged loops",
	} {
		if typ, ok := seen[ip]; ok {
			t.Errorf("%s must not reach the feed, got %q", what, typ)
		}
	}

	if typ, ok := seen["203.0.113.14"]; !ok || typ != "portfolio_visit" {
		t.Errorf("a bot on /hire-me still shows: %v", seen["203.0.113.14"])
	}
	if typ, ok := seen["203.0.113.15"]; !ok || typ != "loops_visit" {
		t.Errorf("a real person on /loops still shows: %v", seen["203.0.113.15"])
	}
	if typ, ok := seen["203.0.113.16"]; !ok || typ != "track_played" {
		t.Errorf("a play with no site token cannot be pinned to a page, so it stays: %v", seen["203.0.113.16"])
	}
	if typ, ok := seen["203.0.113.17"]; !ok || typ != "beats_visit" {
		t.Errorf("a bot on /beats is another page and stays: %v", seen["203.0.113.17"])
	}
	if typ, ok := seen["203.0.113.18"]; !ok || typ != "guest_loops_visit" {
		t.Errorf("the guest soundboard is another page and stays: %v", seen["203.0.113.18"])
	}

	// The Website table is the audit list: every row, bots included.
	all := readSiteEvents(50, siteEventOptions{includeHiddenLocations: true})
	if len(all) != 9 {
		t.Fatalf("the Website table got %d rows, want all 9: %+v", len(all), all)
	}
}
