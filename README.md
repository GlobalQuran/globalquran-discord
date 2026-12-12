# GlobalQuran for Discord

**The Quran in Discord: any ayah in Arabic with 100+ translations, search, tafsir, recitations, and a verse every day.**
Free, open source, no votes, no paywall. From [globalquran.com](https://globalquran.com).

[**Add to your server**](https://discord.com/oauth2/authorize?client_id=1581108170540060734&scope=bot+applications.commands&permissions=52224) · [globalquran.com](https://globalquran.com)

> The live bot also redirects `https://discord.globalquran.com/invite` to this link. It can also be added to your own
> Discord account, so the commands work in any server and in DMs.

## Commands

| | Command | What it does |
|---|---|---|
| 📖 | `/quran 2:255` `[translation] [arabic]` | Up to 10 ayahs in Arabic with a translation. ◀ ▶ read on, across surahs. |
| 📜 | `/surah Al-Kahf` | A surah by name or number: its meaning, number of ayahs, the juz it is in, and its opening ayahs to read on from. A button plays the whole surah. |
| 🧩 | `/juz 30` | Where a juz begins and ends, with its first ayahs. |
| 🎲 | `/random` | A random ayah. |
| 🔎 | `/search patience` `[translation]` | Ayahs holding every word, in any translation; Arabic words search the Arabic text (vowel marks ignored). The whole phrase comes first. A menu opens any result. |
| 📚 | `/tafsir 2:255` `[tafsir]` | Al-Muyassar, al-Jalalayn or al-Baghawi (Arabic). |
| 🔊 | `/recite 2:255-257` `[reciter]` | Up to 5 ayahs as audio files that play in Discord on every device; `/recite 67` links the whole surah. Any reciter Global Quran has. |
| 🌅 | `/dailyverse on timezone:London` `[hour] [translation] [kahf]` | **Your own verse of the day**, by direct message, wherever you are on Discord. On Fridays it can add a reminder to read Surah al-Kahf. `test`, `show`, `off`. |
| ❔ | `/help` | What the bot can do. |

Server setup (needs Manage Server):

| Command | What it does |
|---|---|
| `/settings daily-verse channel:#quran timezone:London [hour] [translation] [role] [kahf]` | Posts the day's ayah in a channel at that hour, in the server's time zone, with an optional role mention and the Friday al-Kahf reminder. |
| `/settings daily-verse-off` | Stops it. |
| `/settings timezone`, `translation`, `reciter`, `language` | The server's defaults. Translation and language default to each member's Discord language. |
| `/settings show` · `/settings test #channel` | What is set up; post today's verse now to check the bot may post there. |

Every server and member gets the same ayah on the same date (the same as the MuslimSalat bot's verse of the day), so
the bot makes one API call a day for it, whatever the number of servers. The order is a fixed shuffle of all 6,236
ayahs, so no ayah repeats within a cycle.

## Other Quran bots, and what this one adds

Researched in December 2026 on top.gg and GitHub.

| Bot | What it has | What it lacks |
|---|---|---|
| [IslamBot](https://github.com/galacticwarrior9/IslamBot) (~31,700 servers) | 100+ translations, many tafsirs, mushaf pages | No daily ayah (asked for since 2021), no next-ayah buttons, no audio files, English only |
| [Daily Quran](https://top.gg/bot/1426967221938290948) | Verses posted at an interval, 30+ languages | No lookup, search or tafsir |
| [Fajr](https://top.gg/bot/1525499215927709796) | Daily ayah, lookup with mushaf images, voice recitation | DM subscriptions limited for members who do not vote |
| [Quran (4i8)](https://github.com/4i8/QuranBot), Quran Bot +, Iqra | Voice-channel recitation | Little or no reading, no search |
| [kaabot](https://github.com/loukamb/kaabot), [ibnaleem/quran-bot](https://github.com/ibnaleem/quran-bot) | Verse lookup, commentary | Self-hosted projects, no daily verse |

What GlobalQuran adds:

1. **Search in any translation and in Arabic**, with the phrase first and a menu to open a result. Few bots search at all.
2. **A personal daily verse by DM** in your own time zone, free for everyone, plus the server's channel post with a role
   and a Friday al-Kahf reminder.
3. **Recitations that play on phones.** Discord now requires end-to-end encrypted voice (DAVE, since March 2026), which
   no Go library supports, and many voice bots broke. Audio files play in the chat on every device instead.
4. **Reading flows:** ◀ ▶ across surahs, `/surah` by name ("kahf", "the cave", "yasin"), `/juz`, `/random`.
5. **Works everywhere:** HTTP interactions (no sharding for commands), installable on a server or on your account.

## How it works

```
Discord ──HTTPS──▶ discord.globalquran.com/interactions ──▶ command handlers ──▶ cache ──▶ api.globalquran.com
scheduler (one container at a time) ──▶ today's verse (cached) ──▶ Discord REST: post in channels and DMs
```

- **Commands** arrive on the Interactions Endpoint (Ed25519-verified). An answer that takes longer than about two
  seconds is deferred and edited in. The gateway (Guilds intent only) shows the bot online and tells it when it is
  removed from a server, so that server's settings are forgotten.
- **Global Quran API** with the bot's own key (`gq_gqdiscord_…`). Lists are cached for a day and text for a week. For
  search, the whole text of an edition is loaded once (about 1 MB) and kept for the eight editions searched most
  recently, so a search makes no API call once its edition is loaded.
- **Daily verses** are planned 26 hours ahead from the settings, in each server's or member's time zone (the hour stays
  the same on the clock when summer time starts or ends). The plan is rebuilt every hour and whenever settings change.
  Each post has a stable ID (`channel:date:verse`) recorded in SQLite **before** it is sent, so a restart, a replan or two
  containers overlapping during a deploy never post it twice. Posts go through a 40 per second limiter. A deleted channel
  stops its verse at once, and closed DMs or missing permissions stop it after five refusals in a row.
- Only the process holding `DATA_DIR/leader.lock` posts and keeps the gateway open, so a deploy has no gap and no
  double posts.

## Data

It keeps each server's settings and daily verse channel, members' `/dailyverse` settings (hour, time zone, translation,
language and the DM channel id) and a 72-hour record of what was posted. It keeps no messages and no member lists, and
has no message content intent. See [PRIVACY.md](PRIVACY.md) and [TERMS.md](TERMS.md).

## Run it

| Variable | |
|---|---|
| `DISCORD_TOKEN`, `DISCORD_APP_ID`, `DISCORD_PUBLIC_KEY` | From the Discord developer portal |
| `GLOBALQURAN_API_KEY` | The bot's Global Quran key (`gq_gqdiscord_…`, migration `000051_globalquran_discord_key`) |
| `GLOBALQURAN_API_URL` | Default `https://api.globalquran.com` |
| `DATA_DIR`, `PORT` | Default `/data`, `8080` |
| `SUPPORT_URL` | Optional: a support server invite, shown in `/help` |
| `TEST_GUILD_ID` | Optional: commands are also registered in this server, where they appear at once |
| `REGISTER_COMMANDS`, `GATEWAY`, `POSTS` | `0` turns each off (the deploy's trial container uses all three) |

```sh
go test -race ./...                         # unit tests, including the scheduling
go test -tags live -run Live ./internal/bot/  # against the real API (also checks the juz table)
docker build -t globalquran-discord .
```

## Deploy

CI (`.github/workflows/ci.yml`) tests every push and builds `ghcr.io/globalquran/globalquran-discord:<sha>` on `main`.
Deploying is manual: Actions › **deploy** › Run workflow (secrets in the `production` environment), or on the server:

```sh
set -a; . /root/.config/globalquran-discord.env; set +a
bash deploy/deploy.sh ghcr.io/globalquran/globalquran-discord:<sha>
```

`deploy/deploy.sh`:

1. Checks the key's prefix.
2. Starts a trial container (health only) and stops if it is not healthy.
3. Starts the new container on `discord.globalquran.com` with the `globalquran-discord-data` volume.
4. Stops the old one once the new one is healthy.
5. Confirms the new one has taken over the daily verses.

`deploy.sh - off` removes the containers and keeps the volume.

## License

Apache 2.0. Quran text, translations, tafsir and recitations come from [Global Quran](https://globalquran.com) and their
sources, credited in each answer.
