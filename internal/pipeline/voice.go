package pipeline

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/ezaz-ahmed/anime-harness/internal/ja"
	"github.com/ezaz-ahmed/anime-harness/internal/render"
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
	Words  [][]struct {
		Text string  `json:"text"`
		At   float64 `json:"at"`
	} `json:"words"` // for each part
	Length float64 `json:"length"`
}

// words lists the spoken words of the parts from first up to, not including, last.
func (s spoken) words(first, last int) (out []render.Word) {
	for i := first; i < last; i++ {
		for _, w := range s.Words[i] {
			out = append(out, render.Word{Text: w.Text, At: w.At, Japanese: s.Parts[i].Kana != ""})
		}
	}
	return out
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

// cardSpeech reads the board. first holds the position of each row's first part.
func (l Lesson) cardSpeech() (parts []part, first []int) {
	for i, r := range l.rows() {
		first = append(first, len(parts))
		says := r.English
		if i == 0 {
			says = l.spokenMeaning()
		}
		explain, _ := splitExplain(r.Explain)
		parts = append(parts, part{Text: r.Ja, Kana: r.Kana, Pause: 0.3}, part{Text: "means, " + strings.TrimRight(says, ".") + ".", Pause: 0.45})
		parts = append(parts, explain...)
		parts[len(parts)-1].Pause = 0.7
	}
	return parts, first
}

// act is one job for workers/teacher.py: [seconds, pose] pairs, and the voice that moves his mouth.
type act struct {
	Voice   string   `json:"voice"`
	Out     string   `json:"out"`
	Seconds float64  `json:"seconds"`
	Width   int      `json:"width"`
	Rise    bool     `json:"rise"`
	Outfit  int      `json:"outfit"` // from 1, starts again after the last one
	Keys    [][2]any `json:"keys"`

	Top      int      `json:"top"`
	Pictures [][2]any `json:"pictures"`
}

func (j job) acts() []act {
	c := j.clip
	card := act{Voice: c.CardVoice, Out: c.CardFrames, Seconds: c.CardTime, Width: render.CardTeacher, Rise: true, Outfit: j.outfit, Top: render.CardTeacherTop}
	for _, r := range c.Rows { // he points at each new row, then explains it
		card.Keys = append(card.Keys, [2]any{r.At, "point"}, [2]any{r.At + 2.2, "talk"})
		card.Pictures = append(card.Pictures, [2]any{r.At, r.Picture})
	}
	card.Keys = append(card.Keys, [2]any{c.CardTime - 0.6, "laugh"})
	out := []act{card}
	if c.Teacher != "" {
		out = append(out, act{Voice: c.TeacherVoice, Out: c.TeacherFrames, Seconds: c.TeacherTime, Width: 1080, Rise: true, Outfit: j.outfit,
			Keys: [][2]any{{0, "surprised"}, {0.6, "talk"}, {c.TeacherPointAt - 0.1, "point"}}})
	}
	return out
}

func (l Lesson) questionSpeech() []part {
	return []part{{Text: "Can you use"}, {Text: l.Head, Kana: l.Kana}, {Text: "in a sentence?"}}
}

// teacherSpeech should take 3 to 4 seconds: long enough to follow, short enough to keep the viewer.
// point is the position of the first part he points at.
func (l Lesson) teacherSpeech() (parts []part, point int) {
	before, after, _ := strings.Cut(l.Ask, " / ")
	parts, _ = splitExplain(before)
	parts[len(parts)-1].Pause = 0.2
	end, _ := splitExplain(after)
	end[len(end)-1].Pause = 0.2
	return append(parts, end...), len(parts)
}

// addVoices speaks all texts in one run of the voice model and sets the card and question lengths.
func addVoices(ctx context.Context, jobs []job, dir string, force bool) error {
	var todo []speech
	for i := range jobs {
		j := &jobs[i]
		j.clip.CardVoice, j.clip.QuestionVoice = filepath.Join(j.work, "card.wav"), filepath.Join(j.work, "question.wav")
		cardParts, _ := j.lesson.cardSpeech()
		j.clip.CardFrames = filepath.Join(j.work, "card")
		texts := []speech{{j.clip.CardVoice, cardParts}, {j.clip.QuestionVoice, j.lesson.questionSpeech()}}
		if j.lesson.Ask != "" {
			j.clip.TeacherVoice, j.clip.TeacherFrames = filepath.Join(j.work, "teacher.wav"), filepath.Join(j.work, "teacher")
			parts, _ := j.lesson.teacherSpeech()
			texts = append(texts, speech{j.clip.TeacherVoice, parts})
		}
		for _, s := range texts {
			var old spoken
			if force || !exists(s.Out) || ReadJSON(s.Out+".json", &old) != nil || !reflect.DeepEqual(old.Parts, s.Parts) || len(old.Words) != len(s.Parts) {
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
		_, first := jobs[i].lesson.cardSpeech()
		first = append(first, len(card.Parts))
		for n := range c.Rows {
			r, at := &c.Rows[n], first[n] // the parts of a row: the Japanese, "means, ...", the explanation
			r.At, r.MeansAt, r.Says = card.Starts[at], card.Words[at+1][1].At, card.words(at+2, first[n+1])
		}
		c.QuestionSays = question.words(0, len(question.Parts))
		for n := range c.QuestionSays {
			if c.QuestionSays[n].Japanese {
				c.QuestionSays[n].Text = "“" + jobs[i].lesson.Romaji + "”" // easier to read than kanji
			}
		}
		if c.Teacher != "" {
			var teacher spoken
			if err := ReadJSON(c.TeacherVoice+".json", &teacher); err != nil {
				return err
			}
			_, point := jobs[i].lesson.teacherSpeech()
			c.TeacherTime, c.TeacherPointAt = math.Ceil(teacher.Length*30)/30, teacher.Starts[point] // whole frames
			for n, p := range teacher.Parts {
				if p.Kana != "" { // a beginner reads romaji
					teacher.Words[n][0].Text, _ = spacedRomaji(p.Kana) // checked by checkAsk
				}
			}
			c.TeacherSays, c.TeacherPhrase = teacher.words(0, len(teacher.Parts)), len(teacher.words(0, point))
		}
		if short := 15.1 - c.Length(); short > 0 {
			c.QuestionTime += min(short, 3) // a little more time to think of an answer
		}
	}
	return nil
}
