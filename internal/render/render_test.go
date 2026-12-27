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
	c := Clip{End: 8, LineEnd: 3, CardTime: 5, QuestionTime: 2, Hook: `a{\pos(0,0)}b`, English: "x", Head: "x", Sound: "x", Meaning: "x", Question: "x", Line: []string{"x"}}
	s, err := c.ASS()
	if err != nil || strings.Contains(s, `a{\pos`) {
		t.Fatalf("%v\n%s", err, s)
	}
}

func TestExampleFindsTheChangedWord(t *testing.T) {
	if w := (Clip{Head: "帰る", Example: [3]string{"もう帰ります"}}).exampleWord(); w != "帰" {
		t.Errorf("got %q", w)
	}
}
