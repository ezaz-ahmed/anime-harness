package pipeline

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// verdict is one line of quality.json. A failed check does not reject the clip, it tells the reviewer where to look.
type verdict struct {
	Check string `json:"check"`
	OK    bool   `json:"ok"`
	Found string `json:"found"`
}

const (
	longestHook  = 4.1 // seconds
	longestClip  = 36.0
	longestShot  = 10.0 // seconds without a new composition
	fastestRead  = 20.0 // letters per second in the subtitles of the scene
	targetVolume = -14.0
)

// checkLesson measures the plan of the clip: hook, pacing, subtitles and quiz.
func (j job) checkLesson() (out []verdict) {
	c, t := j.clip, j.clip.Times()
	add := func(name string, ok bool, format string, args ...any) {
		out = append(out, verdict{name, ok, fmt.Sprintf(format, args...)})
	}
	if c.Teacher != "" {
		add("hook is short", c.TeacherTime <= longestHook, "%.1f s", c.TeacherTime)
	}
	add("hook asks for something", !strings.HasSuffix(strings.TrimSpace(j.lesson.Ask+j.lesson.Hook), "..."), "%s", j.lesson.Ask+j.lesson.Hook)
	add("length fits the lesson", t.End <= longestClip, "%.1f s", t.End)

	cuts := []float64{0, t.Scene, t.Board, t.Replay}
	for _, r := range c.Rows[1:] {
		cuts = append(cuts, t.Rest-c.SplitAt+r.At)
	}
	if len(c.Talk) > 0 {
		cuts = append(cuts, t.Rest-c.SplitAt+c.TalkSays[0].At)
	}
	cuts = append(cuts, t.Quiz, t.Quiz+c.AnswerAt, t.End)
	longest := 0.0
	for i := range cuts[1:] {
		longest = max(longest, cuts[i+1]-cuts[i])
	}
	add("the picture keeps changing", longest <= longestShot, "longest without a change %.1f s", longest)

	fastest := 0.0
	for _, q := range c.Captions {
		if seconds := min(q.End, c.End) - max(q.Start, c.Start); seconds > 0.3 {
			fastest = max(fastest, float64(len(q.Text))/seconds)
		}
	}
	add("subtitles can be read", fastest <= fastestRead, "%.0f letters per second", fastest)
	add("the line lights up in time", len(c.LineAt) > 0, "%d timed characters", len(c.LineAt))
	add("shown in a conversation or example", len(c.Rows) > 1 || len(c.Talk) > 0, "%d texts, %d talk lines", len(c.Rows), len(c.Talk))
	add("time to think", c.AnswerAt-c.ThinkAt >= 2, "%.1f s", c.AnswerAt-c.ThinkAt)
	add("the answer stays on screen", c.QuestionTime-c.AnswerAt >= 1.5, "%.1f s", c.QuestionTime-c.AnswerAt)
	return out
}

var volume = regexp.MustCompile(`I:\s+(-?[\d.]+) LUFS`)

// checkVideo plays the finished file once, so a broken one is found here and not after the upload.
func checkVideo(ctx context.Context, path string, length float64) []verdict {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	info, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "stream=codec_name,width,height,r_frame_rate,duration", "-of", "default=nw=1", path).CombinedOutput()
	text := string(info)
	format := err == nil
	for _, want := range []string{"codec_name=h264", "codec_name=aac", "width=1080", "height=1920", "r_frame_rate=30/1"} {
		format = format && strings.Contains(text, want)
	}
	out := []verdict{{"1080x1920, 30 fps, H.264 and AAC", format, strings.Join(strings.Fields(text), " ")}}

	drift := 0.0
	for _, f := range strings.Fields(text) {
		if s, ok := strings.CutPrefix(f, "duration="); ok {
			d, _ := strconv.ParseFloat(s, 64)
			drift = max(drift, math.Abs(d-length))
		}
	}
	out = append(out, verdict{"sound and picture are equally long", drift < 0.1, fmt.Sprintf("%.2f s apart", drift)})

	played, err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-nostats", "-xerror", "-i", path, "-af", "ebur128=framelog=quiet", "-f", "null", "-").CombinedOutput()
	out = append(out, verdict{"plays without errors", err == nil, fmt.Sprint(err)})
	loud := math.Inf(-1)
	if m := volume.FindAllStringSubmatch(string(played), -1); len(m) > 0 {
		loud, _ = strconv.ParseFloat(m[len(m)-1][1], 64)
	}
	return append(out, verdict{"about -14 LUFS", math.Abs(loud-targetVolume) <= 1.5, fmt.Sprintf("%.1f LUFS", loud)})
}

func (j job) saveQuality(ctx context.Context, video string) error {
	all := append(j.checkLesson(), checkVideo(ctx, video, j.clip.Length())...)
	for _, v := range all {
		if !v.OK {
			fmt.Printf("%s check: %s (%s)\n", j.folder, v.Check, v.Found)
		}
	}
	return WriteJSON(filepath.Join(j.folder, "quality.json"), all)
}

// qualityNote is the text for index.csv: the failed checks, or ok.
func (j job) qualityNote() string {
	var all []verdict
	if err := ReadJSON(filepath.Join(j.folder, "quality.json"), &all); err != nil {
		return "not checked"
	}
	var failed []string
	for _, v := range all {
		if !v.OK {
			failed = append(failed, v.Check+": "+v.Found)
		}
	}
	if len(failed) == 0 {
		return "ok"
	}
	return strings.Join(failed, "; ")
}
