package bot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/bwmarrin/discordgo"

	"github.com/GlobalQuran/globalquran-discord/internal/i18n"
	"github.com/GlobalQuran/globalquran-discord/internal/quran"
	"github.com/GlobalQuran/globalquran-discord/internal/schedule"
)

// Sender posts the daily verses (schedule.Sender).
type Sender struct {
	Bot *Bot

	mu      sync.Mutex
	denied  map[string]int // channel → posts refused in a row
	MaxDeny int            // after this many refusals in a row the channel's daily verse stops (default 5)
}

// Discord error codes that mean the channel will not come back.
const (
	codeUnknownChannel   = 10003
	codeUnknownGuild     = 10004
	codeMissingAccess    = 50001
	codeMissingPerms     = 50013
	codeCannotSendInVoic = 50008
	codeCannotDMUser     = 50007 // the member closed DMs or no longer shares a server with the bot
)

func (s *Sender) Send(ctx context.Context, e schedule.Event) error {
	msg := s.Render(ctx, e)
	if msg == nil {
		return fmt.Errorf("the verse could not be loaded")
	}
	_, err := s.Bot.Discord.ChannelMessageSendComplex(e.ChannelID, msg, discordgo.WithContext(ctx))
	return s.classify(e.ChannelID, err)
}

func (s *Sender) classify(channel string, err error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.denied == nil {
		s.denied = map[string]int{}
	}
	if err == nil {
		delete(s.denied, channel)
		return nil
	}
	var re *discordgo.RESTError
	if !errors.As(err, &re) {
		return err
	}
	code := 0
	if re.Message != nil {
		code = re.Message.Code
	}
	switch {
	case code == codeUnknownChannel || code == codeUnknownGuild || code == codeCannotSendInVoic || re.Response != nil && re.Response.StatusCode == http.StatusNotFound:
		delete(s.denied, channel)
		return fmt.Errorf("%w: %v", schedule.ErrGone, err)
	case code == codeMissingAccess || code == codeMissingPerms || code == codeCannotDMUser || re.Response != nil && re.Response.StatusCode == http.StatusForbidden:
		// permissions can be fixed by an admin, so stop only after several refusals in a row
		s.denied[channel]++
		max := s.MaxDeny
		if max == 0 {
			max = 5
		}
		if s.denied[channel] >= max {
			delete(s.denied, channel)
			return fmt.Errorf("%w: %v", schedule.ErrGone, err)
		}
	}
	return err
}

func eventLang(e schedule.Event) *i18n.Lang {
	if e.UserID != "" {
		return i18n.Get(e.Lang)
	}
	return i18n.Get(langCode(e.Guild))
}

// Render writes the daily verse: the day's ayah in Arabic and the translation, and on a Friday (when asked for)
// a reminder to read Surah al-Kahf.
func (s *Sender) Render(ctx context.Context, e schedule.Event) *discordgo.MessageSend {
	b := s.Bot
	lang := eventLang(e)
	surahs, err := b.Quran.Surahs(ctx)
	if err != nil {
		b.log().Warn("daily verse: surah list", "err", err)
		return nil
	}
	loc := e.Location
	if loc == nil {
		loc = schedule.Location(e.Guild.Timezone)
	}
	date := e.Date.In(loc)
	ref := quran.DailyRef(date, surahs)
	code := lang.Code
	tr := quran.TranslationFor(firstNonEmpty(e.Translation, e.Guild.Translation), code)
	em, err := b.passageEmbed(ctx, lang, surahs, ref, tr, true)
	if err != nil {
		b.log().Warn("daily verse", "ref", ref.String(), "err", err)
		return nil
	}
	em.Author = &discordgo.MessageEmbedAuthor{Name: "📖 " + lang.T("bot.verse_of_day") + " · " + lang.Date(date)}
	if e.UserID != "" {
		em.Footer.Text += " · /dailyverse off"
	}
	embeds := []*discordgo.MessageEmbed{em}
	if e.Kahf {
		embeds = append(embeds, &discordgo.MessageEmbed{Title: "🕌 " + lang.T("bot.kahf_title"), Color: Gold,
			URL:         quran.ReaderURL(quran.Ref{Surah: 18, From: 1, To: 1}, tr),
			Description: lang.T("bot.kahf_text", quran.ReaderURL(quran.Ref{Surah: 18, From: 1, To: 1}, tr))})
	}
	msg := &discordgo.MessageSend{Embeds: embeds, AllowedMentions: &discordgo.MessageAllowedMentions{},
		Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: lang.T("bot.read_on"), Style: discordgo.LinkButton, URL: quran.ReaderURL(ref, tr)}}}}}
	if e.RoleID != "" {
		msg.Content = "<@&" + e.RoleID + ">"
		msg.AllowedMentions = &discordgo.MessageAllowedMentions{Roles: []string{e.RoleID}}
	}
	return msg
}
