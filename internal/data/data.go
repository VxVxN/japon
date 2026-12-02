// Package data holds the static learning content: hiragana and katakana kana
// and phrase categories.
package data

import (
	"maps"
	"sort"
)

// Hiragana maps every hiragana kana to its romaji reading. It includes the
// basic syllabary plus the voiced (dakuten/handakuten) series.
var Hiragana = map[string]string{
	"あ": "a", "い": "i", "う": "u", "え": "e", "お": "o",
	"か": "ka", "き": "ki", "く": "ku", "け": "ke", "こ": "ko",
	"さ": "sa", "し": "shi", "す": "su", "せ": "se", "そ": "so",
	"た": "ta", "ち": "chi", "つ": "tsu", "て": "te", "と": "to",
	"な": "na", "に": "ni", "ぬ": "nu", "ね": "ne", "の": "no",
	"は": "ha", "ひ": "hi", "ふ": "fu", "へ": "he", "ほ": "ho",
	"ま": "ma", "み": "mi", "む": "mu", "め": "me", "も": "mo",
	"や": "ya", "ゆ": "yu", "よ": "yo",
	"ら": "ra", "り": "ri", "る": "ru", "れ": "re", "ろ": "ro",
	"わ": "wa", "を": "wo",
	"ん": "n",
	"が": "ga", "ぎ": "gi", "ぐ": "gu", "げ": "ge", "ご": "go",
	"ざ": "za", "じ": "ji", "ず": "zu", "ぜ": "ze", "ぞ": "zo",
	"だ": "da", "ぢ": "ji", "づ": "zu", "で": "de", "ど": "do",
	"ば": "ba", "び": "bi", "ぶ": "bu", "べ": "be", "ぼ": "bo",
	"ぱ": "pa", "ぴ": "pi", "ぷ": "pu", "ぺ": "pe", "ぽ": "po",
}

// Katakana maps every katakana kana to its romaji reading. It includes the
// basic syllabary plus the voiced (dakuten/handakuten) series, mirroring the
// hiragana set.
var Katakana = map[string]string{
	"ア": "a", "イ": "i", "ウ": "u", "エ": "e", "オ": "o",
	"カ": "ka", "キ": "ki", "ク": "ku", "ケ": "ke", "コ": "ko",
	"サ": "sa", "シ": "shi", "ス": "su", "セ": "se", "ソ": "so",
	"タ": "ta", "チ": "chi", "ツ": "tsu", "テ": "te", "ト": "to",
	"ナ": "na", "ニ": "ni", "ヌ": "nu", "ネ": "ne", "ノ": "no",
	"ハ": "ha", "ヒ": "hi", "フ": "fu", "ヘ": "he", "ホ": "ho",
	"マ": "ma", "ミ": "mi", "ム": "mu", "メ": "me", "モ": "mo",
	"ヤ": "ya", "ユ": "yu", "ヨ": "yo",
	"ラ": "ra", "リ": "ri", "ル": "ru", "レ": "re", "ロ": "ro",
	"ワ": "wa", "ヲ": "wo",
	"ン": "n",
	"ガ": "ga", "ギ": "gi", "グ": "gu", "ゲ": "ge", "ゴ": "go",
	"ザ": "za", "ジ": "ji", "ズ": "zu", "ゼ": "ze", "ゾ": "zo",
	"ダ": "da", "ヂ": "ji", "ヅ": "zu", "デ": "de", "ド": "do",
	"バ": "ba", "ビ": "bi", "ブ": "bu", "ベ": "be", "ボ": "bo",
	"パ": "pa", "ピ": "pi", "プ": "pu", "ペ": "pe", "ポ": "po",
}

// gojuonRows is the syllabary row order used to render the kana tables: every
// entry lists the kana of one row in dictionary (gojuon) order. Rows are split
// into base and voiced parts so the table stays compact; kana not listed here
// (currently none) are appended as an extra row by KanaTable.
var gojuonRows = [][]string{
	{"あ", "い", "う", "え", "お"},
	{"か", "き", "く", "け", "こ", "が", "ぎ", "ぐ", "げ", "ご"},
	{"さ", "し", "す", "せ", "そ", "ざ", "じ", "ず", "ぜ", "ぞ"},
	{"た", "ち", "つ", "て", "と", "だ", "ぢ", "づ", "で", "ど"},
	{"な", "に", "ぬ", "ね", "の"},
	{"は", "ひ", "ふ", "へ", "ほ", "ば", "び", "ぶ", "べ", "ぼ", "ぱ", "ぴ", "ぷ", "ぺ", "ぽ"},
	{"ま", "み", "む", "め", "も"},
	{"や", "ゆ", "よ"},
	{"ら", "り", "る", "れ", "ろ"},
	{"わ", "を"},
	{"ん"},
}

// KanaTable lays a kana map out as rows of [symbol, reading] pairs following
// the gojuon order. It is used to render the full alphabet table next to the
// exercise in the web UI. Unknown kana are appended in sorted order.
func KanaTable(script map[string]string) [][][2]string {
	katakana := isKatakanaSet(script)
	seen := map[string]bool{}
	rows := make([][][2]string, 0, len(gojuonRows)+1)
	for _, row := range gojuonRows {
		var out [][2]string
		for _, h := range row {
			k := h
			if katakana {
				if mapped, ok := hiraToKata(h); ok {
					k = mapped
				}
			}
			if r, ok := script[k]; ok {
				out = append(out, [2]string{k, r})
				seen[k] = true
			}
		}
		if len(out) > 0 {
			rows = append(rows, out)
		}
	}
	// Any kana not covered by the layout (e.g. future additions) goes last.
	var rest []string
	for k := range script {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	if len(rest) > 0 {
		row := make([][2]string, 0, len(rest))
		for _, k := range rest {
			row = append(row, [2]string{k, script[k]})
		}
		rows = append(rows, row)
	}
	return rows
}

// isKatakanaSet reports whether the map contains katakana keys. Only the first
// non-empty key is inspected: both kana tables are homogeneous, and checking a
// single sign avoids misclassifying mixed or partial subsets.
func isKatakanaSet(m map[string]string) bool {
	for k := range m {
		if k == "" {
			continue
		}
		r := []rune(k)[0]
		return r >= 0x30A1 && r <= 0x30FA
	}
	return false
}

// hiraToKata converts a hiragana sign of the gojuon layout to katakana.
func hiraToKata(h string) (string, bool) {
	r := []rune(h)
	if len(r) != 1 || r[0] < 0x3041 || r[0] > 0x3096 {
		return "", false
	}
	return string(r[0] + 0x60), true
}

// Phrase categories shown by the phrases learning flow.
var (
	FoodPhrases = map[string]string{
		"おちゃとごはん、ください。":  "Tea and rice, please.",
		"みずとラーメン、ください。":  "Water and ramen, please.",
		"ピザはおいしいです。":     "Pizza is tasty.",
		"サラダはおいしいですか。":   "Is the salad tasty?",
		"はい、ケーキはおいしいです。": "Yes, cake is tasty.",
	}
	CommonPhrases = map[string]string{
		"こんばんは。":  "Good evening!",
		"こんにちは。":  "Hello!",
		"おはよう。":   "Good morning!",
		"またあした。":  "See you tomorrow.",
		"はじめまして。": "Nice to meet you.",
	}
	ClothesPhrases = map[string]string{
		"あかいかばん。":    "The red bag.",
		"しろいくつ。":     "The white shoes.",
		"コートはどこですか。": "Where is the coat?",
	}
	EtcPhrases = map[string]string{
		"アメリカはおおきいです。": "America is big.",
		"にほんはちいさいですか。": "Is Japan small?",
	}
)

// AllPhrases merges every category into a single map.
func AllPhrases() map[string]string {
	all := map[string]string{}
	for _, m := range []map[string]string{FoodPhrases, CommonPhrases, ClothesPhrases, EtcPhrases} {
		maps.Copy(all, m)
	}
	return all
}
