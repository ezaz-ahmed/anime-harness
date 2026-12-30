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
	s, err := c.ASS()
	if err != nil || c.Length() != plain+2 {
		t.Fatalf("%v, length %f", err, c.Length())
	}
	for _, want := range []string{"0:00:00.00,0:00:02.00", "0:00:01.00,0:00:02.00", "0:00:03.00,0:00:05.00"} { // question, phrase, moved caption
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
