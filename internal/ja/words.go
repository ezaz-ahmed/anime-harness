package ja

import (
	"encoding/csv"
	"fmt"
	"os"
	"strings"

	"github.com/ikawaha/kagome-dict/ipa"
	"github.com/ikawaha/kagome/v2/tokenizer"
)

// Word is one word of a line.
type Word struct {
	Surface string `json:"surface"` // as spoken in the line
	Base    string `json:"base"`    // dictionary form
	Reading string `json:"reading"` // reading of Surface, katakana
	Pos     string `json:"pos"`     // part of speech in Japanese: 名詞, 動詞, ...
	Sub     string `json:"sub"`
}

// Splitter cuts Japanese text into words.
type Splitter struct{ t *tokenizer.Tokenizer }

func NewSplitter() (*Splitter, error) {
	t, err := tokenizer.New(ipa.Dict(), tokenizer.OmitBosEos())
	return &Splitter{t}, err
}

func (s *Splitter) Split(text string) []Word {
	var out []Word
	for _, t := range s.t.Tokenize(text) {
		w := Word{Surface: t.Surface, Base: t.Surface}
		if b, ok := t.BaseForm(); ok && b != "*" {
			w.Base = b
		}
		w.Reading, _ = t.Reading()
		if p := t.POS(); len(p) > 1 {
			w.Pos, w.Sub = p[0], p[1]
		}
		out = append(out, w)
	}
	return out
}

// Level is a word of the JLPT lists.
type Level struct {
	Reading string
	N       int // 5 is the easiest
}

// Levels maps a spelling to its JLPT level.
type Levels map[string]Level

// LoadLevels reads n5.csv and n4.csv (expression,reading,meaning,tags) from dir.
func LoadLevels(dir string) (Levels, error) {
	out := Levels{}
	for _, n := range []int{4, 5} { // 5 last, so the easier level wins
		f, err := os.Open(fmt.Sprintf("%s/n%d.csv", dir, n))
		if err != nil {
			return nil, err
		}
		rows, err := csv.NewReader(f).ReadAll()
		f.Close()
		if err != nil {
			return nil, err
		}
		for _, r := range rows[1:] {
			if r[0] == "" || r[1] == "" {
				continue
			}
			spellings, readings := variants(r[0]), variants(r[1])
			for i, sp := range spellings {
				reading := readings[0]
				if len(readings) == len(spellings) {
					reading = readings[i]
				}
				out[sp] = Level{Reading: reading, N: n}
			}
		}
	}
	return out, nil
}

// variants splits "川; 河" into its spellings.
func variants(s string) []string {
	out := strings.FieldsFunc(s, func(c rune) bool { return strings.ContainsRune("/;、・", c) })
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}
