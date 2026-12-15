package data

import (
	"sort"
	"unicode"
	"unicode/utf8"
)

// DictWord is one entry of the phrase dictionary: a word that occurs in the
// phrase tables, with the gloss shown next to it. Note is an optional
// cultural or usage explanation shown under the gloss (see WordNotes).
type DictWord struct {
	Text        string
	Translation string
	Note        string
}

// WordNotes holds the usage explanations of the dictionary words that need
// them: how the word is used, when it is said, what it literally means. The
// keys must match entries of phraseVocab / texts of the phrase tables.
var WordNotes = map[string]string{
	"いただきます": "Произносят прямо перед началом трапезы — часто складывая ладони вместе и слегка кивая. Дословно она переводится как «смиренно принимаю».",
}

// noteFor returns the explanation of a word, or "" when it has none.
func noteFor(text string) string { return WordNotes[text] }

// phraseVocab is the segmentation lexicon of the phrase tables. Longest-match
// tokenization must consume every phrase using only these entries, so the
// dictionary stays exactly the unique words of the phrases.
var phraseVocab = []DictWord{
	{"はじめまして", "Приятно познакомиться."},
	{"こんにちは", "Привет."},
	{"こんばんは", "Добрый вечер."},
	{"おはよう", "Доброе утро."},
	{"おいしい", "вкусный"},
	{"おおきい", "большой"},
	{"ちいさい", "маленький"},
	{"ください", "пожалуйста"},
	{"あした", "завтра"},
	{"あかい", "красный"},
	{"しろい", "белый"},
	{"かばん", "сумка"},
	{"ごはん", "рис"},
	{"おちゃ", "чай"},
	{"どこ", "где"},
	{"にほん", "Япония"},
	{"みず", "вода"},
	{"はい", "да"},
	{"また", "ещё"},
	{"くつ", "туфли"},
	{"です", "есть"},
	{"ラーメン", "рамен"},
	{"アメリカ", "Америка"},
	{"サラダ", "салат"},
	{"ケーキ", "торт"},
	{"コート", "пальто"},
	{"ピザ", "пицца"},
	{"と", "и"},
	{"は", "частица темы"},
	{"か", "частица вопроса"},
	{"さようなら", "До свидания."},
	{"おやすみ", "Спокойной ночи."},
	{"ありがとう", "Спасибо."},
	{"すみません", "Извините."},
	{"いいえ", "нет"},
	{"パン", "хлеб"},
	{"にく", "мясо"},
	{"さかな", "рыба"},
	{"りんご", "яблоко"},
	{"ぎゅうにゅう", "молоко"},
	{"すし", "суши"},
	{"あおい", "синий"},
	{"くろい", "чёрный"},
	{"ぼうし", "шляпа"},
	{"シャツ", "рубашка"},
	{"ねこ", "кошка"},
	{"いぬ", "собака"},
	{"いえ", "дом"},
	{"くるま", "машина"},
	{"ほん", "книга"},
	{"ともだち", "друг"},
	{"せんせい", "учитель"},
	{"たかい", "дорогой"},
	{"やすい", "дешёвый"},
	{"いただきます", "Приступим к еде."},
	{"ごちそうさま", "Спасибо за еду."},
	{"いってきます", "Я пошёл."},
	{"ただいま", "Я дома."},
	{"おかえり", "С возвращением."},
	{"みかん", "мандарин"},
	{"たまご", "яйцо"},
	{"やさい", "овощи"},
	{"コーヒー", "кофе"},
	{"バナナ", "банан"},
	{"うどん", "удон"},
	{"ズボン", "брюки"},
	{"スカート", "юбка"},
	{"くつした", "носки"},
	{"きいろい", "жёлтый"},
	{"めがね", "очки"},
	{"がっこう", "школа"},
	{"えき", "станция"},
	{"でんしゃ", "поезд"},
	{"えんぴつ", "карандаш"},
	{"こども", "ребёнок"},
	{"おかあさん", "мама"},
	{"おとうさん", "папа"},
	{"あたらしい", "новый"},
	{"ふるい", "старый"},
	{"あつい", "горячий"},
	{"さむい", "холодный"},
	{"あまい", "сладкий"},
	{"からい", "острый"},
	{"かわいい", "миленький"},
	{"みせ", "магазин"},
	{"こうえん", "парк"},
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
		out[i] = DictWord{Text: text, Translation: gloss[text], Note: noteFor(text)}
	}
	return out
}
