# Privacy policy: GlobalQuran for Discord

Last updated 12 December 2026.

GlobalQuran for Discord (the "bot") is run by Global Quran (globalquran.com). This page says what it keeps and why.

## What it keeps

- **Server settings** chosen with `/settings`: the server id, its time zone, language, translation and reciter, and the
  daily verse channel, hour, role and Friday reminder.
- **Your daily verse**, if you turn it on with `/dailyverse`: your Discord user id, the id of your direct message channel
  with the bot, and the hour, time zone, translation and language you chose.
- **A record of what was posted**: an id made of the channel or user id and the date, kept for 72 hours so nothing is
  posted twice.

That is all. The bot does not read messages (it has no message content intent), does not keep member lists, and does not
keep the commands you type. Search words and references are sent to the Global Quran API to answer you and are not
stored by the bot.

## Who sees it

Nobody else. The data stays in the bot's database on Global Quran's server. Commands are answered with the Global Quran
API (api.globalquran.com), which receives the passage or search asked for, never who asked. Audio files come from
audio.globalquran.com.

## Removing it

- `/dailyverse off` deletes your daily verse settings at once.
- `/settings daily-verse-off` deletes a server's daily verse; removing the bot from a server deletes all that server's
  settings.
- If the bot can no longer reach a channel or your DMs, it deletes that subscription.

## Contact

Questions: info@globalquran.com, or an issue at github.com/GlobalQuran/globalquran-discord.
