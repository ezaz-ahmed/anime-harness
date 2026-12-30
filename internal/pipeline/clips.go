package pipeline

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ezaz-ahmed/anime-harness/internal/ja"
	"github.com/ezaz-ahmed/anime-harness/internal/render"
)

// Series is series/<name>.json: choices made by hand for one show.
type Series struct {
	Title string   `json:"title"`
	Skip  []string `json:"skip"` // line IDs whose Japanese is wrong: never taught
	// Fix corrects words Whisper always mishears in this show: wrong text, right text.
	Fix   [][2]string     `json:"fix"`
	Clips map[string]Pick `json:"clips"`
}

// Pick forces a line into the selection. Empty fields are chosen by the harness.
type Pick struct {
	Word string `json:"word"`
	Hook string `json:"hook"`
	// Ask lets the animated teacher open the clip with these words. He points at what comes after " / ".
	Ask string `json:"ask"`
}

// Lesson is everything a finished clip says.
type Lesson struct {
	LineID   string `json:"lineId"`
	EntryID  int    `json:"entryId"`
	Word     string `json:"word"` // as spoken in the line
	Head     string `json:"head"` // as shown on the card
	Kana     string `json:"kana"`
	Romaji   string `json:"romaji"`
	Meaning  string `json:"meaning"`
	Level    string `json:"level"`
	Japanese string `json:"japanese"`
	English  string `json:"english"`
	Hook     string `json:"hook"`
	Ask      string `json:"ask,omitempty"` // the teacher opens the clip with it
	Note
	Phrase     []Row   `json:"phrase,omitempty"` // for a clip that teaches a phrase or sentence
	Question   string  `json:"question"`
	Confidence float64 `json:"confidence"`
	Scores     Scores  `json:"scores"`
}

// Note is one word of lessons/notes.json: hand-written teaching text, shared by all series.
type Note struct {
	Say            string `json:"say,omitempty"` // which JMdict gloss the voice says, when not the first
	Use            string `json:"use,omitempty"`
	Example        string `json:"example,omitempty"`
	ExampleKana    string `json:"exampleKana,omitempty"` // with spaces between words
	ExampleEnglish string `json:"exampleEnglish,omitempty"`
	ExampleSource  string `json:"exampleSource,omitempty"`
	Explain        string `json:"explain,omitempty"` // how the example differs from the word, see Row.Explain
	Icon           string `json:"icon,omitempty"`    // emoji on the board
	ExampleIcon    string `json:"exampleIcon,omitempty"`
	Talk           *Talk  `json:"talk,omitempty"`
	Quiz           *Quiz  `json:"quiz,omitempty"`
}

const (
	perEpisode = 4  // most clips from one episode, unless all clips are wanted
	sameScene  = 60 // clips closer than this many seconds share a scene
)

// LoadTools reads the dictionary files from dir.
func LoadTools(dir string) (t Tools, err error) {
	if t.Dict, err = ja.LoadDict(filepath.Join(dir, "JMdict_e_examp.gz")); err != nil {
		return t, err
	}
	if t.Levels, err = ja.LoadLevels(dir); err != nil {
		return t, err
	}
	t.Splitter, err = ja.NewSplitter()
	return t, err
}

type episode struct {
	name  string
	video string
	audio int
	lines []Line
}

type choice struct {
	Candidate
	ep     *episode
	Scores Scores
	Sense  ja.Sense
	Entry  *ja.Entry
	pick   Pick
	note   Note
	forced bool
	phrase *Phrase // set when the clip teaches a phrase, not one word
}

func (c choice) line() Line { return c.ep.lines[c.Index] }
func (c choice) total() float64 {
	return float64(2*c.Scores.Emotion+2*c.Scores.StandsAlone+c.Scores.Useful) + 2*c.Rank
}

// meaningFor is the card text: up to three glosses, those used in the subtitle first.
func meaningFor(s ja.Sense, english string) string {
	var first, rest []string
	for _, g := range s.Gloss {
		if confirmed(ja.Sense{Gloss: []string{g}}, english) {
			first = append(first, g)
		} else {
			rest = append(rest, g)
		}
	}
	return ja.Sense{Gloss: append(first, rest...)}.Meaning()
}

// confirmed reports that the English subtitle contains the dictionary meaning.
// The subtitle was made by people, so this is the best sign that Whisper heard the word right.
func confirmed(s ja.Sense, english string) bool {
	stems := func(text string) (out []string) {
		for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r < 'a' || r > 'z' }) {
			if len(w) > 2 && !strings.Contains(" the and for that this with one not you are was from into out off ", " "+w+" ") {
				out = append(out, w[:min(len(w), 5)])
			}
		}
		return out
	}
	line := stems(english)
	for _, g := range s.Gloss {
		for _, w := range stems(g) {
			if slices.Contains(line, w) {
				return true
			}
		}
	}
	return false
}

// Run turns all ingested episodes of a series into rendered clips in exportDir.
// want is the most clips to make; 0 makes every possible clip.
// Clips from lessons/phrases.json come on top of want.
// only holds line IDs with commas between them: just those clips are made, and index.csv and taught.json stay as they are.
func Run(ctx context.Context, name string, want int, only string, force bool) error {
	dir, exportDir := filepath.Join("data", name), filepath.Join("export", name)
	var series Series
	if err := ReadJSON(filepath.Join("series", name+".json"), &series); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	notes := map[string]Note{}
	if err := ReadJSON("lessons/notes.json", &notes); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var phrases []Phrase
	if err := ReadJSON("lessons/phrases.json", &phrases); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, p := range phrases {
		if err := p.check(); err != nil {
			return err
		}
	}
	tools, err := LoadTools("data/dict")
	if err != nil {
		return err
	}
	episodes, err := loadEpisodes(dir, series.Fix)
	if err != nil {
		return err
	}
	taught, err := taughtElsewhere("data", name)
	if err != nil {
		return err
	}
	repeated := map[string]bool{}
	series.Skip = append(series.Skip, songs(episodes)...)
	skip := map[string]bool{}
	for _, id := range series.Skip {
		skip[id] = true
	}
	var all []choice
	for _, ep := range episodes {
		for _, c := range tools.findPhrases(ep, phrases, skip) {
			if slices.ContainsFunc(taught, func(w taughtWord) bool { return w.Word == c.Head }) {
				repeated[c.Head] = true
				continue
			}
			all = append(all, c)
		}
		found, err := judgeEpisode(ctx, tools, ep, series, filepath.Join(dir, ep.name, "candidates.json"), force)
		if err != nil {
			return err
		}
		fmt.Printf("%s: %d usable word choices\n", ep.name, len(found))
		for _, c := range found {
			if !c.forced && c.repeats(taught) {
				repeated[c.Head] = true
				continue
			}
			var ok bool
			if c.note, ok = notes[c.Head]; !ok {
				if c.note, ok = tools.exampleFor(c.Sense, c.Head, c.Reading); !ok && !c.forced {
					continue // the voice would have nothing to explain
				}
			}
			all = append(all, c)
		}
	}
	chosen := pickBest(all, want)
	fmt.Printf("left out %d words that other series teach\nselected %d clips\n", len(repeated), len(chosen))

	var jobs []job
	for i, c := range chosen {
		folder := filepath.Join(exportDir, fmt.Sprintf("%03d-%s", i+1, c.slug()))
		j, err := c.prepare(tools, dir, folder, i)
		if err != nil {
			fmt.Printf("%s %s rejected: %v\n", c.LineID, c.Head, err)
			continue
		}
		j.outfit = i + 1 // the number of the clip, so neighbours never look the same
		jobs = append(jobs, j)
	}
	if only != "" {
		var some []job
		for _, id := range strings.Split(only, ",") {
			i := slices.IndexFunc(jobs, func(j job) bool { return j.lesson.LineID == id })
			if i < 0 {
				return fmt.Errorf("line %s is not among the selected clips", id)
			}
			some = append(some, jobs[i])
		}
		jobs = some
	}
	if err := addVoices(ctx, jobs, dir, force); err != nil {
		return err
	}
	if err := addVocals(ctx, jobs, dir, force); err != nil {
		return err
	}
	status, err := renderAll(ctx, jobs, force)
	if err != nil {
		return err
	}
	if only != "" {
		if slices.Contains(status, "failed") {
			return errors.New("not all clips were made")
		}
		return nil
	}
	if err := writeIndex(jobs, status, exportDir); err != nil {
		return err
	}
	return saveTaught(filepath.Join(dir, "taught.json"), jobs)
}

// songs lists the lines that return in three or more episodes: opening, ending and "previously on".
func songs(episodes []*episode) []string {
	key := func(l Line) string { return strings.ToLower(l.En) }
	seen := map[string]map[*episode]bool{}
	for _, ep := range episodes {
		for _, l := range ep.lines {
			if len(strings.Fields(l.En)) < 4 {
				continue // "Thank you very much!" can come back, songs have longer lines too
			}
			if seen[key(l)] == nil {
				seen[key(l)] = map[*episode]bool{}
			}
			seen[key(l)][ep] = true
		}
	}
	var out []string
	for _, ep := range episodes {
		for _, l := range ep.lines {
			if len(seen[key(l)]) >= 3 {
				out = append(out, l.ID)
			}
		}
	}
	return out
}

func loadEpisodes(dir string, fix [][2]string) ([]*episode, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "ep*", "lines.json"))
	if err != nil {
		return nil, err
	}
	var out []*episode
	for _, p := range paths { // Glob sorts by name
		ep := &episode{name: filepath.Base(filepath.Dir(p))}
		var meta Meta
		if err := errors.Join(ReadJSON(p, &ep.lines), ReadJSON(filepath.Join(filepath.Dir(p), "meta.json"), &meta)); err != nil {
			fmt.Printf("%s skipped: %v\n", ep.name, err)
			continue
		}
		ep.video, ep.audio = meta.Video, meta.Audio
		for i := range ep.lines {
			ep.lines[i].Ja = tight(ep.lines[i].Ja)
			for _, f := range fix {
				ep.lines[i].Ja = strings.ReplaceAll(ep.lines[i].Ja, f[0], f[1])
			}
		}
		out = append(out, ep)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no ingested episodes in %s, run ingest first", dir)
	}
	return out, nil
}

// pickBest ranks the season and takes the best, or all of them when want is 0: forced picks first, then by score, with the variety rules.
func pickBest(all []choice, want int) []choice {
	sort.SliceStable(all, func(i, j int) bool {
		if a, b := all[i].phrase != nil, all[j].phrase != nil; a != b {
			return a
		}
		if all[i].forced != all[j].forced {
			return all[i].forced
		}
		if a, b := all[i].note.Use != "", all[j].note.Use != ""; a != b {
			return a // words with a written explanation come first
		}
		return all[i].total() > all[j].total()
	})
	var out []choice
	perEp, usedWord := map[string]int{}, map[string]bool{}
	words := 0 // phrases do not count, they come on top
	for _, c := range all {
		if want > 0 && words == want {
			break
		}
		if usedWord[c.Head] || usedWord[c.Reading] || want > 0 && perEp[c.ep.name] >= perEpisode {
			continue
		}
		clash := false
		for _, o := range out {
			gap := o.line().Start - c.line().Start
			clash = clash || o.ep == c.ep && gap < sameScene && gap > -sameScene
		}
		if clash {
			continue
		}
		usedWord[c.Head], usedWord[c.Reading] = true, true
		if c.phrase == nil {
			words++
			perEp[c.ep.name]++
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LineID < out[j].LineID })
	return out
}

func (c choice) slug() string {
	r, _ := ja.Romaji(c.Reading)
	return strings.ReplaceAll(r, "'", "")
}

// scene opens on line i, the strong moment, and runs 2.5 s past it without cutting another line.
func scene(lines []Line, i int) (start, end float64) {
	const after = 2.5
	l := lines[i]
	end = l.End + after
	for _, o := range lines[i+1:] {
		if o.Start-0.05 < end && end < o.End {
			if o.End <= l.End+2*after {
				end = o.End // let a short line finish
			} else {
				end = max(l.End, o.Start-0.05)
			}
		}
	}
	return max(0, l.Start-0.1), end
}

type job struct {
	lesson Lesson
	clip   render.Clip
	folder string
	work   string // where the ASS file and the log go
	outfit int    // what the teacher wears
	audio  int    // position of the Japanese track among the audio tracks
}

// prepare writes the lesson and checks it. It returns an error when the clip must be rejected.
func (c choice) prepare(t Tools, dir, folder string, n int) (job, error) {
	l := c.line()
	words, ok := t.reliable(c.ep.lines, c.Index)
	if !ok {
		return job{}, errors.New("the Japanese is not clear enough")
	}
	romaji, ok := ja.Romaji(c.Reading)
	if !ok {
		return job{}, fmt.Errorf("no romaji for %q", c.Reading)
	}
	les := Lesson{LineID: c.LineID, EntryID: c.Entry.ID, Word: c.Word.Surface, Head: c.Head, Kana: c.Reading, Romaji: romaji,
		Meaning: meaningFor(c.Sense, l.En), Level: fmt.Sprintf("N%d", c.Level), Japanese: tight(l.Ja), English: strings.ToUpper(l.En[:1]) + l.En[1:],
		Confidence: l.Confidence, Scores: c.Scores, Note: c.note, Ask: c.pick.Ask}
	if c.phrase != nil {
		les.Phrase, les.Meaning, les.Level = c.phrase.Rows, c.phrase.Rows[0].English, ""
		les.Talk, les.Quiz = c.phrase.Talk, c.phrase.Quiz
		if les.Ask = c.phrase.Ask; les.Ask == "" {
			les.Ask = asks[n%len(asks)]
		}
		r, err := spacedRomaji(c.phrase.Rows[0].Kana)
		if err != nil {
			return job{}, err
		}
		les.Romaji = r
	}
	if err := les.applyNote(); err != nil {
		return job{}, err
	}
	if c.Sense.KanaUsual() {
		les.Head = c.Reading
	}
	if isKana(c.Head) {
		les.Head, les.Kana = c.Head, c.Head // katakana words keep their spelling
	}
	work := filepath.Join(dir, c.ep.name, "clips", c.LineID)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return job{}, err
	}
	saved := filepath.Join(work, "lesson.json")
	if c.pick.Hook != "" {
		les.Hook = c.pick.Hook
	}
	if err := checkExtras(les.rows(), les.Talk, les.Quiz); err != nil {
		return job{}, err
	}
	if err := writeTexts(&les, n); err != nil {
		return job{}, err
	}
	if err := WriteJSON(saved, les); err != nil {
		return job{}, err
	}

	start, end := scene(c.ep.lines, c.Index)
	clip := render.Clip{Video: c.ep.video, Start: start, End: end, LineStart: l.Start - 0.05, LineEnd: min(l.End+0.15, end),
		Line: pieces(words), Surface: les.Word, Hook: les.Hook, English: les.English,
		Head: les.Head, Romaji: les.Romaji, Teacher: les.Ask}
	if chars := l.Chars; joined(chars) == les.Japanese {
		for _, ch := range chars {
			clip.LineAt = append(clip.LineAt, ch.Start)
		}
	}
	for i, row := range les.rows() {
		r, err := spacedRomaji(row.Kana)
		if err != nil {
			return job{}, err
		}
		if i == 0 {
			row.English = les.spokenMeaning()
		}
		kana := row.shownKana()
		if row.Ja == kana {
			kana = ""
		}
		clip.Rows = append(clip.Rows, render.Row{Ja: pieces(t.Splitter.Split(row.Ja)), Kana: kana, Romaji: r, English: row.English, Picture: row.Icon})
	}
	bubble := func(r Row) render.Row { // its kana is checked by checkExtras
		romaji, _ := spacedRomaji(r.Kana)
		return render.Row{Ja: pieces(t.Splitter.Split(r.Ja)), Romaji: romaji, English: r.English}
	}
	if les.Talk != nil {
		for _, r := range les.Talk.Lines {
			clip.Talk = append(clip.Talk, bubble(r))
		}
	}
	quiz := les.quiz()
	clip.Options = []render.Row{bubble(*findRow(les.rows(), quiz.Right))}
	if quiz.Wrong != "" {
		clip.Options = append(clip.Options, bubble(*findRow(les.rows(), quiz.Wrong)))
		if n%2 == 1 { // the right answer is not always the first one
			slices.Reverse(clip.Options)
			clip.Right = 1
		}
	}
	for _, o := range c.ep.lines {
		if o.End > start+0.1 && o.Start < end-0.1 {
			text := o.En
			if o.ID == l.ID {
				text = les.English
			}
			clip.Captions = append(clip.Captions, render.Caption{Start: o.Start, End: o.End, Text: text})
		}
	}
	return job{lesson: les, clip: clip, folder: folder, work: work, audio: c.ep.audio}, nil
}

// joined is the text of the timed characters. It differs from the line when series.Fix changed the line.
func joined(chars []Char) string {
	var b strings.Builder
	for _, c := range chars {
		b.WriteString(c.Word)
	}
	return b.String()
}

// renderAll runs a small worker pool: three goroutines take jobs from one channel until it is empty.
// A channel is a safe queue between goroutines; the WaitGroup waits for all of them to finish.
func renderAll(ctx context.Context, jobs []job, force bool) ([]string, error) {
	queue := make(chan int)
	status := make([]string, len(jobs))
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				status[i] = "unreviewed"
				if err := jobs[i].render(ctx, force); err != nil {
					status[i] = "failed"
					fmt.Printf("%s failed: %v\n", jobs[i].folder, err)
					continue
				}
				fmt.Printf("%s done (%.0f s)\n", jobs[i].folder, jobs[i].clip.Length())
			}
		}()
	}
	for i := range jobs {
		queue <- i
	}
	close(queue)
	wg.Wait()
	return status, ctx.Err()
}

func writeIndex(jobs []job, status []string, exportDir string) error {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Write([]string{"clip", "episode", "time", "word", "romaji", "meaning", "japanese", "english", "format", "whisper_confidence", "status", "quality"})
	for i, j := range jobs {
		at := time.Duration(j.clip.LineStart) * time.Second
		w.Write([]string{filepath.Base(j.folder), strings.Split(j.lesson.LineID, "-")[0], at.String(), j.lesson.Head, j.lesson.Romaji, j.lesson.Meaning,
			j.lesson.Japanese, j.lesson.English, j.lesson.format(), strconv.FormatFloat(j.lesson.Confidence, 'f', 2, 64), status[i], j.qualityNote()})
	}
	w.Flush()
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(exportDir, "index.csv"), b.Bytes(), 0o644)
}

func (j job) render(ctx context.Context, force bool) error {
	if n := j.clip.Length(); n < 15 || n > 45 {
		return fmt.Errorf("length %.1f s is outside 15 to 45 s", n)
	}
	ass, err := j.clip.ASS()
	if err != nil {
		return err
	}
	assPath, log, out := filepath.Join(j.work, "clip.ass"), filepath.Join(j.work, "job.log"), filepath.Join(j.folder, "clip.mp4")
	acts := filepath.Join(j.work, "teacher-jobs.json")
	var drawn []act // stays empty for a new clip
	_ = ReadJSON(acts, &drawn)
	sameOutfit := len(drawn) > 0 && drawn[0].Outfit == j.outfit
	old, _ := os.ReadFile(assPath)
	if !force && exists(out) && exists(filepath.Join(j.folder, "cover.jpg")) && string(old) == ass && sameOutfit && !newer(j.clip.Vocals, out) {
		return nil
	}
	if err := os.MkdirAll(j.folder, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(assPath, []byte(ass), 0o644); err != nil {
		return err
	}
	defer os.RemoveAll(j.clip.CardFrames) // about 100 MB per clip
	defer os.RemoveAll(j.clip.TeacherFrames)
	defer os.RemoveAll(j.clip.QuizFrames)
	if err := WriteJSON(acts, j.acts()); err != nil {
		return err
	}
	if err := Exec(ctx, 10*time.Minute, log, "workers/.venv/bin/python", "workers/teacher.py", acts); err != nil {
		return err
	}
	if err := Exec(ctx, 10*time.Minute, log, "ffmpeg", j.clip.Args(assPath, "assets/fonts", out+".tmp")...); err != nil {
		return err
	}
	if err := os.Rename(out+".tmp", out); err != nil {
		return err
	}
	coverAt := 1.0
	if j.clip.Teacher != "" {
		coverAt = j.clip.TeacherTime - 0.3 // he points at the whole question
	}
	if err := Exec(ctx, time.Minute, log, "ffmpeg", "-nostdin", "-v", "error", "-y", "-ss", fmt.Sprintf("%.3f", coverAt), "-i", out,
		"-frames:v", "1", "-q:v", "2", filepath.Join(j.folder, "cover.jpg")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(j.folder, "post.txt"), []byte(j.lesson.post()), 0o644); err != nil {
		return err
	}
	if err := WriteJSON(filepath.Join(j.folder, "lesson.json"), j.lesson); err != nil {
		return err
	}
	return j.saveQuality(ctx, out)
}

func (l Lesson) post() string {
	word := l.Head
	if l.Head != l.Kana {
		word += "・" + l.Kana
	}
	credit := ""
	if l.ExampleSource != "" {
		credit = "\nExample sentence: " + l.ExampleSource
	}
	level, tag := "", ""
	if l.Level != "" {
		level, tag = "JLPT "+l.Level+"\n", " #jlpt #jlpt"+strings.ToLower(l.Level)
	}
	var lesson strings.Builder
	for _, r := range l.rows() {
		romaji, _ := spacedRomaji(r.Kana) // checked when the clip was prepared
		_, explain := splitExplain(r.Explain)
		sound := r.shownKana() + " / " + romaji
		if r.Ja == r.shownKana() {
			sound = romaji
		}
		fmt.Fprintf(&lesson, "%s (%s) = %s\n", r.Ja, sound, r.English)
		if explain != "" {
			fmt.Fprintln(&lesson, explain)
		}
		fmt.Fprintln(&lesson)
	}
	if l.Talk != nil {
		fmt.Fprintln(&lesson, l.Talk.Where)
		for _, r := range l.Talk.Lines {
			romaji, _ := spacedRomaji(r.Kana)
			fmt.Fprintf(&lesson, "%s (%s) = %s\n", r.Ja, romaji, r.English)
		}
		fmt.Fprintln(&lesson)
	}
	return fmt.Sprintf(`%s (%s) = %s | Learn Japanese with Anime

%s
%s

%s%s
%s

Dictionary data: JMdict, © Electronic Dictionary Research and Development Group (edrdg.org), CC BY-SA 4.0%s

#learnjapanese #japanese #anime%s #nihongo
`, word, l.Romaji, l.Meaning, l.Japanese, l.English, lesson.String(), level, l.Question, credit, tag)
}

func (l Lesson) format() string {
	if len(l.Phrase) > 0 {
		return "phrase"
	}
	return "one-line"
}
