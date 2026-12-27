package subs

import (
	"strings"
	"testing"
)

func TestParseASS(t *testing.T) {
	in := `Style: Default,Arial
Dialogue: 0,0:01:20.45,0:01:24.95,screen_text,Sign,0,0,0,,{\pos(1,2)}Quest
Dialogue: 0,0:00:13.20,0:00:19.77,italics,Narr,0,0,0,,{\i1}Wait,\Nwhat?
Dialogue: 0,0:00:04.79,0:00:10.57,Default,Narr,0,0,0,,Hi.
`
	cues, err := ParseASS(strings.NewReader(in), "ep01")
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 || cues[0].En != "Hi." || cues[1].En != "Wait, what?" || cues[1].ID != "ep01-0002" || cues[1].Start != 13.2 {
		t.Fatalf("got %+v", cues)
	}
}
