package bot

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/GlobalQuran/globalquran-discord/internal/fake"
	"github.com/GlobalQuran/globalquran-discord/internal/schedule"
	"github.com/GlobalQuran/globalquran-discord/internal/store"
)

// fakeDiscord records what the bot posts.
type fakeDiscord struct {
	mu    sync.Mutex
	posts map[string][]*discordgo.MessageSend
	edits []*discordgo.WebhookEdit
	err   error
}

func (f *fakeDiscord) ChannelMessageSendComplex(ch string, m *discordgo.MessageSend, _ ...discordgo.RequestOption) (*discordgo.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	if f.posts == nil {
		f.posts = map[string][]*discordgo.MessageSend{}
	}
	f.posts[ch] = append(f.posts[ch], m)
	return &discordgo.Message{}, nil
}

func (f *fakeDiscord) UserChannelCreate(id string, _ ...discordgo.RequestOption) (*discordgo.Channel, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return &discordgo.Channel{ID: "dm-" + id}, nil
}

func (f *fakeDiscord) InteractionResponseEdit(_ *discordgo.Interaction, e *discordgo.WebhookEdit, _ ...discordgo.RequestOption) (*discordgo.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.edits = append(f.edits, e)
	return &discordgo.Message{}, nil
}

type env struct {
	b  *Bot
	dc *fakeDiscord
	q  *fake.Quran
	db *store.Store
}

var testNow = time.Date(2027, 5, 14, 14, 0, 0, 0, time.UTC) // a Friday

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := store.Open(t.TempDir() + "/bot.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	dc := &fakeDiscord{}
	q := &fake.Quran{}
	b := &Bot{Store: db, Quran: q, Discord: dc, Now: func() time.Time { return testNow }, Rand: func(int) int { return 261 },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), InviteURL: InviteURL("123")}
	return &env{b: b, dc: dc, q: q, db: db}
}

// opt builds an option.
func opt(name string, v any) *discordgo.ApplicationCommandInteractionDataOption {
	o := &discordgo.ApplicationCommandInteractionDataOption{Name: name, Value: v}
	switch v.(type) {
	case string:
		o.Type = discordgo.ApplicationCommandOptionString
	case float64:
		o.Type = discordgo.ApplicationCommandOptionInteger
	case bool:
		o.Type = discordgo.ApplicationCommandOptionBoolean
	}
	return o
}

func subcmd(name string, opts ...*discordgo.ApplicationCommandInteractionDataOption) *discordgo.ApplicationCommandInteractionDataOption {
	return &discordgo.ApplicationCommandInteractionDataOption{Name: name, Type: discordgo.ApplicationCommandOptionSubCommand, Options: opts}
}

func command(guild string, name string, opts ...*discordgo.ApplicationCommandInteractionDataOption) *discordgo.Interaction {
	in := &discordgo.Interaction{Type: discordgo.InteractionApplicationCommand, GuildID: guild, Locale: discordgo.EnglishUS, AppID: "123", Token: "tok",
		Data: discordgo.ApplicationCommandInteractionData{Name: name, Options: opts}}
	if guild != "" {
		in.Member = &discordgo.Member{User: &discordgo.User{ID: "u1"}, Permissions: discordgo.PermissionManageGuild}
	} else {
		in.User = &discordgo.User{ID: "u1"}
	}
	return in
}

func (e *env) run(t *testing.T, in *discordgo.Interaction) *Reply {
	t.Helper()
	return e.b.Dispatch(context.Background(), in)
}

func text(r *Reply) string {
	var sb strings.Builder
	sb.WriteString(r.Content)
	for _, e := range r.Embeds {
		if e.Author != nil {
			sb.WriteString("\n" + e.Author.Name)
		}
		sb.WriteString("\n" + e.Title + "\n" + e.Description)
		for _, f := range e.Fields {
			sb.WriteString("\n" + f.Name + ": " + f.Value)
		}
		if e.Footer != nil {
			sb.WriteString("\n" + e.Footer.Text)
		}
	}
	return sb.String()
}

func must(t *testing.T, s string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q in\n%s", w, s)
		}
	}
}

func TestQuranAndButtons(t *testing.T) {
	e := newEnv(t)
	r := e.run(t, command("", "quran", opt("reference", "2:255-257")))
	must(t, text(r), "Al-Baqarah 2:255-257", "[quran-simple 2:255]", "**256.** [en.sahih 2:256]", "Saheeh International (en) · globalquran.com")
	if r.Embeds[0].Color != Teal {
		t.Error("brand colour")
	}
	row := r.Components[0].(discordgo.ActionsRow)
	next := row.Components[1].(discordgo.Button)
	if next.CustomID != "q|2|255|257|en.sahih|1|n" {
		t.Fatalf("next button id %q", next.CustomID)
	}
	press := &discordgo.Interaction{Type: discordgo.InteractionMessageComponent, Locale: discordgo.EnglishUS, User: &discordgo.User{ID: "u"},
		Data: discordgo.MessageComponentInteractionData{CustomID: next.CustomID}}
	r = e.run(t, press)
	if !r.Update || !strings.Contains(text(r), "2:258-260") {
		t.Errorf("next page:\n%s", text(r))
	}
	for ref, want := range map[string]string{"2:300": "has 286 ayahs", "115:1": "114 surahs", "two": "surah:ayah"} {
		if r := e.run(t, command("", "quran", opt("reference", ref))); !strings.Contains(r.Content, want) {
			t.Errorf("%s: %q", ref, r.Content)
		}
	}
}

func TestSurahJuzRandom(t *testing.T) {
	e := newEnv(t)
	r := e.run(t, command("", "surah", opt("surah", "kahf")))
	must(t, text(r), "18. Al-Kahf", "Al-Kahf 18:1-5", "Meaning: The Cave", "Ayahs: 110", "Juz: 15–16")
	row := r.Components[0].(discordgo.ActionsRow)
	if last := row.Components[len(row.Components)-1].(discordgo.Button); !strings.Contains(last.URL, "128kbs-surah/18.mp3") {
		t.Errorf("listen button %v", last)
	}
	if r := e.run(t, command("", "surah", opt("surah", "Yasin"))); !strings.Contains(text(r), "36:1-5") {
		t.Errorf("yasin: %s", text(r))
	}
	if r := e.run(t, command("", "surah", opt("surah", "nonsense"))); !strings.Contains(r.Content, "No surah matches") {
		t.Errorf("unknown surah: %s", r.Content)
	}
	r = e.run(t, command("", "juz", opt("number", 30.0)))
	must(t, text(r), "Juz 30 · 78:1 to 114:6", "An-Naba 78:1-5")
	r = e.run(t, command("", "juz", opt("number", 2.0)))
	must(t, text(r), "Juz 2 · 2:142 to 2:252", "2:142-146")
	r = e.run(t, command("", "random"))
	must(t, text(r), "2:255") // the fake's random number picks ayah 262, Ayat al-Kursi
}

func TestSearch(t *testing.T) {
	e := newEnv(t)
	r := e.run(t, command("", "search", opt("words", "patience and prayer")))
	s := text(r)
	must(t, s, "“patience and prayer”", "**2:45**", "**2:153**", "Saheeh International (en)")
	if strings.Index(s, "2:45") > strings.Index(s, "2:153") {
		t.Error("results must be in Quran order")
	}
	menu := r.Components[0].(discordgo.ActionsRow).Components[0].(discordgo.SelectMenu)
	if menu.CustomID != "s|en.sahih" || len(menu.Options) != 3 || menu.Options[1].Value != "2:153" {
		t.Fatalf("menu %+v", menu)
	}
	pick := &discordgo.Interaction{Type: discordgo.InteractionMessageComponent, Locale: discordgo.EnglishUS, User: &discordgo.User{ID: "u"},
		Data: discordgo.MessageComponentInteractionData{CustomID: menu.CustomID, Values: []string{"2:153"}}}
	if !opensNew(pick) {
		t.Error("a picked result must answer with a new message")
	}
	r = e.run(t, pick)
	if r.Update || !strings.Contains(text(r), "Al-Baqarah 2:153") {
		t.Errorf("picked result:\n%s", text(r))
	}
	// Arabic words search the Arabic text
	r = e.run(t, command("", "search", opt("words", "بالصبر")))
	must(t, text(r), "**2:153**")
	if e.q.Completes[len(e.q.Completes)-1] != "quran-simple" {
		t.Errorf("searched %v", e.q.Completes)
	}
	r = e.run(t, command("", "search", opt("words", "zebra")))
	must(t, text(r), "No ayah in")
	if len(r.Components) != 0 {
		t.Error("no menu without results")
	}
}

func TestTafsirAndRecite(t *testing.T) {
	e := newEnv(t)
	r := e.run(t, command("", "tafsir", opt("reference", "2:255")))
	d := r.Embeds[0].Description
	if !strings.Contains(r.Embeds[0].Footer.Text, "Al-Muyassar") || len([]rune(d)) > 4096 || !strings.Contains(d, "Read on") {
		t.Errorf("tafsir: footer %q, %d runes", r.Embeds[0].Footer.Text, len([]rune(d)))
	}
	r = e.run(t, command("", "recite", opt("reference", "112:1-4")))
	if len(r.Files) != 4 || r.Files[0].Name != "112-001-alafasy.mp3" {
		t.Fatalf("recite files: %d", len(r.Files))
	}
	surahs, _ := e.q.Surahs(context.Background())
	if e.q.Downloads[0] != "https://audio.globalquran.com/ar.alafasy/mp3/128kbs/"+strconv.Itoa(surahs[111].StartAyah)+".mp3" {
		t.Errorf("audio url %s", e.q.Downloads[0])
	}
	// the server's reciter
	e.db.SaveGuild(store.Guild{ID: "g", Reciter: "ar.husary"})
	r = e.run(t, command("g", "recite", opt("reference", "67")))
	if !strings.Contains(r.Content, "no whole-surah recording") {
		t.Errorf("husary surah: %q", r.Content)
	}
}

func TestServerSettingsAndDailyVerse(t *testing.T) {
	e := newEnv(t)
	set := func(sub string, opts ...*discordgo.ApplicationCommandInteractionDataOption) *Reply {
		return e.run(t, command("g1", "settings", subcmd(sub, opts...)))
	}
	if r := set("daily-verse", opt("channel", "c1")); !strings.Contains(r.Content, "timezone:") {
		t.Fatalf("a time zone is needed first: %q", r.Content)
	}
	if r := set("daily-verse", opt("channel", "c1"), opt("timezone", "Mars/Base")); !strings.Contains(r.Content, "not a time zone") {
		t.Errorf("bad zone: %q", r.Content)
	}
	r := set("daily-verse", opt("channel", "c1"), opt("timezone", "Asia/Karachi"), opt("hour", 6.0), opt("role", "r1"), opt("kahf", true))
	must(t, r.Content, "<#c1>", "**06:00** (Asia/Karachi)", "Saheeh International", "<@&r1>", "Surah al-Kahf")
	if !r.Ephemeral {
		t.Error("settings answers are private")
	}
	r = set("translation", opt("translation", "ur.jalandhry"))
	must(t, r.Content, "Fateh Muhammad Jalandhry")
	if r := set("translation", opt("translation", "xx.none")); !strings.Contains(r.Content, "not a translation") {
		t.Errorf("bad translation: %q", r.Content)
	}
	must(t, set("reciter", opt("reciter", "ar.husary")).Content, "محمود خليل الحصري")
	must(t, set("language", opt("language", "tr")).Content, "Türkçe")
	must(t, text(set("show")), "<#c1> · 06:00", "<@&r1>", "Kahf on Fridays", "Asia/Karachi (UTC+5)", "Türkçe", "محمود خليل الحصري")

	// the test post: today's verse, Friday's Kahf reminder, the role
	r = set("test", opt("channel", "c1"))
	must(t, r.Content, "Posted today's verse in <#c1>")
	post := e.dc.posts["c1"][0]
	if len(post.Embeds) != 2 || !strings.Contains(post.Embeds[1].Title, "al-Kahf") {
		t.Errorf("Friday post must carry the Kahf reminder: %d embeds", len(post.Embeds))
	}
	if !strings.Contains(post.Embeds[0].Footer.Text, "Jalandhry") {
		t.Errorf("server translation: %q", post.Embeds[0].Footer.Text)
	}
	// a scheduled post mentions the role, and only it
	g, _ := e.db.Guild("g1")
	msg := (&Sender{Bot: e.b}).Render(context.Background(), schedule.Event{Date: testNow, ChannelID: "c1", RoleID: "r1", Guild: g, Location: time.UTC})
	if msg.Content != "<@&r1>" || len(msg.AllowedMentions.Roles) != 1 {
		t.Errorf("role mention %q %+v", msg.Content, msg.AllowedMentions)
	}
	if !strings.Contains(msg.Embeds[0].Author.Name, "Verse of the day") {
		t.Errorf("author %q", msg.Embeds[0].Author.Name)
	}
	must(t, set("daily-verse-off").Content, "stopped")
	if _, ok, _ := e.db.Verse("g1"); ok {
		t.Error("daily verse not deleted")
	}
	// settings are for servers
	if r := e.run(t, command("", "settings", subcmd("show"))); !strings.Contains(r.Content, "for servers") {
		t.Errorf("DM settings: %q", r.Content)
	}
}

func TestMemberDailyVerse(t *testing.T) {
	e := newEnv(t)
	dv := func(sub string, opts ...*discordgo.ApplicationCommandInteractionDataOption) *Reply {
		return e.run(t, command("", "dailyverse", subcmd(sub, opts...)))
	}
	must(t, dv("show").Content, "no daily verse")
	if r := dv("on"); !strings.Contains(r.Content, "timezone:") {
		t.Fatalf("time zone needed: %q", r.Content)
	}
	r := dv("on", opt("timezone", "Europe/London"), opt("kahf", true))
	must(t, r.Content, "Your daily verse is on", "**08:00** (Europe/London (UTC+1))", "Saheeh International", "Surah al-Kahf")
	if len(e.dc.posts["dm-u1"]) != 1 || !strings.Contains(e.dc.posts["dm-u1"][0].Embeds[0].Title, "daily verse is on") {
		t.Fatal("welcome DM not sent")
	}
	// change one option: the rest stay
	r = dv("on", opt("hour", 21.0))
	must(t, r.Content, "**21:00** (Europe/London")
	u, ok, _ := e.db.UserVerse("u1")
	if !ok || u.Hour != 21 || u.Timezone != "Europe/London" || !u.Kahf || u.DMChannelID != "dm-u1" {
		t.Errorf("saved %+v", u)
	}
	if len(e.dc.posts["dm-u1"]) != 1 {
		t.Error("the welcome comes once")
	}
	must(t, dv("test").Content, "Sent you today's verse")
	msg := e.dc.posts["dm-u1"][1]
	if !strings.Contains(msg.Embeds[0].Footer.Text, "/dailyverse off") || len(msg.Embeds) != 2 {
		t.Errorf("member's verse: footer %q, %d embeds (Friday: Kahf)", msg.Embeds[0].Footer.Text, len(msg.Embeds))
	}
	must(t, dv("off").Content, "stopped")
	if _, ok, _ := e.db.UserVerse("u1"); ok {
		t.Error("not deleted")
	}
	// closed DMs: nothing is saved
	e.dc.err = errors.New("HTTP 403 Forbidden, {\"code\": 50007}")
	if r := dv("on", opt("timezone", "Europe/London")); !strings.Contains(r.Content, "can't send you direct messages") {
		t.Errorf("closed DMs: %q", r.Content)
	}
	if _, ok, _ := e.db.UserVerse("u1"); ok {
		t.Error("saved although DMs are closed")
	}
}

func TestAutocomplete(t *testing.T) {
	e := newEnv(t)
	ac := func(name string, opts ...*discordgo.ApplicationCommandInteractionDataOption) []*discordgo.ApplicationCommandOptionChoice {
		in := command("", name, opts...)
		in.Type = discordgo.InteractionApplicationCommandAutocomplete
		return e.b.Autocomplete(context.Background(), in)
	}
	focus := func(o *discordgo.ApplicationCommandInteractionDataOption) *discordgo.ApplicationCommandInteractionDataOption {
		o.Focused = true
		return o
	}
	c := ac("surah", focus(opt("surah", "cave")))
	if len(c) != 1 || c[0].Value != "18" || !strings.Contains(c[0].Name, "Al-Kahf") {
		t.Errorf("surah: %v", c)
	}
	c = ac("dailyverse", subcmd("on", focus(opt("timezone", "karachi"))))
	if len(c) != 1 || c[0].Value != "Asia/Karachi" || c[0].Name != "Asia/Karachi (UTC+5)" {
		t.Errorf("timezone: %+v", c)
	}
	c = ac("dailyverse", subcmd("on", focus(opt("timezone", "new york"))))
	if len(c) != 1 || c[0].Value != "America/New_York" {
		t.Errorf("new york: %+v", c)
	}
	c = ac("quran", opt("reference", "1:1"), focus(opt("translation", "urdu")))
	if len(c) != 1 || c[0].Value != "ur.jalandhry" {
		t.Errorf("translation: %v", c)
	}
	c = ac("recite", opt("reference", "1:1"), focus(opt("reciter", "")))
	if len(c) != 2 || c[0].Value != DefaultReciter {
		t.Errorf("reciters: %v", c)
	}
}

func TestHelp(t *testing.T) {
	e := newEnv(t)
	r := e.run(t, command("", "help"))
	must(t, text(r), "/search", "/dailyverse on", "/settings daily-verse")
	if !r.Ephemeral {
		t.Error("help is private")
	}
}

func TestSenderStopsGoneChannels(t *testing.T) {
	s := &Sender{}
	gone := &discordgo.RESTError{Response: &http.Response{StatusCode: 404}, Message: &discordgo.APIErrorMessage{Code: 10003}}
	if err := s.classify("c", gone); !errors.Is(err, schedule.ErrGone) {
		t.Error("unknown channel must stop the channel")
	}
	denied := &discordgo.RESTError{Response: &http.Response{StatusCode: 403}, Message: &discordgo.APIErrorMessage{Code: 50007}}
	for i := 1; i < 5; i++ {
		if err := s.classify("d", denied); errors.Is(err, schedule.ErrGone) {
			t.Fatalf("refusal %d stopped the channel too soon", i)
		}
	}
	if err := s.classify("d", denied); !errors.Is(err, schedule.ErrGone) {
		t.Error("five refusals in a row must stop the channel")
	}
}

// Discord's limits on command definitions.
func TestCommandDefinitions(t *testing.T) {
	name := regexp.MustCompile(`^[-_a-z0-9]{1,32}$`)
	var check func(path string, opts []*discordgo.ApplicationCommandOption)
	check = func(path string, opts []*discordgo.ApplicationCommandOption) {
		if len(opts) > 25 {
			t.Errorf("%s: %d options", path, len(opts))
		}
		required := true
		for _, o := range opts {
			p := path + " " + o.Name
			if !name.MatchString(o.Name) {
				t.Errorf("%s: bad name", p)
			}
			if n := len([]rune(o.Description)); n < 1 || n > 100 {
				t.Errorf("%s: description is %d characters", p, n)
			}
			if o.Required && !required {
				t.Errorf("%s: a required option after an optional one", p)
			}
			required = o.Required
			for _, c := range o.Choices {
				if len([]rune(c.Name)) > 100 {
					t.Errorf("%s: choice %q too long", p, c.Name)
				}
			}
			check(p, o.Options)
		}
	}
	for _, c := range Commands() {
		if !name.MatchString(c.Name) || len(c.Description) > 100 || c.Description == "" {
			t.Errorf("command %s", c.Name)
		}
		check(c.Name, c.Options)
	}
}

func TestInteractionsEndpoint(t *testing.T) {
	e := newEnv(t)
	pub, priv, _ := ed25519.GenerateKey(nil)
	h := &Interactions{Bot: e.b, PublicKey: pub}
	srv := httptest.NewServer(h)
	defer srv.Close()
	post := func(body string, sign bool) (*http.Response, map[string]any) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL, bytes.NewBufferString(body))
		ts := "1700000000"
		sig := ed25519.Sign(priv, []byte(ts+body))
		if !sign {
			sig[0] ^= 0xff
		}
		req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(sig))
		req.Header.Set("X-Signature-Timestamp", ts)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		return resp, out
	}
	if resp, _ := post(`{"type":1}`, false); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("bad signature: %d", resp.StatusCode)
	}
	if _, out := post(`{"type":1}`, true); out["type"] != float64(1) {
		t.Errorf("ping: %v", out)
	}
	cmd := `{"type":2,"id":"1","application_id":"123","token":"t","locale":"en-US","user":{"id":"u"},
"data":{"id":"9","name":"quran","type":1,"options":[{"name":"reference","type":3,"value":"1:1"}]}}`
	_, out := post(cmd, true)
	if out["type"] != float64(4) {
		t.Fatalf("command answer type %v", out["type"])
	}
	// a slow answer is deferred, then edited in
	h.Wait = time.Nanosecond
	_, out = post(cmd, true)
	if out["type"] != float64(5) {
		t.Fatalf("slow answer type %v", out["type"])
	}
	// a slow pick from the search menu is a new message (5), not an update of the results (6)
	pick := `{"type":3,"id":"1","application_id":"123","token":"t","locale":"en-US","user":{"id":"u"},
"data":{"custom_id":"s|en.sahih","component_type":3,"values":["2:153"]}}`
	if _, out = post(pick, true); out["type"] != float64(5) {
		t.Errorf("search pick deferred as %v", out["type"])
	}
	next := `{"type":3,"id":"1","application_id":"123","token":"t","locale":"en-US","user":{"id":"u"},
"data":{"custom_id":"q|1|1|1|en.sahih|1|n","component_type":2}}`
	if _, out = post(next, true); out["type"] != float64(6) {
		t.Errorf("next button deferred as %v", out["type"])
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		e.dc.mu.Lock()
		n := len(e.dc.edits)
		e.dc.mu.Unlock()
		if n == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("deferred answers edited in: %d of 3", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestInviteURL(t *testing.T) {
	if u := InviteURL("1234567890"); u != "https://discord.com/oauth2/authorize?client_id=1234567890&scope=bot+applications.commands&permissions=52224" {
		t.Error(u)
	}
}

// withOpt adds an option to a command.
func withOpt(in *discordgo.Interaction, o *discordgo.ApplicationCommandInteractionDataOption) discordgo.ApplicationCommandInteractionData {
	d := in.ApplicationCommandData()
	d.Options = append(d.Options, o)
	return d
}
