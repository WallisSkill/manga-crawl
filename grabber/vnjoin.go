// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Some sites' machine translations come with Vietnamese words broken up by
// spaces ("Ch ư ơ ng 800 th ủ đ ộ ng" for "Chương 800 thủ động"), and their own
// reader shows them so. JoinSplitVietnamese puts such a paragraph back together:
// it splits it into the fewest valid Vietnamese syllables, preferring syllables
// that start with a consonant. A paragraph that isn't broken is left as it is.

// vnOnsets are the consonants a syllable can start with, longest first
var vnOnsets = []string{"ngh", "ng", "nh", "ch", "gh", "gi", "kh", "ph", "qu", "th", "tr", "b", "c", "d", "đ", "g", "h", "k", "l", "m", "n", "p", "r", "s", "t", "v", "x"}

// vnNuclei are the vowel groups of a syllable, without their tone marks
var vnNuclei = map[string]bool{}

// vnCodas are the consonants a syllable can end with
var vnCodas = []string{"ch", "ng", "nh", "c", "m", "n", "p", "t", ""}

func init() {
	for _, n := range strings.Fields(`a ă â e ê i o ô ơ u ư y
		ai ao au ay âu ây eo êu ia iê iu oa oă oe oi ôi ơi ua uâ uê ui uô uơ uy ưa ưi ưu ươ yê
		iêu yêu oai oay oao oeo uây uôi ươi ươu uyê uya uyu`) {
		vnNuclei[n] = true
	}
}

// tone marks, as norm.NFD leaves them: huyền, sắc, ngã, hỏi, nặng
const (
	toneGrave = '̀'
	toneAcute = '́'
	toneTilde = '̃'
	toneHook  = '̉'
	toneDot   = '̣'
)

// vnBase strips a syllable's tone mark and lowercases it, returning the tone
// (0 for none) and whether it had more than one
func vnBase(s string) (base string, tone rune, many bool) {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch r {
		case toneGrave, toneAcute, toneTilde, toneHook, toneDot:
			if tone != 0 {
				many = true
			}
			tone = r
		default:
			b.WriteRune(r)
		}
	}
	return norm.NFC.String(b.String()), tone, many
}

// vnOpenless are the vowel groups that never end a syllable: they take a final
// consonant ("rất", never "rấ")
var vnOpenless = map[string]bool{"ă": true, "â": true, "iê": true, "yê": true, "uô": true, "ươ": true, "uâ": true, "oă": true, "uyê": true}

// vnCommonBare are frequent syllables with no consonant to start them, which
// cost no more than others ("toàn ở" over "toà nở")
var vnCommonBare = map[string]bool{}

func init() {
	for _, s := range strings.Fields("ở ý ít ai ái ăn anh ấy áo ông ở em ác ám an ăn ánh ơn uống ước im ẩn ấn ồ ôm ổn ăng ưa ưu ổ ẩm ích ốc ấm ủng ải ẩn ổi ánh ảnh") {
		vnCommonBare[s] = true
	}
}

// vnSyllable reports whether s is a valid Vietnamese syllable, whether it starts
// with a consonant, and whether it ends with one
func vnSyllable(s string) (valid, onset, coda bool) {
	base, tone, many := vnBase(s)
	if many || base == "" {
		return false, false, false
	}
	// "gì" is gi + ì, but "gìn" is g + ìn: each onset that fits is tried
	starts := []string{""}
	for _, o := range vnOnsets {
		if strings.HasPrefix(base, o) && len(base) > len(o) {
			starts = append([]string{o}, starts...)
		}
	}
	for _, o := range starts {
		rest := base[len(o):]
		for _, c := range vnCodas {
			if !strings.HasSuffix(rest, c) {
				continue
			}
			nucleus := rest[:len(rest)-len(c)]
			if !vnNuclei[nucleus] || (c == "" && vnOpenless[nucleus]) {
				continue
			}
			// a syllable closed by c, ch, p or t takes only sắc or nặng
			if (c == "c" || c == "ch" || c == "p" || c == "t") && tone != toneAcute && tone != toneDot {
				continue
			}
			// ch and nh close only a, ê, i and y; c and ng never close a bare i or ê
			last := nucleus[len(nucleus)-len(string([]rune(nucleus)[len([]rune(nucleus))-1])):]
			if (c == "ch" || c == "nh") && !strings.Contains("aêiy", last) {
				continue
			}
			if (c == "c" || c == "ng") && (nucleus == "i" || nucleus == "ê") {
				continue
			}
			return true, o != "", c != ""
		}
	}
	if base == "gi" {
		return true, true, false
	}
	return false, false, false
}

// syllableCost is what a syllable costs: a little less with a final consonant,
// more without a consonant to start it unless it's a common one
func syllableCost(word string, onset, coda bool) float64 {
	c := 1.0
	if coda {
		c -= 0.01
	}
	if !onset && !vnCommonBare[strings.ToLower(word)] {
		c += 0.4
	}
	return c
}

// vnPiece is a token of a paragraph: its letters and the punctuation around them
type vnPiece struct {
	lead, word, trail string
}

func splitPiece(token string) vnPiece {
	runes := []rune(token)
	i, j := 0, len(runes)
	for i < j && !unicode.IsLetter(runes[i]) && !unicode.IsDigit(runes[i]) {
		i++
	}
	for j > i && !unicode.IsLetter(runes[j-1]) && !unicode.IsDigit(runes[j-1]) {
		j--
	}
	return vnPiece{string(runes[:i]), string(runes[i:j]), string(runes[j:])}
}

func isLetters(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// pieceCost is what a token left alone costs. One that's no syllable, as a
// lone "h" of a broken word, costs the most, so it's joined whenever it can be;
// numbers and foreign words, which can't, cost no more than a syllable
func pieceCost(word string) float64 {
	if !isLetters(word) {
		return 1
	}
	if valid, onset, coda := vnSyllable(word); valid {
		return syllableCost(word, onset, coda)
	}
	if strings.ContainsAny(norm.NFD.String(strings.ToLower(word)), "aeiouyăâêôơư") {
		return 1
	}
	return 3
}

// maxPieces bounds the tokens one syllable is joined from ("ng ư ờ i" is 4)
const maxPieces = 6

// JoinSplitVietnamese rejoins a paragraph whose words were broken up by spaces,
// and returns any other paragraph unchanged
func JoinSplitVietnamese(paragraph string) string {
	tokens := strings.Fields(paragraph)
	if len(tokens) < 4 {
		return paragraph
	}
	pieces := make([]vnPiece, len(tokens))
	for i, t := range tokens {
		pieces[i] = splitPiece(t)
	}
	// cost[i] is the cheapest split of the first i tokens: a syllable costs 1,
	// or more without a consonant to start it, so "ch ỗ t ố i" reads "chỗ tối"
	// rather than "chỗt ối"; a token that's no syllable stays alone
	n := len(pieces)
	cost := make([]float64, n+1)
	from := make([]int, n+1)
	for i := 1; i <= n; i++ {
		cost[i], from[i] = cost[i-1]+pieceCost(pieces[i-1].word), i-1
		word := ""
		for k := i - 1; k >= 0 && i-k <= maxPieces; k-- {
			p := pieces[k]
			// punctuation inside the run ends it: "lực," can't join what follows
			if !isLetters(p.word) || (k < i-1 && p.trail != "") {
				break
			}
			if k < i-1 && pieces[k+1].lead != "" {
				break
			}
			word = p.word + word
			if k == i-1 {
				continue
			}
			valid, onset, coda := vnSyllable(word)
			if !valid {
				continue
			}
			c := cost[k] + syllableCost(word, onset, coda)
			if c < cost[i] {
				cost[i], from[i] = c, k
			}
		}
	}
	var out []string
	for i := n; i > 0; i = from[i] {
		k := from[i]
		var b strings.Builder
		b.WriteString(pieces[k].lead)
		for _, p := range pieces[k:i] {
			b.WriteString(p.word)
		}
		b.WriteString(pieces[i-1].trail)
		out = append(out, b.String())
	}
	// only a paragraph that was broken up loses many of its tokens
	if float64(len(out)) > 0.8*float64(n) {
		return paragraph
	}
	for l, r := 0, len(out)-1; l < r; l, r = l+1, r-1 {
		out[l], out[r] = out[r], out[l]
	}
	return strings.Join(out, " ")
}
