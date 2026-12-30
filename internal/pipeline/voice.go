package pipeline

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"regexp"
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
	Ticks bool    `json:"ticks,omitempty"` // a soft clock ticks in that silence
	Other bool    `json:"other,omitempty"` // the second Japanese voice, for a conversation
}

const englishSpeed = 1.0 // of the voice model

type speech struct {
	Out   string  `json:"out"`
	Parts []part  `json:"parts"`
	Speed float64 `json:"speed"` // of the English voice
}

// spoken is what workers/speak.py writes next to each WAV.
type spoken struct {
	Parts  []part    `json:"parts"`
	Speed  float64   `json:"speed"`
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
		romaji, _ := spacedRomaji(s.Parts[i].Kana) // checked when the clip was prepared
		for _, w := range s.Words[i] {
			out = append(out, render.Word{Text: w.Text, At: w.At, Japanese: s.Parts[i].Kana != "", Romaji: romaji})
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

// cardSpeech reads the board: the rows, then the conversation.
// first holds the position of each row's first part, then of the "where" and of each line of the conversation.
func (l Lesson) cardSpeech() (parts []part, first []int) {
	for i, r := range l.rows() {
		first = append(first, len(parts))
		says := strings.TrimRight(r.English, ".") + "."
		if i == 0 { // once is enough, the board shows that the others are meanings too
			says = "It means, " + l.spokenMeaning() + "."
		}
		explain, _ := splitExplain(r.Explain)
		parts = append(parts, part{Text: r.Ja, Kana: r.Kana, Pause: 0.2}, part{Text: says, Pause: 0.3})
		parts = append(parts, explain...)
		parts[len(parts)-1].Pause = 0.35
	}
	if l.Talk != nil {
		first = append(first, len(parts))
		parts = append(parts, part{Text: l.Talk.Where, Pause: 0.3})
		for i, r := range l.Talk.Lines {
			first = append(first, len(parts))
			parts = append(parts, part{Text: r.Ja, Kana: r.Kana, Other: i == 0, Pause: 0.5}) // time to read the English
		}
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
	key := func(a *act, at float64, pose string) { a.Keys = append(a.Keys, [2]any{at, pose}) }
	for i, r := range c.Rows { // he points at the new text, says what it means, then explains it
		key(&card, r.At, "point")
		key(&card, r.MeansAt, "talk")
		if len(r.Says) > 0 && i == 0 {
			key(&card, r.Says[0].At, "explain")
		}
		card.Pictures = append(card.Pictures, [2]any{r.At, r.Picture})
	}
	if len(c.Talk) > 0 { // others speak now, he listens
		card.Pictures = append(card.Pictures, [2]any{c.TalkSays[0].At, ""})
		key(&card, c.TalkSays[0].At, "talk")
		key(&card, c.Talk[0].At, "idle")
		key(&card, c.Talk[len(c.Talk)-1].At, "happy")
	}
	quiz := act{Voice: c.QuestionVoice, Out: c.QuizFrames, Seconds: c.QuestionTime, Width: render.CardTeacher, Outfit: j.outfit}
	key(&quiz, 0, "talk")
	key(&quiz, c.ThinkAt, "think")
	key(&quiz, c.AnswerAt, "happy")
	if len(c.WhySays) > 0 {
		key(&quiz, c.WhySays[0].At, "talk")
		key(&quiz, c.QuestionTime-0.7, "happy")
	}
	out := []act{card, quiz}
	if c.Teacher != "" {
		end := "point"
		if warning.MatchString(j.lesson.Ask) {
			end = "warn"
		}
		out = append(out, act{Voice: c.TeacherVoice, Out: c.TeacherFrames, Seconds: c.TeacherTime, Width: 1080, Rise: true, Outfit: j.outfit,
			Keys: [][2]any{{0, "surprised"}, {0.6, "talk"}, {c.TeacherPointAt - 0.1, end}}})
	}
	return out
}

// warning finds openings about a mistake: "Don't say ...", "... is too casual!"
var warning = regexp.MustCompile(`(?i)\b(don't|stop|never|too|wrong)\b`)

const thinkTime = 2.2 // seconds to choose an answer, after the question was read

// questionSpeech asks the quiz, waits, and answers it. The answer is part number answer.
func (l Lesson) questionSpeech() (parts []part, answer int) {
	q := l.quiz()
	parts, _ = splitExplain(q.Ask)
	last := &parts[len(parts)-1]
	last.Pause, last.Ticks = thinkTime, true
	answer = len(parts)
	parts = append(parts, part{Text: q.Right, Kana: findRow(l.rows(), q.Right).Kana, Pause: 0.3})
	why, _ := splitExplain(q.Why)
	return append(parts, why...), answer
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

// wholeFrames rounds a length up to full video frames, so sound and picture end together.
func wholeFrames(seconds float64) float64 { return math.Ceil(seconds*30-1e-6) / 30 }

// addVoices speaks all texts in one run of the voice model and sets the card and question lengths.
func addVoices(ctx context.Context, jobs []job, dir string, force bool) error {
	var todo []speech
	for i := range jobs {
		j := &jobs[i]
		j.clip.CardVoice, j.clip.QuestionVoice = filepath.Join(j.work, "card.wav"), filepath.Join(j.work, "question.wav")
		cardParts, _ := j.lesson.cardSpeech()
		j.clip.CardFrames = filepath.Join(j.work, "card")
		j.clip.QuizFrames = filepath.Join(j.work, "quiz")
		quizParts, _ := j.lesson.questionSpeech()
		texts := []speech{{j.clip.CardVoice, cardParts, englishSpeed}, {j.clip.QuestionVoice, quizParts, englishSpeed}}
		if j.lesson.Ask != "" {
			j.clip.TeacherVoice, j.clip.TeacherFrames = filepath.Join(j.work, "teacher.wav"), filepath.Join(j.work, "teacher")
			parts, _ := j.lesson.teacherSpeech()
			texts = append(texts, speech{j.clip.TeacherVoice, parts, englishSpeed})
		}
		for _, s := range texts {
			var old spoken
			if force || !exists(s.Out) || ReadJSON(s.Out+".json", &old) != nil || old.Speed != s.Speed || !reflect.DeepEqual(old.Parts, s.Parts) || len(old.Words) != len(s.Parts) {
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
		c.CardTime, c.QuestionTime = wholeFrames(card.Length+0.2), wholeFrames(question.Length+0.9)
		_, first := jobs[i].lesson.cardSpeech()
		first = append(first, len(card.Parts))
		for n := range c.Rows {
			r, at := &c.Rows[n], first[n] // the parts of a row: the Japanese, "means, ...", the explanation
			r.At, r.MeansAt, r.Says = card.Starts[at], card.Words[at+1][0].At, card.words(at+2, first[n+1])
		}
		if len(c.Talk) > 0 {
			talk := first[len(c.Rows):]
			c.TalkSays = card.words(talk[0], talk[0]+1)
			for n := range c.Talk {
				c.Talk[n].At = card.Starts[talk[n+1]]
			}
		}
		c.SplitAt = c.CardTime
		if len(first) > len(c.Rows)+1 || len(c.Rows) > 1 { // the replay comes when the first row is explained
			c.SplitAt = math.Floor(card.Starts[first[1]]*30) / 30
		}
		_, answer := jobs[i].lesson.questionSpeech()
		c.AskSays, c.WhySays = question.words(0, answer), question.words(answer+1, len(question.Parts))
		c.AnswerAt = question.Starts[answer]
		c.ThinkAt = c.AnswerAt - thinkTime
		if c.Teacher != "" {
			var teacher spoken
			if err := ReadJSON(c.TeacherVoice+".json", &teacher); err != nil {
				return err
			}
			_, point := jobs[i].lesson.teacherSpeech()
			c.TeacherTime, c.TeacherPointAt = wholeFrames(teacher.Length), teacher.Starts[point]
			c.TeacherSays, c.TeacherPhrase = teacher.words(0, len(teacher.Parts)), len(teacher.words(0, point))
		}
		if short := 15.1 - c.Length(); short > 0 {
			c.QuestionTime += wholeFrames(min(short, 3))
		}
	}
	return nil
}
