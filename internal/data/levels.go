package data

import (
	"sort"
	"strings"
)

// baseRows lists the basic (unvoiced) gojuon rows in syllabary order. Every
// entry is one row of five kana in hiragana; the katakana counterpart of a
// row is obtained by shifting every rune by 0x60. The voiced series are not
// listed here: they extend their base row automatically (see Levels).
var baseRows = [][]string{
	{"あ", "い", "う", "え", "お"},
	{"か", "き", "く", "け", "こ"},
	{"さ", "し", "す", "せ", "そ"},
	{"た", "ち", "つ", "て", "と"},
	{"な", "に", "ぬ", "ね", "の"},
	{"は", "ひ", "ふ", "へ", "ほ"},
	{"ま", "み", "む", "め", "も"},
	{"や", "ゆ", "よ"},
	{"ら", "り", "る", "れ", "ろ"},
	{"わ", "を"},
	{"ん"},
}

// Level describes one exercise level of a kana script.
type Level struct {
	Number  int               // 1-based level number
	Label   string            // short label, e.g. "1 · あいうえお" or "3 · повторение"
	Rows    []int             // 1-based indices of the gojuon rows covered
	Review  bool              // true when the level only repeats earlier ones
	Kana    map[string]string // every kana of the level (incl. previously learned)
	NewKana map[string]string // kana introduced by this level (nil on pure reviews)
}

// Levels builds the full ordered level list for the given script table
// (data.Hiragana or data.Katakana). Each new gojuon row is taught on its own
// level together with its voiced series, and repetition levels keep mixing
// previously learned rows:
//
//	1 = row 1, 2 = row 2, 3 = repeat(1+2), 4 = row 3, 5 = row 4,
//	6 = repeat(3+4), 7 = repeat(all learned), 8 = row 5, ...
//
// A row whose voiced (dakuten/handakuten) kana exist in the table is taught
// together with them, so the ga-/za-/da-/ba-/pa- signs join their base rows.
func Levels(table map[string]string) []*Level {
	return levelsFor(table, isKatakanaSet(table))
}

// levelsFor builds the schedule against a script table using the *hiragana*
// row layout. The caller's isKatakanaSet heuristic is unreliable for partial
// tables (a katakana subset made only of basic kana like ア/イ/ウ contains no
// dakuten signs at all and would be mistaken for hiragana), so the web layer
// passes the layout explicitly while keeping its own table as the source of
// readings.
func levelsFor(table map[string]string, katakana bool) []*Level {
	nums := make([][]string, len(baseRows))
	for i, row := range baseRows {
		base := row
		if katakana {
			base = toKatakanaRow(row)
		}
		nums[i] = append(nums[i], base...)
		nums[i] = append(nums[i], voicedOf(base, katakana)...)
	}

	var levels []*Level
	introduced := map[int]bool{} // rows already taught by an earlier level
	next := func(rows []int, review bool) {
		seen := map[int]bool{}
		kana := map[string]string{}
		newKana := map[string]string{}
		var names []string
		fresh := false
		for _, idx := range rows {
			if seen[idx] {
				continue
			}
			seen[idx] = true
			names = append(names, strings.Join(rowDisplay(idx-1, katakana), ""))
			isNew := !introduced[idx]
			if isNew {
				introduced[idx] = true
			}
			fresh = fresh || isNew
			for _, k := range nums[idx-1] {
				if r, ok := table[k]; ok {
					kana[k] = r
					if isNew {
						newKana[k] = r
					}
				}
			}
		}
		n := len(levels) + 1
		label := itoa(n) + " \u00b7 "
		if !review && len(seen) == 1 {
			label += names[0]
		} else {
			label += "\u043f\u043e\u0432\u0442\u043e\u0440\u0435\u043d\u0438\u0435"
		}
		if !fresh {
			newKana = nil
		}
		levels = append(levels, &Level{Number: n, Label: label, Rows: rows, Review: review, Kana: kana, NewKana: newKana})
	}

	// The syllabary rows are consumed one per level, grouped into blocks of two
	// new rows. Every block is closed by a repetition over its own two rows and,
	// from the second block on, by a consolidation over all rows learned so far:
	//
	//	1=row1, 2=row2, 3=repeat(1+2), 4=row3, 5=row4, 6=repeat(3+4),
	//	7=repeat(1..4), 8=row5, 9=row6, 10=repeat(5+6), 11=repeat(1..6), ...
	for i := 0; i < len(baseRows); {
		remaining := len(baseRows) - i
		if remaining >= 2 {
			next([]int{i + 1}, false)
			next([]int{i + 2}, false)
			next([]int{i + 1, i + 2}, true)
			if i > 0 {
				all := make([]int, i+2)
				for j := range all {
					all[j] = j + 1
				}
				next(all, true)
			}
			i += 2
			continue
		}
		next([]int{i + 1}, false)
		i++
	}
	return levels
}

// voicedOf returns the voiced (dakuten) and semi-voiced (handakuten) kana
// belonging to a base row, written in the same script as the table (hiragana
// or katakana). Two rows need special handling:
//
//   - The "ha" series shifts by one extra position in Unicode because は+1 is
//     the standalone voiced sound mark ゛ (U+309B), not a syllable: the real
//     kana are ば = は+4 and ぱ = は+5. The remaining four signs of the row
//     take their dakuten at the usual +1.
//   - Only ぷ/プ has a handakuten form beyond the ha row; it sits right after
//     the regular dakuten counterpart of ふ/フ, at base+2.
//
// Every other sign takes its dakuten at base+1.
func voicedOf(row []string, katakana bool) []string {
	var out []string
	for _, h := range row {
		r := []rune(h)[0]
		dakuten := r + 1
		handakuten := rune(0)
		switch r {
		case '\u306f', '\u30cf': // は / ハ
			// The sound mark ゛/゜ occupies the +1 slot, so the whole
			// ba/pa series sits four and five positions further out.
			dakuten = r + 4    // ば (U+3070) / バ (U+30D0)
			handakuten = r + 5 // ぱ (U+3071) / パ (U+30D1)
		case '\u3075', '\u30d5': // ふ / フ
			handakuten = r + 2 // ぷ (U+3077) / プ (U+30D7)
		}
		out = append(out, string(dakuten))
		if handakuten != 0 {
			out = append(out, string(handakuten))
		}
	}
	return out
}

// itoa is a tiny strconv.Itoa replacement to keep imports minimal.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// toKatakanaRow shifts every hiragana rune of a base row into katakana.
func toKatakanaRow(row []string) []string {
	out := make([]string, 0, len(row))
	for _, h := range row {
		r := []rune(h)
		if len(r) == 1 && r[0] >= 0x3041 && r[0] <= 0x3096 {
			out = append(out, string(r[0]+0x60))
			continue
		}
		out = append(out, h)
	}
	return out
}

// rowDisplay returns the kana of one base row in the requested script, used
// for level labels ("あいうえお" vs "アイウエオ").
func rowDisplay(i int, katakana bool) []string {
	if katakana {
		return toKatakanaRow(baseRows[i])
	}
	return baseRows[i]
}

// ScriptLevels builds the level schedule for one script table. The layout
// flag states which script's row geometry to use; it must be passed
// explicitly because heuristic script detection fails on partial tables
// (e.g. katakana subsets containing only basic kana).
func ScriptLevels(table map[string]string, katakanaLayout bool) []*Level {
	return levelsFor(table, katakanaLayout)
}

// KanaOrder lists the full syllabary in learning order: every base row
// followed by its voiced series, ending with ん/ン. It is used to sort study
// cards and quiz pools so they follow the gojuon sequence instead of raw
// code-point order (where ば sits before か).
func KanaOrder(katakana bool) []string {
	var out []string
	for _, row := range baseRows {
		base := row
		if katakana {
			base = toKatakanaRow(row)
		}
		out = append(out, base...)
		out = append(out, voicedOf(base, katakana)...)
	}
	return out
}

// OrderKana returns the keys of kana sorted by their position in the
// syllabary (see KanaOrder); keys unknown to the ordering are appended in
// code-point order at the end.
func OrderKana(kana map[string]string, katakana bool) []string {
	pos := map[string]int{}
	for i, k := range KanaOrder(katakana) {
		pos[k] = i
	}
	out := make([]string, 0, len(kana))
	for k := range kana {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		pi, oki := pos[out[i]]
		pj, okj := pos[out[j]]
		switch {
		case oki && okj:
			return pi < pj
		case oki:
			return true
		case okj:
			return false
		default:
			return out[i] < out[j]
		}
	})
	return out
}

// SortedKana returns the kana keys sorted by their code points so tables and
// study cards render in a stable, syllabary-like order.
func SortedKana(kana map[string]string) []string {
	out := make([]string, 0, len(kana))
	for k := range kana {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
