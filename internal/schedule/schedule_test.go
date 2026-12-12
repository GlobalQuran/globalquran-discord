package schedule

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/GlobalQuran/globalquran-discord/internal/store"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestPlanHoursInEachTimeZone(t *testing.T) {
	from := time.Date(2027, 5, 10, 0, 0, 0, 0, time.UTC) // a Monday
	c := Config{
		Guilds: map[string]store.Guild{"g1": {ID: "g1", Timezone: "Asia/Karachi"}, "g2": {ID: "g2"}},
		Verses: []store.Verse{{GuildID: "g1", ChannelID: "c1", Hour: 8}, {GuildID: "g2", ChannelID: "c2", Hour: 8}},
		Users:  []store.UserVerse{{UserID: "u1", DMChannelID: "d1", Hour: 6, Timezone: "America/New_York"}},
	}
	ev := Plan(c, from, from.Add(24*time.Hour))
	if len(ev) != 3 {
		t.Fatalf("%d events, want one each: %v", len(ev), ev)
	}
	want := map[string]time.Time{
		"c1": time.Date(2027, 5, 10, 3, 0, 0, 0, time.UTC),  // 08:00 in Karachi (UTC+5)
		"c2": time.Date(2027, 5, 10, 8, 0, 0, 0, time.UTC),  // no time zone: UTC
		"d1": time.Date(2027, 5, 10, 10, 0, 0, 0, time.UTC), // 06:00 in New York (UTC-4 in May)
	}
	for _, e := range ev {
		if !e.At.Equal(want[e.ChannelID]) {
			t.Errorf("%s at %v, want %v", e.ChannelID, e.At, want[e.ChannelID])
		}
	}
	for i := 1; i < len(ev); i++ {
		if ev[i].At.Before(ev[i-1].At) {
			t.Error("events are not in time order")
		}
	}
	if ev[0].ID != "c1:2027-05-10:verse" || ev[2].ID != "ud1:2027-05-10:verse" && ev[2].ID != "uu1:2027-05-10:verse" {
		t.Errorf("ids %s %s", ev[0].ID, ev[2].ID)
	}
}

// The hour is local: it stays 07:00 on the clock across the change to summer time, and an hour skipped by the
// change still gets its post (an hour later on the clock).
func TestPlanAcrossClockChanges(t *testing.T) {
	london := zone(t, "Europe/London")
	c := Config{Guilds: map[string]store.Guild{"g": {ID: "g", Timezone: "Europe/London"}},
		Verses: []store.Verse{{GuildID: "g", ChannelID: "c", Hour: 7}, {GuildID: "h", ChannelID: "skip", Hour: 1}},
		Users:  []store.UserVerse{{UserID: "u", DMChannelID: "d", Hour: 1, Timezone: "Europe/London"}}}
	from := time.Date(2027, 3, 27, 0, 0, 0, 0, time.UTC) // the clocks go forward at 01:00 on Sunday 28 March 2027
	ev := Plan(c, from, from.Add(72*time.Hour))
	var sevens, ones []time.Time
	for _, e := range ev {
		switch e.ChannelID {
		case "c":
			sevens = append(sevens, e.At.In(london))
		case "d":
			ones = append(ones, e.At.In(london))
		}
	}
	if len(sevens) != 3 {
		t.Fatalf("%d posts at 07:00 over three days", len(sevens))
	}
	for _, at := range sevens {
		if at.Hour() != 7 {
			t.Errorf("post at %v, not 07:00 London time", at)
		}
	}
	if len(ones) != 3 || ones[1].Day() != 28 || ones[1].Hour() != 2 {
		t.Errorf("01:00 on the night it does not exist: %v", ones)
	}
}

func TestKahfOnlyOnFridays(t *testing.T) {
	c := Config{Guilds: map[string]store.Guild{"g": {ID: "g", Timezone: "Asia/Jakarta"}},
		Verses: []store.Verse{{GuildID: "g", ChannelID: "c", Hour: 6, Kahf: true}, {GuildID: "g2", ChannelID: "nokahf", Hour: 6}}}
	from := time.Date(2027, 5, 10, 0, 0, 0, 0, time.UTC)
	fridays := 0
	for _, e := range Plan(c, from, from.Add(7*24*time.Hour)) {
		local := e.At.In(e.Location)
		if e.Kahf {
			fridays++
			if local.Weekday() != time.Friday || e.ChannelID != "c" {
				t.Errorf("Kahf reminder on %v in %s", local.Weekday(), e.ChannelID)
			}
		}
	}
	if fridays != 1 {
		t.Errorf("%d Kahf reminders in a week", fridays)
	}
}

func TestUnknownTimeZoneIsUTC(t *testing.T) {
	if Location("Mars/Olympus") != time.UTC || Location("") != time.UTC {
		t.Error("bad zones must fall back to UTC")
	}
}

// ---------- runner ----------

type sink struct {
	mu   sync.Mutex
	sent []Event
	gone map[string]bool
}

func (s *sink) Send(_ context.Context, e Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gone[e.ChannelID] {
		return fmt.Errorf("%w: test", ErrGone)
	}
	s.sent = append(s.sent, e)
	return nil
}

func (s *sink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent)
}

func openDB(t *testing.T, path string) *store.Store {
	t.Helper()
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func wait(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Two containers share the database during a deploy: each verse is posted once.
func TestRunnersShareTheDatabase(t *testing.T) {
	path := t.TempDir() + "/bot.db"
	a, b := openDB(t, path), openDB(t, path)
	for i := 0; i < 50; i++ {
		g := fmt.Sprintf("g%d", i)
		if err := a.SaveGuild(store.Guild{ID: g, Timezone: "Europe/London"}); err != nil {
			t.Fatal(err)
		}
		if err := a.PutVerse(store.Verse{GuildID: g, ChannelID: "c" + g, Hour: 9}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2027, 5, 10, 7, 59, 0, 0, time.UTC) // a minute before 09:00 in London
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	out := &sink{}
	ctx := context.Background()
	r1 := &Runner{DB: a, Out: out, Log: quiet(), Now: clock, PerSec: 1000}
	r2 := &Runner{DB: b, Out: out, Log: quiet(), Now: clock, PerSec: 1000}
	r1.Start(ctx)
	r2.Start(ctx)
	r1.Tick(ctx)
	r2.Tick(ctx)
	if out.count() != 0 || r1.Pending() != 100 { // today and tomorrow, within 26 hours
		t.Fatalf("posted early: %d, pending %d", out.count(), r1.Pending())
	}
	mu.Lock()
	now = now.Add(2 * time.Minute)
	mu.Unlock()
	r1.Tick(ctx)
	r2.Tick(ctx)
	r1.Stop()
	r2.Stop()
	if out.count() != 50 {
		t.Fatalf("%d posts, want 50 (each once)", out.count())
	}
	seen := map[string]bool{}
	for _, e := range out.sent {
		if seen[e.ID] {
			t.Errorf("%s posted twice", e.ID)
		}
		seen[e.ID] = true
	}
}

func TestRunnerSkipsStalePostsAndDropsGoneChannels(t *testing.T) {
	db := openDB(t, ":memory:")
	db.SaveGuild(store.Guild{ID: "g", Timezone: "UTC"})
	db.PutVerse(store.Verse{GuildID: "g", ChannelID: "gone", Hour: 9})
	db.PutUserVerse(store.UserVerse{UserID: "u", DMChannelID: "dm", Hour: 6, Timezone: "UTC"})
	now := time.Date(2027, 5, 10, 9, 0, 30, 0, time.UTC) // 09:00 just passed; 06:00 was three hours ago
	out := &sink{gone: map[string]bool{"gone": true}}
	r := &Runner{DB: db, Out: out, Log: quiet(), Now: func() time.Time { return now }}
	ctx := context.Background()
	r.Start(ctx)
	r.Tick(ctx)
	r.Stop()
	if out.count() != 0 {
		t.Errorf("a post three hours late was sent: %v", out.sent)
	}
	wait(t, func() bool { vs, _ := db.Verses(); return len(vs) == 0 })
	if us, _ := db.UserVerses(); len(us) != 1 {
		t.Error("the member's verse must stay")
	}
}

func TestSettingsChangeReplans(t *testing.T) {
	db := openDB(t, ":memory:")
	now := time.Date(2027, 5, 10, 7, 0, 0, 0, time.UTC)
	var planned [][]Event
	r := &Runner{DB: db, Out: &sink{}, Log: quiet(), Now: func() time.Time { return now }, OnPlanned: func(e []Event) { planned = append(planned, e) }}
	ctx := context.Background()
	r.Start(ctx)
	defer r.Stop()
	r.Tick(ctx)
	r.Tick(ctx) // nothing changed: no new plan
	db.PutUserVerse(store.UserVerse{UserID: "u", DMChannelID: "dm", Hour: 8, Timezone: "UTC"})
	r.Tick(ctx)
	if len(planned) != 2 || len(planned[1]) != 2 { // 08:00 today and tomorrow, within 26 hours
		t.Fatalf("plans: %d, last %v", len(planned), planned[len(planned)-1])
	}
}
