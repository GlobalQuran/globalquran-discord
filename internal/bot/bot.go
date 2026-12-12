// Package bot is the Discord side: slash commands, buttons, the interactions endpoint and the daily verse posts.
package bot

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/GlobalQuran/globalquran-discord/internal/quran"
	"github.com/GlobalQuran/globalquran-discord/internal/store"
)

// Quran is what the bot reads from Global Quran (quran.Client).
type Quran interface {
	Editions(ctx context.Context) ([]quran.Edition, error)
	Edition(ctx context.Context, id string) (quran.Edition, bool)
	Surahs(ctx context.Context) ([]quran.Surah, error)
	Passage(ctx context.Context, r quran.Ref, editions []string) ([]quran.Ayah, error)
	Complete(ctx context.Context, edition string) ([]string, error)
	Reciters(ctx context.Context) ([]quran.Reciter, error)
	Download(ctx context.Context, url string, max int64) ([]byte, error)
}

// Discord is the part of the REST API the bot uses (discordgo.Session).
type Discord interface {
	ChannelMessageSendComplex(channelID string, data *discordgo.MessageSend, options ...discordgo.RequestOption) (*discordgo.Message, error)
	InteractionResponseEdit(interaction *discordgo.Interaction, newresp *discordgo.WebhookEdit, options ...discordgo.RequestOption) (*discordgo.Message, error)
	UserChannelCreate(recipientID string, options ...discordgo.RequestOption) (*discordgo.Channel, error)
}

// Bot holds what the handlers need.
type Bot struct {
	Store   *store.Store
	Quran   Quran
	Discord Discord
	Log     *slog.Logger
	Now     func() time.Time
	Rand    func(n int) int // a random number in [0, n), for /random; nil: math/rand

	AppID      string // the Discord application id, for the invite link
	InviteURL  string
	SupportURL string
	// MaxUpload is the largest file attached to a message (Discord's limit for bots is 10 MiB).
	MaxUpload int64
}

func (b *Bot) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

func (b *Bot) log() *slog.Logger {
	if b.Log != nil {
		return b.Log
	}
	return slog.Default()
}

// Brand: the colours of globalquran.com.
const (
	Teal     = 0x0F3D3E // the deep teal of the GlobalQuran apps
	Gold     = 0xA58A3A // the reader's gold (--gold)
	IconURL  = "https://globalquran.com/img/icons/icon-512.png"
	SiteURL  = "https://globalquran.com"
	SiteName = "globalquran.com"
)

// InviteURL is the one-click link that adds the bot to a server: the bot and slash-command scopes, and only the
// permissions it uses: View Channel, Send Messages, Embed Links, Attach Files (recitations). A daily verse's role
// is mentioned when the role allows anyone to mention it; the bot does not ask for Mention Everyone.
func InviteURL(appID string) string {
	const perms = 1024 + 2048 + 16384 + 32768
	return "https://discord.com/oauth2/authorize?client_id=" + appID + "&scope=bot+applications.commands&permissions=" + strconv.Itoa(perms)
}
