package pipeline

import (
	"slices"
	"strings"
	"unicode"

	"github.com/ezaz-ahmed/anime-harness/internal/ja"
)

// Candidate is a line that code found suitable, with one word to teach.
type Candidate struct {
	LineID  string
	Index   int // position in the episode's lines
	Word    ja.Word
	Head    string // spelling to look up, dictionary form
	Reading string // hiragana
	Entries []*ja.Entry
	Level   int
	Rank    float64 // how clear and easy the line is, before the LLM looks
}

// Tools are the loaded dictionaries.
type Tools struct {
	Dict     ja.Dict
	Levels   ja.Levels
	Splitter *ja.Splitter
}

const minConfidence = 0.86

// Words that beginners know from day one, or that carry no meaning alone.
var tooPlain = strings.Fields("する いる ある なる こと もの それ これ あれ ここ そこ ため よう 言う いう 何 人 私 俺 その この ない いい もう まだ 一 二 三 日 行く くる 来る できる 思う 見る 今 前 後 中 上 下 方 時 くれる 本 さん ちゃん そう")

func tight(s string) string { return strings.Join(strings.Fields(s), "") }

// reliable reports that the Japanese of a line can be shown on screen.
// A word the splitter does not know is usually a misheard name.
func (t Tools) reliable(lines []Line, i int) ([]ja.Word, bool) {
	l := lines[i]
	if l.Confidence < minConfidence || l.Ja == "" {
		return nil, false
	}
	for j := max(0, i-4); j < min(len(lines), i+5); j++ {
		if j != i && lines[j].Start < l.End-0.1 && l.Start < lines[j].End-0.1 {
			return nil, false // two people speak at once
		}
	}
	words := t.Splitter.Split(tight(l.Ja))
	for _, w := range words {
		if w.Pos != "記号" && (w.Reading == "" || w.Reading == "*") && !isKana(w.Surface) || strings.ContainsFunc(w.Surface, func(r rune) bool { return unicode.Is(unicode.Latin, r) }) {
			return nil, false
		}
		if w.Pos == "名詞" && w.Reading == "" && len([]rune(w.Surface)) > 2 {
			return nil, false
		}
	}
	return words, true
}

func isKana(s string) bool {
	_, ok := ja.Romaji(s)
	return ok
}

// Candidates lists every line and word worth asking the LLM about.
func (t Tools) Candidates(lines []Line) []Candidate {
	var out []Candidate
	for i, l := range lines {
		words, ok := t.reliable(lines, i)
		n := 0
		for _, w := range words {
			if w.Pos != "記号" {
				n++
			}
		}
		if d := l.End - l.Start; !ok || n < 3 || n > 14 || len([]rune(tight(l.Ja))) > 26 || d < 1 || d > 6.5 {
			continue
		}
		pos := 0
		for _, w := range words {
			at := pos
			pos += len([]rune(w.Surface))
			c, ok := t.teachable(w)
			if !ok || l.clearness(at, pos) < 0.6 {
				continue
			}
			c.LineID, c.Index = l.ID, i
			c.Rank = l.Confidence
			out = append(out, c)
		}
	}
	return out
}

// teachable looks the word up in the level list and the dictionary.
// It is refused when the reading heard, the list and JMdict do not agree.
func (t Tools) teachable(w ja.Word) (Candidate, bool) {
	content := w.Pos == "副詞" || w.Pos == "形容詞" && w.Sub == "自立" || w.Pos == "動詞" && w.Sub == "自立" || w.Pos == "感動詞" ||
		w.Pos == "名詞" && slices.Contains([]string{"一般", "サ変接続", "形容動詞語幹", "副詞可能"}, w.Sub)
	level, known := t.Levels[w.Base]
	if !content || !known || slices.Contains(tooPlain, w.Base) || len([]rune(w.Base)) < 2 && isKana(w.Base) {
		return Candidate{}, false
	}
	reading, heard := []rune(ja.Hiragana(level.Reading)), []rune(ja.Hiragana(w.Reading))
	if len(reading) == 0 || len(heard) == 0 || reading[0] != heard[0] {
		return Candidate{}, false
	}
	if w.Base == w.Surface && string(reading) != string(heard) {
		return Candidate{}, false
	}
	entries := t.Dict.Find(w.Base, level.Reading)
	if len(entries) == 0 {
		return Candidate{}, false
	}
	return Candidate{Word: w, Head: w.Base, Reading: string(reading), Entries: entries, Level: level.N}, true
}

// clearness is the mean alignment score of the characters from..to of the line.
func (l Line) clearness(from, to int) float64 {
	chars := l.timed()
	if to > len(chars) {
		return 0
	}
	sum := 0.0
	for _, c := range chars[from:to] {
		sum += c.Score
	}
	return sum / float64(to-from)
}

// timed returns one Char per character of the line without spaces.
func (l Line) timed() []Char {
	var out []Char
	for _, c := range l.Chars {
		if strings.TrimSpace(c.Word) != "" {
			out = append(out, c)
		}
	}
	return out
}

// pieces joins words so that a line break never falls before a particle or an ending.
func pieces(words []ja.Word) []string {
	var out []string
	glue := false
	for _, w := range words {
		attached := w.Pos == "助詞" || w.Pos == "助動詞" || w.Pos == "記号" || w.Sub == "接尾" || w.Sub == "非自立" || w.Sub == "数"
		if len(out) > 0 && (attached || glue) {
			out[len(out)-1] += w.Surface
		} else {
			out = append(out, w.Surface)
		}
		glue = w.Pos == "接頭詞" || w.Sub == "数"
	}
	return out
}
