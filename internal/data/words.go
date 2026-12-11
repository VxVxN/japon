package data

import (
	"sort"
	"unicode"
	"unicode/utf8"
)

// DictWord is one entry of the phrase dictionary: a word that occurs in the
// phrase tables, with the gloss shown next to it.
type DictWord struct {
	Text        string
	Translation string
}

// phraseVocab is the segmentation lexicon of the phrase tables. Longest-match
// tokenization must consume every phrase using only these entries, so the
// dictionary stays exactly the unique words of the phrases.
var phraseVocab = []DictWord{
	{"はじめまして", "Nice to meet you."},
	{"こんにちは", "Hello."},
	{"こんばんは", "Good evening."},
	{"おはよう", "Good morning."},
	{"おいしい", "tasty"},
	{"おおきい", "big"},
	{"ちいさい", "small"},
	{"ください", "please"},
	{"あした", "tomorrow"},
	{"あかい", "red"},
	{"しろい", "white"},
	{"かばん", "bag"},
	{"ごはん", "rice"},
	{"おちゃ", "tea"},
	{"どこ", "where"},
	{"にほん", "Japan"},
	{"みず", "water"},
	{"はい", "yes"},
	{"また", "again"},
	{"くつ", "shoes"},
	{"です", "is"},
	{"ラーメン", "ramen"},
	{"アメリカ", "America"},
	{"サラダ", "salad"},
	{"ケーキ", "cake"},
	{"コート", "coat"},
	{"ピザ", "pizza"},
	{"と", "and"},
	{"は", "topic"},
	{"か", "question"},
	{"さようなら", "Goodbye."},
	{"おやすみ", "Good night."},
	{"ありがとう", "Thank you."},
	{"すみません", "Excuse me."},
	{"いいえ", "no"},
	{"パン", "bread"},
	{"にく", "meat"},
	{"さかな", "fish"},
	{"りんご", "apple"},
	{"ぎゅうにゅう", "milk"},
	{"すし", "sushi"},
	{"あおい", "blue"},
	{"くろい", "black"},
	{"ぼうし", "hat"},
	{"シャツ", "shirt"},
	{"ねこ", "cat"},
	{"いぬ", "dog"},
	{"いえ", "house"},
	{"くるま", "car"},
	{"ほん", "book"},
	{"ともだち", "friend"},
	{"せんせい", "teacher"},
	{"たかい", "expensive"},
	{"やすい", "cheap"},
	{"いただきます", "Let's eat."},
	{"ごちそうさま", "Thank you for the meal."},
	{"いってきます", "I'm off."},
	{"ただいま", "I'm home."},
	{"おかえり", "Welcome back."},
	{"みかん", "orange"},
	{"たまご", "egg"},
	{"やさい", "vegetables"},
	{"コーヒー", "coffee"},
	{"バナナ", "banana"},
	{"うどん", "udon"},
	{"ズボン", "pants"},
	{"スカート", "skirt"},
	{"くつした", "socks"},
	{"きいろい", "yellow"},
	{"めがね", "glasses"},
	{"がっこう", "school"},
	{"えき", "station"},
	{"でんしゃ", "train"},
	{"えんぴつ", "pencil"},
	{"こども", "child"},
	{"おかあさん", "mother"},
	{"おとうさん", "father"},
	{"あたらしい", "new"},
	{"ふるい", "old"},
	{"あつい", "hot"},
	{"さむい", "cold"},
	{"あまい", "sweet"},
	{"からい", "spicy"},
	{"かわいい", "cute"},
	{"みせ", "shop"},
	{"こうえん", "park"},
}

// vocabLongestFirst returns the lexicon ordered so a longer word wins over a
// word that is its prefix (かばん before か).
func vocabLongestFirst() []DictWord {
	out := append([]DictWord(nil), phraseVocab...)
	sort.Slice(out, func(i, j int) bool {
		li, lj := utf8.RuneCountInString(out[i].Text), utf8.RuneCountInString(out[j].Text)
		if li != lj {
			return li > lj
		}
		return out[i].Text < out[j].Text
	})
	return out
}

// isPhraseBreak reports punctuation and whitespace that separate words but
// are not words themselves.
func isPhraseBreak(r rune) bool {
	return unicode.Is(unicode.P, r) || unicode.IsSpace(r)
}

// TokenizePhrase splits a phrase into dictionary words. uncovered is the
// leftover text that matched no lexicon entry; it is empty when the phrase
// is fully covered.
func TokenizePhrase(phrase string) (words []string, uncovered string) {
	lex := vocabLongestFirst()
	rs := []rune(phrase)
	i := 0
	for i < len(rs) {
		if isPhraseBreak(rs[i]) {
			i++
			continue
		}
		matched := ""
		for _, e := range lex {
			wr := []rune(e.Text)
			if i+len(wr) <= len(rs) && string(rs[i:i+len(wr)]) == e.Text {
				matched = e.Text
				break
			}
		}
		if matched == "" {
			return words, string(rs[i:])
		}
		words = append(words, matched)
		i += utf8.RuneCountInString(matched)
	}
	return words, ""
}

// PhraseWords returns the distinct dictionary words of one phrase, in the
// order the longest-match tokenizer produces them. A phrase that is not fully
// covered by the lexicon still yields the words found before the gap.
func PhraseWords(phrase string) []string {
	words, _ := TokenizePhrase(phrase)
	seen := make(map[string]bool, len(words))
	out := make([]string, 0, len(words))
	for _, w := range words {
		if seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// PhraseDictionary returns every unique word that occurs in the phrase
// tables, sorted. A word is included only when tokenization of some phrase
// actually produces it.
func PhraseDictionary() []DictWord {
	gloss := make(map[string]string, len(phraseVocab))
	for _, e := range phraseVocab {
		gloss[e.Text] = e.Translation
	}
	seen := map[string]struct{}{}
	var texts []string
	for phrase := range AllPhrases() {
		words, _ := TokenizePhrase(phrase)
		for _, w := range words {
			if _, ok := seen[w]; ok {
				continue
			}
			seen[w] = struct{}{}
			texts = append(texts, w)
		}
	}
	sort.Strings(texts)
	out := make([]DictWord, len(texts))
	for i, text := range texts {
		out[i] = DictWord{Text: text, Translation: gloss[text]}
	}
	return out
}
