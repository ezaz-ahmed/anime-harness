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
	setupBox   = 124
	phraseTop  = 402 // the teacher's phrase, under his question
	phraseBox  = 130
	teacherTop = 490

	// The board: a picture, one Japanese text, its kana, romaji and meaning. Under them the teacher's words, then he himself.
	pictureTop   = 262
	rowTop       = 474
	rowBox       = 280
	kanaTop      = 756
	kanaBox      = 56
	romajiTop    = 814
	romajiBox    = 98
	englishTop   = 914
	englishBox   = 100
	sayTop       = 1030
	sayBox       = 110
	cardTeachTop = 1130
	frameTop     = 430
	frameEnd     = 1038
	capTop       = 1050
	capBox       = 190

	// The conversation: where it happens, then two bubbles.
	whereBox    = 90
	bubbleTop   = 400
	bubbleBox   = 270
	bubbleWidth = 740

	// The quiz: the question, two answers, a bar that runs out, the reason.
	askBox    = 140
	optionTop = 440
	optionBox = 216
	barTop    = 928
	whyTop    = 970
	whyBox    = 120
)

// CardTeacher is how wide the teacher is while he explains the board, CardTeacherTop how far he stands below the picture.
const (
	CardTeacher    = 756
	CardTeacherTop = cardTeachTop - pictureTop
)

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
	return fitWidth(pieces, textWidth, boxHeight, maxSize, minSize)
}

func fitWidth(pieces []string, wide, boxHeight, maxSize, minSize int) (lines []string, size int, err error) {
	for size = maxSize; size >= minSize; size -= 2 {
		lines = []string{""}
		ok := true
		for _, p := range pieces {
			last := &lines[len(lines)-1]
			if *last != "" && width(strings.TrimSpace(*last+p), size) > float64(wide) {
				lines = append(lines, "")
				last = &lines[len(lines)-1]
			}
			*last += p
			ok = ok && width(strings.TrimSpace(*last), size) <= float64(wide)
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

// roundRect is an ASS drawing of a rectangle with round corners.
func roundRect(w, h, r int) string {
	k := r * 45 / 100 // how far the curve handles stay from the corner
	return fmt.Sprintf("m %d 0 l %d 0 b %d 0 %d %d %d %d l %d %d b %d %d %d %d %d %d l %d %d b %d %d 0 %d 0 %d l 0 %d b 0 %d %d 0 %d 0",
		r, w-r, w-k, w, k, w, r, w, h-r, w, h-k, w-k, h, w-r, h, r, h, k, h, h-k, h-r, r, k, k, r)
}
