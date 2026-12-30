package pipeline

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// vocals is one job for workers/vocals.py, which also saves it next to the WAV.
type vocals struct {
	Video  string  `json:"video"`
	Audio  int     `json:"audio"`
	Start  float64 `json:"start"`
	Length float64 `json:"length"`
	Out    string  `json:"out"`
}

// addVocals takes the music and effects out of every scene and keeps the voices.
func addVocals(ctx context.Context, jobs []job, dir string, force bool) error {
	var todo []vocals
	for i := range jobs {
		c := &jobs[i].clip
		c.Vocals = filepath.Join(jobs[i].work, "vocals.wav")
		v := vocals{Video: c.Video, Audio: jobs[i].audio, Start: c.Start, Length: c.End - c.Start, Out: c.Vocals}
		var old vocals
		if force || !exists(v.Out) || ReadJSON(v.Out+".json", &old) != nil || old != v {
			todo = append(todo, v)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	fmt.Printf("removing the music from %d scenes\n", len(todo))
	list := filepath.Join(dir, "vocals-jobs.json")
	if err := WriteJSON(list, todo); err != nil {
		return err
	}
	return Exec(ctx, 15*time.Minute, filepath.Join(dir, "voice.log"), "workers/.venv/bin/python", "workers/vocals.py", list)
}

// newer tells whether file a was written after file b.
func newer(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && x.ModTime().After(y.ModTime())
}
