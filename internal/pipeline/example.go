package pipeline

import (
	"slices"
	"strings"
	"unicode"

	"github.com/ezaz-ahmed/anime-harness/internal/ja"
)

// tatoeba is the credit for example sentences that come with JMdict.
const tatoeba = "Tatoeba (tatoeba.org), CC BY 2.0"

// exampleFor takes the easiest dictionary example for this meaning that fits the card.
// It is used for words without a note in lessons/notes.json.
func (t Tools) exampleFor(s ja.Sense, head, reading string) (Note, bool) {
	var best Note
	bestCost := 0
	for _, e := range s.Examples {
		text, english := strings.TrimSuffix(e.In("jpn"), "。"), e.In("eng")
		n := len([]rune(text))
		if n < 4 || n > 18 || english == "" || len(english) > 60 {
			continue
		}
		kana, hard, ok := t.readAloud(text, head, reading)
		if cost := 10*hard + n; ok && (best.Example == "" || cost < bestCost) {
			bestCost = cost
			best = Note{Example: text, ExampleKana: kana, ExampleEnglish: english, ExampleSource: tatoeba}
		}
	}
	return best, best.Example != ""
}

// readAloud writes a sentence in kana with spaces between words. Particles are written as they sound.
// It refuses a sentence when a kanji word has more than one common reading, so a card never shows a guess,
// and when the taught word (head) is not in it. hard counts the words that are not beginner words.
func (t Tools) readAloud(text, head, reading string) (kana string, hard int, ok bool) {
	var out []string
	found := false
	last := ja.Word{}
	for _, w := range t.Splitter.Split(text) {
		if w.Pos == "記号" {
			if !strings.Contains("、。！？!?", w.Surface) {
				return "", 0, false
			}
			last = w
			continue
		}
		kana := ja.Hiragana(w.Reading)
		if w.Pos == "助詞" && w.Surface == "は" {
			kana = "わ"
		} else if w.Pos == "助詞" && w.Surface == "へ" {
			kana = "え"
		}
		if isKana(w.Surface) && kana == "" {
			kana = ja.Hiragana(w.Surface)
		}
		if kana == "" || w.Sub == "数" {
			return "", 0, false
		}
		if strings.ContainsFunc(w.Surface, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			only := t.Dict.OnlyReading(w.Base)
			switch w.Base {
			case head:
				only = reading
			case "私":
				only = "わたし" // also わたくし, which is only for formal speech
			case "彼":
				only = "かれ" // あれ is no longer written this way
			}
			if only == "" || w.Surface == w.Base && kana != only || []rune(kana)[0] != []rune(only)[0] {
				return "", 0, false
			}
		}
		found = found || w.Base == head || w.Base == reading
		if _, easy := t.Levels[w.Base]; !easy && w.Pos != "助詞" && w.Pos != "助動詞" {
			hard++
		}
		verb := last.Pos == "動詞" || last.Pos == "助動詞" || last.Pos == "形容詞"
		ending := w.Pos == "助動詞" && (verb || w.Surface == "う") || w.Sub == "接尾" ||
			w.Pos == "助詞" && verb && slices.Contains([]string{"て", "で", "ば", "ちゃ", "たり", "だり"}, w.Surface) || strings.HasSuffix(last.Reading, "ッ") ||
			verb && slices.Contains([]string{"てる", "でる", "なさる"}, w.Base)
		if len(out) > 0 && last.Pos != "記号" && (ending || last.Pos == "接頭詞") {
			out[len(out)-1] += kana
		} else {
			out = append(out, kana)
		}
		last = w
	}
	kana = strings.Join(out, " ")
	_, err := spacedRomaji(kana)
	return kana, hard, found && err == nil
}
