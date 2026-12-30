package pipeline

import (
	"strings"
	"testing"

	"github.com/ezaz-ahmed/anime-harness/internal/ja"
)

func LoadToolsForTest(t *testing.T) Tools {
	tools, err := LoadTools("../../data/dict")
	if err != nil {
		t.Skip("dictionary files not downloaded:", err)
	}
	return tools
}

func TestCandidates(t *testing.T) {
	tools := LoadToolsForTest(t)
	line := func(ja string, conf float64) Line {
		l := Line{Ja: ja, Confidence: conf}
		l.Start, l.End = 10, 13
		for _, r := range tight(ja) {
			l.Chars = append(l.Chars, Char{Word: string(r), Score: 0.9})
		}
		return l
	}
	got := tools.Candidates([]Line{line("それは きっと人間に違いない", 0.88)})
	if len(got) == 0 || got[0].Head != "きっと" || got[0].Entries[0].ID != 1003430 {
		t.Fatalf("got %+v", got)
	}
	if got := tools.Candidates([]Line{line("それはきっと人間に違いない", 0.5)}); len(got) != 0 {
		t.Error("an unclear line must be refused")
	}
	if got := tools.Candidates([]Line{line("それはきっとSatisfyに違いない", 0.95)}); len(got) != 0 {
		t.Error("a line with a misheard name must be refused")
	}
	if p := pieces([]ja.Word{{Surface: "俺", Pos: "名詞"}, {Surface: "を", Pos: "助詞"}, {Surface: "見る", Pos: "動詞"}}); len(p) != 2 {
		t.Errorf("pieces %q", p)
	}
}

func TestSceneNeverCutsSpeech(t *testing.T) {
	mk := func(s, e float64) Line { l := Line{}; l.Start, l.End = s, e; return l }
	for name, c := range map[string]struct {
		next []Line
		end  float64
	}{
		"nobody speaks":     {nil, 13.5},
		"short line":        {[]Line{mk(12, 14)}, 14},
		"long line":         {[]Line{mk(12, 19)}, 11.95},
		"two lines in turn": {[]Line{mk(12, 13), mk(13.4, 20)}, 13.35},
	} {
		start, end := scene(append([]Line{mk(8, 11)}, c.next...), 0)
		if start != 7.9 || end < c.end-0.001 || end > c.end+0.001 {
			t.Errorf("%s: %v-%v, want end %v", name, start, end, c.end)
		}
	}
}

func TestSpokenMeaning(t *testing.T) {
	for in, want := range map[string]string{
		"(finger) ring": "ring", "to join (a club, company, etc.), to enter": "to join", "strong, potent": "strong",
	} {
		if got := (Lesson{Meaning: in}).spokenMeaning(); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
}

func TestConfirmed(t *testing.T) {
	s := ja.Sense{Gloss: []string{"surely", "almost certainly"}}
	if !confirmed(s, "it will most certainly be a human.") || confirmed(s, "It's this ring.") {
		t.Error("the subtitle must hold the meaning")
	}
}

func TestMeaningUsedInTheSceneComesFirst(t *testing.T) {
	s := ja.Sense{Gloss: []string{"to memorize", "to memorise", "to learn by heart", "to remember"}}
	if got := meaningFor(s, "You don't remember me?"); got != "to remember, to memorize, to memorise" {
		t.Error(got)
	}
}

func TestTexts(t *testing.T) {
	short := Lesson{English: "I refuse to lose!", Romaji: "makeru", Meaning: "to lose, to be defeated"}
	long := Lesson{English: "That was a very long line that nobody can read.", Romaji: "x", Meaning: "to pay (money), y"}
	if writeTexts(&short, 0) != nil || short.Hook != "No English! Say “to lose” in Japanese" {
		t.Error(short.Hook)
	}
	if writeTexts(&long, 0) != nil || long.Hook != "No English! Say “to pay” in Japanese" {
		t.Error(long.Hook)
	}
	if writeTexts(&Lesson{English: "x", Hook: "one two three four five six seven eight nine"}, 0) == nil {
		t.Error("a hook over 8 words must fail")
	}
}

func TestAllClips(t *testing.T) {
	ep := &episode{name: "ep01"}
	var all []choice
	for i, w := range []string{"一", "二", "三", "四", "五", "六"} {
		l := Line{}
		l.Start = float64(100 * i)
		ep.lines = append(ep.lines, l)
		all = append(all, choice{Candidate: Candidate{Head: w, Reading: w, Index: i}, ep: ep})
	}
	if n := len(pickBest(all, 50)); n != perEpisode {
		t.Errorf("a season takes %d from one episode, got %d", perEpisode, n)
	}
	if n := len(pickBest(all, 0)); n != 6 {
		t.Errorf("want all 6, got %d", n)
	}
}

func TestOpeningsDiffer(t *testing.T) {
	for _, a := range asks {
		if err := checkAsk(a); err != nil {
			t.Error(err)
		}
	}
	for _, bad := range []string{"No mark here!", " / only the end", "only the start / ", "Say {日本|日本} / now!"} {
		if checkAsk(bad) == nil {
			t.Errorf("%q must fail", bad)
		}
	}
	for i := range titles {
		l := Lesson{Meaning: "to be defeated"}
		if err := writeTexts(&l, i); err != nil || strings.Contains(l.Hook, "{") {
			t.Errorf("%q %v", l.Hook, err)
		}
	}
	own := Lesson{Ask: "You can't say {今日は|こんにちは}. / Now greet me!"}
	if err := writeTexts(&own, 0); err != nil || own.Hook != "" {
		t.Fatal(err, own.Hook)
	}
	p, point := own.teacherSpeech()
	if len(p) != 3 || point != 2 || p[1].Kana != "こんにちは" || p[2].Text != "Now greet me!" {
		t.Errorf("%d %+v", point, p)
	}
}
