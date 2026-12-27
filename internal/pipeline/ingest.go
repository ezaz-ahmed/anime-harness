package pipeline

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
}

var episodeNumber = regexp.MustCompile(`(?i)(?:S\d+E| - )(\d{2})(?:v\d)?[ .]`)

// Ingest prepares every .mkv in folder: audio, English subtitles and timed Japanese lines.
// One bad episode is reported and the others continue.
func Ingest(ctx context.Context, folder, seriesDir string, force bool) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	done, failed := 0, 0
	for _, e := range entries {
		m := episodeNumber.FindStringSubmatch(e.Name())
		if filepath.Ext(e.Name()) != ".mkv" || m == nil {
			continue
		}
		ep := "ep" + m[1]
		began := time.Now()
		if err := ingestOne(ctx, filepath.Join(folder, e.Name()), filepath.Join(seriesDir, ep), ep, force); err != nil {
			failed++
			fmt.Printf("%s FAILED: %v\n", ep, err)
			continue
		}
		done++
		fmt.Printf("%s ready (%s)\n", ep, time.Since(began).Round(time.Second))
	}
	if done == 0 {
		return fmt.Errorf("no episode ingested from %s (%d failed)", folder, failed)
	}
	return nil
}

func ingestOne(ctx context.Context, video, dir, ep string, force bool) error {
	out := filepath.Join(dir, "lines.json")
	if !force {
		var lines []Line
		if ReadJSON(out, &lines) == nil && len(lines) > 0 {
			return nil
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := WriteJSON(filepath.Join(dir, "meta.json"), Meta{Video: video}); err != nil {
		return err
	}
	log := filepath.Join(dir, "job.log")
	audio, ass := filepath.Join(dir, "audio.wav"), filepath.Join(dir, "en.ass")
	if err := Exec(ctx, 10*time.Minute, log, "ffmpeg", "-nostdin", "-v", "error", "-y", "-i", video,
		"-map", "0:a:m:language:jpn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", audio,
		"-map", "0:s:m:language:eng", "-c:s", "ass", ass); err != nil {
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
