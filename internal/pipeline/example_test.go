package pipeline

import "testing"

func TestReadAloud(t *testing.T) {
	tools := LoadToolsForTest(t)
	for _, c := range []struct{ text, head, reading, want string }{
		{"彼は駅へ急いだ", "急ぐ", "いそぐ", "かれ わ えき え いそいだ"},
		{"強い風だ", "風", "かぜ", "つよい かぜ だ"},
		{"コートを着なさい", "着る", "きる", "こーと を きなさい"},
		{"その村へはバスが通っている", "通る", "とおる", ""}, // here it is kayotte, another verb
		{"あの人は強い", "強い", "つよい", ""},        // hito, jin or nin
		{"彼は駅へ急いだ", "走る", "はしる", ""},       // not in the sentence
	} {
		got, _, ok := tools.readAloud(c.text, c.head, c.reading)
		if ok != (c.want != "") || ok && got != c.want {
			t.Errorf("%s: got %q %v, want %q", c.text, got, ok, c.want)
		}
	}
}
