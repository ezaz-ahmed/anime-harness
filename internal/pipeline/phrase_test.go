package pipeline

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitExplain(t *testing.T) {
	parts, shown := splitExplain("“{お礼|おれい}” is the thanks. Add “{する}”, to do.")
	want := []part{{Text: "お礼", Kana: "おれい"}, {Text: "is the thanks. Add"}, {Text: "する", Kana: "する"}, {Text: "to do."}}
	if !reflect.DeepEqual(parts, want) || shown != "“お礼” is the thanks. Add “する”, to do." {
		t.Errorf("%v\n%q", parts, shown)
	}
}

func TestShownKana(t *testing.T) {
	if got := (Row{Ja: "俺は伝説だ", Kana: "おれ わ でんせつ だ"}).shownKana(); got != "おれはでんせつだ" {
		t.Error(got)
	}
}

// Every hand-written lesson must be speakable: known kana, and no Japanese left for the English voice.
func TestLessonFiles(t *testing.T) {
	var notes map[string]Note
	var phrases []Phrase
	if err := ReadJSON("../../lessons/notes.json", &notes); err != nil {
		t.Fatal(err)
	}
	if err := ReadJSON("../../lessons/phrases.json", &phrases); err != nil {
		t.Fatal(err)
	}
	var explains []string
	for w, n := range notes {
		if _, err := spacedRomaji(n.ExampleKana); err != nil {
			t.Errorf("%s: %v", w, err)
		}
		explains = append(explains, n.Explain)
		l := Lesson{Head: w, Kana: w, Meaning: "x", Note: n}
		if q := l.quiz(); checkExtras(l.rows(), n.Talk, &q) != nil {
			t.Errorf("%s: %v", w, checkExtras(l.rows(), n.Talk, &q))
		}
	}
	for _, p := range phrases {
		if err := p.check(); err != nil {
			t.Error(err)
		}
		for _, r := range p.Rows {
			explains = append(explains, r.Explain)
		}
	}
	for _, e := range explains {
		parts, _ := splitExplain(e)
		for _, p := range parts {
			if _, err := spacedRomaji(p.Kana); err != nil || p.Kana == "" && strings.ContainsFunc(p.Text, func(r rune) bool { return r >= 0x3000 }) {
				t.Errorf("%q cannot be read aloud", e)
			}
		}
	}
}

func TestPhrasesComeOnTop(t *testing.T) {
	ep := &episode{name: "ep01", lines: []Line{{ID: "a", Start: 0}, {ID: "b", Start: 100}}}
	word := choice{ep: ep, Candidate: Candidate{LineID: "a", Index: 0, Head: "x", Reading: "x"}}
	phrase := choice{ep: ep, phrase: &Phrase{}, Candidate: Candidate{LineID: "b", Index: 1, Head: "y", Reading: "y"}}
	if got := pickBest([]choice{word, phrase}, 1); len(got) != 2 {
		t.Errorf("got %d clips", len(got))
	}
}

// The teacher keeps the same outfit in the opening and at the board.
func TestOutfitInEveryAct(t *testing.T) {
	j := job{outfit: 5}
	j.clip.Teacher = "thank you"
	acts := j.acts()
	if len(acts) != 3 || acts[0].Outfit != 5 || acts[1].Outfit != 5 || acts[2].Outfit != 5 {
		t.Errorf("%+v", acts)
	}
}

func TestQuizWaitsBeforeTheAnswer(t *testing.T) {
	l := Lesson{Head: "お礼", Kana: "おれい", Meaning: "thanks", Note: Note{Example: "お礼を言う", ExampleKana: "おれい を いう", ExampleEnglish: "to say thank you"}}
	parts, answer := l.questionSpeech()
	if parts[answer].Text != "お礼を言う" || parts[answer-1].Pause != thinkTime || !parts[answer-1].Ticks {
		t.Errorf("%+v", parts)
	}
	l.Quiz = &Quiz{Ask: "Which?", Right: "さようなら"}
	if checkExtras(l.rows(), nil, l.Quiz) == nil {
		t.Error("an answer that the lesson did not teach was accepted")
	}
}
