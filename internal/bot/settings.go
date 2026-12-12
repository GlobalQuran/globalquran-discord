package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/GlobalQuran/globalquran-discord/internal/i18n"
	"github.com/GlobalQuran/globalquran-discord/internal/quran"
	"github.com/GlobalQuran/globalquran-discord/internal/schedule"
	"github.com/GlobalQuran/globalquran-discord/internal/store"
	"github.com/GlobalQuran/globalquran-discord/internal/zones"
)

// DefaultHour is when the daily verse comes unless another hour is chosen.
const DefaultHour = 8

func (b *Bot) cmdSettings(ctx context.Context, r *req) (*Reply, error) {
	if r.in.GuildID == "" {
		return nil, uerr("Settings are for servers. In DMs, use `/dailyverse` for your own verse of the day.")
	}
	g := r.guild
	g.ID = r.in.GuildID
	lang := r.lang
	ok := func(s string) (*Reply, error) { return &Reply{Content: "✅ " + s, Ephemeral: true}, nil }
	switch r.sub {
	case "daily-verse":
		ch := r.id("channel")
		if tz := r.str("timezone"); tz != "" {
			if !zones.Valid(tz) {
				return nil, uerr("%q is not a time zone. Type a city and pick from the list.", tz)
			}
			g.Timezone = tz
		}
		if g.Timezone == "" {
			return nil, uerr("Add `timezone:` (type a city such as London or Karachi) so the verse comes at the right hour.")
		}
		tr := r.str("translation")
		if tr != "" {
			if err := b.checkTranslation(ctx, tr); err != nil {
				return nil, err
			}
		}
		if err := b.Store.SaveGuild(g); err != nil {
			return nil, err
		}
		v := store.Verse{GuildID: g.ID, ChannelID: ch, Hour: r.integer("hour", DefaultHour), Translation: tr, RoleID: r.id("role"),
			Kahf: r.boolean("kahf", false)}
		if err := b.Store.PutVerse(v); err != nil {
			return nil, err
		}
		trName := b.editionLabel(ctx, quran.TranslationFor(firstNonEmpty(tr, g.Translation), langCode(g)))
		msg := lang.T("bot.verse_set", "<#"+ch+">", fmt.Sprintf("%02d:00", v.Hour), g.Timezone, trName)
		if v.RoleID != "" {
			msg += "\n" + lang.T("bot.verse_role", "<@&"+v.RoleID+">")
		}
		if v.Kahf {
			msg += "\n" + lang.T("bot.verse_kahf")
		}
		msg += "\n" + lang.T("bot.verse_tip")
		return ok(msg)
	case "daily-verse-off":
		if _, err := b.Store.DeleteVerse(g.ID); err != nil {
			return nil, err
		}
		return ok(lang.T("bot.verse_off"))
	case "timezone":
		tz := r.str("timezone")
		if !zones.Valid(tz) {
			return nil, uerr("%q is not a time zone. Type a city and pick from the list.", tz)
		}
		g.Timezone = tz
		if err := b.Store.SaveGuild(g); err != nil {
			return nil, err
		}
		return ok(lang.T("bot.timezone_set", zones.Label(tz, b.now())))
	case "translation":
		tr := r.str("translation")
		if err := b.checkTranslation(ctx, tr); err != nil {
			return nil, err
		}
		g.Translation = tr
		if err := b.Store.SaveGuild(g); err != nil {
			return nil, err
		}
		return ok(lang.T("bot.translation_set", b.editionLabel(ctx, tr)))
	case "reciter":
		rc, err := b.findReciter(ctx, r.str("reciter"))
		if err != nil {
			return nil, err
		}
		g.Reciter = rc.ID
		if err := b.Store.SaveGuild(g); err != nil {
			return nil, err
		}
		return ok(lang.T("bot.reciter_set", isolate(rc.Name)))
	case "language":
		code := r.str("language")
		if code == "auto" {
			g.Lang = ""
		} else if i18n.Known(code) {
			g.Lang = code
		} else {
			return nil, uerr("Pick a language from the list.")
		}
		if err := b.Store.SaveGuild(g); err != nil {
			return nil, err
		}
		if g.Lang == "" {
			return ok(lang.T("bot.lang_auto"))
		}
		l := i18n.Get(g.Lang)
		return ok(l.T("bot.lang_set", l.Name, b.editionLabel(ctx, quran.TranslationFor(g.Translation, g.Lang))))
	case "show":
		return b.showSettings(ctx, r, g)
	case "test":
		return b.testPost(ctx, r, g)
	}
	return nil, uerr("Unknown setting.")
}

func (b *Bot) checkTranslation(ctx context.Context, id string) error {
	eds, err := b.Quran.Editions(ctx)
	if err != nil {
		return err
	}
	for _, e := range eds {
		if e.ID == id && (e.Type == "translation" || e.Type == "quran") {
			return nil
		}
	}
	return uerr("%q is not a translation. Start typing a language or name and pick from the list.", id)
}

func (b *Bot) findReciter(ctx context.Context, id string) (quran.Reciter, error) {
	recs, err := b.Quran.Reciters(ctx)
	if err != nil {
		return quran.Reciter{}, err
	}
	for _, rc := range recs {
		if rc.ID == id {
			return rc, nil
		}
	}
	return quran.Reciter{}, uerr("Pick a reciter from the list.")
}

func (b *Bot) editionLabel(ctx context.Context, id string) string {
	if e, ok := b.Quran.Edition(ctx, id); ok {
		return e.Label()
	}
	return id
}

// langCode is the language posts use in a server: its chosen one, else English.
func langCode(g store.Guild) string {
	if g.Lang != "" {
		return g.Lang
	}
	return "en"
}

func (b *Bot) showSettings(ctx context.Context, r *req, g store.Guild) (*Reply, error) {
	lang := r.lang
	tz := lang.T("bot.not_set_tz")
	if g.Timezone != "" {
		tz = zones.Label(g.Timezone, b.now())
	}
	langName := lang.T("bot.lang_each")
	if g.Lang != "" {
		langName = i18n.Get(g.Lang).Name
	}
	tr := b.editionLabel(ctx, quran.TranslationFor(g.Translation, langCode(g)))
	if g.Translation == "" {
		tr += " · " + lang.T("bot.by_language")
	}
	rc := firstNonEmpty(g.Reciter, DefaultReciter)
	if rec, err := b.findReciter(ctx, rc); err == nil {
		rc = rec.Name
	}
	verse := lang.T("bot.none_yet")
	if v, ok, err := b.Store.Verse(g.ID); err != nil {
		return nil, err
	} else if ok {
		verse = fmt.Sprintf("<#%s> · %02d:00", v.ChannelID, v.Hour)
		if v.Translation != "" {
			verse += " · " + b.editionLabel(ctx, v.Translation)
		}
		if v.RoleID != "" {
			verse += " · <@&" + v.RoleID + ">"
		}
		if v.Kahf {
			verse += " · " + lang.T("bot.kahf_short")
		}
	}
	e := &discordgo.MessageEmbed{Title: "⚙️ " + lang.T("bot.settings_title"), Color: Gold,
		Fields: []*discordgo.MessageEmbedField{
			{Name: lang.T("bot.daily_verse"), Value: verse},
			{Name: lang.T("bot.timezone"), Value: tz, Inline: true},
			{Name: lang.T("bot.language"), Value: langName, Inline: true},
			{Name: lang.T("bot.translation"), Value: tr},
			{Name: lang.T("bot.reciter"), Value: rc, Inline: true},
		},
		Footer: &discordgo.MessageEmbedFooter{Text: SiteName, IconURL: IconURL}}
	return &Reply{Embeds: []*discordgo.MessageEmbed{e}, Ephemeral: true}, nil
}

func (b *Bot) testPost(ctx context.Context, r *req, g store.Guild) (*Reply, error) {
	ch := r.id("channel")
	e := schedule.Event{ID: "test", At: b.now(), Date: b.now(), GuildID: g.ID, ChannelID: ch, Location: schedule.Location(g.Timezone), Guild: g}
	if v, ok, _ := b.Store.Verse(g.ID); ok && v.ChannelID == ch {
		e.Translation, e.RoleID = v.Translation, ""
		e.Kahf = v.Kahf && b.now().In(e.Location).Weekday() == time.Friday
	}
	s := &Sender{Bot: b}
	msg := s.Render(ctx, e)
	if msg == nil {
		return nil, uerr("The verse could not be loaded from Global Quran just now. Please try again in a minute.")
	}
	msg.Content = "-# " + r.lang.T("bot.test_note")
	if _, err := b.Discord.ChannelMessageSendComplex(ch, msg); err != nil {
		return nil, uerr("%s", cannotPost(ch, err))
	}
	return &Reply{Content: "✅ " + r.lang.T("bot.test_ok", "<#"+ch+">"), Ephemeral: true}, nil
}

// cannotPost explains a refused post: almost always the channel's permissions.
func cannotPost(ch string, err error) string {
	msg := err.Error()
	if strings.Contains(msg, "50013") || strings.Contains(msg, "50001") || strings.Contains(msg, "403") {
		return fmt.Sprintf("I may not post in <#%s>. In the channel's settings › Permissions, allow the GlobalQuran bot to View Channel, "+
			"Send Messages, Embed Links and Attach Files.", ch)
	}
	return "Posting failed: " + msg
}
