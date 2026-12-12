package bot

import (
	"github.com/bwmarrin/discordgo"
)

func ptr[T any](v T) *T { return &v }

var (
	everywhere = &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild, discordgo.InteractionContextBotDM, discordgo.InteractionContextPrivateChannel}
	guildOnly  = &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild}
	anyInstall = &[]discordgo.ApplicationIntegrationType{discordgo.ApplicationIntegrationGuildInstall, discordgo.ApplicationIntegrationUserInstall}
	guildInst  = &[]discordgo.ApplicationIntegrationType{discordgo.ApplicationIntegrationGuildInstall}
)

func translationOpt(desc string) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "translation", Autocomplete: true, Description: desc}
}

const trHelp = "Translation (default: the server's, else your language's)"

func refOpt(desc string, max int) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "reference", Required: true, MaxLength: max, Description: desc}
}

func channelOpt(desc string, required bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionChannel, Name: "channel", Description: desc, Required: required,
		ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews}}
}

func hourOpt(desc string) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "hour", MinValue: ptr(0.0), MaxValue: 23, Description: desc}
}

func timezoneOpt(desc string, required bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "timezone", Autocomplete: true, Required: required,
		MaxLength: 64, Description: desc}
}

func boolOpt(name, desc string) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionBoolean, Name: name, Description: desc}
}

func sub(name, desc string, opts ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: desc, Options: opts}
}

func required(o *discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
	o.Required = true
	return o
}

// Commands is every slash command. They are registered in one bulk call at start-up (idempotent).
func Commands() []*discordgo.ApplicationCommand {
	manage := int64(discordgo.PermissionManageGuild)
	public := func(c *discordgo.ApplicationCommand) *discordgo.ApplicationCommand {
		c.Contexts, c.IntegrationTypes = everywhere, anyInstall
		return c
	}
	return []*discordgo.ApplicationCommand{
		public(&discordgo.ApplicationCommand{Name: "quran", Description: "Read an ayah or a few, in Arabic with a translation",
			Options: []*discordgo.ApplicationCommandOption{
				refOpt("surah:ayah, for example 2:255 or 2:255-257 (up to 10 ayahs)", 20),
				translationOpt(trHelp),
				boolOpt("arabic", "Show the Arabic text too (default yes)")}}),
		public(&discordgo.ApplicationCommand{Name: "surah", Description: "A surah: its meaning, length and opening ayahs",
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionString, Name: "surah", Required: true, Autocomplete: true, MaxLength: 40,
					Description: "A name or number: Al-Kahf, Yasin, 67"},
				translationOpt(trHelp)}}),
		public(&discordgo.ApplicationCommand{Name: "juz", Description: "Where a juz (one of the 30 parts) begins, to read on from",
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionInteger, Name: "number", Required: true, MinValue: ptr(1.0), MaxValue: 30, Description: "1 to 30"},
				translationOpt(trHelp)}}),
		public(&discordgo.ApplicationCommand{Name: "random", Description: "A random ayah",
			Options: []*discordgo.ApplicationCommandOption{translationOpt(trHelp)}}),
		public(&discordgo.ApplicationCommand{Name: "search", Description: "Find ayahs by words, in a translation or in Arabic",
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionString, Name: "words", Required: true, MinLength: ptr(2), MaxLength: 100,
					Description: "Words to find, such as \"patience\" or \"الصبر\""},
				translationOpt("The translation to search (Arabic words search the Arabic text)")}}),
		public(&discordgo.ApplicationCommand{Name: "tafsir", Description: "Tafsir (commentary) of an ayah, in Arabic",
			Options: []*discordgo.ApplicationCommandOption{
				refOpt("surah:ayah, for example 2:255", 10),
				{Type: discordgo.ApplicationCommandOptionString, Name: "tafsir", Description: "Which tafsir (default Al-Muyassar)", Choices: tafsirChoices()}}}),
		public(&discordgo.ApplicationCommand{Name: "recite", Description: "Listen to a recitation: ayahs as audio files, or a whole surah",
			Options: []*discordgo.ApplicationCommandOption{
				refOpt("2:255, 2:255-257 (up to 5 ayahs), or a surah number such as 67", 20),
				{Type: discordgo.ApplicationCommandOptionString, Name: "reciter", Autocomplete: true, Description: "Reciter (default: the server's, else Mishary Alafasy)"}}}),
		public(&discordgo.ApplicationCommand{Name: "dailyverse", Description: "Your own verse of the day, sent to you by direct message",
			Options: []*discordgo.ApplicationCommandOption{
				sub("on", "Get an ayah by direct message every day (run again to change any option)",
					timezoneOpt("Your time zone: type your city (needed the first time)", false),
					hourOpt("Hour of the day, your time (default 8)"),
					translationOpt("Translation (default: your language's)"),
					boolOpt("kahf", "On Fridays, also a reminder to read Surah al-Kahf")),
				sub("off", "Stop your daily verse"),
				sub("show", "Show your daily verse settings"),
				sub("test", "Send yourself today's verse now"),
			}}),
		public(&discordgo.ApplicationCommand{Name: "help", Description: "What the bot can do, and how to set it up"}),
		{Name: "settings", Description: "Set up the daily verse, translation, reciter and language for this server",
			DefaultMemberPermissions: &manage, Contexts: guildOnly, IntegrationTypes: guildInst,
			Options: []*discordgo.ApplicationCommandOption{
				sub("daily-verse", "Post an ayah every day in a channel",
					channelOpt("Where to post", true),
					timezoneOpt("The server's time zone: type a city (needed the first time)", false),
					hourOpt("Hour of the day, in the server's time zone (default 8)"),
					translationOpt("Translation (default: the server's)"),
					&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionRole, Name: "role", Description: "A role to mention (optional)"},
					boolOpt("kahf", "On Fridays, also a reminder to read Surah al-Kahf")),
				sub("daily-verse-off", "Stop the daily verse"),
				sub("timezone", "The server's time zone, for the daily verse", timezoneOpt("Type a city: London, Karachi, New York", true)),
				sub("translation", "The server's Quran translation", required(translationOpt("Translation"))),
				sub("reciter", "The server's reciter for /recite",
					&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "reciter", Required: true, Autocomplete: true, Description: "Reciter"}),
				sub("language", "The language of answers and daily verses in this server",
					&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "language", Required: true, Autocomplete: true,
						Description: "A language, or \"auto\" to answer each member in their own Discord language"}),
				sub("show", "Show this server's settings"),
				sub("test", "Post today's verse now, to check the bot may post in a channel", channelOpt("The channel", true)),
			}},
	}
}

func tafsirChoices() []*discordgo.ApplicationCommandOptionChoice {
	return []*discordgo.ApplicationCommandOptionChoice{
		{Name: "Al-Muyassar (King Fahd Complex)", Value: "ar.muyassar"},
		{Name: "Tafsir al-Jalalayn", Value: "ar.jalalayn"},
		{Name: "Tafsir al-Baghawi", Value: "ar.baghawi"},
	}
}
