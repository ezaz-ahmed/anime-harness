package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ezaz-ahmed/anime-harness/internal/ja"
)

func TestTaughtElsewhere(t *testing.T) {
	data, clips := t.TempDir(), t.TempDir()
	for _, s := range []string{"one", "two"} {
		if err := os.Mkdir(filepath.Join(data, s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	done := job{folder: clips, lesson: Lesson{EntryID: 1, Head: "帰る"}}
	if err := os.WriteFile(filepath.Join(clips, "clip.mp4"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	failed := job{folder: filepath.Join(clips, "none"), lesson: Lesson{EntryID: 2, Head: "強い"}}
	if err := saveTaught(filepath.Join(data, "one", "taught.json"), []job{done, failed}); err != nil {
		t.Fatal(err)
	}
	if own, err := taughtElsewhere(data, "one"); err != nil || len(own) != 0 {
		t.Errorf("a series must keep its own words: %v %v", own, err)
	}
	taught, err := taughtElsewhere(data, "two")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id   int
		head string
		want bool
	}{{1, "かえる", true}, {3, "変える", false}, {2, "強い", false}} {
		got := choice{Candidate: Candidate{Head: c.head}, Entry: &ja.Entry{ID: c.id}}.repeats(taught)
		if got != c.want {
			t.Errorf("%s: got %v", c.head, got)
		}
	}
}
