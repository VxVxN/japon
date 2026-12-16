package data

import (
	"sort"
	"strings"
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

// WordNotes holds the usage explanations of the set phrases of the phrase
// tables: how the expression is used, when it is said, what it literally
// means. A key may be a single dictionary word ("いただきます") or a whole
// phrase as written in the phrase tables, punctuation included
// ("みずとラーメン、ください。"). Phrase keys let a fixed expression carry its
// own explanation even though segmentation splits it into ordinary words.
var WordNotes = map[string]string{
	// Single words of the dictionary.
	"いただきます": "Произносят прямо перед началом трапезы — часто складывая ладони вместе и слегка кивая. Дословно она переводится как «смиренно принимаю».",
	// Whole phrases of the tables: the key is the phrase text as written in
	// the table, so a fixed expression carries its own explanation even
	// though segmentation splits it into ordinary words.
	"はじめまして。": "Говорят только при первой встрече, обычно с лёгким поклоном. Дословно — «впервые»; отвечают той же фразой.",
}

// noteFor returns the explanation of a word, or "" when it has none. Exact
// table text wins over the bare (punctuation-free) form of the same stretch,
// so a note attached to a whole phrase is not lost by trailing 。 or 、.
func noteFor(text string) string {
	if n := WordNotes[text]; n != "" {
		return n
	}
	return WordNotes[stripPhraseBreaks(text)]
}

// stripPhraseBreaks removes the punctuation and whitespace of s, leaving the
// bare word sequence used for the fallback lookup of noteFor.
func stripPhraseBreaks(s string) string {
	var b strings.Builder
	for _, r := range s {
		if !isPhraseBreak(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// PhraseNotes returns the explanations attached to a phrase. Both levels are
// consulted: first a note bound to the phrase itself (a whole-phrase key of
// WordNotes), then the notes of the dictionary words the tokenizer finds in
// it. Notes come out in the order the words appear in the phrase, duplicates
// removed. Phrases whose tokenization breaks on an unknown stretch still
// yield the notes of the words found before the gap, and the note of the
// phrase as a whole.
func PhraseNotes(phrase string) []string {
	var out []string
	seen := map[string]struct{}{}
	add := func(n string) {
		if n == "" {
			return
		}
		if _, ok := seen[n]; ok {
			return
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	add(noteFor(phrase))
	// TokenizePhrase stops at the first stretch it cannot cover, which would
	// silently drop the notes of every word behind such a gap. Resuming after
	// the uncovered rune keeps the lookup robust: a note can never go missing
	// because one stray character broke the segmentation of the phrase.
	rs := []rune(phrase)
	for len(rs) > 0 {
		words, uncovered := TokenizePhrase(string(rs))
		for _, w := range words {
			add(noteFor(w))
		}
		if uncovered == "" {
			break
		}
		skip := len(rs) - utf8.RuneCountInString(uncovered) + 1
		if skip > len(rs) {
			break
		}
		rs = rs[skip:]
	}
	return out
}

// TokenizeWords is the plain (non-deduplicated) segmentation of a phrase into
// dictionary words; uncovered leftovers are dropped.
func TokenizeWords(phrase string) []string {
	words, _ := TokenizePhrase(phrase)
	return words
}

// phraseVocab is the segmentation lexicon of the phrase tables. Longest-match
// tokenization must consume every phrase using only these entries, so the
// dictionary stays exactly the unique words of the phrases.
var phraseVocab = []DictWord{
	// くて is not a standalone word: it is the conjunctive form of an い-
	// adjective (おおきい → おおきくて). The lexicon keeps no entry for it,
	// not even the bare stem く: a one-rune token would let the longest-
	// match tokenizer spend the く and the て of an adjective's くて form on
	// unrelated dictionary words (く «туфли», て …) and silently break the
	// segmentation behind it. Only AdjectiveStems below can produce cute,
	// as one whole token; see vocabLongestFirst and TokenizePhrase.
	{Text: "はじめまして", Translation: "Приятно познакомиться."},
	{Text: "こんにちは", Translation: "Привет."},
	{Text: "こんばんは", Translation: "Добрый вечер."},
	{Text: "おはよう", Translation: "Доброе утро."},
	{Text: "おいしい", Translation: "вкусный"},
	{Text: "おおきい", Translation: "большой"},
	{Text: "ちいさい", Translation: "маленький"},
	{Text: "ください", Translation: "пожалуйста"},
	{Text: "あした", Translation: "завтра"},
	{Text: "あかい", Translation: "красный"},
	{Text: "しろい", Translation: "белый"},
	{Text: "かばん", Translation: "сумка"},
	{Text: "ごはん", Translation: "рис"},
	{Text: "おちゃ", Translation: "чай"},
	{Text: "どこ", Translation: "где"},
	{Text: "にほん", Translation: "Япония"},
	{Text: "みず", Translation: "вода"},
	{Text: "はい", Translation: "да"},
	{Text: "また", Translation: "ещё"},
	{Text: "くつ", Translation: "туфли"},
	{Text: "です", Translation: "есть"},
	{Text: "ラーメン", Translation: "рамен"},
	{Text: "アメリカ", Translation: "Америка"},
	{Text: "サラダ", Translation: "салат"},
	{Text: "ケーキ", Translation: "торт"},
	{Text: "コート", Translation: "пальто"},
	{Text: "ピザ", Translation: "пицца"},
	{Text: "と", Translation: "и"},
	{Text: "は", Translation: "частица темы"},
	{Text: "か", Translation: "частица вопроса"},
	{Text: "さようなら", Translation: "До свидания."},
	{Text: "おやすみ", Translation: "Спокойной ночи."},
	{Text: "ありがとう", Translation: "Спасибо."},
	{Text: "すみません", Translation: "Извините."},
	{Text: "いいえ", Translation: "нет"},
	{Text: "パン", Translation: "хлеб"},
	{Text: "にく", Translation: "мясо"},
	{Text: "さかな", Translation: "рыба"},
	{Text: "りんご", Translation: "яблоко"},
	{Text: "ぎゅうにゅう", Translation: "молоко"},
	{Text: "すし", Translation: "суши"},
	{Text: "あおい", Translation: "синий"},
	{Text: "くろい", Translation: "чёрный"},
	{Text: "ぼうし", Translation: "шляпа"},
	{Text: "シャツ", Translation: "рубашка"},
	{Text: "ねこ", Translation: "кошка"},
	{Text: "いぬ", Translation: "собака"},
	{Text: "いえ", Translation: "дом"},
	{Text: "くるま", Translation: "машина"},
	{Text: "ほん", Translation: "книга"},
	{Text: "ともだち", Translation: "друг"},
	{Text: "せんせい", Translation: "учитель"},
	{Text: "たかい", Translation: "дорогой"},
	{Text: "やすい", Translation: "дешёвый"},
	{Text: "いただきます", Translation: "Приступим к еде."},
	{Text: "ごちそうさま", Translation: "Спасибо за еду."},
	{Text: "いってきます", Translation: "Я пошёл."},
	{Text: "ただいま", Translation: "Я дома."},
	{Text: "おかえり", Translation: "С возвращением."},
	{Text: "みかん", Translation: "мандарин"},
	{Text: "たまご", Translation: "яйцо"},
	{Text: "やさい", Translation: "овощи"},
	{Text: "コーヒー", Translation: "кофе"},
	{Text: "バナナ", Translation: "банан"},
	{Text: "うどん", Translation: "удон"},
	{Text: "ズボン", Translation: "брюки"},
	{Text: "スカート", Translation: "юбка"},
	{Text: "くつした", Translation: "носки"},
	{Text: "きいろい", Translation: "жёлтый"},
	{Text: "めがね", Translation: "очки"},
	{Text: "がっこう", Translation: "школа"},
	{Text: "えき", Translation: "станция"},
	{Text: "でんしゃ", Translation: "поезд"},
	{Text: "えんぴつ", Translation: "карандаш"},
	{Text: "こども", Translation: "ребёнок"},
	{Text: "おかあさん", Translation: "мама"},
	{Text: "おとうさん", Translation: "папа"},
	{Text: "あたらしい", Translation: "новый"},
	{Text: "ふるい", Translation: "старый"},
	{Text: "あつい", Translation: "горячий"},
	{Text: "さむい", Translation: "холодный"},
	{Text: "あまい", Translation: "сладкий"},
	{Text: "からい", Translation: "острый"},
	{Text: "かわいい", Translation: "миленький"},
	{Text: "みせ", Translation: "магазин"},
	{Text: "こうえん", Translation: "парк"},
}

// AdjectiveStems are the い-adjectives of the phrase tables whose くて form
// (おおきい → おおきくて «большой и …») occurs in a catalog phrase. くて is not
// a word on its own — it is an inflected form — so it never enters the lexicon
// through phraseVocab; vocabLongestFirst expands every entry listed here into
// its full くて token instead. The dictionary therefore shows one learnable
// piece («the linking form of an adjective», see cuteGloss) rather than a
// fake per-adjective entry, and the segmentation cannot break on it.
var AdjectiveStems = []string{"おおきい"}

// cuteGloss is the dictionary explanation attached to every cute form the
// tokenizer produces from AdjectiveStems. It is stored on the generated
// lexicon entries so PhraseDictionary finds it without a per-adjective key.
const cuteGloss = "«и» между прилагательными: форма связки и-прилагательного (おおきい → おおきくて)"

// vocabLongestFirst returns the lexicon ordered so a longer word wins over a
// word that is its prefix (かばん before か). AdjectiveStems are expanded into
// their whole くて form (see the note above): the token must consume both runes
// at once, because leaving the て uncovered would strand everything after it.
func vocabLongestFirst() []DictWord {
	out := append([]DictWord(nil), phraseVocab...)
	for _, adj := range AdjectiveStems {
		cute := strings.TrimSuffix(adj, "い") + "くて"
		if hasText(out, cute) {
			continue
		}
		out = append(out, DictWord{Text: cute, Translation: cuteGloss})
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := utf8.RuneCountInString(out[i].Text), utf8.RuneCountInString(out[j].Text)
		if li != lj {
			return li > lj
		}
		return out[i].Text < out[j].Text
	})
	return out
}

// hasText reports whether the lexicon already holds an entry with this word.
func hasText(entries []DictWord, text string) bool {
	for _, e := range entries {
		if e.Text == text {
			return true
		}
	}
	return false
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
// actually produces it. The glosses come from vocabLongestFirst rather than
// the raw phraseVocab: the generated cute tokens live only there, and a
// dictionary entry without a translation would otherwise slip through.
func PhraseDictionary() []DictWord {
	gloss := make(map[string]string, len(phraseVocab))
	for _, e := range vocabLongestFirst() {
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
