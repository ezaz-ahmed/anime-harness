// Package render draws the captions and cards and builds the FFmpeg command.
package render

import (
	"fmt"
	"strings"
)

// SlowSpeed is the speed of the second time the line is played.
const SlowSpeed = 0.75

// TeacherAsks is what the animated teacher says before his phrase.
const TeacherAsks = "Want to know how Japanese people say"

// Caption is one English subtitle shown during the scene. Times are episode times.
type Caption struct {
	Start, End float64
	Text       string
}

// Row is one step on the board.
type Row struct {
	Ja, Sound []string // pieces, cut where a line break is allowed
	English   string
	Picture   string  // emoji
	At        float64 // seconds into the card
	MeansAt   float64 // when the voice says the meaning
	Says      []Word  // the explanation
}

// Word is one spoken word. At is counted from the start of its voice file.
type Word struct {
	Text     string
	At       float64
	Japanese bool
}

// Clip is everything needed to draw one one-line clip. Times are episode times.
type Clip struct {
	Video              string
	Audio              int     // position of the Japanese track among the audio tracks
	Start, End         float64 // the scene, it opens on the taught line
	LineStart, LineEnd float64 // the taught line, played again slowly
	Captions           []Caption
	Line               []string // pieces of the taught line, cut where a line break is allowed
	Surface            string   // the word as written in the line
	Hook, English      string
	Head               string // the word, yellow wherever the board shows it
	Rows               []Row  // the board, one row at a time
	CardFrames         string // folder of PNG frames: the teacher at the board
	Question           string
	CardVoice          string // WAV files
	QuestionVoice      string
	CardTime           float64
	QuestionTime       float64
	QuestionSays       []Word
	Teacher            string  // the phrase he asks about; empty when the clip opens on the scene
	TeacherVoice       string  // WAV file
	TeacherFrames      string  // folder of PNG frames
	TeacherTime        float64 // seconds before the scene
	TeacherPointAt     float64 // when he says the phrase
	TeacherSays        []Word  // his whole question
	TeacherPhrase      int     // position of the first word of the phrase in TeacherSays
	QuietCard          bool    // someone speaks after the scene, so only the voice is heard
}

func (c Clip) sceneLen() float64 { return c.End - c.Start }
func (c Clip) slowLen() float64  { return (c.LineEnd - c.LineStart) / SlowSpeed }

// Length is the length of the finished clip in seconds.
func (c Clip) Length() float64 {
	return c.TeacherTime + c.sceneLen() + c.CardTime + c.slowLen() + c.QuestionTime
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
	fit := func(pieces []string, box, maxSize, minSize int) ([]string, int) {
		cleaned := make([]string, len(pieces))
		for i, p := range pieces {
			cleaned[i] = clean(p)
		}
		lines, size, err := Fit(cleaned, box, maxSize, minSize)
		if firstErr == nil {
			firstErr = err
		}
		return lines, size
	}
	line := func(from, to float64, middle, size int, out string) {
		if to > from {
			fmt.Fprintf(&b, "Dialogue: 1,%s,%s,Text,,0,0,0,,{\\pos(540,%d)\\fs%d}%s\n", timestamp(from), timestamp(to), middle, size, out)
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
	// It writes one event per spoken word. Words still to come are there but invisible, so the line does not move.
	pop := func(words []Word, start, until float64, top, box, maxSize, minSize int, color string) {
		pieces := make([]string, len(words))
		for i, w := range words {
			pieces[i] = w.Text + " "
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
					out.WriteString(hidden + p + shown)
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

	opens := c.TeacherTime
	card := opens + c.sceneLen()
	slow := card + c.CardTime
	question := slow + c.slowLen()
	end := question + c.QuestionTime

	if c.Teacher != "" {
		leave := opens - 0.02 // rounding must not leave his words on the first frame of the scene
		asks, phrase := c.TeacherSays[:c.TeacherPhrase], c.TeacherSays[c.TeacherPhrase:]
		half := (len(asks) + 1) / 2 // two even lines
		for i, part := range [][]Word{asks[:half], asks[half:]} {
			done := c.TeacherPointAt
			if i == 0 && half < len(asks) {
				done = asks[half].At
			}
			var all []string
			for _, w := range part {
				all = append(all, w.Text+" ")
			}
			pop(part, 0, done, hookTop+62*i, 62, 62, 50, white)
			text(done, leave, all, hookTop+62*i, 62, 62, 50, white, "") // only the word he says now is yellow
		}
		pop(phrase, 0, leave, phraseTop, phraseBox, 92, 50, yellow)
	}
	if c.Hook != "" {
		text(opens, card, EnglishPieces(c.Hook), hookTop, hookBox, 84, 56, yellow, "")
	}
	for _, q := range c.Captions {
		text(opens+max(q.Start, c.Start)-c.Start, opens+min(q.End, c.End)-c.Start, EnglishPieces(q.Text), capTop, capBox, 80, 46, "", "")
	}

	for i, r := range c.Rows {
		to := slow
		if i+1 < len(c.Rows) {
			to = card + c.Rows[i+1].At
		}
		// A comment is not drawn. It makes the clip render again when only the picture changes.
		fmt.Fprintf(&b, "Comment: 0,%s,%s,Text,,0,0,0,,%s\n", timestamp(card+r.At), timestamp(to), r.Picture)
		same := sharedStart(c.Head, strings.Join(r.Ja, ""))
		if i == 0 {
			same = ""
		}
		big(r, same, card, to)
		animated(card+r.At+0.15, to, r.Sound, soundTop, soundBox, 80, 40, `{\fad(180,0)}`)
		animated(card+r.MeansAt, to, EnglishPieces(r.English), englishTop, englishBox, 100, 54, slam(60))
		groups := phrases(r.Says)
		for n, g := range groups {
			until := to
			if n+1 < len(groups) {
				until = card + groups[n+1][0].At
			}
			pop(g, card, until, sayTop, sayBox, 104, 50, white)
		}
	}

	text(slow, question, EnglishPieces(c.English), hookTop, hookBox, 72, 44, "", "")
	text(slow, question, c.Line, capTop, capBox, 84, 60, "", c.Surface)
	pop(c.QuestionSays, question, end, capTop, capBox, 80, 50, white)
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
	input(c.Start, c.sceneLen())
	input(c.LineStart, c.LineEnd-c.LineStart)
	input(c.End-0.1, 0.1) // the frame to freeze
	input(c.End, c.CardTime)
	args = append(args, "-i", c.CardVoice, "-i", c.QuestionVoice, "-framerate", "30", "-i", c.CardFrames+"/%04d.png")

	underVoice := 0.12
	if c.QuietCard {
		underVoice = 0
	}
	fades := func(length float64) string {
		return fmt.Sprintf("aresample=48000,aformat=channel_layouts=stereo,apad,atrim=0:%.3f,asetpts=PTS-STARTPTS,afade=t=in:d=0.04,afade=t=out:st=%.3f:d=0.08", length, length-0.08)
	}
	// Every video part is padded with its last frame, then cut to the exact length, so sound and picture stay together.
	part := func(length float64) string {
		return fmt.Sprintf("fps=30,scale=trunc(iw*sar/2)*2:ih,setsar=1,tpad=stop_mode=clone:stop_duration=%.3f,trim=0:%.3f,setpts=PTS-STARTPTS", length, length)
	}
	const blurred = "scale=270:480:force_original_aspect_ratio=increase,crop=270:480,gblur=sigma=9,eq=brightness=-0.12,scale=1080:1920,setsar=1"
	graph := []string{
		"[0:v]" + part(c.sceneLen()) + "[v1]", fmt.Sprintf("[0:a:%d]", c.Audio) + fades(c.sceneLen()) + "[a1]",
		"[2:v]split[f1][f2]",
		"[f1]" + part(c.CardTime) + "[v2]",
		fmt.Sprintf("[3:a:%d]volume=%.2f,%s,afade=t=out:st=%.2f:d=1[under]", c.Audio, underVoice, fades(c.CardTime), c.CardTime-1),
		"[4:a]" + fades(c.CardTime) + "[voice]",
		"[under][voice]amix=inputs=2:normalize=0[a2]",
		fmt.Sprintf("[1:v]setpts=(PTS-STARTPTS)/%.2f,%s[v3]", SlowSpeed, part(c.slowLen())),
		fmt.Sprintf("[1:a:%d]atempo=%.2f,%s[a3]", c.Audio, SlowSpeed, fades(c.slowLen())),
		"[f2]" + part(c.QuestionTime) + "[v4]", "[5:a]" + fades(c.QuestionTime) + "[a4]",
		"[v1][a1][v2][a2][v3][a3][v4][a4]concat=n=4:v=1:a=1[v][a]",
		"[v]split[bg][fg]",
		"[bg]" + blurred + "[blur]",
		// 4:3 and cinema pictures keep their shape
		fmt.Sprintf("[fg]scale=1080:%d:force_original_aspect_ratio=decrease:force_divisible_by=2:flags=lanczos,setsar=1[frame]", frameEnd-frameTop),
		fmt.Sprintf("[blur][frame]overlay=(W-w)/2:%d-h/2:enable='lt(t,%.3f)+gte(t,%.3f)'[scenes]", (frameTop+frameEnd)/2, c.sceneLen(), c.sceneLen()+c.CardTime),
		fmt.Sprintf("[scenes]drawbox=w=iw:h=ih:t=fill:color=%s:enable='gte(t,%.3f)*lt(t,%.3f)'[board]", boardColor, c.sceneLen(), c.sceneLen()+c.CardTime),
		fmt.Sprintf("[6:v]setpts=PTS-STARTPTS+%.3f/TB[teach]", c.sceneLen()),
		fmt.Sprintf("[board][teach]overlay=(W-w)/2:%d:eof_action=pass:enable='gte(t,%.3f)*lt(t,%.3f)'[lesson]", pictureTop, c.sceneLen(), c.sceneLen()+c.CardTime),
	}
	picture, sound := "[lesson]", "[a]"
	if c.Teacher != "" { // he stands in front of one still picture of the scene, blurred
		input((c.LineStart+c.LineEnd)/2, 0.1)
		args = append(args, "-framerate", "30", "-i", c.TeacherFrames+"/%04d.png", "-i", c.TeacherVoice)
		graph = append(graph,
			"[7:v]trim=end_frame=1,"+part(c.TeacherTime)+","+blurred+"[wall]",
			fmt.Sprintf("[wall][8:v]overlay=0:%d,format=yuv420p,setsar=1[v0]", teacherTop),
			"[9:a]"+fades(c.TeacherTime)+"[a0]",
			"[lesson]format=yuv420p,setsar=1[v5]",
			"[v0][a0][v5][a]concat=n=2:v=1:a=1[whole][sound]")
		picture, sound = "[whole]", "[sound]"
	}
	graph = append(graph,
		fmt.Sprintf("%sass=filename=%s:fontsdir=%s,format=yuv420p[vout]", picture, assPath, fontsDir),
		sound+"acompressor=threshold=-24dB:ratio=3:attack=10:release=200,loudnorm=I=-14:TP=-1.5:LRA=11,aresample=48000[aout]")
	return append(args, "-filter_complex", strings.Join(graph, ";"),
		"-map", "[vout]", "-map", "[aout]", "-r", "30",
		"-c:v", "libx264", "-preset", "medium", "-crf", "19", "-c:a", "aac", "-b:a", "192k",
		"-t", fmt.Sprintf("%.3f", c.Length()), "-movflags", "+faststart", "-f", "mp4", out)
}
