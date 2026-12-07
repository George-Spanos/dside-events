package e2e

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	// homeDays mirrors the server constant: a founder decision, deliberately
	// not configurable, so the number is hardcoded here too. The window is
	// today plus the next four Athens days.
	homeDays = 5

	linkAllUpcoming = "All upcoming events →"
	// The signed-in footer link that keeps /mine reachable now that the Mine
	// column is gone.
	linkMine = "My feed →"
	// What the empty date card says instead of rows: the stream never
	// collapses, so its empty copy is a spec obligation. Anon gets the Follow
	// explanation (the only place it is stated); a signed-in visitor gets the
	// plain fact about the five-day window — events may still exist on
	// /upcoming, one link below.
	mineEmptyAnon = "Follow an event and it starts a list on this device. No sign-up, no email."
	emptyUpcoming = "No events in the next five days. Check back soon."
)

// farEvents creates n events by p on consecutive days about a thousand days
// out (well inside the three-year limit), tagged tag, so by date they come
// after everything else the suite posts. Returned in date order.
func farEvents(t testing.TB, p *client, n int, tag string) []eventForm {
	t.Helper()
	out := make([]eventForm, 0, n)
	for i := 0; i < n; i++ {
		f := validEvent(t, daysFromNow(1000+i))
		f.Title = uniqTitle(t, fmt.Sprintf("Far %02d", i))
		f.Tags = []string{tag}
		createEvent(t, p, f)
		out = append(out, f)
	}
	return out
}

// eventLinks counts the event rows in s by their detail links.
func eventLinks(s string) int { return strings.Count(s, `href="/e/`) }

// daycard matches one date card: the home stream's per-day container.
var daycard = regexp.MustCompile(`(?s)<section class="daycard">.*?</section>`)

// daycards returns the home page's date cards in order.
func daycards(body string) []string { return daycard.FindAllString(body, -1) }

// spec: Home, Home.FiveDays, UpcomingAll, home_days, Visitor
func TestHome_Stream_FiveDays_LinksToAll(t *testing.T) {
	// The window is today plus the next four Athens days, so day five is the
	// first day outside it. An isolated server keeps the count independent of
	// events other tests have posted.
	s := startServer(t)
	p := openLink(t, s, addPoster(t, s, "Window Poster", "").Link)
	inside := make([]eventForm, 0, homeDays-1)
	for i := 1; i < homeDays; i++ {
		f := validEvent(t, daysFromNow(i))
		f.Title = uniqTitle(t, fmt.Sprintf("Window %02d", i))
		f.Tags = []string{"film"}
		createEvent(t, p, f)
		inside = append(inside, f)
	}
	outside := validEvent(t, daysFromNow(homeDays))
	outside.Title = uniqTitle(t, "Outside Window")
	outside.Tags = []string{"film"}
	createEvent(t, p, outside)

	v := newClient(t, s)
	r := v.get("/")
	assertStatus(t, r, 200)
	if cards := daycards(r.Body); len(cards) != len(inside) {
		t.Errorf("home window: %d date cards, want %d\nbody: %s", len(cards), len(inside), snippet(r.Body))
	}
	// The window is a date bound, not an event cap: every event inside it
	// renders.
	if n := eventLinks(r.Body); n != len(inside) {
		t.Errorf("home window lists %d events, want exactly %d\nbody: %s", n, len(inside), snippet(r.Body))
	}
	for _, f := range inside {
		assertContains(t, r, f.Title)
	}
	assertNotContains(t, r, outside.Title)
	if !strings.Contains(r.Body, `<a href="/upcoming">`+linkAllUpcoming+`</a>`) {
		t.Errorf("home lacks the footer link <a href=\"/upcoming\">%s</a>\nbody: %s", linkAllUpcoming, snippet(r.Body))
	}
	// No paging: one link to the full list, nothing else.
	if strings.Count(r.Body, linkAllUpcoming) != 1 {
		t.Errorf("home page shows %q %d times, want 1", linkAllUpcoming, strings.Count(r.Body, linkAllUpcoming))
	}
	for _, frag := range []string{"?page=", "?offset=", ">Next<", ">Previous<", ">More<"} {
		assertNotContains(t, r, frag)
	}

	// Filtered by tag: the same window, and the footer link keeps the filter.
	r = v.get("/?tag=film")
	assertStatus(t, r, 200)
	if n := eventLinks(r.Body); n != len(inside) {
		t.Errorf("home stream (tag=film) lists %d events, want exactly %d", n, len(inside))
	}
	for _, f := range inside {
		assertContains(t, r, f.Title)
	}
	assertNotContains(t, r, outside.Title)
	if !strings.Contains(r.Body, `<a href="/upcoming?tag=film">`+linkAllUpcoming+`</a>`) {
		t.Errorf("filtered home lacks <a href=\"/upcoming?tag=film\">%s</a>", linkAllUpcoming)
	}

	// A tag with nothing inside the window keeps the card and says the window
	// is empty, not that the calendar is.
	r = p.get("/?tag=theater")
	assertStatus(t, r, 200)
	cards := daycards(r.Body)
	if len(cards) != 1 {
		t.Fatalf("home stream filtered by empty tag: %d date cards, want exactly 1\nbody: %s", len(cards), snippet(r.Body))
	}
	if !strings.Contains(cards[0], "No theater events in the next five days. Check back soon.") {
		t.Errorf("empty tag card lacks the window copy\ncard: %s", snippet(cards[0]))
	}
}

// spec: UpcomingAll, Home, Home.FiveDays, Event.is_upcoming
func TestUpcoming_ListsBeyondTheHomeWindow(t *testing.T) {
	p := asPoster(t, poster1)
	far := farEvents(t, p, 12, "exhibition")
	v := anon(t)

	home := v.get("/")
	assertStatus(t, home, 200)
	all := v.get("/upcoming")
	assertStatus(t, all, 200)
	for _, f := range far {
		assertContains(t, all, f.Title)
		assertNotContains(t, home, f.Title)
	}
	assertBefore(t, all, far[0].Title, far[len(far)-1].Title)
	if n := eventLinks(all.Body); n < len(far) {
		t.Errorf("/upcoming lists %d events, want at least the %d outside the home window", n, len(far))
	}
	assertContains(t, home, `<a href="/upcoming">`+linkAllUpcoming+`</a>`)

	homeTag := v.get("/?tag=exhibition")
	assertStatus(t, homeTag, 200)
	allTag := v.get("/upcoming?tag=exhibition")
	assertStatus(t, allTag, 200)
	for _, f := range far {
		assertContains(t, allTag, f.Title)
		assertNotContains(t, homeTag, f.Title)
	}
	// The full list is one column: no Mine section, no home footer link.
	assertNotContains(t, all, `<section class="mine">`)
	assertNotContains(t, all, linkAllUpcoming)
}

// spec: Home, Home.DateCards, MyEvents, Visitor
func TestHome_EmptyStream_CopyForAnonAndUser(t *testing.T) {
	// An isolated server: the stream is empty only when the store is, and
	// the shared suite has already posted events.
	s := startServer(t)
	anon := newClient(t, s)
	user := openLink(t, s, addPoster(t, s, "Empty Poster", "").Link)

	// With no events the stream still renders one card, and with no session
	// that card is the only place the visitor is told what pressing Follow
	// costs.
	for name, tc := range map[string]struct {
		c        *client
		empty    string
		wantLink bool
	}{
		"anon":                     {anon, mineEmptyAnon, false},
		"user with nothing marked": {user, emptyUpcoming, true},
	} {
		r := tc.c.get("/")
		assertStatus(t, r, 200)
		cards := daycards(r.Body)
		if len(cards) != 1 {
			t.Fatalf("%s: empty store: %d date cards, want exactly 1\nbody: %s", name, len(cards), snippet(r.Body))
		}
		if !strings.Contains(cards[0], tc.empty) {
			t.Errorf("%s: empty date card lacks %q\ncard: %s", name, tc.empty, snippet(cards[0]))
		}
		// /mine is reachable as soon as there is an account to reach it for,
		// so a mis-pressed Hide is always recoverable; an anonymous visitor
		// has no list yet and gets no link.
		if got := strings.Contains(r.Body, `<a href="/mine">`+linkMine+`</a>`); got != tc.wantLink {
			t.Errorf("%s: link to /mine present = %v, want %v\nbody: %s", name, got, tc.wantLink, snippet(r.Body))
		}
	}
}

// spec: Home, UpcomingAll.FilterableByTag, AccountPage, Visitor
func TestCurrentPage_MarkedOnTheLinkItself(t *testing.T) {
	createEvent(t, asPoster(t, poster1), validEvent(t, tomorrow()))
	v := anon(t)

	// aria-current has to sit on the anchor: a screen reader moving by link
	// is how the filter row and the nav are read, and a wrapper carrying the
	// attribute says nothing to it.
	for _, tc := range []struct{ path, want string }{
		{"/?tag=film", `<a href="/?tag=film" aria-current="page">film</a>`},
		{"/upcoming?tag=theater", `<a href="/upcoming?tag=theater" aria-current="page">theater</a>`},
		{"/account", `<a href="/account" aria-current="page">account</a>`},
	} {
		r := v.get(tc.path)
		assertStatus(t, r, 200)
		assertContains(t, r, tc.want)
		if strings.Contains(r.Body, `<strong aria-current`) {
			t.Errorf("%s marks the current page on a wrapper, not the link\nbody: %s", tc.path, snippet(r.Body))
		}
	}

	// The theme control names what it does, not just the state it targets.
	assertContains(t, v.get("/"), `aria-label="Switch to dark theme"`)
	// And the list is one tab stop away.
	assertContains(t, v.get("/"), `<a href="#main" class="skip">`)
}

// spec: Home, UpcomingAll, Event.follower_count
func TestRow_NoCountUntilSomeoneFollows(t *testing.T) {
	f := validEvent(t, tomorrow())
	f.Title = uniqTitle(t, "Uncounted")
	slug := createEvent(t, asPoster(t, poster1), f)
	alice := newUser(t)

	// A zero under a curator's name reads as a score, ten rows deep
	// (founder, 2026-09-06). Nobody yet means the line is not there.
	row := rowFor(alice.get("/upcoming").Body, slug)
	if row == "" {
		t.Fatalf("/upcoming has no row for /e/%s", slug)
	}
	if strings.Contains(row, "0 following") || strings.Contains(row, "following</span>") {
		t.Errorf("row shows a follower count with nobody following\nrow: %s", snippet(row))
	}

	// It appears with the first follow and goes again when cleared.
	assertRedirect(t, setEventFollow(alice, slug, "follow", "/upcoming"), "/upcoming")
	if row = rowFor(alice.get("/upcoming").Body, slug); !strings.Contains(row, "1 following") {
		t.Errorf("followed row lacks \"1 following\"\nrow: %s", snippet(row))
	}
	assertRedirect(t, setEventFollow(alice, slug, "clear", "/upcoming"), "/upcoming")
	if row = rowFor(alice.get("/upcoming").Body, slug); strings.Contains(row, "following</span>") {
		t.Errorf("row still shows a count after the only follow was cleared\nrow: %s", snippet(row))
	}
}

// spec: Home, UpcomingAll, Event.follower_count, Poster
func TestRow_MetaLineOrder(t *testing.T) {
	f := validEvent(t, tomorrow())
	f.Title = uniqTitle(t, "Ordered")
	f.Venue, f.Price = uniqTitle(t, "Venue"), "€12"
	slug := createEvent(t, asPoster(t, poster1), f)

	// The founder fixed the row at five lines on 2026-09-06 and their order
	// with it: the follower count no longer sits directly under the curator's
	// name, and the name ends the row. Order is the whole obligation here, so
	// assert the sequence rather than mere presence.
	// Follow it first: the count line only exists once someone follows
	// (founder, 2026-09-06), and its position is half of what this asserts.
	alice := newUser(t)
	assertRedirect(t, setEventFollow(alice, slug, "follow", "/upcoming"), "/upcoming")

	// /upcoming renders the same row partial with no home window, so the
	// row is always present however many events the suite has posted.
	row := rowFor(alice.get("/upcoming").Body, slug)
	if row == "" {
		t.Fatalf("/upcoming has no row for /e/%s", slug)
	}
	want := []string{f.Title, f.Tags[0], f.Venue, "€12", "1 following", poster1.Name}
	at := -1
	for _, s := range want {
		i := strings.Index(row, s)
		if i < 0 {
			t.Fatalf("row lacks %q\nrow: %s", s, snippet(row))
		}
		if i < at {
			t.Errorf("row has %q out of order (want title, tags, venue, price, count, curator)\nrow: %s", s, snippet(row))
		}
		at = i
	}
}

// spec: Home, Home.DateCards, FollowEvent, UnfollowEvent, HideEvent, MyEvents
func TestHome_Stream_ShowsFollowedUpcoming(t *testing.T) {
	s := startServer(t)
	alice := openLink(t, s, addPoster(t, s, "Follow Poster", "").Link)
	f := validEvent(t, tomorrow())
	f.Title = uniqTitle(t, "Followed")
	slug := createEvent(t, alice, f)

	// A row toggle posts back to the list it was pressed on.
	assertRedirect(t, setEventFollow(alice, slug, "follow", "/"), "/")

	r := alice.get("/")
	assertStatus(t, r, 200)
	row := rowFor(r.Body, slug)
	if row == "" {
		t.Fatalf("home stream has no row for /e/%s\nbody: %s", slug, snippet(r.Body))
	}
	assertRowToggle(t, "home stream", row, slug, true)
	// The card header states the follow, not just the pressed row.
	if !strings.Contains(r.Body, "1 of 1 yours") {
		t.Errorf("followed card header lacks \"1 of 1 yours\"\nbody: %s", snippet(r.Body))
	}
	// The footer keeps /mine reachable now that the Mine column is gone.
	assertContains(t, r, `<a href="/mine">`+linkMine+`</a>`)
	assertContains(t, r, `<a href="/upcoming">`+linkAllUpcoming+`</a>`)
	// Alice's follow is hers alone: another visitor sees the public row, but
	// never her pressed toggle or her count.
	other := newClient(t, s).get("/")
	assertRowToggle(t, "other home", rowFor(other.Body, slug), slug, false)
	assertNotContains(t, other, "yours")

	// Clearing drops the mark and the count; the event itself is public and
	// stays in the stream.
	assertRedirect(t, setEventFollow(alice, slug, "clear", "/"), "/")
	r = alice.get("/")
	assertStatus(t, r, 200)
	if row := rowFor(r.Body, slug); row == "" {
		t.Fatalf("home stream lost the public event after clearing\nbody: %s", snippet(r.Body))
	} else {
		assertRowToggle(t, "home stream", row, slug, false)
	}
	assertNotContains(t, r, "yours")

	// A hidden event leaves the stream for alice.
	assertRedirect(t, setEventFollow(alice, slug, "hide", "/"), "/")
	r = alice.get("/")
	assertStatus(t, r, 200)
	assertNotContains(t, r, f.Title)
}

// spec: Home, Home.DateCards, UpcomingAll.FilterableByTag, FollowEvent
func TestHome_Stream_FollowsTagFilter(t *testing.T) {
	s := startServer(t)
	alice := openLink(t, s, addPoster(t, s, "Tag Poster", "").Link)
	concert := validEvent(t, tomorrow())
	concert.Title = uniqTitle(t, "Mine concert")
	film := validEvent(t, tomorrow())
	film.Title, film.Tags = uniqTitle(t, "Mine film"), []string{"film"}
	concertSlug := createEvent(t, alice, concert)
	filmSlug := createEvent(t, alice, film)
	assertRedirect(t, setEventFollow(alice, concertSlug, "follow", "/"), "/")
	assertRedirect(t, setEventFollow(alice, filmSlug, "follow", "/"), "/")

	// Unfiltered: both followed events sit in the one stream.
	r := alice.get("/")
	for _, slug := range []string{concertSlug, filmSlug} {
		if rowFor(r.Body, slug) == "" {
			t.Errorf("home stream lacks /e/%s\nbody: %s", slug, snippet(r.Body))
		}
	}
	// Filtered: the stream narrows to the tag like Upcoming does.
	r = alice.get("/?tag=film")
	if rowFor(r.Body, filmSlug) == "" {
		t.Errorf("home stream filtered by film lacks /e/%s\nbody: %s", filmSlug, snippet(r.Body))
	}
	if rowFor(r.Body, concertSlug) != "" {
		t.Errorf("home stream filtered by film still lists the concert /e/%s\nbody: %s", concertSlug, snippet(r.Body))
	}
	// A tag with no upcoming events keeps the card and states the fact,
	// rather than deleting the stream mid-session (founder, 2026-09-06).
	r = alice.get("/?tag=exhibition")
	assertStatus(t, r, 200)
	cards := daycards(r.Body)
	if len(cards) != 1 {
		t.Fatalf("home stream filtered by exhibition: %d date cards, want exactly 1\nbody: %s", len(cards), snippet(r.Body))
	}
	if !strings.Contains(cards[0], "No exhibition events in the next five days. Check back soon.") {
		t.Errorf("empty tag card lacks the tag copy\ncard: %s", snippet(cards[0]))
	}
}

// spec: Home, Home.DateCards, MyEvents, Event.is_upcoming, FollowEvent
func TestHome_Stream_EmptyWhenOnlyPastFollowed(t *testing.T) {
	s := startServer(t)
	alice := openLink(t, s, addPoster(t, s, "Past Poster", "").Link)
	past := validEvent(t, yesterday())
	past.Title = uniqTitle(t, "Gone By")
	slug := createEvent(t, alice, past)
	assertRedirect(t, setEventFollow(alice, slug, "follow", "/mine"), "/mine")

	r := alice.get("/mine")
	assertStatus(t, r, 200)
	assertBefore(t, r, "Past", past.Title)

	// The stream renders and stays empty: home is upcoming only, and the
	// past event is one link away behind "My feed →".
	r = alice.get("/")
	assertStatus(t, r, 200)
	cards := daycards(r.Body)
	if len(cards) != 1 {
		t.Fatalf("past-only follow: %d date cards, want exactly 1\nbody: %s", len(cards), snippet(r.Body))
	}
	if !strings.Contains(cards[0], emptyUpcoming) {
		t.Errorf("empty card lacks %q\ncard: %s", emptyUpcoming, snippet(cards[0]))
	}
	assertContains(t, r, `<a href="/mine">`+linkMine+`</a>`)
	assertNotContains(t, r, past.Title)
}

// spec: Home.DateCards, Home.YoursCount, Home.StreamNeverEmpty, FollowEvent, Visitor
func TestHome_DateCardStream(t *testing.T) {
	// With nothing in the store the stream still renders: one card for today
	// carrying the signed-out explanation of Follow.
	s := startServer(t)
	v := newClient(t, s)
	r := v.get("/")
	assertStatus(t, r, 200)
	cards := daycards(r.Body)
	if len(cards) != 1 {
		t.Fatalf("empty store: %d date cards, want exactly 1\nbody: %s", len(cards), snippet(r.Body))
	}
	if !strings.Contains(cards[0], mineEmptyAnon) {
		t.Errorf("empty store: the card lacks the Follow explanation\ncard: %s", snippet(cards[0]))
	}

	// With events, a followed row marks only its own card: the day header
	// states how many of that day's rows the visitor follows, and a day with
	// no follow says nothing.
	alice := openLink(t, s, addPoster(t, s, "Stream Poster", "").Link)
	a := validEvent(t, tomorrow())
	a.Title = uniqTitle(t, "Stream A")
	aSlug := createEvent(t, alice, a)
	b := validEvent(t, daysFromNow(2))
	b.Title = uniqTitle(t, "Stream B")
	createEvent(t, alice, b)
	c := validEvent(t, daysFromNow(2))
	c.Title = uniqTitle(t, "Stream C")
	createEvent(t, alice, c)

	assertRedirect(t, setEventFollow(alice, aSlug, "follow", "/"), "/")
	r = alice.get("/")
	assertStatus(t, r, 200)
	cards = daycards(r.Body)
	if len(cards) != 2 {
		t.Fatalf("two days: %d date cards, want exactly 2\nbody: %s", len(cards), snippet(r.Body))
	}
	first, second := cards[0], cards[1]
	if !strings.Contains(first, a.Title) {
		t.Fatalf("first card lacks the followed event %q\ncard: %s", a.Title, snippet(first))
	}
	if !strings.Contains(first, "1 of 1 yours") {
		t.Errorf("followed day card header lacks \"1 of 1 yours\"\ncard: %s", snippet(first))
	}
	if strings.Contains(second, "yours") {
		t.Errorf("unfollowed day card claims a follow count\ncard: %s", snippet(second))
	}
}

// spec: UpcomingAll, Visitor
func TestUpcoming_Page_TagFilter_Unknown404(t *testing.T) {
	p := asPoster(t, poster1)
	th := validEvent(t, tomorrow())
	th.Title = uniqTitle(t, "Stage Play")
	th.Tags = []string{"theater"}
	co := validEvent(t, tomorrow())
	co.Title = uniqTitle(t, "Live Gig")
	co.Tags = []string{"concert"}
	createEvent(t, p, th)
	createEvent(t, p, co)

	v := anon(t)
	r := v.get("/upcoming")
	assertStatus(t, r, 200)
	assertContains(t, r, "<h1>Upcoming</h1>")
	assertContains(t, r, "<title>Upcoming events in Athens · dside events</title>")
	assertContains(t, r, th.Title)
	assertContains(t, r, co.Title)
	assertNotContains(t, r, `href="/mine"`)
	assertContains(t, r, `href="/account"`)
	assertHeaderContains(t, r, "Cache-Control", "no-store")
	if v.cookie("session") != nil || sessionSetCookie(r) != "" {
		t.Errorf("GET /upcoming set a session cookie")
	}

	r = v.get("/upcoming?tag=theater")
	assertStatus(t, r, 200)
	assertContains(t, r, "<h1>Upcoming</h1>")
	assertContains(t, r, th.Title)
	assertNotContains(t, r, co.Title)
	for _, row := range eventRows(r.Body) {
		s := slugOf(row)
		if !strings.Contains(v.get("/e/"+s).Body, `href="/?tag=theater"`) {
			t.Errorf("/upcoming?tag=theater lists /e/%s, which is not tagged theater", s)
		}
	}

	r = v.get("/upcoming?tag=concert")
	assertStatus(t, r, 200)
	assertContains(t, r, co.Title)
	assertNotContains(t, r, th.Title)

	r = v.get("/upcoming?tag=bogus")
	assertStatus(t, r, 404)
	assertContains(t, r, "Page not found")
	assertStatus(t, v.get("/upcoming/"), 404)
	assertStatus(t, v.get("/upcoming/extra"), 404)
}

var (
	dayHeading = regexp.MustCompile(`(?s)<h3 class="day">.*?</h3>`)
	weekdays   = "Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday"
	// A day heading that is not the contract's <h3 class="day">: an <h2>
	// or a class-less <h3> carrying a weekday.
	staleDayHeading = regexp.MustCompile(`<h[23]>(?:<b>)?(?:Today · |Tomorrow · )?(?:<b>)?(?:` + weekdays + `)\b`)
)

// spec: UpcomingAll, Home, MyEvents, PosterPage
func TestUpcoming_DayHeadings_WeekdayBold(t *testing.T) {
	p := asPoster(t, poster1)
	far := time.Now().In(athens).AddDate(0, 0, 45)
	a := validEvent(t, far.Format("2006-01-02"))
	a.Title = uniqTitle(t, "Day A")
	a.Time = "19:00"
	b := validEvent(t, far.Format("2006-01-02"))
	b.Title = uniqTitle(t, "Day B")
	b.Time = "22:00"
	today := validEvent(t, daysFromNow(0))
	today.Title = uniqTitle(t, "Tonight")
	today.Time = "23:59"
	tmrw := validEvent(t, tomorrow())
	tmrw.Title = uniqTitle(t, "Morrow")
	createEvent(t, p, a)
	createEvent(t, p, b)
	createEvent(t, p, today)
	createEvent(t, p, tmrw)

	v := anon(t)
	r := v.get("/upcoming")
	assertStatus(t, r, 200)
	heads := dayHeading.FindAllString(r.Body, -1)
	if len(heads) == 0 {
		t.Fatalf(`/upcoming has no <h3 class="day"> heading`+"\nbody: %s", snippet(r.Body))
	}
	for _, h := range heads {
		if !strings.Contains(h, "<b>") || !strings.Contains(h, "</b>") {
			t.Errorf("day heading without a bold weekday: %s", h)
		}
	}
	if m := staleDayHeading.FindString(r.Body); m != "" {
		t.Errorf("/upcoming still renders a day as %q; want <h3 class=\"day\">", m)
	}
	// A plain day: bold weekday, the rest normal; one heading for both events.
	farHead := `<h3 class="day"><b>` + far.Format("Monday") + `</b> ` + far.Format("2 January") + `</h3>`
	assertContains(t, r, farHead)
	if n := strings.Count(r.Body, farHead); n != 1 {
		// One heading per day; rows show the clock only.
		t.Errorf("%q appears %d times on /upcoming, want 1 (one heading per day)", farHead, n)
	}
	assertBefore(t, r, farHead, a.Title)
	assertBefore(t, r, a.Title, b.Title)
	// Today and tomorrow carry their prefix inside the heading.
	now := time.Now().In(athens)
	for _, tc := range []struct {
		label string
		d     time.Time
		title string
	}{{"Today", now, today.Title}, {"Tomorrow", now.AddDate(0, 0, 1), tmrw.Title}} {
		re := regexp.MustCompile(`<h3 class="day">(?:<b>)?` + tc.label + ` · (?:</b>)?(?:<b>)?` + tc.d.Format("Monday") + `</b> ` + tc.d.Format("2 January") + `</h3>`)
		if !re.MatchString(r.Body) {
			t.Errorf("/upcoming lacks a %s heading matching %s\nheadings: %s", tc.label, re, strings.Join(heads, " "))
		}
		assertBefore(t, r, tc.label+" · ", tc.title)
	}

	// The same heading markup serves the home page and the other lists.
	for _, path := range []string{"/", "/p/" + poster1.Slug} {
		r := v.get(path)
		assertStatus(t, r, 200)
		if len(dayHeading.FindAllString(r.Body, -1)) == 0 {
			t.Errorf(`%s has no <h3 class="day"> heading`, path)
		}
		if m := staleDayHeading.FindString(r.Body); m != "" {
			t.Errorf("%s still renders a day as %q", path, m)
		}
	}
	alice := newUser(t)
	assertRedirect(t, setEventFollow(alice, createEvent(t, p, validEvent(t, tomorrow())), "follow", "/mine"), "/mine")
	r = alice.get("/mine")
	if len(dayHeading.FindAllString(r.Body, -1)) == 0 {
		t.Errorf(`/mine has no <h3 class="day"> heading`)
	}
}
