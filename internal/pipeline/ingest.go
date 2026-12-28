package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ezaz-ahmed/anime-harness/internal/subs"
)

// Line is one spoken line with the Japanese heard by Whisper.
type Line struct {
	subs.Cue
	Ja         string  `json:"ja"`
	Confidence float64 `json:"confidence"`
	Chars      []Char  `json:"chars"`
}

// Char is one timed character. Start and End are 0 when it could not be timed.
type Char struct {
	Word  string  `json:"word"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Score float64 `json:"score"`
}

// Meta remembers where an episode came from.
type Meta struct {
	Video string `json:"video"`
	Audio int    `json:"audio"` // position of the Japanese track among the audio tracks
}

// Ingest prepares one video, or every video in a folder: audio, English subtitles and timed Japanese lines.
// One bad episode is reported and the others continue.
func Ingest(ctx context.Context, path, seriesDir string, force bool) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	folder, only := path, ""
	if !info.IsDir() {
		folder, only = filepath.Dir(path), filepath.Base(path)
		if !hasType(only, videoTypes) {
			return fmt.Errorf("%s is not a video (%s)", only, strings.Join(videoTypes, " "))
		}
	}
	files, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	var videos []string
	for _, f := range files {
		if (only == "" || f.Name() == only) && !f.IsDir() && hasType(f.Name(), videoTypes) {
			videos = append(videos, f.Name())
		}
	}
	done, failed := 0, 0
	owner := map[string]string{}
	for _, name := range videos {
		ep := episodeOf(name)
		if ep == "" && len(videos) == 1 {
			ep = "ep01" // a film
		}
		subEp := ep
		if only != "" {
			subEp = "" // other files here can be other shows, so only the name counts
		}
		began := time.Now()
		switch {
		case ep == "":
			err = errors.New("no episode number in the file name")
		case owner[ep] != "":
			err = fmt.Errorf("same episode number as %s; use one folder and one --series per season", owner[ep])
		default:
			owner[ep] = name
			err = ingestOne(ctx, folder, name, subtitleFile(files, name, subEp), filepath.Join(seriesDir, ep), ep, force)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			failed++
			fmt.Printf("%s FAILED: %v\n", name, err)
			continue
		}
		done++
		fmt.Printf("%s ready (%s)\n", ep, time.Since(began).Round(time.Second))
	}
	if done == 0 {
		return fmt.Errorf("no episode ingested from %s (%d videos, %d failed)", path, len(videos), failed)
	}
	return nil
}

// ingestOne prepares one video. subFile is an English subtitle file next to it, or "".
func ingestOne(ctx context.Context, folder, name, subFile, dir, ep string, force bool) error {
	video, err := filepath.Abs(filepath.Join(folder, name))
	if err != nil {
		return err
	}
	out, metaPath := filepath.Join(dir, "lines.json"), filepath.Join(dir, "meta.json")
	var old Meta
	if ReadJSON(metaPath, &old) == nil && old.Video != video && (filepath.Base(old.Video) != name || exists(old.Video)) && !force {
		return fmt.Errorf("%s already holds %s; use another --series name, or --force to replace it", dir, old.Video)
	}
	streams, err := probe(ctx, video)
	if err != nil {
		return err
	}
	audioTrack, err := japaneseAudio(streams)
	if err != nil {
		return err
	}
	subTrack := englishSubs(streams)
	if subTrack < 0 && subFile == "" {
		return errors.New("no English text subtitles: put an .srt or .ass file with the same name next to the video (picture subtitles from discs cannot be read)")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := WriteJSON(metaPath, Meta{Video: video, Audio: audioTrack}); err != nil {
		return err
	}
	if !force {
		var lines []Line
		if ReadJSON(out, &lines) == nil && len(lines) > 0 {
			return nil
		}
	}
	log := filepath.Join(dir, "job.log")
	audio, ass := filepath.Join(dir, "audio.wav"), filepath.Join(dir, "en.ass")
	args := []string{"-nostdin", "-v", "error", "-y", "-i", video}
	subMap := fmt.Sprintf("0:s:%d", subTrack)
	if subTrack < 0 {
		args = append(args, "-i", filepath.Join(folder, subFile))
		subMap = "1:s:0"
	}
	args = append(args, "-map", fmt.Sprintf("0:a:%d", audioTrack), "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", audio,
		"-map", subMap, "-c:s", "ass", ass)
	if err := Exec(ctx, 10*time.Minute, log, "ffmpeg", args...); err != nil {
		return err
	}
	f, err := os.Open(ass)
	if err != nil {
		return err
	}
	defer f.Close()
	cues, err := subs.ParseASS(f, ep)
	if err != nil {
		return err
	}
	if len(cues) == 0 {
		return fmt.Errorf("no English dialogue in %s", ass)
	}
	cuesPath := filepath.Join(dir, "cues.json")
	if err := WriteJSON(cuesPath, cues); err != nil {
		return err
	}
	return Exec(ctx, 20*time.Minute, log, "workers/.venv/bin/python", "workers/align.py", audio, cuesPath, out)
}
