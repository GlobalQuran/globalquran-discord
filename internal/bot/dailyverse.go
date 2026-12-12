package bot

import (
	"context"
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/GlobalQuran/globalquran-discord/internal/quran"
	"github.com/GlobalQuran/globalquran-discord/internal/schedule"
	"github.com/GlobalQuran/globalquran-discord/internal/store"
	"github.com/GlobalQuran/globalquran-discord/internal/zones"
)

// cmdDailyVerse is a member's own verse of the day, sent by direct message: it works in every server, in DMs,
// and when the app is installed on the member's account rather than in a server.
func (b *Bot) cmdDailyVerse(ctx context.Context, r *req) (*Reply, error) {
	if r.userID == "" {
		return nil, uerr("I could not tell who you are.")
	}
	lang := r.lang
	cur, have, err := b.Store.UserVerse(r.userID)
	if err != nil {
		return nil, err
	}
	switch r.sub {
	case "off":
		if _, err := b.Store.DeleteUserVerse(r.userID); err != nil {
			return nil, err
		}
		return &Reply{Content: "✅ " + lang.T("bot.my_off"), Ephemeral: true}, nil
	case "show":
		if !have {
			return &Reply{Content: lang.T("bot.my_none"), Ephemeral: true}, nil
		}
		return &Reply{Content: b.mySummary(ctx, cur), Ephemeral: true}, nil
	case "test":
		if !have {
			return &Reply{Content: lang.T("bot.my_none"), Ephemeral: true}, nil
		}
		s := &Sender{Bot: b}
		e := userEvent(cur, b.now())
		e.ID = "test"
		if err := s.Send(ctx, e); err != nil {
			return nil, uerr("%s", lang.T("bot.my_cannot_dm", err.Error()))
		}
		return &Reply{Content: "✅ " + lang.T("bot.my_test_ok"), Ephemeral: true}, nil
	}

	// on: start, or change what was given
	u := cur
	u.UserID = r.userID
	if !have {
		u.Hour = DefaultHour
	}
	if tz := r.str("timezone"); tz != "" {
		if !zones.Valid(tz) {
			return nil, uerr("%q is not a time zone. Type your city and pick from the list.", tz)
		}
		u.Timezone = tz
	}
	if u.Timezone == "" {
		return nil, uerr("Add `timezone:` (type your city, such as London or Karachi) so the verse comes at the right hour for you.")
	}
	if r.has("hour") {
		u.Hour = r.integer("hour", DefaultHour)
	}
	if tr := r.str("translation"); tr != "" {
		if err := b.checkTranslation(ctx, tr); err != nil {
			return nil, err
		}
		u.Translation = tr
	}
	if r.has("kahf") {
		u.Kahf = r.boolean("kahf", false)
	}
	u.Lang = lang.Code
	if u.DMChannelID == "" {
		ch, err := b.Discord.UserChannelCreate(r.userID)
		if err != nil {
			return nil, uerr("%s", lang.T("bot.my_cannot_dm", err.Error()))
		}
		u.DMChannelID = ch.ID
	}
	if !have { // a welcome message proves the bot can reach them before anything is saved
		welcome := &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{{
			Title: "📖 " + lang.T("bot.my_welcome_title"), Color: Teal,
			Description: lang.T("bot.my_welcome", fmt.Sprintf("%02d:00", u.Hour), zones.Label(u.Timezone, b.now())),
			Footer:      &discordgo.MessageEmbedFooter{Text: SiteName, IconURL: IconURL},
		}}, AllowedMentions: &discordgo.MessageAllowedMentions{}}
		if _, err := b.Discord.ChannelMessageSendComplex(u.DMChannelID, welcome); err != nil {
			return nil, uerr("%s", lang.T("bot.my_cannot_dm", err.Error()))
		}
	}
	if err := b.Store.PutUserVerse(u); err != nil {
		return nil, err
	}
	return &Reply{Content: "✅ " + lang.T("bot.my_on") + "\n" + b.mySummary(ctx, u), Ephemeral: true}, nil
}

func (b *Bot) mySummary(ctx context.Context, u store.UserVerse) string {
	lang := langFor(u.Lang)
	tr := b.editionLabel(ctx, quran.TranslationFor(u.Translation, u.Lang))
	s := lang.T("bot.my_summary", fmt.Sprintf("%02d:00", u.Hour), zones.Label(u.Timezone, b.now()), tr)
	if u.Kahf {
		s += "\n" + lang.T("bot.verse_kahf")
	}
	return s + "\n" + lang.T("bot.my_tip")
}

func userEvent(u store.UserVerse, now time.Time) schedule.Event {
	loc := schedule.Location(u.Timezone)
	t := now.In(loc)
	return schedule.Event{At: t, Date: t, ChannelID: u.DMChannelID, UserID: u.UserID, Location: loc, Translation: u.Translation,
		Lang: u.Lang, Kahf: u.Kahf && t.Weekday() == time.Friday}
}
