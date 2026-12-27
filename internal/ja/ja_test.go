package ja

import "testing"

func TestRomaji(t *testing.T) {
	for in, want := range map[string]string{
		"きっと": "kitto", "まっちゃ": "matcha", "きょう": "kyou", "しんよう": "shin'you",
		"ゲーム": "geemu", "ちゅうい": "chuui", "りゅう": "ryuu", "ほんとう": "hontou", "ざっし": "zasshi",
	} {
		if got, ok := Romaji(in); !ok || got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
	if _, ok := Romaji("人間"); ok {
		t.Error("kanji must not be accepted")
	}
}

func TestDictAndSplit(t *testing.T) {
	d, err := LoadDict("../../data/dict/JMdict_e_examp.gz")
	if err != nil {
		t.Skip("JMdict not downloaded:", err)
	}
	e := d.Find("きっと", "キット")
	if len(e) == 0 || e[0].ID != 1003430 || e[0].Meanings("きっと", "きっと")[0].Meaning() != "surely, undoubtedly, almost certainly" {
		t.Fatalf("kitto: %+v", e)
	}
	s, err := NewSplitter()
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range s.Split("それはきっと人間に違いない") {
		t.Logf("%+v", w)
	}
}
