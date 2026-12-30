package render

import (
	"fmt"
	"strings"
)

// The part of the 1080x1920 screen that apps do not cover: x 120-960, y 269-1248.
const (
	textWidth  = 840
	hookTop    = 275
	hookBox    = 150
	phraseTop  = 405 // the teacher's phrase, under his question
	phraseBox  = 110
	teacherTop = 440

	// The board with the lesson. The teacher stands below it.
	boardTop     = 255
	boardEnd     = 1060
	recapTop     = 270 // the first row, small, while a later one is explained
	recapBox     = 80
	rowTop       = 355
	rowBox       = 215
	soundTop     = 622
	soundBox     = 115
	englishTop   = 752
	englishBox   = 130
	explainTop   = 893
	explainBox   = 155
	cardTeachTop = 1010
	frameTop     = 430
	frameEnd     = 1038
	capTop       = 1050
	capBox       = 190
)

// CardTeacher is how wide the teacher is while he explains the board.
const CardTeacher = 756

// notoEm: libass font size counts line height; for Noto Sans JP a letter is size/1.448 wide.
const notoEm = 1.448

func width(s string, size int) float64 {
	em := 0.0
	for _, r := range s {
		if r >= 0x2E80 {
			em++
		} else {
			em += 0.6 // shortcut: average bold Latin letter, measure the font if text ever overflows
		}
	}
	return em * float64(size) / notoEm
}

// Fit wraps pieces (words that must stay whole) into a box, using the largest size that fits.
func Fit(pieces []string, boxHeight, maxSize, minSize int) (lines []string, size int, err error) {
	for size = maxSize; size >= minSize; size -= 2 {
		lines = []string{""}
		ok := true
		for _, p := range pieces {
			last := &lines[len(lines)-1]
			if *last != "" && width(strings.TrimSpace(*last+p), size) > textWidth {
				lines = append(lines, "")
				last = &lines[len(lines)-1]
			}
			*last += p
			ok = ok && width(strings.TrimSpace(*last), size) <= textWidth
		}
		if ok && len(lines)*size <= boxHeight {
			for i := range lines {
				lines[i] = strings.TrimSpace(lines[i])
			}
			return lines, size, nil
		}
	}
	return nil, 0, fmt.Errorf("text does not fit the safe area: %q", strings.Join(pieces, ""))
}

// EnglishPieces splits at spaces and keeps the space with the word before it.
func EnglishPieces(s string) []string { return strings.SplitAfter(strings.TrimSpace(s), " ") }

// clean stops subtitle text from being read as ASS commands.
func clean(s string) string {
	return strings.NewReplacer("{", "(", "}", ")", `\`, "/", "\n", " ").Replace(s)
}

func timestamp(s float64) string {
	cs := int(s*100 + 0.5)
	return fmt.Sprintf("%d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}
