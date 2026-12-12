package bot

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/GlobalQuran/globalquran-discord/internal/i18n"
	"github.com/GlobalQuran/globalquran-discord/internal/zones"
)

// isEphemeral says, before the work is done, whether the answer is private (it must be decided when deferring).
func (b *Bot) isEphemeral(in *discordgo.Interaction) bool {
	if in.Type != discordgo.InteractionApplicationCommand {
		return false
	}
	switch in.ApplicationCommandData().Name {
	case "settings", "help", "dailyverse":
		return true
	}
	return false
}

// opensNew says whether a button or menu answers with a new message (a search result) rather than changing
// the message it is on (◀ ▶).
func opensNew(in *discordgo.Interaction) bool {
	return in.Type == discordgo.InteractionMessageComponent && strings.HasPrefix(in.MessageComponentData().CustomID, "s|")
}

// Dispatch runs one command, button or menu.
func (b *Bot) Dispatch(ctx context.Context, in *discordgo.Interaction) *Reply {
	r, err := b.newReq(in)
	if err != nil {
		return errorReply(err)
	}
	var rep *Reply
	if in.Type == discordgo.InteractionMessageComponent {
		rep, err = b.button(ctx, in, r.lang)
	} else {
		switch r.name {
		case "quran":
			rep, err = b.cmdQuran(ctx, r)
		case "surah":
			rep, err = b.cmdSurah(ctx, r)
		case "juz":
			rep, err = b.cmdJuz(ctx, r)
		case "random":
			rep, err = b.cmdRandom(ctx, r)
		case "search":
			rep, err = b.cmdSearch(ctx, r)
		case "tafsir":
			rep, err = b.cmdTafsir(ctx, r)
		case "recite":
			rep, err = b.cmdRecite(ctx, r)
		case "dailyverse":
			rep, err = b.cmdDailyVerse(ctx, r)
		case "help":
			rep = b.cmdHelp(r)
		case "settings":
			rep, err = b.cmdSettings(ctx, r)
		default:
			rep = &Reply{Content: "Unknown command.", Ephemeral: true}
		}
	}
	if err != nil {
		if _, user := err.(*userError); !user {
			b.log().Warn("command failed", "command", r.name, "sub", r.sub, "guild", in.GuildID, "err", err)
		}
		rep = errorReply(err)
	}
	return rep
}

func (b *Bot) cmdHelp(r *req) *Reply {
	lang := r.lang
	e := &discordgo.MessageEmbed{
		Title: "📖 GlobalQuran", URL: SiteURL, Color: Teal, Description: lang.T("bot.help_intro"),
		Thumbnail: &discordgo.MessageEmbedThumbnail{URL: IconURL},
		Fields: []*discordgo.MessageEmbedField{
			{Name: lang.T("bot.help_read"), Value: lang.T("bot.help_read_list")},
			{Name: lang.T("bot.help_listen"), Value: lang.T("bot.help_listen_list")},
			{Name: lang.T("bot.help_daily"), Value: lang.T("bot.help_daily_list")},
			{Name: lang.T("bot.help_setup"), Value: lang.T("bot.help_setup_list")},
		},
		Footer: &discordgo.MessageEmbedFooter{Text: lang.T("bot.help_footer"), IconURL: IconURL},
	}
	var buttons []discordgo.MessageComponent
	if b.InviteURL != "" {
		buttons = append(buttons, discordgo.Button{Label: lang.T("bot.add_to_server"), Style: discordgo.LinkButton, URL: b.InviteURL})
	}
	buttons = append(buttons, discordgo.Button{Label: SiteName, Style: discordgo.LinkButton, URL: SiteURL})
	if b.SupportURL != "" {
		buttons = append(buttons, discordgo.Button{Label: lang.T("bot.support"), Style: discordgo.LinkButton, URL: b.SupportURL})
	}
	return &Reply{Embeds: []*discordgo.MessageEmbed{e}, Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: buttons}}, Ephemeral: true}
}

// Autocomplete suggests surahs, translations, reciters, time zones and languages as the member types.
func (b *Bot) Autocomplete(ctx context.Context, in *discordgo.Interaction) []*discordgo.ApplicationCommandOptionChoice {
	r, err := b.newReq(in)
	if err != nil {
		return nil
	}
	f, ok := r.focused()
	if !ok {
		return nil
	}
	typed, _ := f.Value.(string)
	q := strings.ToLower(strings.TrimSpace(typed))
	var out []*discordgo.ApplicationCommandOptionChoice
	add := func(name, value string) bool {
		if len([]rune(name)) > 100 {
			name = string([]rune(name)[:97]) + "…"
		}
		out = append(out, &discordgo.ApplicationCommandOptionChoice{Name: name, Value: value})
		return len(out) < 25
	}
	match := func(s ...string) bool {
		if q == "" {
			return true
		}
		for _, v := range s {
			if strings.Contains(strings.ToLower(v), q) {
				return true
			}
		}
		return false
	}
	switch f.Name {
	case "surah":
		surahs, err := b.Quran.Surahs(ctx)
		if err != nil {
			return nil
		}
		for _, s := range surahs {
			n := strconv.Itoa(s.Number)
			if (q == n || match(s.NameEnglish, s.Translation, s.NameArabic) || strings.HasPrefix(n, q)) &&
				!add(fmt.Sprintf("%d. %s · %s (%s)", s.Number, s.NameEnglish, s.Translation, s.NameArabic), n) {
				break
			}
		}
	case "translation":
		eds, err := b.Quran.Editions(ctx)
		if err != nil {
			return nil
		}
		// the member's language first
		mine := r.lang.Code
		if mine == "ckb" {
			mine = "ku"
		}
		sort.SliceStable(eds, func(i, j int) bool { return eds[i].Language == mine && eds[j].Language != mine })
		for _, e := range eds {
			if e.Type != "translation" {
				continue
			}
			if match(e.ID, e.Name, e.EnglishName, e.Language, languageName(e.Language)) && !add(e.Label()+" · "+e.ID, e.ID) {
				break
			}
		}
	case "reciter":
		recs, err := b.Quran.Reciters(ctx)
		if err != nil {
			return nil
		}
		sort.SliceStable(recs, func(i, j int) bool { return recs[i].ID == DefaultReciter && recs[j].ID != DefaultReciter })
		for _, rc := range recs {
			if match(rc.ID, rc.Name) && !add(rc.Name+" · "+rc.ID, rc.ID) {
				break
			}
		}
	case "timezone":
		for _, z := range zones.Match(typed, 25) {
			add(zones.Label(z, b.now()), z)
		}
	case "language":
		add("Each member's own Discord language", "auto")
		for _, l := range i18n.All() {
			if match(l.Code, l.Name, l.English) && !add(l.Name+" · "+l.English, l.Code) {
				break
			}
		}
	}
	return out
}

// languageName is the English name of a language code, for searching translations by "urdu" or "turkish".
func languageName(code string) string {
	if code == "ku" {
		code = "ckb"
	}
	if code == "tl" {
		code = "fil"
	}
	if i18n.Known(code) {
		return i18n.Get(code).English
	}
	return ""
}

// langFor is a stored language code's language (English when empty or unknown).
func langFor(code string) *i18n.Lang { return i18n.Get(code) }
