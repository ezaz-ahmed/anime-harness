// Package render draws the captions and cards and builds the FFmpeg command.
package render

import (
	"fmt"
	"math"
	"strings"
)

// SlowSpeed is the speed of the second time the line is played.
const SlowSpeed = 0.75

// Caption is one English subtitle shown during the scene. Times are episode times.
type Caption struct {
	Start, End float64
	Text       string
}

// Row is one step on the board.
type Row struct {
	Ja      []string // pieces, cut where a line break is allowed
	Kana    string   // empty when Ja is kana already
	Romaji  string
	English string
	Picture string  // emoji
	At      float64 // seconds into the card
	MeansAt float64 // when the voice says the meaning
	Says    []Word  // the explanation
}

// Word is one spoken word. At is counted from the start of its voice file.
type Word struct {
	Text     string
	At       float64
	Japanese bool
	Romaji   string // shown instead of Text in the subtitles: a beginner cannot read 疲れ
}

func (w Word) shown() string {
	if w.Romaji != "" {
		return w.Romaji
	}
	return w.Text
}

// Clip is everything needed to draw one one-line clip. Times are episode times.
type Clip struct {
	Video              string
	Vocals             string  // WAV file: only the voices of the scene, from Start to End
	Start, End         float64 // the scene, it opens on the taught line
	LineStart, LineEnd float64 // the taught line, played again slowly
	Captions           []Caption
	LineAt             []float64 // when each character of Line is spoken, empty when not known
	Line               []string  // pieces of the taught line, cut where a line break is allowed
	Surface            string    // the word as written in the line
	Hook, English      string
	Head, Romaji       string  // the word, yellow wherever the board shows it
	Rows               []Row   // the board, one row at a time
	CardFrames         string  // folder of PNG frames: the teacher at the board
	SplitAt            float64 // seconds into the board: here the slow replay interrupts it
	Talk               []Row   // two lines of a conversation, after the rows
	TalkSays           []Word  // where it happens
	CardVoice          string  // WAV files
	QuestionVoice      string
	CardTime           float64
	QuestionTime       float64
	QuizFrames         string // folder of PNG frames
	Options            []Row  // the answers of the quiz; with only one, it stays hidden until AnswerAt
	Right              int    // position of the right one
	AskSays, WhySays   []Word
	ThinkAt, AnswerAt  float64 // seconds into the quiz
	Teacher            string  // his opening; empty when the clip opens on the scene
	TeacherVoice       string  // WAV file
	TeacherFrames      string  // folder of PNG frames
	TeacherTime        float64 // seconds before the scene
	TeacherPointAt     float64 // when he says the phrase
	TeacherSays        []Word  // his whole question
	TeacherPhrase      int     // position in TeacherSays of the first word he points at
}

func (c Clip) sceneLen() float64 { return wholeFrames(c.End - c.Start) }
func (c Clip) slowLen() float64  { return wholeFrames((c.LineEnd - c.LineStart) / SlowSpeed) }

// wholeFrames rounds up to full video frames. Six parts that each end inside a frame would push the text out of time.
func wholeFrames(seconds float64) float64 { return math.Ceil(seconds*30-1e-6) / 30 }

// Times are the seconds at which the parts of the finished clip begin.
type Times struct{ Scene, Board, Replay, Rest, Quiz, End float64 }

// Times lists the parts in order: opening, scene, first row of the board, slow replay, rest of the board, quiz.
func (c Clip) Times() (t Times) {
	t.Scene = c.TeacherTime
	t.Board = t.Scene + c.sceneLen()
	t.Replay = t.Board + c.SplitAt
	t.Rest = t.Replay + c.slowLen()
	t.Quiz = t.Rest + c.CardTime - c.SplitAt
	t.End = t.Quiz + c.QuestionTime
	return t
}

// Length is the length of the finished clip in seconds.
func (c Clip) Length() float64 {
	return c.Times().End
}

const header = `[Script Info]
ScriptType: v4.00+
PlayResX: 1080
PlayResY: 1920
WrapStyle: 2
ScaledBorderAndShadow: yes

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Text,Noto Sans JP,80,&H00FFFFFF,&H00FFFFFF,&H00101010,&H80000000,0,0,0,0,100,100,0,0,1,5,0,5,0,0,0,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`

const (
	yellow = `{\c&H3CD7FF&}`
	white  = `{\c&HFFFFFF&}`
	hidden = `{\alpha&HFF&}`
	shown  = `{\alpha&H00&}`
	still  = `{\fscx100\fscy100}`

	// box colors, in the order of ASS: blue, green, red
	panel     = "7A3E30"
	rightBox  = "4C8A1F"
	barColor  = "3CD7FF"
	coverBlue = "4A2017" // boardColor

	boardColor = "0x17204A" // dark blue, so yellow and white stand out
)

// slam makes a text jump from this size in percent, a little too far, then back to normal.
func slam(from int) string {
	return fmt.Sprintf(`{\fscx%d\fscy%d\t(0,80,\fscx116\fscy116)\t(80,170,\fscx100\fscy100)}`, from, from)
}

// phrases cuts an explanation into groups of two or three words. A group never crosses a comma or a full stop.
func phrases(words []Word) (out [][]Word) {
	for len(words) > 0 {
		n := 1
		for n < len(words) && !strings.ContainsAny(words[n-1].Text, ".,:;!?") {
			n++
		}
		part := words[:n]
		words = words[n:]
		for groups := (n + 2) / 3; groups > 0; groups-- { // even groups, so no word is left alone
			size := (len(part) + groups - 1) / groups
			out = append(out, part[:size])
			part = part[size:]
		}
	}
	return out
}

// ASS writes the subtitle file for the clip. It fails when a text cannot fit the safe area.
func (c Clip) ASS() (string, error) {
	var b strings.Builder
	b.WriteString(header)
	var firstErr error
	wide := textWidth
	fit := func(pieces []string, box, maxSize, minSize int) ([]string, int) {
		cleaned := make([]string, len(pieces))
		for i, p := range pieces {
			cleaned[i] = clean(p)
		}
		lines, size, err := fitWidth(cleaned, wide, box, maxSize, minSize)
		if firstErr == nil {
			firstErr = err
		}
		return lines, size
	}
	centre := 540
	line := func(from, to float64, middle, size int, out string) {
		if to > from {
			fmt.Fprintf(&b, "Dialogue: 1,%s,%s,Text,,0,0,0,,{\\pos(%d,%d)\\fs%d}%s\n", timestamp(from), timestamp(to), centre, middle, size, out)
		}
	}
	// box draws a filled rectangle with round corners behind the text.
	box := func(layer int, from, to float64, x, y, w, h, round int, color, effect string) {
		if to > from {
			fmt.Fprintf(&b, "Dialogue: %d,%s,%s,Text,,0,0,0,,{\\an7\\pos(%d,%d)\\bord0\\shad0\\1c&H%s&%s\\p1}%s\n",
				layer, timestamp(from), timestamp(to), x, y, color, effect, roundRect(w, h, round))
		}
	}
	// animated draws pieces centred in a box that starts at top. effect is an ASS tag block.
	animated := func(from, to float64, pieces []string, top, box, maxSize, minSize int, effect string) {
		lines, size := fit(pieces, box, maxSize, minSize)
		line(from, to, top+box/2, size, effect+strings.Join(lines, `\N`))
	}
	text := func(from, to float64, pieces []string, top, box, maxSize, minSize int, color, highlight string) {
		lines, size := fit(pieces, box, maxSize, minSize)
		out := strings.Join(lines, `\N`)
		if highlight != "" {
			out = strings.Replace(out, highlight, yellow+highlight+white, 1)
		}
		line(from, to, top+box/2, size, color+out)
	}
	// pop shows each word at the moment it is spoken: it jumps in, yellow, and the words before it stay.
	// It writes one event per spoken word. Words still to come already take their place, so the line does not move.
	// next is the look of the words still to come: hidden, or white when the whole sentence can be read at once.
	pop := func(words []Word, start, until float64, top, box, maxSize, minSize int, color, next string) {
		pieces := make([]string, len(words))
		for i, w := range words {
			pieces[i] = w.shown() + " "
		}
		lines, size := fit(pieces, box, maxSize, minSize)
		for now := range words {
			to := until
			if now+1 < len(words) {
				to = start + words[now+1].At
			}
			var out strings.Builder
			row, rest := 0, ""
			if len(lines) > 0 {
				rest = lines[0]
			}
			for i, p := range pieces {
				p = strings.TrimSpace(clean(p))
				if rest == "" && row+1 < len(lines) {
					row++
					rest = lines[row]
					out.WriteString(`\N`)
				} else if i > 0 {
					out.WriteString(" ")
				}
				rest = strings.TrimSpace(strings.TrimPrefix(rest, p))
				switch {
				case i < now:
					out.WriteString(color + p)
				case i == now:
					out.WriteString(yellow + slam(55) + p + still)
				default:
					out.WriteString(next + p + shown)
				}
			}
			line(start+words[now].At, to, top+box/2, size, out.String())
		}
	}
	// big is the Japanese text of a row. It crashes in from very large, and a part of it grows each time the teacher says that part.
	big := func(r Row, same string, card, to float64) {
		lines, size := fit(r.Ja, rowBox, 300, 64)
		ja := strings.Join(lines, `\N`)
		calm := yellow + ja
		if same != "" {
			calm = white + strings.Replace(ja, same, yellow+same+white, 1)
		}
		from, enter := card+r.At, `{\fscx320\fscy320\blur14\alpha&HFF&\t(0,170,0.6,\fscx92\fscy92\blur0\alpha&H00&)\t(170,300,\fscx100\fscy100)}`
		for i, w := range r.Says {
			if !w.Japanese || !strings.Contains(ja, w.Text) {
				continue
			}
			line(from, card+w.At, rowTop+rowBox/2, size, enter+calm)
			from, enter = card+w.At, ""
			until := to
			if i+1 < len(r.Says) {
				until = card + r.Says[i+1].At
			}
			line(from, until, rowTop+rowBox/2, size, white+strings.Replace(ja, w.Text, yellow+`{\t(0,120,\fscx118\fscy118)\t(120,240,\fscx112\fscy112)}`+w.Text+still+white, 1))
			from = until
		}
		line(from, to, rowTop+rowBox/2, size, enter+calm)
	}

	at := c.Times()
	opens, card := at.Scene, at.Board

	// spoken shows the line above the picture. Each character lights up when it is heard, the taught word in yellow.
	spoken := func(from, to, speed float64) {
		lines, size := fit(c.Line, hookBox, 104, 56)
		text := strings.Join(lines, `\N`)
		first := strings.Index(strings.Join(lines, ""), c.Surface)
		var out strings.Builder
		done, n, bytes := 0, 0, 0 // done: centiseconds since from
		for _, r := range text {
			if r == '\\' {
				out.WriteString(`\N`)
				continue
			}
			if r == 'N' && strings.HasSuffix(out.String(), `\N`) {
				continue
			}
			color := white
			if first >= 0 && bytes >= first && bytes < first+len(c.Surface) {
				color = yellow
			}
			if n < len(c.LineAt) {
				if due := int((c.LineAt[n] - c.LineStart) / speed * 100); due > done {
					fmt.Fprintf(&out, `{\k%d}`, due-done)
					done = due
				}
			}
			out.WriteString(color + `{\2c&H9A9A9A&\k0}` + string(r))
			n++
			bytes += len(string(r))
		}
		line(from, to, hookTop+hookBox/2, size, out.String())
	}

	if c.Teacher != "" {
		leave := opens - 0.02 // rounding must not leave his words on the first frame of the scene
		asks, phrase := c.TeacherSays[:c.TeacherPhrase], c.TeacherSays[c.TeacherPhrase:]
		var all []string
		for _, w := range asks {
			all = append(all, w.shown()+" ")
		}
		pop(asks, 0, c.TeacherPointAt, hookTop, setupBox, 104, 50, white, white) // readable from the first frame
		text(c.TeacherPointAt, leave, all, hookTop, setupBox, 104, 50, white, "")
		pop(phrase, 0, leave, phraseTop, phraseBox, 130, 50, yellow, hidden)
	}
	if c.Hook != "" {
		text(opens, card, EnglishPieces(c.Hook), hookTop, hookBox, 84, 56, yellow, "")
	} else {
		spoken(opens+c.LineStart-c.Start, card, 1)
	}
	for _, q := range c.Captions {
		text(opens+max(q.Start, c.Start)-c.Start, opens+min(q.End, c.End)-c.Start, EnglishPieces(q.Text), capTop, capBox, 80, 46, "", "")
	}

	boardEnd := at.Quiz
	if len(c.Talk) > 0 {
		boardEnd = at.Rest - c.SplitAt + c.TalkSays[0].At
	}
	for i, r := range c.Rows {
		card, to := card, boardEnd
		if i == 0 {
			to = at.Replay
		} else {
			card = at.Rest - c.SplitAt // the replay came in between
		}
		if i > 0 && i+1 < len(c.Rows) {
			to = card + c.Rows[i+1].At
		}
		// A comment is not drawn. It makes the clip render again when only the picture changes.
		fmt.Fprintf(&b, "Comment: 0,%s,%s,Text,,0,0,0,,%s\n", timestamp(card+r.At), timestamp(to), r.Picture)
		same := sharedStart(c.Head, strings.Join(r.Ja, ""))
		if i == 0 {
			same = ""
		}
		big(r, same, card, to)
		if r.Kana != "" {
			animated(card+r.At+0.15, to, []string{r.Kana}, kanaTop, kanaBox, 54, 26, `{\fad(180,0)}`)
		}
		animated(card+r.At+0.15, to, EnglishPieces(r.Romaji), romajiTop, romajiBox, 92, 44, `{\fad(180,0)}`)
		animated(card+r.MeansAt, to, EnglishPieces(r.English), englishTop, englishBox, 74, 44, slam(80))
		groups := phrases(r.Says)
		for n, g := range groups {
			until := to
			if n+1 < len(groups) {
				until = card + groups[n+1][0].At
			}
			pop(g, card, until, sayTop, sayBox, 84, 50, white, hidden)
		}
	}

	if len(c.Talk) > 0 { // two speech bubbles, one from each side
		start := at.Rest - c.SplitAt
		pop(c.TalkSays, start, at.Quiz, hookTop, whereBox, 72, 44, white, hidden)
		wide = bubbleWidth - 60
		for i, r := range c.Talk {
			x, y := 120, bubbleTop+i*(bubbleBox+30)
			if i%2 == 1 {
				x = 960 - bubbleWidth
			}
			from := start + r.At
			box(0, from, at.Quiz, x, y, bubbleWidth, bubbleBox, 44, panel, `\fad(120,0)`)
			centre = x + bubbleWidth/2
			lines, size := fit(r.Ja, 120, 116, 56)
			ja := strings.Join(lines, `\N`)
			if same := strings.Join(c.Rows[0].Ja, ""); strings.Contains(ja, same) {
				ja = strings.Replace(ja, same, yellow+same+white, 1)
			} else {
				ja = strings.Replace(ja, c.Head, yellow+c.Head+white, 1)
			}
			line(from, at.Quiz, y+14+60, size, `{\fad(120,0)}`+ja)
			animated(from, at.Quiz, EnglishPieces(r.Romaji), y+136, 60, 60, 30, `{\fad(120,0)}`)
			animated(from+0.3, at.Quiz, EnglishPieces(r.English), y+198, 60, 56, 30, `{\fad(120,0)}`)
		}
		centre, wide = 540, textWidth
	}

	spoken(at.Replay, at.Rest, SlowSpeed)
	text(at.Replay, at.Rest, []string{c.Romaji}, capTop, 80, 72, 30, "", "")
	text(at.Replay, at.Rest, EnglishPieces(c.English), capTop+84, capBox-84, 60, 36, "", "")

	// The quiz: question, answers, a bar that runs out while the viewer thinks, then the right answer in green.
	answer := at.Quiz + c.AnswerAt
	pop(c.AskSays, at.Quiz, at.End, hookTop, askBox, 84, 50, white, white)
	wide = textWidth - 60
	for i, r := range c.Options {
		y := optionTop + i*(optionBox+26)
		color, fade := rightBox, ""
		if i != c.Right {
			color, fade = panel, `{\alpha&HA0&}`
		}
		draw := func(from, to float64, look string) {
			lines, size := fit(r.Ja, 124, 120, 56)
			line(from, to, y+12+62, size, look+strings.Join(lines, `\N`))
			animated(from, to, EnglishPieces(r.Romaji), y+138, 66, 62, 30, look)
		}
		box(0, at.Quiz, answer, 120, y, textWidth, optionBox, 36, panel, "")
		if len(c.Options) > 1 {
			draw(at.Quiz, answer, "")
		} else {
			line(at.Quiz, answer, y+optionBox/2, 150, yellow+"?")
		}
		box(0, answer, at.End, 120, y, textWidth, optionBox, 36, color, strings.Trim(fade, "{}"))
		draw(answer, at.End, fade)
	}
	centre, wide = 540, textWidth
	bar := fmt.Sprintf(`\t(0,%d,\fscx0)`, int((c.AnswerAt-c.ThinkAt)*1000))
	box(0, at.Quiz+c.ThinkAt, answer, 120, barTop, textWidth, 16, 8, barColor, bar)
	groups := phrases(c.WhySays)
	for n, g := range groups {
		until := at.End
		if n+1 < len(groups) {
			until = at.Quiz + groups[n+1][0].At
		}
		pop(g, at.Quiz, until, whyTop, whyBox, 84, 50, white, hidden)
	}

	for _, cut := range []float64{at.Board, at.Replay, at.Rest, at.Quiz} { // a soft dip into the color of the board
		if cut < at.End {
			box(9, cut-0.1, cut+0.13, 0, 0, 1080, 1920, 0, coverBlue, `\fad(100,130)`)
		}
	}
	return b.String(), firstErr
}

// sharedStart is the longest start of the word that the text contains: 帰る is 帰 in 帰ります.
func sharedStart(word, text string) string {
	for r := []rune(word); len(r) > 0; r = r[:len(r)-1] {
		if strings.Contains(text, string(r)) {
			return string(r)
		}
	}
	return ""
}

// Args builds the FFmpeg arguments. assPath must not contain quotes or colons.
func (c Clip) Args(assPath, fontsDir, out string) []string {
	args := []string{"-nostdin", "-v", "error", "-y"}
	input := func(start, length float64) {
		args = append(args, "-ss", fmt.Sprintf("%.3f", start), "-t", fmt.Sprintf("%.3f", length), "-i", c.Video)
	}
	frames := func(folder string) { args = append(args, "-framerate", "30", "-i", folder+"/%04d.png") }
	input(c.Start, c.sceneLen())
	input(c.LineStart, c.LineEnd-c.LineStart)
	input(c.End-0.1, 0.1) // the frame behind the quiz
	args = append(args, "-i", c.CardVoice, "-i", c.QuestionVoice)
	frames(c.CardFrames)
	args = append(args, "-i", c.Vocals)
	frames(c.QuizFrames)

	fades := func(length float64) string {
		return fmt.Sprintf("aresample=48000,aformat=channel_layouts=stereo,apad,atrim=0:%.3f,asetpts=PTS-STARTPTS,afade=t=in:d=0.04,afade=t=out:st=%.3f:d=0.08", length, max(0, length-0.08))
	}
	// Every video part is padded with its last frame, then cut to the exact length, so sound and picture stay together.
	part := func(length float64) string {
		return fmt.Sprintf("fps=30,scale=trunc(iw*sar/2)*2:ih,setsar=1,tpad=stop_mode=clone:stop_duration=%.3f,trim=0:%.3f,setpts=PTS-STARTPTS", length, length)
	}
	const (
		blurred = "scale=270:480:force_original_aspect_ratio=increase,crop=270:480,gblur=sigma=9,eq=brightness=-0.12,scale=1080:1920,setsar=1"
		same    = "format=yuv420p,setsar=1" // concat wants equal parts
	)
	// framed puts the whole picture in the middle, in front of a blurred copy.
	framed := func(from, to string, length float64) []string {
		return []string{
			from + part(length) + ",split" + "[" + to + "b][" + to + "f]",
			"[" + to + "b]" + blurred + "[" + to + "blur]",
			// 4:3 and cinema pictures keep their shape
			fmt.Sprintf("[%sf]scale=1080:%d:force_original_aspect_ratio=decrease:force_divisible_by=2:flags=lanczos,setsar=1[%sframe]", to, frameEnd-frameTop, to),
			fmt.Sprintf("[%sblur][%sframe]overlay=(W-w)/2:%d-h/2,%s[%s]", to, to, (frameTop+frameEnd)/2, same, to),
		}
	}
	graph := append(framed("[0:v]", "v1", c.sceneLen()), framed(fmt.Sprintf("[1:v]setpts=(PTS-STARTPTS)/%.2f,", SlowSpeed), "v3", c.slowLen())...)
	graph = append(graph,
		"[6:a]asplit[said][again]", "[said]"+fades(c.sceneLen())+"[a1]",
		fmt.Sprintf("[again]atrim=%.3f:%.3f,asetpts=PTS-STARTPTS,atempo=%.2f,%s[a3]", max(0, c.LineStart-c.Start), c.LineEnd-c.Start, SlowSpeed, fades(c.slowLen())),
		fmt.Sprintf("color=c=%s:s=1080x1920:r=30:d=%.3f[plain]", boardColor, c.CardTime),
		fmt.Sprintf("[plain][5:v]overlay=(W-w)/2:%d,%s,trim=0:%.3f[board]", pictureTop, same, c.CardTime),
		"[2:v]trim=end_frame=1,"+part(c.QuestionTime)+","+blurred+",eq=brightness=-0.1[wall2]",
		fmt.Sprintf("[wall2][7:v]overlay=(W-w)/2:%d,%s[v5]", cardTeachTop, same),
		"[4:a]"+fades(c.QuestionTime)+"[a5]")
	order := "[v1][a1]"
	if rest := c.CardTime - c.SplitAt; rest > 0.01 { // the replay cuts the board in two
		graph = append(graph,
			"[board]split[b2][b4]", "[3:a]asplit[c2][c4]",
			fmt.Sprintf("[b2]trim=0:%.3f,setpts=PTS-STARTPTS[v2]", c.SplitAt), "[c2]"+fades(c.SplitAt)+"[a2]",
			fmt.Sprintf("[b4]trim=start=%.3f,setpts=PTS-STARTPTS[v4]", c.SplitAt),
			fmt.Sprintf("[c4]atrim=start=%.3f,asetpts=PTS-STARTPTS,%s[a4]", c.SplitAt, fades(rest)))
		order += "[v2][a2][v3][a3][v4][a4][v5][a5]"
	} else {
		graph = append(graph, "[board]null[v2]", "[3:a]"+fades(c.CardTime)+"[a2]")
		order += "[v2][a2][v3][a3][v5][a5]"
	}
	if c.Teacher != "" { // he stands in front of one still picture of the scene, blurred
		input((c.LineStart+c.LineEnd)/2, 0.1)
		frames(c.TeacherFrames)
		args = append(args, "-i", c.TeacherVoice)
		graph = append(graph,
			"[8:v]trim=end_frame=1,"+part(c.TeacherTime)+","+blurred+"[wall]",
			fmt.Sprintf("[wall][9:v]overlay=0:%d,%s[v0]", teacherTop, same),
			"[10:a]"+fades(c.TeacherTime)+"[a0]")
		order = "[v0][a0]" + order
	}
	graph = append(graph,
		fmt.Sprintf("%sconcat=n=%d:v=1:a=1[picture][sound]", order, strings.Count(order, "[v")),
		fmt.Sprintf("[picture]ass=filename=%s:fontsdir=%s,format=yuv420p[vout]", assPath, fontsDir),
		"[sound]acompressor=threshold=-24dB:ratio=3:attack=10:release=200,loudnorm=I=-14:TP=-1.5:LRA=11,aresample=48000[aout]")
	return append(args, "-filter_complex", strings.Join(graph, ";"),
		"-map", "[vout]", "-map", "[aout]", "-r", "30",
		"-c:v", "libx264", "-preset", "medium", "-crf", "19", "-c:a", "aac", "-b:a", "192k",
		"-t", fmt.Sprintf("%.3f", c.Length()), "-movflags", "+faststart", "-f", "mp4", out)
}
