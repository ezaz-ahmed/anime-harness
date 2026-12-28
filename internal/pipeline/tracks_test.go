package pipeline

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEpisodeOf(t *testing.T) {
	for name, want := range map[string]string{
		"[SubsPlease] Tempal - Item no Chikara - 01v2 (1080p) [657EFD0C].mkv": "ep01",
		"Mob Psycho 100 - 05 [1080p].mkv":                                     "ep05",
		"Show.S02E11.1080p.x265.10bit.DDP5.1.mkv":                             "ep11",
		"[Group][Show][07][1080p][HEVC].mkv":                                  "ep07",
		"Show Episode 3.mp4":                                                  "ep03",
		"Show_EP12_720p.mp4":                                                  "ep12",
		"04 - The Title.mkv":                                                  "ep04",
		"One Show - 1071 (1080p).mkv":                                         "",
		"Show - 100 (1080p).mkv":                                              "ep100",
		"Film (1080p).mkv":                                                    "",
	} {
		if got := episodeOf(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func track(kind, codec, lang, title string) stream {
	s := stream{Type: kind, Codec: codec}
	s.Tags.Language, s.Tags.Title = lang, title
	return s
}

func TestTracks(t *testing.T) {
	dual := []stream{track("video", "h264", "", ""), track("audio", "aac", "eng", "English"), track("audio", "aac", "jpn", "Commentary"),
		track("audio", "aac", "jpn", ""), track("subtitle", "ass", "eng", "Signs & Songs"), track("subtitle", "hdmv_pgs_subtitle", "eng", "Full"),
		track("subtitle", "subrip", "eng", "Dubtitles"), track("subtitle", "ass", "eng", "Full Subtitles"), track("subtitle", "ass", "spa", "")}
	if a, err := japaneseAudio(dual); err != nil || a != 2 {
		t.Errorf("audio %d %v", a, err)
	}
	if s := englishSubs(dual); s != 3 {
		t.Errorf("subtitles %d", s)
	}
	if a, err := japaneseAudio([]stream{track("audio", "aac", "eng", ""), track("audio", "aac", "und", "")}); err != nil || a != 1 {
		t.Errorf("unnamed audio %d %v", a, err)
	}
	if _, err := japaneseAudio([]stream{track("audio", "aac", "eng", "")}); err == nil {
		t.Error("a dub must be refused")
	}
	if s := englishSubs([]stream{track("subtitle", "ass", "ger", "")}); s != -1 {
		t.Errorf("German subtitles used: %d", s)
	}
}

func TestSubtitleFile(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"Show - 01 [BD].mkv", "Show - 01.ja.srt", "Show - 01.srt", "Show - 02.en.ass"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := os.ReadDir(dir)
	if got := subtitleFile(files, "Show - 01 [BD].mkv", "ep01"); got != "Show - 01.srt" {
		t.Errorf("got %q", got)
	}
	if got := subtitleFile(files, "Other - 01.mkv", ""); got != "" {
		t.Errorf("subtitles of another show used: %q", got)
	}
	if got := subtitleFile(files, "Show - 03.mkv", "ep03"); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestSongs(t *testing.T) {
	var eps []*episode
	for _, id := range []string{"a", "b", "c"} {
		song, talk := Line{}, Line{}
		song.ID, song.En = id+"1", "Fly across the endless sky"
		talk.ID, talk.En = id+"2", "Only episode "+id+" says this"
		eps = append(eps, &episode{name: id, lines: []Line{song, talk}})
	}
	if got := songs(eps); len(got) != 3 || got[0] != "a1" {
		t.Errorf("got %q", got)
	}
}

func TestSeriesName(t *testing.T) {
	for path, want := range map[string]string{
		"/d/[SubsPlease] Tempal - Item no Chikara - 01v2 (1080p) [657EFD0C].mkv": "tempal-item-no-chikara-ep01",
		"/d/Show.S02E11.1080p.x265.mkv":                                          "show-ep11",
		"/d/My Show/epi1.mp4":                                                    "my-show-epi1",
		"/d/My Show/01.mkv":                                                      "my-show-01",
		"/d/Some Film (1080p).mkv":                                               "some-film",
		"/進撃/巨人.mkv":                                                             "show",
	} {
		if got := SeriesName(path, false); got != want {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
	if got := SeriesName("/d/[SubsPlease] My Show (01-12) (1080p)", true); got != "my-show" {
		t.Errorf("folder: got %q", got)
	}
}
