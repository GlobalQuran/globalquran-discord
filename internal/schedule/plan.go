// Package schedule turns the daily verse settings of every server and member into a list of timed posts and
// posts each one once.
//
// How it scales: the plan covers the next day and is rebuilt every hour and whenever settings change; between
// rebuilds the runner only sleeps until the next post. Every post on the same date shows the same ayah, so one
// API call (cached) serves all of them. Each post has a stable ID recorded in the database before it is sent,
// so a restart, a replan or a second container during a deploy never posts it twice.
package schedule

import (
	"fmt"
	"sort"
	"time"

	"github.com/GlobalQuran/globalquran-discord/internal/store"
)

// Event is one daily verse to post: in a server's channel, or (UserID set) in a member's direct messages.
type Event struct {
	ID        string
	At        time.Time
	Date      time.Time // the local date the verse is for
	GuildID   string
	ChannelID string
	RoleID    string
	UserID    string
	Location  *time.Location
	Kahf      bool // a Friday, with the Surah al-Kahf reminder asked for

	Guild       store.Guild
	Translation string // empty: the server's or the language's
	Lang        string // a member's language; empty: the server's
}

// Config is a snapshot of every daily verse setting.
type Config struct {
	Guilds map[string]store.Guild
	Verses []store.Verse
	Users  []store.UserVerse
}

// Location reads a time zone name; an empty or unknown one is UTC.
func Location(name string) *time.Location {
	if name == "" {
		return time.UTC
	}
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	return time.UTC
}

// Plan lists every post due in [from, to), in time order.
func Plan(c Config, from, to time.Time) []Event {
	var out []Event
	for _, v := range c.Verses {
		g := c.Guilds[v.GuildID]
		g.ID = v.GuildID
		loc := Location(g.Timezone)
		for _, at := range daily(v.Hour, loc, from, to) {
			out = append(out, Event{ID: fmt.Sprintf("%s:%s:verse", v.ChannelID, at.Format("2006-01-02")), At: at, Date: at,
				GuildID: v.GuildID, ChannelID: v.ChannelID, RoleID: v.RoleID, Location: loc, Guild: g, Translation: v.Translation,
				Kahf: v.Kahf && at.Weekday() == time.Friday})
		}
	}
	for _, u := range c.Users {
		loc := Location(u.Timezone)
		for _, at := range daily(u.Hour, loc, from, to) {
			out = append(out, Event{ID: fmt.Sprintf("u%s:%s:verse", u.UserID, at.Format("2006-01-02")), At: at, Date: at,
				ChannelID: u.DMChannelID, UserID: u.UserID, Location: loc, Translation: u.Translation, Lang: u.Lang,
				Kahf: u.Kahf && at.Weekday() == time.Friday})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// daily is hour:00 local time on each day that falls in [from, to). On the night clocks go forward and the hour
// does not exist, Go moves it on by the gap (2:00 becomes 3:00), so the post still goes out that day.
func daily(hour int, loc *time.Location, from, to time.Time) []time.Time {
	var out []time.Time
	lf := from.In(loc)
	for day := time.Date(lf.Year(), lf.Month(), lf.Day()-1, 12, 0, 0, 0, loc); day.Before(to.Add(24 * time.Hour)); day = day.AddDate(0, 0, 1) {
		at := time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, loc)
		if !at.Before(from) && at.Before(to) {
			out = append(out, at)
		}
	}
	return out
}
