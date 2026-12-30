package pipeline

import (
	"fmt"
	"strings"

	"github.com/ezaz-ahmed/anime-harness/internal/ja"
)

// Row is one step of the lesson: a Japanese text and what it means.
type Row struct {
	Ja      string `json:"ja"`
	Kana    string `json:"kana"` // with spaces between words; the particles は and へ as they sound: わ, え
	English string `json:"english"`
	Explain string `json:"explain,omitempty"` // Japanese inside it is written {漢字|かんじ}, so the Japanese voice says it
	Icon    string `json:"icon,omitempty"`    // emoji on the board
}

// Phrase is one item of lessons/phrases.json: a set phrase or a full sentence, written by hand and shared by all series.
// The first row is the phrase itself. The others take it apart or compare it.
type Phrase struct {
	Ask  string `json:"ask,omitempty"` // the teacher's opening for this phrase, see checkAsk; empty takes one from the list
	Rows []Row  `json:"rows"`
	Talk *Talk  `json:"talk,omitempty"`
	Quiz *Quiz  `json:"quiz,omitempty"`
}

// Talk is a short conversation that uses the lesson in real life. Only Ja, Kana and English of a line are used.
type Talk struct {
	Where string `json:"where"` // said by the teacher first: "The work day is over."
	Lines []Row  `json:"lines"` // two lines, by two speakers
}

// Quiz ends the clip: a question, time to think, the answer. Right and Wrong are Japanese texts from the rows,
// so a quiz never brings in Japanese that the lesson did not teach.
type Quiz struct {
	Ask   string `json:"ask"`
	Right string `json:"right"`
	Wrong string `json:"wrong,omitempty"`
	Why   string `json:"why,omitempty"`
}

func (p Phrase) reading() string { return strings.ReplaceAll(p.Rows[0].Kana, " ", "") }

// check refuses a phrase that cannot be shown.
func (p Phrase) check() error {
	if len(p.Rows) == 0 || p.Rows[0].Ja == "" {
		return fmt.Errorf("lessons/phrases.json: a phrase without rows")
	}
	for _, r := range p.Rows {
		if _, err := spacedRomaji(r.Kana); err != nil || r.Kana == "" || r.English == "" {
			return fmt.Errorf("lessons/phrases.json: %q needs kana and english", r.Ja)
		}
	}
	return checkExtras(p.Rows, p.Talk, p.Quiz)
}

// checkExtras refuses a conversation or a quiz that cannot be shown.
func checkExtras(rows []Row, talk *Talk, quiz *Quiz) error {
	if talk != nil {
		if talk.Where == "" || len(talk.Lines) != 2 {
			return fmt.Errorf("the talk of %q needs a where and two lines", rows[0].Ja)
		}
		for _, r := range talk.Lines {
			if _, err := spacedRomaji(r.Kana); err != nil || r.Ja == "" || r.Kana == "" || r.English == "" {
				return fmt.Errorf("the talk line %q needs kana and english", r.Ja)
			}
		}
	}
	if quiz != nil {
		if quiz.Ask == "" || quiz.Right == quiz.Wrong || findRow(rows, quiz.Right) == nil || quiz.Wrong != "" && findRow(rows, quiz.Wrong) == nil {
			return fmt.Errorf("the quiz of %q needs an ask, and answers that are rows of the lesson", rows[0].Ja)
		}
	}
	return nil
}

func findRow(rows []Row, ja string) *Row {
	for i := range rows {
		if rows[i].Ja == ja {
			return &rows[i]
		}
	}
	return nil
}

// quiz is the hand-written quiz, or one built from the rows: which of the two texts has this meaning?
func (l Lesson) quiz() Quiz {
	if l.Quiz != nil {
		return *l.Quiz
	}
	rows := l.rows()
	last := rows[len(rows)-1]
	if len(rows) == 1 {
		return Quiz{Ask: fmt.Sprintf("How do you say “%s” in Japanese?", l.spokenMeaning()), Right: last.Ja}
	}
	return Quiz{Ask: fmt.Sprintf("Which one means: %s?", strings.TrimRight(last.English, ".!?")), Right: last.Ja, Wrong: rows[0].Ja}
}

// findPhrases returns every clear line that contains a phrase. pickBest keeps one line per phrase.
func (t Tools) findPhrases(ep *episode, phrases []Phrase, skip map[string]bool) []choice {
	var out []choice
	for i, l := range ep.lines {
		for _, p := range phrases {
			at := strings.Index(l.Ja, p.Rows[0].Ja)
			if at < 0 || skip[l.ID] || l.End-l.Start < 0.8 || l.End-l.Start > 6.5 {
				continue
			}
			if _, ok := t.reliable(ep.lines, i); !ok {
				continue
			}
			rank := l.Confidence
			if l.Ja == p.Rows[0].Ja {
				rank++ // the line is just the phrase
			}
			out = append(out, choice{ep: ep, phrase: &p, Entry: &ja.Entry{},
				Candidate: Candidate{LineID: l.ID, Index: i, Head: p.Rows[0].Ja, Reading: p.reading(), Word: ja.Word{Surface: p.Rows[0].Ja}, Rank: rank}})
		}
	}
	return out
}

// rows is what the board shows, one after the other.
func (l Lesson) rows() []Row {
	if len(l.Phrase) > 0 {
		return l.Phrase
	}
	out := []Row{{Ja: l.Head, Kana: l.Kana, English: l.Meaning, Explain: l.Use, Icon: l.Icon}}
	if l.Example != "" {
		out = append(out, Row{Ja: l.Example, Kana: l.ExampleKana, English: l.ExampleEnglish, Explain: l.Explain, Icon: l.ExampleIcon})
	}
	return out
}

// shownKana is the kana as it is written: は and へ, not わ and え.
func (r Row) shownKana() string {
	words := strings.Fields(r.Kana)
	for i, w := range words {
		if w == "わ" && strings.Contains(r.Ja, "は") {
			words[i] = "は"
		} else if w == "え" && strings.Contains(r.Ja, "へ") {
			words[i] = "へ"
		}
	}
	return strings.Join(words, "")
}

// splitExplain cuts "Add {言う|いう}, to say." into spoken parts, and gives the text for the screen.
func splitExplain(s string) (parts []part, shown string) {
	english := func(t string) {
		shown += t
		if t = strings.Trim(t, " “”"); strings.ContainsFunc(t, func(r rune) bool { return r >= 'A' && r <= 'z' || r >= '0' && r <= '9' }) {
			parts = append(parts, part{Text: strings.TrimLeft(strings.ReplaceAll(strings.ReplaceAll(t, "“", ""), "”", ""), ",. ")})
		}
	}
	for {
		before, rest, ok := strings.Cut(s, "{")
		in, after, closed := strings.Cut(rest, "}")
		if !ok || !closed {
			english(s)
			return parts, shown
		}
		english(before)
		text, kana, ok := strings.Cut(in, "|")
		if !ok {
			kana = text
		}
		parts = append(parts, part{Text: text, Kana: kana})
		shown += text
		s = after
	}
}
