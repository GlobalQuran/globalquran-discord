// Package store keeps each server's settings, the daily verses servers and members asked for, and the record of
// what was posted, in one SQLite file (WAL mode, safe for the two containers that run side by side for a few
// seconds during a deploy).
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Guild is one server's settings. Empty fields mean the default: each member's Discord language, the usual
// translation for the language, Mishary Alafasy, UTC.
type Guild struct {
	ID          string
	Lang        string // one of i18n's codes; empty: each member's Discord language
	Translation string // Global Quran edition id; empty: by language
	Reciter     string // Global Quran reciter id; empty: the default
	Timezone    string // IANA name, for the daily verse; empty: UTC
}

// Verse posts one ayah a day in a channel at an hour of the server's time zone.
type Verse struct {
	GuildID     string
	ChannelID   string
	Hour        int
	Translation string // empty: the server's
	RoleID      string // mentioned with each post; empty: none
	Kahf        bool   // on Fridays, also a reminder to read Surah al-Kahf
}

// UserVerse is a member's own daily verse, sent as a direct message wherever they are on Discord.
type UserVerse struct {
	UserID      string
	DMChannelID string
	Hour        int
	Timezone    string
	Translation string
	Lang        string
	Kahf        bool
}

type Store struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS guilds (
  guild_id TEXT PRIMARY KEY, lang TEXT NOT NULL DEFAULT '', translation TEXT NOT NULL DEFAULT '',
  reciter TEXT NOT NULL DEFAULT '', timezone TEXT NOT NULL DEFAULT '', updated_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS verses (
  guild_id TEXT PRIMARY KEY, channel_id TEXT NOT NULL, hour INTEGER NOT NULL, translation TEXT NOT NULL DEFAULT '',
  role_id TEXT NOT NULL DEFAULT '', kahf INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS user_verses (
  user_id TEXT PRIMARY KEY, dm_channel_id TEXT NOT NULL, hour INTEGER NOT NULL, timezone TEXT NOT NULL,
  translation TEXT NOT NULL DEFAULT '', lang TEXT NOT NULL DEFAULT '', kahf INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS sent (id TEXT PRIMARY KEY, at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS sent_at ON sent (at);
CREATE TABLE IF NOT EXISTS meta (k TEXT PRIMARY KEY, v INTEGER NOT NULL);
INSERT OR IGNORE INTO meta (k, v) VALUES ('config_version', 0);
`

// Open opens (and creates) the database. path ":memory:" is for tests.
func Open(path string) (*Store, error) {
	dsn := path
	if path != ":memory:" {
		dsn = "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if path == ":memory:" {
		db.SetMaxOpenConns(1) // one connection, or each would get its own empty database
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("database schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Ping() error { return s.db.Ping() }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// write runs f in a transaction and marks that settings changed, so every running scheduler plans again.
func (s *Store) write(f func(tx *sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`UPDATE meta SET v = v + 1 WHERE k = 'config_version'`); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ConfigVersion changes whenever any settings change.
func (s *Store) ConfigVersion() (int64, error) {
	var v int64
	err := s.db.QueryRow(`SELECT v FROM meta WHERE k = 'config_version'`).Scan(&v)
	return v, err
}

// ---------- guilds ----------

const guildCols = `guild_id, lang, translation, reciter, timezone`

func scanGuild(sc interface{ Scan(...any) error }) (Guild, error) {
	var g Guild
	err := sc.Scan(&g.ID, &g.Lang, &g.Translation, &g.Reciter, &g.Timezone)
	return g, err
}

// Guild returns a server's settings; a server never set up gets the zero settings with its ID.
func (s *Store) Guild(id string) (Guild, error) {
	g, err := scanGuild(s.db.QueryRow(`SELECT `+guildCols+` FROM guilds WHERE guild_id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Guild{ID: id}, nil
	}
	return g, err
}

func (s *Store) SaveGuild(g Guild) error {
	return s.write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO guilds (`+guildCols+`, updated_at) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (guild_id) DO UPDATE SET lang = excluded.lang, translation = excluded.translation, reciter = excluded.reciter,
 timezone = excluded.timezone, updated_at = excluded.updated_at`,
			g.ID, g.Lang, g.Translation, g.Reciter, g.Timezone, time.Now().Unix())
		return err
	})
}

// Guilds returns every server that has settings.
func (s *Store) Guilds() (map[string]Guild, error) {
	rows, err := s.db.Query(`SELECT ` + guildCols + ` FROM guilds`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Guild{}
	for rows.Next() {
		g, err := scanGuild(rows)
		if err != nil {
			return nil, err
		}
		out[g.ID] = g
	}
	return out, rows.Err()
}

// DeleteGuild forgets everything about a server (it removed the bot).
func (s *Store) DeleteGuild(id string) error {
	return s.write(func(tx *sql.Tx) error {
		for _, t := range []string{"guilds", "verses"} {
			if _, err := tx.Exec(`DELETE FROM `+t+` WHERE guild_id = ?`, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteChannel stops everything posted in a channel the bot can no longer use (a server channel or a DM).
func (s *Store) DeleteChannel(channelID string) error {
	return s.write(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM verses WHERE channel_id = ?`, channelID); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM user_verses WHERE dm_channel_id = ?`, channelID)
		return err
	})
}

// ---------- servers' daily verse ----------

const verseCols = `guild_id, channel_id, hour, translation, role_id, kahf`

func scanVerse(sc interface{ Scan(...any) error }) (Verse, error) {
	var v Verse
	var kahf int
	err := sc.Scan(&v.GuildID, &v.ChannelID, &v.Hour, &v.Translation, &v.RoleID, &kahf)
	v.Kahf = kahf == 1
	return v, err
}

func (s *Store) PutVerse(v Verse) error {
	return s.write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT OR REPLACE INTO verses (`+verseCols+`) VALUES (?, ?, ?, ?, ?, ?)`,
			v.GuildID, v.ChannelID, v.Hour, v.Translation, v.RoleID, b2i(v.Kahf))
		return err
	})
}

func (s *Store) DeleteVerse(guildID string) (bool, error) {
	var n int64
	err := s.write(func(tx *sql.Tx) error {
		res, err := tx.Exec(`DELETE FROM verses WHERE guild_id = ?`, guildID)
		if err == nil {
			n, _ = res.RowsAffected()
		}
		return err
	})
	return n > 0, err
}

// Verse returns a server's daily verse setting.
func (s *Store) Verse(guildID string) (Verse, bool, error) {
	v, err := scanVerse(s.db.QueryRow(`SELECT `+verseCols+` FROM verses WHERE guild_id = ?`, guildID))
	if errors.Is(err, sql.ErrNoRows) {
		return Verse{}, false, nil
	}
	return v, err == nil, err
}

// Verses returns every server's daily verse.
func (s *Store) Verses() ([]Verse, error) {
	rows, err := s.db.Query(`SELECT ` + verseCols + ` FROM verses ORDER BY guild_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Verse
	for rows.Next() {
		v, err := scanVerse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---------- members' daily verse ----------

const userVerseCols = `user_id, dm_channel_id, hour, timezone, translation, lang, kahf`

func scanUserVerse(sc interface{ Scan(...any) error }) (UserVerse, error) {
	var u UserVerse
	var kahf int
	err := sc.Scan(&u.UserID, &u.DMChannelID, &u.Hour, &u.Timezone, &u.Translation, &u.Lang, &kahf)
	u.Kahf = kahf == 1
	return u, err
}

func (s *Store) PutUserVerse(u UserVerse) error {
	return s.write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT OR REPLACE INTO user_verses (`+userVerseCols+`) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			u.UserID, u.DMChannelID, u.Hour, u.Timezone, u.Translation, u.Lang, b2i(u.Kahf))
		return err
	})
}

func (s *Store) UserVerse(userID string) (UserVerse, bool, error) {
	u, err := scanUserVerse(s.db.QueryRow(`SELECT `+userVerseCols+` FROM user_verses WHERE user_id = ?`, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return UserVerse{}, false, nil
	}
	return u, err == nil, err
}

// UserVerses returns every member's subscription.
func (s *Store) UserVerses() ([]UserVerse, error) {
	rows, err := s.db.Query(`SELECT ` + userVerseCols + ` FROM user_verses ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserVerse
	for rows.Next() {
		u, err := scanUserVerse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) DeleteUserVerse(userID string) (bool, error) {
	var n int64
	err := s.write(func(tx *sql.Tx) error {
		res, err := tx.Exec(`DELETE FROM user_verses WHERE user_id = ?`, userID)
		if err == nil {
			n, _ = res.RowsAffected()
		}
		return err
	})
	return n > 0, err
}

// ---------- what was posted ----------

// MarkSent records an event as posted. It returns false when it was already recorded, by this process or by
// another one sharing the database, so nothing is posted twice.
func (s *Store) MarkSent(id string, at time.Time) (bool, error) {
	res, err := s.db.Exec(`INSERT OR IGNORE INTO sent (id, at) VALUES (?, ?)`, id, at.Unix())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// PruneSent forgets events older than t.
func (s *Store) PruneSent(t time.Time) error {
	_, err := s.db.Exec(`DELETE FROM sent WHERE at < ?`, t.Unix())
	return err
}

// Stats counts what is set up, for the health page and logs.
func (s *Store) Stats() (map[string]int, error) {
	out := map[string]int{}
	for _, t := range []string{"guilds", "verses", "user_verses"} {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM ` + t).Scan(&n); err != nil {
			return nil, err
		}
		out[strings.TrimSuffix(t, "s")] = n
	}
	return out, nil
}
