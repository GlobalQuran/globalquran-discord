//go:build live

// Run against the real Global Quran API: go test -tags live ./internal/bot/ (GLOBALQURAN_API_KEY optional).
package bot

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GlobalQuran/globalquran-discord/internal/quran"
	"github.com/GlobalQuran/globalquran-discord/internal/store"
)

func TestLive(t *testing.T) {
	db, _ := store.Open(":memory:")
	q := quran.NewClient("https://api.globalquran.com", os.Getenv("GLOBALQURAN_API_KEY"), "globalquran-discord/test")
	e := &env{b: &Bot{Store: db, Quran: q, Discord: &fakeDiscord{}, Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, dc: &fakeDiscord{}, db: db}
	for _, c := range []struct {
		name string
		opts []any
		want []string
	}{
		{"surah", []any{"surah", "kahf"}, []string{"18. Al-Kahf", "Ayahs: 110", "Juz: 15–16"}},
		{"surah", []any{"surah", "Yasin"}, []string{"36:1-5"}},
		{"juz", []any{"number", 30.0}, []string{"Juz 30 · 78:1 to 114:6"}},
		{"search", []any{"words", "seek help through patience"}, []string{"**2:45**", "**2:153**"}},
		{"search", []any{"words", "بالصبر والصلاة"}, []string{"**2:45**", "**2:153**"}},
		{"search", []any{"words", "sabr", "translation", "ur.jalandhry"}, []string{"“sabr”"}},
		{"quran", []any{"reference", "2:255", "translation", "tr.diyanet"}, []string{"Al-Baqarah 2:255"}},
	} {
		in := command("", c.name)
		for i := 0; i < len(c.opts); i += 2 {
			in.Data = withOpt(in, opt(c.opts[i].(string), c.opts[i+1]))
		}
		r := e.run(t, in)
		s := text(r)
		for _, w := range c.want {
			if !strings.Contains(s, w) {
				t.Errorf("%s %v: missing %q in\n%s", c.name, c.opts, w, s)
			}
		}
	}
}

// The juz table matches the API's /juz endpoint: each juz's first ayah.
func TestLiveJuzStarts(t *testing.T) {
	for n := 1; n <= 30; n++ {
		resp, err := http.Get(fmt.Sprintf("https://api.globalquran.com/v1/juz/%d/quran-simple", n))
		if err != nil {
			t.Fatal(err)
		}
		var env struct {
			Quran map[string]map[string]struct{ Surah, Ayah int } `json:"quran"`
		}
		json.NewDecoder(resp.Body).Decode(&env)
		resp.Body.Close()
		first := [2]int{999, 999}
		for _, v := range env.Quran["quran-simple"] {
			if v.Surah < first[0] || v.Surah == first[0] && v.Ayah < first[1] {
				first = [2]int{v.Surah, v.Ayah}
			}
		}
		if first != quran.JuzStarts[n-1] {
			t.Errorf("juz %d starts at %v on the API, %v in the table", n, first, quran.JuzStarts[n-1])
		}
	}
}
