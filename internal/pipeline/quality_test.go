package pipeline

import (
	"testing"

	"github.com/ezaz-ahmed/anime-harness/internal/render"
)

func TestQualityFindsAStaticBoard(t *testing.T) {
	c := render.Clip{End: 4, LineEnd: 1.5, CardTime: 14, SplitAt: 6, QuestionTime: 7, ThinkAt: 2, AnswerAt: 4.2, LineAt: []float64{0}, Rows: []render.Row{{}, {At: 6}}}
	failed := func() (out []string) {
		for _, v := range (job{clip: c}).checkLesson() {
			if !v.OK {
				out = append(out, v.Check)
			}
		}
		return out
	}
	if got := failed(); len(got) != 0 {
		t.Errorf("a good clip failed: %q", got)
	}
	c.SplitAt, c.Rows[1].At = 12, 12
	if got := failed(); len(got) != 1 || got[0] != "the picture keeps changing" {
		t.Errorf("got %q", got)
	}
}
