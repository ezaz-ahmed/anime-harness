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

func TestParseConvertedSRT(t *testing.T) {
	in := `Dialogue: 0,0:00:01.00,0:00:02.00,Subtitle,,0,0,0,,[door opens]
Dialogue: 0,0:00:03.00,0:00:04.00,Subtitle,,0,0,0,,(TARO) Run!
Dialogue: 0,0:00:05.00,0:00:06.00,Subtitle,,0,0,0,,♪ la la ♪
Dialogue: 0,0:00:05.00,0:00:06.00,ED - English,,0,0,0,,A song
Dialogue: 0,0:00:05.00,0:00:06.00,Episode Title,,0,0,0,,The Start
Dialogue: 0,0:00:07.00,0:00:08.00,Fred,,0,0,0,,Rank up (S).
`
	cues, err := ParseASS(strings.NewReader(in), "ep01")
	if err != nil || len(cues) != 2 || cues[0].En != "Run!" || cues[1].En != "Rank up (S)." {
		t.Fatalf("got %+v %v", cues, err)
	}
}
