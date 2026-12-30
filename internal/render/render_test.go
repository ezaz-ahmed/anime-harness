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
	c := Clip{End: 8, LineEnd: 3, CardTime: 5, QuestionTime: 2, Hook: `a{\pos(0,0)}b`, English: "x", Head: "x", Question: "x", Line: []string{"x"}}
	s, err := c.ASS()
	if err != nil || strings.Contains(s, `a{\pos`) {
		t.Fatalf("%v\n%s", err, s)
	}
}

func TestTeacherMovesEverythingAfterHim(t *testing.T) {
	c := Clip{End: 8, LineEnd: 3, CardTime: 5, QuestionTime: 2, Hook: "x", English: "x", Head: "x", Question: "x", Line: []string{"x"},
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
	if args := strings.Join(c.Args("a", "f", "o"), " "); !strings.Contains(args, "[v0][a0][v5][a]concat") {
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
	c := Clip{End: 8, LineEnd: 3, CardTime: 5, QuestionTime: 2, English: "x", Head: "お礼", Line: []string{"x"},
		Rows: []Row{{Ja: []string{"お礼", "を", "言う"}, Sound: []string{"x"}, English: "x", MeansAt: 1, Says: says}}}
	s, err := c.ASS()
	if err != nil {
		t.Fatal(err)
	}
	// the word on the board grows while it is spoken, and the last word stays until the board is over
	for _, want := range []string{"0:00:10.00,0:00:10.50,Text,,0,0,0,,{\\pos(540,625)", "0:00:12.00,0:00:13.00,Text"} {
		if !strings.Contains(s, want) {
			t.Errorf("no text at %s\n%s", want, s)
		}
	}
}

func TestOnlyTheVoicesOfTheSceneAreHeard(t *testing.T) {
	c := Clip{Video: "ep.mkv", Vocals: "vocals.wav", Start: 10, End: 18, LineStart: 10.05, LineEnd: 13, CardTime: 5, QuestionTime: 2}
	args := strings.Join(c.Args("a", "f", "o"), " ")
	if strings.Contains(args, "[0:a") || strings.Contains(args, "[1:a") || !strings.Contains(args, "-i vocals.wav") {
		t.Errorf("the sound of the video is used\n%s", args)
	}
	if !strings.Contains(args, "[again]atrim=0.050:3.000") {
		t.Errorf("the replay does not start at the line\n%s", args)
	}
}
