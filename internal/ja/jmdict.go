// Package ja holds the Japanese facts: dictionary, word splitting, levels and romaji.
package ja

import (
	"compress/gzip"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
)

// Entry is one JMdict entry.
type Entry struct {
	ID    int `xml:"ent_seq"`
	Kanji []struct {
		Text string   `xml:"keb"`
		Info []string `xml:"ke_inf"`
		Pri  []string `xml:"ke_pri"`
	} `xml:"k_ele"`
	Kana []struct {
		Text     string    `xml:"reb"`
		NoKanji  *struct{} `xml:"re_nokanji"`
		Restrict []string  `xml:"re_restr"`
		Info     []string  `xml:"re_inf"`
		Pri      []string  `xml:"re_pri"`
	} `xml:"r_ele"`
	Senses []Sense `xml:"sense"`
}

// Sense is one meaning of an entry.
type Sense struct {
	Kanji []string `xml:"stagk"` // set when the meaning is only for these spellings
	Kana  []string `xml:"stagr"`
	Pos   []string `xml:"pos"`
	Misc  []string `xml:"misc"`
	Gloss []string `xml:"gloss"`
	// Examples come from Tatoeba, translated by people.
	Examples []Example `xml:"example"`
}

// Example is a sentence that uses the word with this meaning.
type Example struct {
	Sentences []struct {
		Lang string `xml:"lang,attr"`
		Text string `xml:",chardata"`
	} `xml:"ex_sent"`
}

// In returns the sentence in a language: "jpn" or "eng".
func (e Example) In(lang string) string {
	for _, s := range e.Sentences {
		if s.Lang == lang {
			return s.Text
		}
	}
	return ""
}

// Dict finds entries by any spelling.
type Dict map[string][]*Entry

// LoadDict reads JMdict_e_examp.gz.
func LoadDict(path string) (Dict, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	dec := xml.NewDecoder(gz)
	dec.Strict = false // keeps JMdict's own entities as text, for example "&uk;"
	d := Dict{}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return d, nil
		}
		if err != nil {
			return nil, err
		}
		el, ok := tok.(xml.StartElement)
		if !ok || el.Name.Local != "entry" {
			continue
		}
		e := &Entry{}
		if err := dec.DecodeElement(e, &el); err != nil {
			return nil, err
		}
		for i := range e.Senses { // JMdict leaves pos out when it repeats
			if i > 0 && len(e.Senses[i].Pos) == 0 {
				e.Senses[i].Pos = e.Senses[i-1].Pos
			}
		}
		for _, k := range e.Kanji {
			d[k.Text] = append(d[k.Text], e)
		}
		for _, r := range e.Kana {
			d[r.Text] = append(d[r.Text], e)
		}
	}
}

// Find returns the entries spelled word and read as reading (any kana type).
func (d Dict) Find(word, reading string) []*Entry {
	var out []*Entry
	for _, e := range d[word] {
		for _, r := range e.Kana {
			if Hiragana(r.Text) == Hiragana(reading) && (len(r.Restrict) == 0 || word == r.Text || slices.Contains(r.Restrict, word)) {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// OnlyReading returns the hiragana of a spelling that has a single common reading, else "".
func (d Dict) OnlyReading(word string) string {
	only := ""
	for _, e := range d[word] {
		for _, r := range e.Kana {
			if len(r.Pri) == 0 || len(r.Restrict) > 0 && !slices.Contains(r.Restrict, word) {
				continue
			}
			h := Hiragana(r.Text)
			if only != "" && only != h {
				return ""
			}
			only = h
		}
	}
	return only
}

// Meanings returns the senses a beginner could meet for this spelling and reading,
// without archaic, obsolete, rare or vulgar ones.
func (e *Entry) Meanings(word, reading string) []Sense {
	var out []Sense
	for _, s := range e.Senses {
		if len(s.Kanji) > 0 && !slices.Contains(s.Kanji, word) || len(s.Kana) > 0 && !slices.Contains(s.Kana, reading) {
			continue
		}
		if s.has("arch", "obs", "rare", "vulg", "X") || len(s.Gloss) == 0 {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (s Sense) has(names ...string) bool {
	return slices.ContainsFunc(s.Misc, func(m string) bool { return slices.Contains(names, strings.Trim(m, "&;")) })
}

// KanaUsual reports that this meaning is normally written in kana.
func (s Sense) KanaUsual() bool { return s.has("uk") }

// Meaning is the text for the word card: the first three glosses.
func (s Sense) Meaning() string { return strings.Join(s.Gloss[:min(3, len(s.Gloss))], ", ") }
