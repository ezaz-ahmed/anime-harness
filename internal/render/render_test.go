package render

import (
	"strings"
	"testing"
)

func TestFitKeepsWordsWholeAndInsideTheBox(t *testing.T) {
	lines, size, err := Fit([]string{"いつか", "俺たちを", "脅かすほどの", "超越的な", "存在が", "登場すると", "したら"}, capBox, 84, 60)
	if err != nil || len(lines) != 2 {
		t.Fatalf("%q %d %v", lines, size, err)
	}
	for _, l := range lines {
		if width(l, size) > textWidth {
			t.Errorf("too wide: %s", l)
		}
	}
	if _, _, err := Fit([]string{strings.Repeat("あ", 60)}, capBox, 84, 60); err == nil {
		t.Error("a word wider than the screen must fail")
	}
}

func TestTextCannotInjectASS(t *testing.T) {
	c := Clip{End: 8, LineEnd: 3, CardTime: 5, SplitAt: 5, QuestionTime: 2, Hook: `a{\pos(0,0)}b`, English: "x", Head: "x", Line: []string{"x"}}
	s, err := c.ASS()
	if err != nil || strings.Contains(s, `a{\pos`) {
		t.Fatalf("%v\n%s", err, s)
	}
}

func TestTeacherMovesEverythingAfterHim(t *testing.T) {
	c := Clip{End: 8, LineEnd: 3, CardTime: 5, SplitAt: 5, QuestionTime: 2, Hook: "x", English: "x", Head: "x", Line: []string{"x"},
		Captions: []Caption{{Start: 1, End: 3, Text: "first"}}}
	plain := c.Length()
	c.Teacher, c.TeacherTime, c.TeacherPointAt = "I'd like to thank you", 2, 1
	c.TeacherSays, c.TeacherPhrase = []Word{{Text: "Say", At: 0}, {Text: "“thanks”", At: 1}}, 1
	s, err := c.ASS()
	if err != nil || c.Length() != plain+2 {
		t.Fatalf("%v, length %f", err, c.Length())
	}
	for _, want := range []string{"0:00:00.00,0:00:01.00", "0:00:01.00,0:00:01.98", "0:00:03.00,0:00:05.00"} { // question, phrase, moved caption
		if !strings.Contains(s, want) {
			t.Errorf("no text at %s\n%s", want, s)
		}
	}
	if args := strings.Join(c.Args("a", "f", "o"), " "); !strings.Contains(args, "[v0][a0][v1][a1][v2][a2][v3][a3][v5][a5]concat=n=5") {
		t.Error("the teacher is not in the video")
	}
}

func TestExampleFindsTheChangedWord(t *testing.T) {
	if w := sharedStart("帰る", "もう帰ります"); w != "帰" {
		t.Errorf("got %q", w)
	}
}

func TestSpokenWordsAppearInTime(t *testing.T) {
	word := func(s string, at float64) Word { return Word{Text: s, At: at, Japanese: s == "お礼"} }
	says := []Word{word("お礼", 2), word("is", 2.5), word("the", 2.7), word("thanks", 2.9), word("itself.", 3.2), word("Nice!", 4)}
	var got []string
	for _, g := range phrases(says) {
		var s []string
		for _, w := range g {
			s = append(s, w.Text)
		}
		got = append(got, strings.Join(s, " "))
	}
	if strings.Join(got, "|") != "お礼 is the|thanks itself.|Nice!" {
		t.Errorf("groups: %q", got)
	}
	c := Clip{End: 8, LineEnd: 3, CardTime: 5, SplitAt: 5, QuestionTime: 2, English: "x", Head: "お礼", Line: []string{"x"},
		Rows: []Row{{Ja: []string{"お礼", "を", "言う"}, Romaji: "x", English: "x", MeansAt: 1, Says: says}}}
	s, err := c.ASS()
	if err != nil {
		t.Fatal(err)
	}
	// the word on the board grows while it is spoken, and the last word stays until the board is over
	for _, want := range []string{"0:00:10.00,0:00:10.50,Text,,0,0,0,,{\\pos(540,614)", "0:00:12.00,0:00:13.00,Text"} {
		if !strings.Contains(s, want) {
			t.Errorf("no text at %s\n%s", want, s)
		}
	}
}

func TestOnlyTheVoicesOfTheSceneAreHeard(t *testing.T) {
	c := Clip{Video: "ep.mkv", Vocals: "vocals.wav", Start: 10, End: 18, LineStart: 10.05, LineEnd: 13, CardTime: 5, SplitAt: 5, QuestionTime: 2}
	args := strings.Join(c.Args("a", "f", "o"), " ")
	if strings.Contains(args, "[0:a") || strings.Contains(args, "[1:a") || !strings.Contains(args, "-i vocals.wav") {
		t.Errorf("the sound of the video is used\n%s", args)
	}
	if !strings.Contains(args, "[again]atrim=0.050:3.000") {
		t.Errorf("the replay does not start at the line\n%s", args)
	}
}

func TestReplayCutsTheBoardInTwo(t *testing.T) {
	c := Clip{End: 8, LineEnd: 3, CardTime: 12, SplitAt: 5, QuestionTime: 6, AnswerAt: 4, ThinkAt: 2, English: "x", Head: "x", Line: []string{"x"},
		Rows:     []Row{{Ja: []string{"x"}, English: "one"}, {Ja: []string{"y"}, English: "two", At: 5, MeansAt: 6}},
		TalkSays: []Word{{Text: "Work", At: 8}}, Talk: []Row{{Ja: []string{"a"}, English: "aa", At: 9}, {Ja: []string{"b"}, English: "bb", At: 10}},
		Options: []Row{{Ja: []string{"yes"}}, {Ja: []string{"no"}}}}
	if c.Length() != 8+12+4+6 {
		t.Fatalf("length %f", c.Length())
	}
	s, err := c.ASS()
	if err != nil {
		t.Fatal(err)
	}
	find := func(text string) string {
		for _, l := range strings.Split(s, "\n") {
			if strings.HasSuffix(l, "}"+text) {
				return l
			}
		}
		return ""
	}
	// board 8-13, replay 13-17, rest of the board 17-24, quiz 24-30
	for text, when := range map[string]string{"two": "0:00:18.00,0:00:20.00", "bb": "0:00:22.30,0:00:24.00"} {
		if !strings.Contains(find(text), when) {
			t.Errorf("%s is not at %s: %s", text, when, find(text))
		}
	}
	if args := strings.Join(c.Args("a", "f", "o"), " "); !strings.Contains(args, "[v2][a2][v3][a3][v4][a4][v5][a5]concat=n=5") {
		t.Error("the replay is not inside the board")
	}
}

func TestCharactersLightUpWhenTheyAreHeard(t *testing.T) {
	c := Clip{Start: 9.9, End: 14, LineStart: 10, LineEnd: 11.5, LineAt: []float64{10.3, 10.6}, CardTime: 5, SplitAt: 5, QuestionTime: 2,
		English: "x", Head: "い", Surface: "い", Line: []string{"は", "い"}}
	s, err := c.ASS()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, `{\k30}{\c&HFFFFFF&}{\2c&H9A9A9A&\k0}は{\k`) || !strings.Contains(s, `{\k40}`) { // the replay is slower
		t.Error(s)
	}
}
