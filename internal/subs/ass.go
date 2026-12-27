// Package subs reads subtitle files.
package subs

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Cue is one spoken line. Times are in seconds from the start of the episode.
type Cue struct {
	ID    string  `json:"id"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	En    string  `json:"en"`
}

var (
	tag = regexp.MustCompile(`\{[^}]*\}`)
	// "Subtitle" is a dialogue style, so "title" must not follow a "b".
	signStyle = regexp.MustCompile(`(?i)sign|screen|(^|[^b])title|song|lyric|karaoke|(^|[^a-z])(op|ed|opening|ending)([^a-z]|$)`)
	placed    = regexp.MustCompile(`\\(pos|move|p[1-9]|k[fo]?\d)`)
	// "[door opens]" and "(TARO)" at the start of a line, from subtitles for the deaf.
	sound = regexp.MustCompile(`^[-\s]*(\[[^\]]*\]|\([^)]*\))\s*:?`)
)

// ParseASS returns the dialogue of an ASS file sorted by time, without on-screen signs.
// IDs are prefix-0001, prefix-0002, ...
func ParseASS(r io.Reader, prefix string) ([]Cue, error) {
	var cues []Cue
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20) // drawings can make very long lines
	for sc.Scan() {
		line, ok := strings.CutPrefix(sc.Text(), "Dialogue:")
		if !ok {
			continue
		}
		// Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
		f := strings.SplitN(line, ",", 10)
		if len(f) < 10 {
			return nil, fmt.Errorf("bad Dialogue line: %q", line)
		}
		if signStyle.MatchString(f[3]) || placed.MatchString(f[9]) {
			continue
		}
		start, err := seconds(f[1])
		if err != nil {
			return nil, err
		}
		end, err := seconds(f[2])
		if err != nil {
			return nil, err
		}
		text := tag.ReplaceAllString(f[9], "")
		text = strings.NewReplacer(`\N`, " ", `\n`, " ", `\h`, " ").Replace(text)
		text = strings.Join(strings.Fields(text), " ")
		text = strings.TrimSpace(sound.ReplaceAllString(text, ""))
		if text == "" || strings.ContainsAny(text, "♪♫") || end <= start {
			continue
		}
		cues = append(cues, Cue{Start: start, End: end, En: text})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(cues, func(i, j int) bool { return cues[i].Start < cues[j].Start })
	for i := range cues {
		cues[i].ID = fmt.Sprintf("%s-%04d", prefix, i+1)
	}
	return cues, nil
}

// seconds turns "0:01:20.45" into 80.45.
func seconds(s string) (float64, error) {
	p := strings.Split(strings.TrimSpace(s), ":")
	if len(p) != 3 {
		return 0, fmt.Errorf("bad time %q", s)
	}
	var total float64
	for _, part := range p {
		v, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0, fmt.Errorf("bad time %q: %w", s, err)
		}
		total = total*60 + v
	}
	return total, nil
}
