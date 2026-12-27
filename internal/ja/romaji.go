package ja

import "strings"

var kanaRomaji = map[string]string{
	"あ": "a", "い": "i", "う": "u", "え": "e", "お": "o",
	"か": "ka", "き": "ki", "く": "ku", "け": "ke", "こ": "ko",
	"さ": "sa", "し": "shi", "す": "su", "せ": "se", "そ": "so",
	"た": "ta", "ち": "chi", "つ": "tsu", "て": "te", "と": "to",
	"な": "na", "に": "ni", "ぬ": "nu", "ね": "ne", "の": "no",
	"は": "ha", "ひ": "hi", "ふ": "fu", "へ": "he", "ほ": "ho",
	"ま": "ma", "み": "mi", "む": "mu", "め": "me", "も": "mo",
	"や": "ya", "ゆ": "yu", "よ": "yo",
	"ら": "ra", "り": "ri", "る": "ru", "れ": "re", "ろ": "ro",
	"わ": "wa", "を": "o", "ゔ": "vu",
	"が": "ga", "ぎ": "gi", "ぐ": "gu", "げ": "ge", "ご": "go",
	"ざ": "za", "じ": "ji", "ず": "zu", "ぜ": "ze", "ぞ": "zo",
	"だ": "da", "ぢ": "ji", "づ": "zu", "で": "de", "ど": "do",
	"ば": "ba", "び": "bi", "ぶ": "bu", "べ": "be", "ぼ": "bo",
	"ぱ": "pa", "ぴ": "pi", "ぷ": "pu", "ぺ": "pe", "ぽ": "po",
	"しゃ": "sha", "しゅ": "shu", "しょ": "sho", "しぇ": "she",
	"ちゃ": "cha", "ちゅ": "chu", "ちょ": "cho", "ちぇ": "che",
	"じゃ": "ja", "じゅ": "ju", "じょ": "jo", "じぇ": "je",
	"てぃ": "ti", "でぃ": "di", "とぅ": "tu", "どぅ": "du",
	"ふぁ": "fa", "ふぃ": "fi", "ふぇ": "fe", "ふぉ": "fo",
	"うぃ": "wi", "うぇ": "we", "うぉ": "wo",
	"ゔぁ": "va", "ゔぃ": "vi", "ゔぇ": "ve", "ゔぉ": "vo",
}

// Hiragana turns katakana into hiragana and leaves everything else alone.
func Hiragana(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ァ' && r <= 'ヶ' {
			return r - 0x60
		}
		return r
	}, s)
}

// Romaji writes kana in Hepburn, letter by letter ("ou", not "ō").
// ok is false when s holds anything that is not kana.
func Romaji(s string) (out string, ok bool) {
	k := []rune(Hiragana(s))
	var b strings.Builder
	double := false // a small っ was just read
	for i := 0; i < len(k); i++ {
		switch k[i] {
		case 'っ':
			double = true
			continue
		case 'ー':
			if b.Len() == 0 {
				return "", false
			}
			b.WriteByte(b.String()[b.Len()-1])
			continue
		case 'ん':
			b.WriteByte('n')
			if i+1 < len(k) && strings.ContainsRune("あいうえおやゆよ", k[i+1]) {
				b.WriteByte('\'')
			}
			continue
		}
		var r string
		if i+1 < len(k) {
			if two := string(k[i : i+2]); kanaRomaji[two] != "" {
				r = kanaRomaji[two]
				i++
			} else if y := strings.IndexRune("ゃゅょ", k[i+1]); y >= 0 && strings.HasSuffix(kanaRomaji[string(k[i])], "i") {
				// き + ゃ = kya. Each small kana is 3 bytes long.
				base := kanaRomaji[string(k[i])]
				r = base[:len(base)-1] + []string{"ya", "yu", "yo"}[y/3]
				i++
			}
		}
		if r == "" {
			r = kanaRomaji[string(k[i])]
		}
		if r == "" {
			return "", false
		}
		if double {
			if strings.HasPrefix(r, "ch") {
				b.WriteByte('t')
			} else {
				b.WriteByte(r[0])
			}
			double = false
		}
		b.WriteString(r)
	}
	return b.String(), b.Len() > 0
}
