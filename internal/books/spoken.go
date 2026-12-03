package books

// Matching ledger names written in Tamil or Devanagari script, as speech-to-text
// writes them ("சர்மா டிரேடர்ஸ்", "शर्मा ट्रेडर्स"), against the English names
// in Tally. Both sides are reduced to a consonant skeleton (first letter plus
// consonants, with sounds the scripts don't distinguish folded together), and
// compared allowing one slip in longer words.

import (
	"strings"
	"unicode"
)

var (
	taCons = map[rune]string{'க': "k", 'ங': "ng", 'ச': "s", 'ஞ': "nj", 'ட': "t", 'ண': "n", 'த': "t", 'ந': "n", 'ப': "p", 'ம': "m",
		'ய': "y", 'ர': "r", 'ல': "l", 'வ': "v", 'ழ': "l", 'ள': "l", 'ற': "r", 'ன': "n", 'ஜ': "j", 'ஷ': "sh", 'ஸ': "s", 'ஹ': "h"}
	taVowel = map[rune]string{'அ': "a", 'ஆ': "aa", 'இ': "i", 'ஈ': "ii", 'உ': "u", 'ஊ': "uu", 'எ': "e", 'ஏ': "ee", 'ஐ': "ai", 'ஒ': "o", 'ஓ': "oo", 'ஔ': "au"}
	taSign  = map[rune]string{'ா': "aa", 'ி': "i", 'ீ': "ii", 'ு': "u", 'ூ': "uu", 'ெ': "e", 'ே': "ee", 'ை': "ai", 'ொ': "o", 'ோ': "oo", 'ௌ': "au"}
	hiCons  = map[rune]string{'क': "k", 'ख': "kh", 'ग': "g", 'घ': "gh", 'ङ': "n", 'च': "ch", 'छ': "chh", 'ज': "j", 'झ': "jh", 'ञ': "n",
		'ट': "t", 'ठ': "th", 'ड': "d", 'ढ': "dh", 'ण': "n", 'त': "t", 'थ': "th", 'द': "d", 'ध': "dh", 'न': "n", 'प': "p", 'फ': "ph", 'ब': "b", 'भ': "bh",
		'म': "m", 'य': "y", 'र': "r", 'ल': "l", 'व': "v", 'श': "sh", 'ष': "sh", 'स': "s", 'ह': "h"}
	hiVowel = map[rune]string{'अ': "a", 'आ': "aa", 'इ': "i", 'ई': "ii", 'उ': "u", 'ऊ': "uu", 'ए': "e", 'ऐ': "ai", 'ओ': "o", 'औ': "au", 'ऋ': "ri", 'ऑ': "o"}
	hiSign  = map[rune]string{'ा': "aa", 'ि': "i", 'ी': "ii", 'ु': "u", 'ू': "uu", 'े': "e", 'ै': "ai", 'ो': "o", 'ौ': "au", 'ृ': "ri", 'ॉ': "o", 'ं': "n", 'ँ': "n"}
)

// Transliterate writes Tamil and Devanagari text in rough Latin letters; other
// text passes through unchanged.
func Transliterate(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		cons, isTa := taCons[r]
		if !isTa {
			cons = hiCons[r]
		}
		switch {
		case cons != "":
			b.WriteString(cons)
			next := rune(0)
			if i+1 < len(rs) {
				next = rs[i+1]
			}
			switch {
			case next == '்' || next == '्':
				i++
			case taSign[next] != "":
				b.WriteString(taSign[next])
				i++
			case hiSign[next] != "":
				b.WriteString(hiSign[next])
				i++
			case isTa || !(i+1 >= len(rs) || unicode.IsSpace(next) || unicode.IsPunct(next)): // Hindi drops the final "a"
				b.WriteString("a")
			}
		case taVowel[r] != "":
			b.WriteString(taVowel[r])
		case hiVowel[r] != "":
			b.WriteString(hiVowel[r])
		case taSign[r] != "" || hiSign[r] != "" || r == '்' || r == '्' || r == '़':
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// skeleton keeps the first letter and the consonants, folding sounds Tamil and
// Hindi spellings don't separate (k/g/c/q, t/d, p/b/f, s/sh/z/j, v/w).
func skeleton(word string) string {
	w := strings.ToLower(word)
	w = strings.NewReplacer("sh", "s", "ch", "s", "th", "t", "dh", "t", "ph", "p", "bh", "p", "kh", "k", "gh", "k", "ck", "k", "x", "ks").Replace(w)
	var b strings.Builder
	for i, r := range w {
		if !unicode.IsLetter(r) {
			continue
		}
		if i == 0 && strings.ContainsRune("aeiou", r) {
			b.WriteRune('a')
			continue
		}
		var c rune
		switch r {
		case 'a', 'e', 'i', 'o', 'u', 'h', 'y':
			continue
		case 'g', 'c', 'q':
			c = 'k'
		case 'd':
			c = 't'
		case 'b', 'f':
			c = 'p'
		case 'z', 'j':
			c = 's'
		case 'w':
			c = 'v'
		default:
			c = r
		}
		if s := b.String(); len(s) > 0 && rune(s[len(s)-1]) == c {
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

func skeletonMatch(a, b string) bool {
	if a == b {
		return len(a) >= 2
	}
	if len(a) < 4 || len(b) < 4 {
		return false
	}
	return editDistance(a, b) <= 1
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

var spokenGeneric = map[string]bool{"traders": true, "trading": true, "and": true, "sons": true, "co": true, "pvt": true, "ltd": true, "enterprises": true,
	"industries": true, "company": true, "the": true, "of": true, "a/c": true, "bank": true, "current": true, "account": true}

// MatchLedgerSpoken finds the ledger named in text written in Tamil or
// Devanagari script (or mixed with English). The first distinctive word of the
// ledger name must be there, and every other distinctive word that is there
// must agree; when two ledgers fit equally, there is no match.
func MatchLedgerSpoken(ledgers []Ledger, text string, groups ...string) (Ledger, bool) {
	var toks []string
	for _, w := range strings.FieldsFunc(Transliterate(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '&' }) {
		toks = append(toks, skeleton(w))
	}
	has := func(word string) bool {
		k := skeleton(word)
		for _, t := range toks {
			if skeletonMatch(k, t) {
				return true
			}
		}
		return false
	}
	best, bestScore, tie := Ledger{}, 0, false
	for _, l := range ledgers {
		if len(groups) > 0 && !inGroups(l.Group, groups) {
			continue
		}
		var words []string
		for _, w := range strings.Fields(strings.ToLower(l.Name)) {
			if w = strings.Trim(w, ".,()"); !spokenGeneric[w] && len(w) >= 2 {
				words = append(words, w)
			}
		}
		if len(words) == 0 || !has(words[0]) {
			continue
		}
		score := 1
		for _, w := range words[1:] {
			if has(w) {
				score++
			}
		}
		switch {
		case score > bestScore:
			best, bestScore, tie = l, score, false
		case score == bestScore:
			tie = true
		}
	}
	return best, bestScore > 0 && !tie
}

func inGroups(g string, groups []string) bool {
	for _, x := range groups {
		if g == x {
			return true
		}
	}
	return false
}
