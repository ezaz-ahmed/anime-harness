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
	Keys    [][2]any `json:"keys"`
}

func (j job) acts() []act {
	c := j.clip
	card := act{Voice: c.CardVoice, Out: c.CardFrames, Seconds: c.CardTime, Width: render.CardTeacher, Rise: true}
	for _, r := range c.Rows { // he points at each new row, then explains it
		card.Keys = append(card.Keys, [2]any{r.At, "point"}, [2]any{r.At + 2.2, "talk"})
	}
	card.Keys = append(card.Keys, [2]any{c.CardTime - 0.6, "laugh"})
	out := []act{card}
	if c.Teacher != "" {
		out = append(out, act{c.TeacherVoice, c.TeacherFrames, c.TeacherTime, 1080, true,
			[][2]any{{0, "surprised"}, {0.6, "talk"}, {c.TeacherPointAt - 0.1, "point"}}})
	}
	return out
}

func (l Lesson) questionSpeech() []part {
	return []part{{Text: "Can you use"}, {Text: l.Head, Kana: l.Kana}, {Text: "in a sentence?"}}
}

// teacherSpeech should take 3 to 4 seconds: long enough to follow, short enough to keep the viewer.
func (l Lesson) teacherSpeech() []part {
	return []part{{Text: render.TeacherAsks + ",", Pause: 0.2}, {Text: strings.TrimRight(l.Teacher, ".,!?") + "?", Pause: 0.2}}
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
		if j.lesson.Teacher != "" {
			j.clip.TeacherVoice, j.clip.TeacherFrames = filepath.Join(j.work, "teacher.wav"), filepath.Join(j.work, "teacher")
			texts = append(texts, speech{j.clip.TeacherVoice, j.lesson.teacherSpeech()})
		}
		for _, s := range texts {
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
		_, first := jobs[i].lesson.cardSpeech()
		for n := range c.Rows {
			c.Rows[n].At = card.Starts[first[n]]
		}
		if c.Teacher != "" {
			var teacher spoken
			if err := ReadJSON(c.TeacherVoice+".json", &teacher); err != nil {
				return err
			}
			c.TeacherTime, c.TeacherPointAt = math.Ceil(teacher.Length*30)/30, teacher.Starts[1] // whole frames
		}
		if short := 15.1 - c.Length(); short > 0 {
			c.QuestionTime += min(short, 3) // a little more time to think of an answer
		}
	}
	return nil
}
