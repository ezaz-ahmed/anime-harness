package pipeline

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/ezaz-ahmed/anime-harness/internal/ja"
	"github.com/ezaz-ahmed/anime-harness/internal/llm"
)

// Scores are the LLM's marks for a line, 1 to 5.
type Scores struct {
	Emotion     int `json:"emotion"`
	StandsAlone int `json:"standsAlone"`
	Useful      int `json:"useful"`
}

// judged is what candidates.json keeps for each line and word, including refusals.
type judged struct {
	LineID  string `json:"lineId"`
	Word    string `json:"word"`
	EntryID int    `json:"targetEntryId"`
	Meaning string `json:"meaning"`
	Format  string `json:"format"`
	Scores  Scores `json:"scores"`
	Reject  string `json:"reject,omitempty"`
}

const matchPrompt = `Japanese speech was written down by a machine that sometimes mishears. You get the Japanese and the official English subtitle.
Subtitles are free translations. Answer "same" when both can be the same line. Answer "different" when the Japanese is nonsense or says something else.
same:
それはきっと人間に違いない = it will most certainly be a human.
でもこのゲームで頑張れば = But if I work hard in this game,
また借金しなきゃならねえのか = Do I have to go into debt again?
納得がいかねえよ = It's not fair!
早く逃げろ = Get out of here!
different:
皮膚みつむ = One, two, three, four, five...
こんな土地置き県も許さねえクソクエスト = This damn quest won't let me discard it.
これ打ったほうが絶対に儲けられる = I can make a lot more selling it!
本当にクリア可能なのかよ = System guidance.
もかかわらず真珠を捨ててしまう = Earl Ashur? You're kidding me!`

const sensePrompt = `Choose which dictionary meaning a Japanese word has in a line. Use the English subtitle as the guide.
Answer with the number of the meaning, or "none" when no listed meaning fits the line.`

const scorePrompt = `You choose lines from anime for very short videos that teach Japanese to beginners. Give each mark from 1 to 5.
emotion: is it dramatic, funny or touching?
standsAlone: does a viewer who never saw the show understand it?
useful: could a learner say this in real life?
Good lines (4-5): "I'll never give up!", "Why didn't you tell me?", "Thank you for everything.", "I can get rich, too!", "It's not fair!"
Bad lines (1-2): "The guild rank is B.", "That item, then.", "Level 73, Swordsman.", "As for the previous matter,", "Huh?"
Use the whole range. Most lines deserve 2 or 3.`

// judgeEpisode asks the LLM about every candidate of an episode and saves the answers.
func judgeEpisode(ctx context.Context, t Tools, ep *episode, s Series, path string, force bool) ([]choice, error) {
	var saved []judged
	if !force {
		_ = ReadJSON(path, &saved) // a missing or broken file only means asking again
	}
	known := map[string]judged{}
	for _, j := range saved {
		known[j.LineID+j.Word] = j
	}
	var out []choice
	var answers []judged
	matched := map[string]bool{} // one line can hold several words, ask about it once
	for _, c := range t.Candidates(ep.lines) {
		pick, forced := s.Clips[c.LineID]
		if slices.Contains(s.Skip, c.LineID) || forced && pick.Word != "" && pick.Word != c.Head {
			continue
		}
		senses, _ := c.senses()
		if !forced && !slices.ContainsFunc(senses, func(s ja.Sense) bool { return confirmed(s, ep.lines[c.Index].En) }) {
			continue
		}
		j, ok := known[c.LineID+c.Head]
		if !ok {
			var err error
			if j, err = judge(ctx, c, ep.lines, matched); err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if errors.Is(err, llm.ErrServer) {
					return nil, err // saving this as a refusal would lose the line for good
				}
				j.Reject = err.Error()
			}
		}
		answers = append(answers, j)
		if !ok { // keep every old and new answer, so a stopped run loses nothing
			known[c.LineID+c.Head] = j
			if err := WriteJSON(path, slices.Collect(maps.Values(known))); err != nil {
				return nil, err
			}
		}
		if j.Reject != "" && !forced {
			continue
		}
		sense, entry, err := findSense(c, j)
		if err != nil || !forced && !confirmed(sense, ep.lines[c.Index].En) {
			continue
		}
		out = append(out, choice{Candidate: c, ep: ep, Scores: j.Scores, Sense: sense, Entry: entry, pick: pick, forced: forced})
	}
	return out, WriteJSON(path, answers)
}

func judge(ctx context.Context, c Candidate, lines []Line, matched map[string]bool) (judged, error) {
	l := lines[c.Index]
	j := judged{LineID: c.LineID, Word: c.Head, Format: "one-line"}
	fine := func() error { return nil }

	same, asked := matched[l.ID]
	if !asked {
		var a struct{ Answer string }
		if err := llm.Ask(ctx, matchPrompt, tight(l.Ja)+" = "+l.En, llm.Object(map[string]any{"answer": llm.OneOf("same", "different")}), &a, fine); err != nil {
			return j, err
		}
		same = a.Answer == "same"
		matched[l.ID] = same
	}
	if !same {
		j.Reject = "Japanese and English do not match"
		return j, nil
	}

	senses, entries := c.senses()
	var list strings.Builder
	options := []string{"none"}
	for i, s := range senses {
		options = append(options, strconv.Itoa(i+1))
		fmt.Fprintf(&list, "%d. %s\n", i+1, strings.Join(s.Gloss, ", "))
	}
	var m struct{ Meaning string }
	q := fmt.Sprintf("Line: %s\nSubtitle: %s\nWord: %s\n%s", tight(l.Ja), l.En, c.Head, list.String())
	if err := llm.Ask(ctx, sensePrompt, q, llm.Object(map[string]any{"meaning": llm.OneOf(options...)}), &m, fine); err != nil {
		return j, err
	}
	n, err := strconv.Atoi(m.Meaning)
	if err != nil || n < 1 || n > len(senses) {
		j.Reject = "no dictionary meaning fits"
		return j, nil
	}
	j.EntryID, j.Meaning = entries[n-1].ID, senses[n-1].Meaning()

	mark := map[string]any{"type": "integer", "minimum": 1, "maximum": 5}
	var around strings.Builder
	for i := max(0, c.Index-5); i < min(len(lines), c.Index+6); i++ {
		fmt.Fprintf(&around, "%s\n", lines[i].En)
	}
	err = llm.Ask(ctx, scorePrompt, "Scene:\n"+around.String()+"\nMark this line: "+l.En,
		llm.Object(map[string]any{"emotion": mark, "standsAlone": mark, "useful": mark}), &j.Scores, func() error {
			for _, v := range []int{j.Scores.Emotion, j.Scores.StandsAlone, j.Scores.Useful} {
				if v < 1 || v > 5 {
					return fmt.Errorf("mark %d", v)
				}
			}
			return nil
		})
	return j, err
}

// senses lists the possible meanings, with the entry of each, at most 8.
func (c Candidate) senses() (senses []ja.Sense, entries []*ja.Entry) {
	for _, e := range c.Entries {
		for _, s := range e.Meanings(c.Head, c.Reading) {
			if len(senses) < 8 {
				senses, entries = append(senses, s), append(entries, e)
			}
		}
	}
	return senses, entries
}

func findSense(c Candidate, j judged) (ja.Sense, *ja.Entry, error) {
	senses, entries := c.senses()
	for i, s := range senses {
		if entries[i].ID == j.EntryID && s.Meaning() == j.Meaning {
			return s, entries[i], nil
		}
	}
	return ja.Sense{}, nil, errors.New("meaning not in JMdict")
}

// Openings rotate between four styles: challenge, curiosity, common mistake, real-life scenario.

// asks are the teacher's openings for a phrase without one of its own. He points at what comes after " / ".
var asks = []string{
	"You can't use English. / Now say this in Japanese!",
	"Anime characters say this a lot. / Do you know what it means?",
	"This phrase is easy to get wrong. / Do you know when to use it?",
	"You're in Tokyo and someone says this. / What do they mean?",
}

// titles open the clips without the teacher. {} is the meaning of the word, [] its romaji.
var titles = []string{
	"No English! Say “{}” in Japanese",
	"You hear “[]”. What does it mean?",
	"Don't guess! What does “[]” mean?",
	"Someone in Tokyo says “[]”. What is it?",
}

// checkAsk makes sure an opening can be spoken: "You can't say {こんにちは|こんにちは}. / Now greet me!"
func checkAsk(s string) error {
	before, after, _ := strings.Cut(s, " / ")
	for _, half := range []string{before, after} {
		parts, _ := splitExplain(half)
		if len(parts) == 0 {
			return fmt.Errorf("the ask %q needs words before and after \" / \"", s)
		}
		for _, p := range parts {
			if _, err := spacedRomaji(p.Kana); err != nil {
				return fmt.Errorf("the ask %q: %w", s, err)
			}
		}
	}
	return nil
}

// writeTexts fills in the hook and the question when they were not written by hand.
// The 4B model copied the examples and invented facts about the scene, so code builds
// both from the dictionary meaning.
// n is the number of the clip: neighbours open in different ways.
func writeTexts(l *Lesson, n int) error {
	if l.Ask != "" {
		if err := checkAsk(l.Ask); err != nil {
			return err
		}
	} else if l.Hook == "" {
		l.Hook = strings.NewReplacer("{}", l.spokenMeaning(), "[]", l.Romaji).Replace(titles[n%len(titles)])
	}
	if l.Question == "" {
		l.Question = fmt.Sprintf("Can you use “%s” in a sentence?", l.Romaji)
	}
	if len(strings.Fields(l.Hook)) > 8 {
		return fmt.Errorf("the hook is over 8 words: %q", l.Hook)
	}
	return nil
}
