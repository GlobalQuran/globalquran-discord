package fake

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/GlobalQuran/globalquran-discord/internal/quran"
)

// Quran stands in for the Global Quran client.
type Quran struct {
	mu        sync.Mutex
	Downloads []string
	Completes []string
}

// Surahs: real ayah counts for the surahs the tests use, 7 ayahs for the rest.
func (q *Quran) Surahs(context.Context) ([]quran.Surah, error) {
	counts := map[int]int{1: 7, 2: 286, 18: 110, 36: 83, 67: 30, 78: 40, 112: 4, 113: 5, 114: 6}
	names := map[int]string{1: "Al-Fatihah", 2: "Al-Baqarah", 18: "Al-Kahf", 36: "Ya-Sin", 67: "Al-Mulk", 78: "An-Naba", 91: "Ash-Shams",
		112: "Al-Ikhlas", 113: "Al-Falaq", 114: "An-Nas"}
	meanings := map[int]string{1: "The Opening", 2: "The Cow", 18: "The Cave", 36: "Ya Sin", 67: "The Sovereignty"}
	var out []quran.Surah
	start := 1
	for i := 1; i <= 114; i++ {
		n := counts[i]
		if n == 0 {
			n = 7
		}
		name := names[i]
		if name == "" {
			name = fmt.Sprintf("Surah %d", i)
		}
		out = append(out, quran.Surah{Number: i, NameEnglish: name, NameArabic: "سورة", Translation: meanings[i], Ayahs: n, StartAyah: start})
		start += n
	}
	return out, nil
}

func (q *Quran) Editions(context.Context) ([]quran.Edition, error) {
	return []quran.Edition{
		{ID: "quran-simple", Name: "Simple", EnglishName: "Simple", Language: "ar", Type: "quran"},
		{ID: "en.sahih", Name: "Saheeh International", EnglishName: "Saheeh International", Language: "en", Type: "translation"},
		{ID: "ur.jalandhry", Name: "جالندہری", EnglishName: "Fateh Muhammad Jalandhry", Language: "ur", Type: "translation"},
		{ID: "tr.diyanet", Name: "Diyanet", EnglishName: "Diyanet Isleri", Language: "tr", Type: "translation"},
		{ID: "ar.muyassar", Name: "الميسر", EnglishName: "King Fahad Quran Complex", Language: "ar", Type: "tafsir"},
	}, nil
}

func (q *Quran) Edition(ctx context.Context, id string) (quran.Edition, bool) {
	eds, _ := q.Editions(ctx)
	for _, e := range eds {
		if e.ID == id {
			return e, true
		}
	}
	return quran.Edition{ID: id}, false
}

func (q *Quran) Passage(_ context.Context, r quran.Ref, eds []string) ([]quran.Ayah, error) {
	var out []quran.Ayah
	for a := r.From; a <= r.To; a++ {
		ay := quran.Ayah{Surah: r.Surah, Number: a, Text: map[string]string{}}
		for _, e := range eds {
			if e == "en.bogus" {
				return nil, fmt.Errorf("no text came back for %s; check the translation", r)
			}
			ay.Text[e] = fmt.Sprintf("[%s %d:%d]", e, r.Surah, a)
			if strings.HasPrefix(e, "ar.") { // a long tafsir
				ay.Text[e] = strings.Repeat("تفسير ", 1200)
			}
		}
		out = append(out, ay)
	}
	return out, nil
}

func (q *Quran) Reciters(context.Context) ([]quran.Reciter, error) {
	return []quran.Reciter{
		{ID: "ar.alafasy", Name: "مشاري راشد العفاسي", Language: "ar", Media: []quran.Media{
			{Mode: "surahbysurah", Type: "mp3", Kbs: 128, Path: "ar.alafasy/mp3/128kbs-surah/"},
			{Mode: "versebyverse", Type: "mp3", Kbs: 128, Path: "ar.alafasy/mp3/128kbs/"},
		}},
		{ID: "ar.husary", Name: "محمود خليل الحصري", Language: "ar", Media: []quran.Media{
			{Mode: "versebyverse", Type: "mp3", Kbs: 64, Path: "ar.husary/mp3/64kbs/"},
		}},
	}, nil
}

func (q *Quran) Download(_ context.Context, u string, max int64) ([]byte, error) {
	q.mu.Lock()
	q.Downloads = append(q.Downloads, u)
	q.mu.Unlock()
	return []byte("ID3fake-mp3"), nil
}

// Complete: "verse N" for every ayah, with a few real ones to search. 2:153 is global ayah 160.
func (q *Quran) Complete(_ context.Context, ed string) ([]string, error) {
	q.mu.Lock()
	q.Completes = append(q.Completes, ed)
	q.mu.Unlock()
	t := make([]string, 6237)
	for i := 1; i <= 6236; i++ {
		t[i] = fmt.Sprintf("verse %d", i)
	}
	switch ed {
	case "quran-simple":
		t[160] = "يَا أَيُّهَا الَّذِينَ آمَنُوا اسْتَعِينُوا بِالصَّبْرِ وَالصَّلَاةِ"
	default:
		t[160] = "O you who have believed, seek help through patience and prayer. Indeed, Allah is with the patient."
		t[52] = "And seek help through patience and prayer; and indeed, it is difficult except for the humbly submissive."
		t[300] = "Prayer brings you peace, and patience is light."
	}
	return t, nil
}
