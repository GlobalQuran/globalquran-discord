package quran

import (
	"testing"
	"time"
)

func surahs() []Surah {
	// the real ayah counts
	counts := []int{7, 286, 200, 176, 120, 165, 206, 75, 129, 109, 123, 111, 43, 52, 99, 128, 111, 110, 98, 135, 112, 78, 118, 64, 77, 227, 93, 88, 69, 60, 34, 30, 73, 54, 45, 83, 182, 88, 75, 85, 54, 53, 89, 59, 37, 35, 38, 29, 18, 45, 60, 49, 62, 55, 78, 96, 29, 22, 24, 13, 14, 11, 11, 18, 12, 12, 30, 52, 52, 44, 28, 28, 20, 56, 40, 31, 50, 40, 46, 42, 29, 19, 36, 25, 22, 17, 19, 26, 30, 20, 15, 21, 11, 8, 8, 19, 5, 8, 8, 11, 11, 8, 3, 9, 5, 4, 7, 3, 6, 3, 5, 4, 5, 6}
	var out []Surah
	start := 1
	for i, n := range counts {
		out = append(out, Surah{Number: i + 1, Ayahs: n, StartAyah: start})
		start += n
	}
	return out
}

func TestParseRef(t *testing.T) {
	s := surahs()
	if s[113].StartAyah+s[113].Ayahs-1 != 6236 {
		t.Fatal("ayah counts do not add up to 6236")
	}
	for in, want := range map[string]string{"2:255": "2:255", " 2 : 255 - 257 ": "2:255-257", "18.10": "18:10", "2 255": "2:255",
		"1:5-20": "1:5-7", "2:1-50": "2:1-10"} {
		r, err := ParseRef(in, s)
		if err != nil || r.String() != want {
			t.Errorf("%q → %v %v, want %s", in, r, err, want)
		}
	}
	for _, bad := range []string{"", "2", "0:1", "115:1", "2:0", "2:287", "2:10-5", "a:b"} {
		if _, err := ParseRef(bad, s); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// Every ayah comes up once before any repeats.
func TestDailyRefCoversEveryAyah(t *testing.T) {
	s := surahs()
	seen := map[string]bool{}
	d := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 6236; i++ {
		r := DailyRef(d.AddDate(0, 0, i), s)
		if seen[r.String()] {
			t.Fatalf("day %d repeats %s", i, r)
		}
		seen[r.String()] = true
	}
	// the same day gives the same ayah in every zone's midnight
	a := DailyRef(time.Date(2027, 3, 1, 0, 0, 0, 0, time.FixedZone("x", 13*3600)), s)
	b := DailyRef(time.Date(2027, 3, 1, 23, 0, 0, 0, time.FixedZone("y", -10*3600)), s)
	if a != b {
		t.Errorf("same local date gave %s and %s", a, b)
	}
}

func TestAudioURL(t *testing.T) {
	s := surahs()
	r := Reciter{ID: "ar.x", Media: []Media{
		{Mode: "versebyverse", Type: "mp3", Kbs: 192, Path: "x/192/"},
		{Mode: "versebyverse", Type: "mp3", Kbs: 64, Path: "x/64/"},
		{Mode: "versebyverse", Type: "mp3", Kbs: 128, Path: "x/128/"},
		{Mode: "versebyverse", Type: "ogg", Kbs: 128, Path: "x/ogg/"},
	}}
	u, err := AudioURL(r, s[1], 255)
	if err != nil || u != AudioBase+"x/128/262.mp3" {
		t.Errorf("%s %v", u, err)
	}
	if _, err := AudioURL(r, s[66], 0); err == nil {
		t.Error("no surah recording, yet a link")
	}
	r.Media = []Media{{Mode: "surahbysurah", Type: "mp3", Kbs: 192, Path: "x/s/"}}
	if u, _ := AudioURL(r, s[66], 0); u != AudioBase+"x/s/67.mp3" {
		t.Error(u)
	}
}

func TestTranslationFor(t *testing.T) {
	if TranslationFor("", "ur") != "ur.jalandhry" || TranslationFor("en.asad", "ur") != "en.asad" || TranslationFor("", "xx") != "en.sahih" {
		t.Error("translation defaults")
	}
}

func TestJuz(t *testing.T) {
	s := surahs()
	for _, c := range []struct{ surah, ayah, juz int }{{1, 1, 1}, {2, 141, 1}, {2, 142, 2}, {2, 286, 3}, {18, 74, 15}, {18, 75, 16},
		{67, 1, 29}, {66, 12, 28}, {78, 1, 30}, {114, 6, 30}} {
		if j := JuzOf(c.surah, c.ayah); j != c.juz {
			t.Errorf("%d:%d is in juz %d, not %d", c.surah, c.ayah, c.juz, j)
		}
	}
	for i, st := range JuzStarts {
		if st[1] < 1 || st[1] > s[st[0]-1].Ayahs {
			t.Errorf("juz %d starts at %d:%d, outside the surah", i+1, st[0], st[1])
		}
		if i > 0 && (st[0] < JuzStarts[i-1][0] || st[0] == JuzStarts[i-1][0] && st[1] <= JuzStarts[i-1][1]) {
			t.Errorf("juz %d does not come after juz %d", i+1, i)
		}
	}
}

func TestRefAt(t *testing.T) {
	s := surahs()
	for n, want := range map[int]string{1: "1:1", 7: "1:7", 8: "2:1", 262: "2:255", 6236: "114:6"} {
		if r := RefAt(n, s); r.String() != want {
			t.Errorf("ayah %d is %s, want %s", n, r, want)
		}
	}
}

func TestFindSurah(t *testing.T) {
	s := surahs()
	names := map[int][2]string{2: {"Al-Baqarah", "The Cow"}, 18: {"Al-Kahf", "The Cave"}, 36: {"Ya-Sin", "Ya Sin"}, 91: {"Ash-Shams", "The Sun"},
		114: {"An-Nas", "Mankind"}}
	for n, v := range names {
		s[n-1].NameEnglish, s[n-1].Translation = v[0], v[1]
	}
	for q, want := range map[string]int{"2": 2, "al-baqarah": 2, "Baqara": 2, "the cow": 2, "kahf": 18, "Al Kahf": 18, "yasin": 36,
		"shams": 91, "ash-shams": 91, "nas": 114, "115": 0, "0": 0, "": 0} {
		got, ok := FindSurah(q, s)
		if want == 0 {
			if ok {
				t.Errorf("%q matched %d", q, got.Number)
			}
			continue
		}
		if !ok || got.Number != want {
			t.Errorf("%q → %d %v, want %d", q, got.Number, ok, want)
		}
	}
}

func TestSearch(t *testing.T) {
	text := make([]string, 6237)
	text[1] = "In the name of Allah, the Entirely Merciful, the Especially Merciful."
	text[52] = "And seek help through patience and prayer."
	text[160] = "O you who have believed, seek help through patience and prayer."
	text[300] = "Prayer brings peace, and patience is light."
	hits, total := Search(text, "Patience  and prayer", 10)
	if total != 3 || hits[0].N != 52 || hits[1].N != 160 || hits[2].N != 300 {
		t.Errorf("phrase first, then scattered words in Quran order: %v (%d)", hits, total)
	}
	if _, total := Search(text, "patience mercy", 10); total != 0 {
		t.Error("every word must be in the ayah")
	}
	if hits, total := Search(text, "merciful", 1); total != 1 || len(hits) != 1 {
		t.Errorf("max: %v %d", hits, total)
	}
	ar := make([]string, 6237)
	ar[160] = "يَا أَيُّهَا الَّذِينَ آمَنُوا اسْتَعِينُوا بِالصَّبْرِ وَالصَّلَاةِ"
	if hits, _ := Search(ar, "بالصبر", 10); len(hits) != 1 || hits[0].N != 160 {
		t.Errorf("Arabic without vowel marks must match: %v", hits)
	}
	if hits, _ := Search(ar, "امنوا", 10); len(hits) != 1 {
		t.Error("alif forms must match")
	}
	if !IsArabic("الصبر") || IsArabic("patience") {
		t.Error("IsArabic")
	}
}
