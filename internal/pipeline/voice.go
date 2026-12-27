package pipeline

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/ezaz-ahmed/anime-harness/internal/ja"
)

// part is one piece of speech. A part with Kana is spoken by the Japanese voice.
type part struct {
	Text  string  `json:"text"`
	Kana  string  `json:"kana,omitempty"`
	Pause float64 `json:"pause,omitempty"` // seconds of silence after it
}

type speech struct {
	Out   string `json:"out"`
	Parts []part `json:"parts"`
}

// spoken is what workers/speak.py writes next to each WAV.
type spoken struct {
	Parts  []part    `json:"parts"`
	Starts []float64 `json:"starts"`
	Length float64   `json:"length"`
}

// applyNote checks the hand-written note and puts the spoken meaning first on the card.
func (l *Lesson) applyNote() error {
	if l.Say == "" {
		return nil
	}
	rest := strings.Split(l.Meaning, ", ")
	if !strings.Contains(l.Meaning, l.Say) {
		return fmt.Errorf("lessons/notes.json says %q, but the card meaning is %q", l.Say, l.Meaning)
	}
	if strings.Contains(l.Meaning, "(") {
		return nil // commas inside brackets, leave the order alone
	}
	out := []string{l.Say}
	for _, g := range rest {
		if g != l.Say {
			out = append(out, g)
		}
	}
	l.Meaning = strings.Join(out, ", ")
	return nil
}

// spokenMeaning is the one meaning the voice says, without notes in brackets.
func (l Lesson) spokenMeaning() string {
	if l.Say != "" {
		return l.Say
	}
	text := l.Meaning
	for { // "(finger) ring" is said "ring"
		a, b := strings.Index(text, "("), strings.Index(text, ")")
		if a < 0 || b < a {
			break
		}
		text = text[:a] + text[b+1:]
	}
	first, _, _ := strings.Cut(text, ",")
	return strings.Join(strings.Fields(first), " ")
}

func (l Lesson) exampleText() string {
	if l.Example == "" {
		return ""
	}
	return "\n" + strings.TrimSpace(l.Use+"\n"+l.Example+"\n"+l.ExampleEnglish) + "\n"
}

func spacedRomaji(kana string) (string, error) {
	var out []string
	for _, w := range strings.Fields(kana) {
		r, ok := ja.Romaji(w)
		if !ok {
			return "", fmt.Errorf("example kana %q is not kana", kana)
		}
		out = append(out, r)
	}
	return strings.Join(out, " "), nil
}

func (l Lesson) cardSpeech() []part {
	word := part{Text: l.Head, Kana: l.Kana}
	parts := []part{word, {Text: strings.TrimSpace("means " + l.spokenMeaning() + ". " + l.Use), Pause: 0.35}}
	if l.Example != "" {
		english := l.ExampleEnglish
		if !strings.ContainsAny(english[len(english)-1:], ".?!") {
			english += "."
		}
		parts = append(parts, part{Text: "For example,"}, part{Text: l.Example, Kana: l.ExampleKana, Pause: 0.3}, part{Text: english})
	}
	return parts
}

func (l Lesson) questionSpeech() []part {
	return []part{{Text: "Can you use"}, {Text: l.Head, Kana: l.Kana}, {Text: "in a sentence?"}}
}

// addVoices speaks all texts in one run of the voice model and sets the card and question lengths.
func addVoices(ctx context.Context, jobs []job, dir string, force bool) error {
	var todo []speech
	for i := range jobs {
		j := &jobs[i]
		j.clip.CardVoice, j.clip.QuestionVoice = filepath.Join(j.work, "card.wav"), filepath.Join(j.work, "question.wav")
		for _, s := range []speech{{j.clip.CardVoice, j.lesson.cardSpeech()}, {j.clip.QuestionVoice, j.lesson.questionSpeech()}} {
			var old spoken
			if force || !exists(s.Out) || ReadJSON(s.Out+".json", &old) != nil || !reflect.DeepEqual(old.Parts, s.Parts) {
				todo = append(todo, s)
			}
		}
	}
	if len(todo) > 0 {
		fmt.Printf("speaking %d texts\n", len(todo))
		list := filepath.Join(dir, "voice-jobs.json")
		if err := WriteJSON(list, todo); err != nil {
			return err
		}
		if err := Exec(ctx, 15*time.Minute, filepath.Join(dir, "voice.log"), "workers/.venv/bin/python", "workers/speak.py", list); err != nil {
			return err
		}
	}
	for i := range jobs {
		c := &jobs[i].clip
		var card, question spoken
		if err := ReadJSON(c.CardVoice+".json", &card); err != nil {
			return err
		}
		if err := ReadJSON(c.QuestionVoice+".json", &question); err != nil {
			return err
		}
		c.CardTime, c.QuestionTime = card.Length+0.5, question.Length+0.8
		if len(card.Starts) > 2 {
			c.ExampleAt = card.Starts[2]
		}
		if short := 15.1 - c.Length(); short > 0 {
			c.QuestionTime += min(short, 3) // a little more time to think of an answer
		}
	}
	return nil
}
