package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// stream is one track as ffprobe describes it.
type stream struct {
	Type  string `json:"codec_type"`
	Codec string `json:"codec_name"`
	Tags  struct {
		Language string `json:"language"`
		Title    string `json:"title"`
	} `json:"tags"`
	Disposition struct {
		Forced int `json:"forced"`
	} `json:"disposition"`
}

func probe(ctx context.Context, video string) ([]stream, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_streams", "-of", "json", video).Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe %s: %w", video, err)
	}
	var p struct{ Streams []stream }
	err = json.Unmarshal(out, &p)
	return p.Streams, err
}

func (s stream) language() string {
	l := strings.ToLower(s.Tags.Language)
	title := strings.ToLower(s.Tags.Title)
	switch {
	case l == "jpn" || l == "ja" || l == "jp":
		return "ja"
	case l == "eng" || l == "en":
		return "en"
	case l != "" && l != "und":
		return l
	case strings.Contains(title, "japanese"):
		return "ja"
	case strings.Contains(title, "english"):
		return "en"
	}
	return ""
}

var (
	commentary = regexp.MustCompile(`(?i)comment`)
	partial    = regexp.MustCompile(`(?i)sign|song|forced|comment`) // not the full dialogue
	dubbed     = regexp.MustCompile(`(?i)dub|sdh|\bcc\b`)           // follows the English voices
	textSubs   = []string{"ass", "ssa", "subrip", "mov_text", "webvtt", "text"}
)

// japaneseAudio returns the position of the Japanese track among the audio tracks.
// A track without a language is used only when no track says it is Japanese.
func japaneseAudio(streams []stream) (int, error) {
	n, unnamed := -1, -1
	var found []string
	for _, s := range streams {
		if s.Type != "audio" {
			continue
		}
		n++
		found = append(found, s.language())
		if commentary.MatchString(s.Tags.Title) {
			continue
		}
		if s.language() == "ja" {
			return n, nil
		}
		if s.language() == "" && unnamed < 0 {
			unnamed = n
		}
	}
	if unnamed < 0 {
		return 0, fmt.Errorf("no Japanese audio track (languages found: %q)", found)
	}
	return unnamed, nil
}

// englishSubs returns the position of the best English dialogue track among the subtitle tracks, or -1.
func englishSubs(streams []stream) int {
	n, best, bestScore := -1, -1, 0
	for _, s := range streams {
		if s.Type != "subtitle" {
			continue
		}
		n++
		lang := s.language()
		if !slices.Contains(textSubs, s.Codec) || lang != "en" && lang != "" || partial.MatchString(s.Tags.Title) || s.Disposition.Forced == 1 {
			continue
		}
		score := 1
		if lang == "en" {
			score += 2
		}
		if !dubbed.MatchString(s.Tags.Title) {
			score++
		}
		if score > bestScore {
			best, bestScore = n, score
		}
	}
	return best
}

var (
	videoTypes = []string{".mkv", ".mp4", ".m4v", ".webm", ".avi", ".mov", ".ts", ".m2ts"}
	subTypes   = []string{".ass", ".ssa", ".srt", ".vtt"}
	langCode   = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]+)?$`)
	// The first pattern that matches wins, the surest first.
	numberIn = []*regexp.Regexp{
		regexp.MustCompile(`(?i)S\d+[ ._]?E(\d{1,3})`),
		regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:ep|episode|e)[ ._-]*(\d{1,3})(?:v\d)?(?:[^a-z0-9]|$)`),
		regexp.MustCompile(`(?i) - (\d{1,3})(?:v\d)?(?:[^a-z0-9]|$)`),
		regexp.MustCompile(`(?i)(?:^|[ ._\[-])(\d{1,3})(?:v\d)?(?:[ ._\]-]|$)`),
	}
)

func hasType(name string, types []string) bool {
	return slices.Contains(types, strings.ToLower(filepath.Ext(name)))
}

// episodeOf finds the episode number in a file name: "ep01". It is "" when there is none.
func episodeOf(name string) string {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	for _, re := range numberIn {
		if m := re.FindStringSubmatch(name); m != nil {
			n, _ := strconv.Atoi(m[1])
			return fmt.Sprintf("ep%02d", n)
		}
	}
	return ""
}

var (
	inBrackets = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)`)
	notName    = regexp.MustCompile(`[^a-z0-9]+`)
	onlyNumber = regexp.MustCompile(`^(episode|epi|ep|e|video|movie)?-?\d*$`)
)

// SeriesName makes a short name from a video or folder: "show" for a folder, "show-ep01" for one episode.
func SeriesName(path string, isDir bool) string {
	slug := func(s string) string {
		return strings.Trim(notName.ReplaceAllString(strings.ToLower(inBrackets.ReplaceAllString(s, " ")), "-"), "-")
	}
	base := filepath.Base(path)
	if isDir {
		if name := slug(base); name != "" {
			return name
		}
		return "show"
	}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	ep := episodeOf(base)
	if ep != "" {
		for _, re := range numberIn {
			if at := re.FindStringIndex(stem); at != nil {
				if before := slug(stem[:at[0]]); before != "" {
					return before + "-" + ep // what follows the number is quality and group names
				}
				break
			}
		}
	}
	name := slug(stem)
	if name == "" || onlyNumber.MatchString(name) { // "epi1.mp4" says nothing, its folder does
		name = strings.Trim(slug(filepath.Base(filepath.Dir(path)))+"-"+name, "-")
	}
	if name == "" {
		return "show"
	}
	return name
}

// subtitleFile finds an English subtitle file for the video in the same folder.
// The file has the same name or, when ep is given, the same episode number.
func subtitleFile(files []os.DirEntry, video, ep string) string {
	stem := strings.TrimSuffix(video, filepath.Ext(video))
	for _, f := range files {
		name := f.Name()
		if !hasType(name, subTypes) || !strings.HasPrefix(name, stem) && (ep == "" || episodeOf(name) != ep) {
			continue
		}
		// "Show 01.ja.srt" names its language before the last dot.
		lang := strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSuffix(name, filepath.Ext(name))), "."))
		if langCode.MatchString(lang) && !strings.HasPrefix(lang, "en") {
			continue
		}
		return name
	}
	return ""
}
