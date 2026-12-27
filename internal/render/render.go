// Package render draws the captions and cards and builds the FFmpeg command.
package render

import (
	"fmt"
	"strings"
)

// SlowSpeed is the speed of the second time the line is played.
const SlowSpeed = 0.75

// Caption is one English subtitle shown during the scene. Times are episode times.
type Caption struct {
	Start, End float64
	Text       string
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
	Head, Sound        string // word card: big text, then the reading
	Meaning, Use       string
	Example            [3]string // Japanese, romaji, English; empty when there is no example
	ExampleAt          float64   // seconds into the card
	Question           string
	CardVoice          string // WAV files
	QuestionVoice      string
	CardTime           float64
	QuestionTime       float64
	QuietCard          bool // someone speaks after the scene, so only the voice is heard
}

func (c Clip) sceneLen() float64 { return c.End - c.Start }
func (c Clip) slowLen() float64  { return (c.LineEnd - c.LineStart) / SlowSpeed }

// Length is the length of the finished clip in seconds.
func (c Clip) Length() float64 {
	return c.sceneLen() + c.CardTime + c.slowLen() + c.QuestionTime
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

	card := c.sceneLen()
	slow := card + c.CardTime
	question := slow + c.slowLen()
	end := question + c.QuestionTime

	text(0, card, EnglishPieces(c.Hook), hookTop, hookBox, 84, 56, yellow, "")
	for _, q := range c.Captions {
		text(max(q.Start, c.Start)-c.Start, min(q.End, c.End)-c.Start, EnglishPieces(q.Text), capTop, capBox, 80, 46, "", "")
	}

	// The card shows the word, then changes to the example when the voice reaches it.
	fmt.Fprintf(&b, "Dialogue: 0,%s,%s,Panel,,0,0,0,,{\\pos(0,0)\\fad(150,0)\\p1}m 100 700 l 980 700 980 1244 100 1244\n", timestamp(card), timestamp(slow))
	wordEnd := slow
	if c.Example[0] != "" {
		wordEnd = card + c.ExampleAt
		text(wordEnd, slow, []string{c.Example[0]}, 715, 210, 130, 64, "", c.exampleWord())
		text(wordEnd, slow, EnglishPieces(c.Example[1]), 930, 100, 72, 44, "", "")
		text(wordEnd, slow, EnglishPieces(c.Example[2]), 1040, 190, 74, 46, "", "")
	}
	text(card, wordEnd, []string{c.Head}, 715, 210, 200, 90, yellow, "")
	text(card, wordEnd, []string{c.Sound}, 930, 100, 84, 50, "", "")
	text(card, wordEnd, EnglishPieces(c.Meaning), 1040, 190, 74, 46, "", "")
	if c.Use != "" {
		text(card, wordEnd, EnglishPieces(c.Use), hookTop, hookBox, 64, 44, "", "")
	}

	text(slow, question, EnglishPieces(c.English), hookTop, hookBox, 72, 44, "", "")
	text(slow, question, c.Line, capTop, capBox, 84, 60, "", c.Surface)
	text(question, end, EnglishPieces(c.Question), capTop, capBox, 80, 50, yellow, "")
	return b.String(), firstErr
}

// exampleWord is the longest start of the word that the example contains: 帰る is 帰 in 帰ります.
func (c Clip) exampleWord() string {
	for r := []rune(c.Head); len(r) > 0; r = r[:len(r)-1] {
		if strings.Contains(c.Example[0], string(r)) {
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
	args = append(args, "-i", c.CardVoice, "-i", c.QuestionVoice)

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
		"[bg]scale=270:480:force_original_aspect_ratio=increase,crop=270:480,gblur=sigma=9,eq=brightness=-0.12,scale=1080:1920,setsar=1[blur]",
		// 4:3 and cinema pictures keep their shape
		fmt.Sprintf("[fg]scale=1080:%d:force_original_aspect_ratio=decrease:force_divisible_by=2:flags=lanczos,setsar=1[frame]", frameEnd-frameTop),
		fmt.Sprintf("[blur][frame]overlay=(W-w)/2:%d-h/2,ass=filename=%s:fontsdir=%s,format=yuv420p[vout]", (frameTop+frameEnd)/2, assPath, fontsDir),
		"[a]acompressor=threshold=-24dB:ratio=3:attack=10:release=200,loudnorm=I=-14:TP=-1.5:LRA=11,aresample=48000[aout]",
	}
	return append(args, "-filter_complex", strings.Join(graph, ";"),
		"-map", "[vout]", "-map", "[aout]", "-r", "30",
		"-c:v", "libx264", "-preset", "medium", "-crf", "19", "-c:a", "aac", "-b:a", "192k",
		"-t", fmt.Sprintf("%.3f", c.Length()), "-movflags", "+faststart", "-f", "mp4", out)
}
