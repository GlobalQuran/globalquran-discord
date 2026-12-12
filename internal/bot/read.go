package bot

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"

	"github.com/GlobalQuran/globalquran-discord/internal/i18n"
	"github.com/GlobalQuran/globalquran-discord/internal/quran"
)

// opening is how many ayahs /surah and /juz show to start with; ▶ reads on.
const opening = 5

func span(surahs []quran.Surah, surah, from int) quran.Ref {
	to := from + opening - 1
	if n := surahs[surah-1].Ayahs; to > n {
		to = n
	}
	return quran.Ref{Surah: surah, From: from, To: to}
}

func (b *Bot) cmdSurah(ctx context.Context, r *req) (*Reply, error) {
	surahs, err := b.Quran.Surahs(ctx)
	if err != nil {
		return nil, err
	}
	s, ok := quran.FindSurah(r.str("surah"), surahs)
	if !ok {
		return nil, uerr("No surah matches %q. Type a name such as Al-Kahf, or a number from 1 to 114.", r.str("surah"))
	}
	ref := span(surahs, s.Number, 1)
	tr := b.translationFor(r)
	rep, err := b.passageReply(ctx, r.lang, surahs, ref, tr, true)
	if err != nil {
		return nil, err
	}
	e := rep.Embeds[0]
	first, last := quran.JuzOf(s.Number, 1), quran.JuzOf(s.Number, s.Ayahs)
	juz := strconv.Itoa(first)
	if last != first {
		juz += "–" + strconv.Itoa(last)
	}
	e.Author = &discordgo.MessageEmbedAuthor{Name: fmt.Sprintf("%d. %s · %s", s.Number, s.NameEnglish, s.NameArabic)}
	e.Fields = []*discordgo.MessageEmbedField{
		{Name: r.lang.T("bot.meaning"), Value: firstNonEmpty(s.Translation, "—"), Inline: true},
		{Name: r.lang.T("bot.ayahs"), Value: strconv.Itoa(s.Ayahs), Inline: true},
		{Name: r.lang.T("bot.juz"), Value: juz, Inline: true},
	}
	if u := b.surahAudio(ctx, r, s); u != "" {
		row := rep.Components[0].(discordgo.ActionsRow)
		row.Components = append(row.Components, discordgo.Button{Label: "🔊 " + r.lang.T("bot.listen"), Style: discordgo.LinkButton, URL: u})
		rep.Components[0] = row
	}
	return rep, nil
}

// surahAudio is the whole surah's recording by the server's reciter, or "" when there is none.
func (b *Bot) surahAudio(ctx context.Context, r *req, s quran.Surah) string {
	recs, err := b.Quran.Reciters(ctx)
	if err != nil {
		return ""
	}
	want := firstNonEmpty(r.guild.Reciter, DefaultReciter)
	for _, rc := range recs {
		if rc.ID == want {
			if u, err := quran.AudioURL(rc, s, 0); err == nil {
				return u
			}
		}
	}
	return ""
}

func (b *Bot) cmdJuz(ctx context.Context, r *req) (*Reply, error) {
	n := r.integer("number", 0)
	if n < 1 || n > 30 {
		return nil, uerr("There are 30 juz.")
	}
	surahs, err := b.Quran.Surahs(ctx)
	if err != nil {
		return nil, err
	}
	st := quran.JuzStarts[n-1]
	rep, err := b.passageReply(ctx, r.lang, surahs, span(surahs, st[0], st[1]), b.translationFor(r), true)
	if err != nil {
		return nil, err
	}
	end := "114:6"
	if n < 30 {
		nx := quran.JuzStarts[n]
		if nx[1] > 1 {
			end = fmt.Sprintf("%d:%d", nx[0], nx[1]-1)
		} else {
			end = fmt.Sprintf("%d:%d", nx[0]-1, surahs[nx[0]-2].Ayahs)
		}
	}
	rep.Embeds[0].Author = &discordgo.MessageEmbedAuthor{Name: r.lang.T("bot.juz_range", n, fmt.Sprintf("%d:%d", st[0], st[1]), end)}
	return rep, nil
}

func (b *Bot) cmdRandom(ctx context.Context, r *req) (*Reply, error) {
	surahs, err := b.Quran.Surahs(ctx)
	if err != nil {
		return nil, err
	}
	pick := b.Rand
	if pick == nil {
		pick = rand.IntN
	}
	return b.passageReply(ctx, r.lang, surahs, quran.RefAt(pick(6236)+1, surahs), b.translationFor(r), true)
}

// maxHits is how many search results are listed (and offered in the menu).
const maxHits = 10

func (b *Bot) cmdSearch(ctx context.Context, r *req) (*Reply, error) {
	words := r.str("words")
	if utf8.RuneCountInString(words) < 2 {
		return nil, uerr("Type at least two letters to search for.")
	}
	tr := b.translationFor(r)
	ed := tr
	if quran.IsArabic(words) {
		ed = ArabicEdition
	}
	surahs, err := b.Quran.Surahs(ctx)
	if err != nil {
		return nil, err
	}
	text, err := b.Quran.Complete(ctx, ed)
	if err != nil {
		return nil, err
	}
	hits, total := quran.Search(text, words, maxHits)
	edition, _ := b.Quran.Edition(ctx, ed)
	e := &discordgo.MessageEmbed{Title: "🔎 " + r.lang.T("bot.search_title", words), Color: Teal,
		Footer: &discordgo.MessageEmbedFooter{Text: edition.Label() + " · " + SiteName, IconURL: IconURL}}
	if total == 0 {
		e.Description = r.lang.T("bot.search_none", edition.Label())
		return &Reply{Embeds: []*discordgo.MessageEmbed{e}}, nil
	}
	var sb strings.Builder
	menu := discordgo.SelectMenu{MenuType: discordgo.StringSelectMenu, CustomID: "s|" + tr, Placeholder: r.lang.T("bot.search_open")}
	for _, h := range hits {
		ref := quran.RefAt(h.N, surahs)
		s := surahs[ref.Surah-1]
		snip := snippet(h.Text, words, 160)
		line := fmt.Sprintf("[**%s**](%s) %s", ref, quran.ReaderURL(ref, ed), snip)
		if quran.IsRTL(ed) {
			line = fmt.Sprintf("[**%s**](%s) %s", ref, quran.ReaderURL(ref, ed), rtl(snip))
		}
		sb.WriteString(ltr(line) + "\n")
		menu.Options = append(menu.Options, discordgo.SelectMenuOption{Label: fmt.Sprintf("%s %s", s.NameEnglish, ref),
			Value: ref.String(), Description: trimRunes(h.Text, 90)})
	}
	if total > len(hits) {
		sb.WriteString("\n" + r.lang.T("bot.search_more", total, len(hits)))
	}
	e.Description = clip(lrm+sb.String(), 4000, SiteURL)
	return &Reply{Embeds: []*discordgo.MessageEmbed{e}, Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{menu}}}}, nil
}

// openHit shows a search result picked from the menu, below the results.
func (b *Bot) openHit(ctx context.Context, d discordgo.MessageComponentInteractionData, lang *i18n.Lang) (*Reply, error) {
	if len(d.Values) != 1 {
		return nil, uerr("Pick one ayah.")
	}
	surahs, err := b.Quran.Surahs(ctx)
	if err != nil {
		return nil, err
	}
	ref, err := quran.ParseRef(d.Values[0], surahs)
	if err != nil {
		return nil, uerr("%s", err.Error())
	}
	return b.passageReply(ctx, lang, surahs, ref, strings.TrimPrefix(d.CustomID, "s|"), true)
}

// snippet is the part of a verse around the first word searched for, at most max letters.
func snippet(text, query string, max int) string {
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	at := 0
	nt := []rune(quran.Normalize(text))
	for _, w := range strings.Fields(quran.Normalize(query)) {
		if i := strings.Index(string(nt), w); i >= 0 && len(nt) == len(r) {
			at = utf8.RuneCountInString(string(nt)[:i])
			break
		}
	}
	start := at - max/3
	if start < 0 {
		start = 0
	}
	end := start + max
	if end > len(r) {
		end, start = len(r), len(r)-max
	}
	out := strings.TrimSpace(string(r[start:end]))
	if start > 0 {
		out = "…" + out
	}
	if end < len(r) {
		out += "…"
	}
	return out
}

func trimRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
