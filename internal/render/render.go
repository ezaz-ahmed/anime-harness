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
	Ja, Sound        []string // pieces, cut where a line break is allowed
	English, Explain string
	At               float64 // seconds into the card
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
	Teacher            string  // the phrase he asks about; empty when the clip opens on the scene
	TeacherVoice       string  // WAV file
	TeacherFrames      string  // folder of PNG frames
	TeacherTime        float64 // seconds before the scene
	TeacherPointAt     float64 // when he says the phrase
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
Style: Panel,Noto Sans JP,20,&H18201814,&H00FFFFFF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,0,0,7,0,0,0,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`

const (
	yellow = `{\c&H3CD7FF&}`
	white  = `{\c&HFFFFFF&}`
)

// ASS writes the subtitle file for the clip. It fails when a text cannot fit the safe area.
func (c Clip) ASS() (string, error) {
	var b strings.Builder
	b.WriteString(header)
	var firstErr error
	// text draws pieces centred in a box that starts at top.
	text := func(from, to float64, pieces []string, top, box, maxSize, minSize int, color, highlight string) {
		clean1 := make([]string, len(pieces))
		for i, p := range pieces {
			clean1[i] = clean(p)
		}
		lines, size, err := Fit(clean1, box, maxSize, minSize)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		out := strings.Join(lines, `\N`)
		if highlight != "" {
			out = strings.Replace(out, highlight, yellow+highlight+white, 1)
		}
		fmt.Fprintf(&b, "Dialogue: 1,%s,%s,Text,,0,0,0,,{\\pos(540,%d)\\fs%d}%s%s\n",
			timestamp(from), timestamp(to), top+box/2, size, color, out)
	}

	opens := c.TeacherTime
	card := opens + c.sceneLen()
	slow := card + c.CardTime
	question := slow + c.slowLen()
	end := question + c.QuestionTime

	if c.Teacher != "" {
		text(0, opens, []string{"Want to know how ", "Japanese people say"}, hookTop, 120, 84, 56, "", "") // TeacherAsks in two even lines
		text(c.TeacherPointAt, opens, EnglishPieces("“"+c.Teacher+"”"), phraseTop, phraseBox, 92, 50, yellow, "")
	}
	text(opens, card, EnglishPieces(c.Hook), hookTop, hookBox, 84, 56, yellow, "")
	for _, q := range c.Captions {
		text(opens+max(q.Start, c.Start)-c.Start, opens+min(q.End, c.End)-c.Start, EnglishPieces(q.Text), capTop, capBox, 80, 46, "", "")
	}

	fmt.Fprintf(&b, "Dialogue: 0,%s,%s,Panel,,0,0,0,,{\\pos(0,0)\\fad(150,0)\\p1}m 60 %d l 1020 %d 1020 %d 60 %d\n",
		timestamp(card), timestamp(slow), boardTop, boardTop, boardEnd, boardEnd)
	for i, r := range c.Rows {
		from, to := card+r.At, slow
		if i+1 < len(c.Rows) {
			to = card + c.Rows[i+1].At
		}
		ja := strings.Join(r.Ja, "")
		same := sharedStart(c.Head, ja)
		if i == 0 || same == "" || len(r.Ja) > 1 && strings.Contains(c.Head, ja) {
			text(from, to, r.Ja, rowTop, rowBox, 210, 64, yellow, "")
		} else {
			text(from, to, r.Ja, rowTop, rowBox, 210, 64, "", same)
		}
		if i > 0 {
			first := strings.Join(c.Rows[0].Ja, "")
			recap := []string{first + " = " + c.Rows[0].English}
			if _, _, err := Fit(recap, recapBox, 62, 46); err != nil {
				recap = c.Rows[0].Ja // too long with its meaning
			}
			text(card+r.At, to, recap, recapTop, recapBox, 62, 40, "", ja)
		}
		text(from, to, r.Sound, soundTop, soundBox, 78, 46, "", "")
		text(from, to, EnglishPieces(r.English), englishTop, englishBox, 92, 54, "", "")
		if r.Explain != "" {
			text(from, to, EnglishPieces(r.Explain), explainTop, explainBox, 72, 46, "", "")
		}
	}

	text(slow, question, EnglishPieces(c.English), hookTop, hookBox, 72, 44, "", "")
	text(slow, question, c.Line, capTop, capBox, 84, 60, "", c.Surface)
	text(question, end, EnglishPieces(c.Question), capTop, capBox, 80, 50, yellow, "")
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
		fmt.Sprintf("[blur][frame]overlay=(W-w)/2:%d-h/2:enable='lt(t,%.3f)+gte(t,%.3f)'[scenes]", (frameTop+frameEnd)/2, c.sceneLen(), c.sceneLen()+c.CardTime), // the board hides the picture
		fmt.Sprintf("[6:v]setpts=PTS-STARTPTS+%.3f/TB[teach]", c.sceneLen()),
		fmt.Sprintf("[scenes][teach]overlay=(W-w)/2:%d:eof_action=pass:enable='gte(t,%.3f)*lt(t,%.3f)'[lesson]", cardTeachTop, c.sceneLen(), c.sceneLen()+c.CardTime),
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
