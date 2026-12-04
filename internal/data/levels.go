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
	Label   string            // short label, e.g. "1 · あいうえお" or "3 · тест"
	Rows    []int             // 1-based indices of the gojuon rows covered
	Review  bool              // true when the level is a test over earlier ones
	Kana    map[string]string // every kana of the level (incl. previously learned)
	NewKana map[string]string // kana introduced by this level (nil on pure reviews)
}

// Levels builds the full ordered level list for the given script table
// (data.Hiragana or data.Katakana). Each new gojuon row is taught on its own
// level together with its voiced series, and repetition levels keep mixing
// previously learned rows:
//
//	1 = row 1, 2 = row 2, 3 = repeat(1+2), 4 = row 3, 5 = row 4,
//	6 = repeat(4+5), 7 = repeat(1+2+4+5), 8 = row 5, ...
//
// A row whose voiced (dakuten/handakuten) kana exist in the table is taught
// together with them, so the ga-/za-/da-/ba-/pa- signs join their base rows.
// The ha-row is the largest: fifteen signs once ば/ぱ join は/ひ/ふ/へ/ほ, and
// it is still one study step. Splitting it left a second level with only the
// three leftover handakuten signs, which is too thin to be its own lesson.
//
// The schedule always ends with one closing test over every row. The last
// row is a single sign (ん/ン); it is taught in the same lesson as わ/ワ,
// and the cumulative test that would otherwise sit just in front of it is
// left out, because the closing test already covers the whole syllabary.
func Levels(table map[string]string) []*Level {
	return ScriptLevels(table, isKatakanaSet(table))
}

// levelsFor builds the schedule against a script table using the row layout of
// the requested script. The caller's isKatakanaSet heuristic is unreliable for
// partial tables (a katakana subset made only of basic kana like ア/イ/ウ
// contains no
// dakuten signs at all and would be mistaken for hiragana), so the web layer
// passes the layout explicitly while keeping its own table as the source of
// readings.
func levelsFor(table map[string]string, katakana bool) []*Level {
	// fullRows keeps the untouched row geometry (base signs plus their voiced
	// series); steps tracks what is still left to teach, so a row that is too
	// large for one study step can be consumed by two consecutive levels
	// without dropping any kana.
	fullRows := make([][]string, len(baseRows))
	for i, row := range baseRows {
		fullRows[i] = rowKana(row, katakana)
	}
	steps := make([][]string, len(fullRows))
	for i, r := range fullRows {
		steps[i] = append([]string{}, r...)
	}

	var levels []*Level

	// add appends one level covering the given rows. parts lists the exact kana
	// each row contributes (a split row passes only its current slice), names
	// holds the row display names used for the label, and review tells a
	// repetition level apart from one that introduces new signs.
	add := func(rows []int, parts [][]string, names []string, review bool) {
		kana := map[string]string{}
		newKana := map[string]string{}
		for _, part := range parts {
			for _, k := range part {
				if r, ok := table[k]; ok {
					kana[k] = r
					if !review {
						newKana[k] = r
					}
				}
			}
		}
		n := len(levels) + 1
		label := itoa(n) + " \u00b7 "
		switch {
		case review:
			label += "тест"
			newKana = nil
		default:
			label += strings.Join(names, " + ")
		}
		if len(newKana) == 0 {
			newKana = nil
		}
		levels = append(levels, &Level{Number: n, Label: label, Rows: rows, Review: review, Kana: kana, NewKana: newKana})
	}

	// teach consumes up to maxRowSize remaining kana of row i (0-based) as one
	// study level and reports whether the row is fully taught afterwards.
	teach := func(i int) bool {
		part := steps[i]
		if len(part) > maxRowSize {
			part = part[:maxRowSize]
		}
		steps[i] = steps[i][len(part):]
		name := strings.Join(rowDisplay(i, katakana), "")
		if len(steps[i]) > 0 {
			// Only the first half of the row fits into this step.
			name += " \u00b7 \u0447\u0430\u0441\u0442\u044c 1/2"
		} else if len(part) < len(fullRows[i]) {
			name += " \u00b7 \u0447\u0430\u0441\u0442\u044c 2/2"
		}
		add([]int{i + 1}, [][]string{part}, []string{name}, false)
		return len(steps[i]) == 0
	}

	// teachTogether consumes several still-untaught rows as one study lesson.
	// The trailing ん/ン row is a single sign, too thin for a lesson of its own,
	// so it joins the わ/ワ lesson and the label lists every sign in order.
	teachTogether := func(idxs ...int) {
		parts := make([][]string, 0, len(idxs))
		rows := make([]int, 0, len(idxs))
		var glyphs []string
		for _, i := range idxs {
			parts = append(parts, steps[i])
			steps[i] = nil
			rows = append(rows, i+1)
			glyphs = append(glyphs, rowDisplay(i, katakana)...)
		}
		add(rows, parts, []string{strings.Join(glyphs, "")}, false)
	}

	// repeat builds a review level over the given rows, always using their
	// complete geometry so nothing learned earlier gets lost.
	repeat := func(rows []int) {
		parts := make([][]string, 0, len(rows))
		names := make([]string, 0, len(rows))
		for _, idx := range rows {
			parts = append(parts, fullRows[idx-1])
		}
		add(rows, parts, names, true)
	}

	// Rows are consumed in blocks of two; every block is closed by a repetition
	// of its own rows and, from the second block on, by a consolidation over
	// everything learned so far:
	//
	//	1=row1, 2=row2, 3=repeat(1+2), 4=row3, 5=row4, 6=repeat(3+4),
	//	7=repeat(1..4), 8=row5, ...
	//
	// A row larger than maxRowSize would be taught across consecutive levels and
	// its block would skip the pair-repetition, because the next consolidation
	// repeats both halves. No current row is that large: the ha-row's fifteen
	// signs stay in one level.
	learned := []int{}
	for i := 0; i < len(baseRows); {
		// ら, わ and ん are what is left at the end, and ん is one sign. Teach
		// ん together with わ, review that pair once, and do not insert another
		// full-script test here — the closing repeat below is the last test.
		if len(baseRows)-i == 3 && len(fullRows[i+2]) == 1 {
			teach(i)
			teachTogether(i+1, i+2)
			learned = append(learned, i+1, i+2, i+3)
			repeat([]int{i + 1, i + 2, i + 3})
			break
		}
		if len(baseRows)-i >= 2 {
			big := len(fullRows[i+1]) > maxRowSize
			teach(i)
			for done := teach(i + 1); !done; done = teach(i + 1) {
			}
			learned = append(learned, i+1, i+2)
			if !big {
				repeat([]int{i + 1, i + 2})
			}
			if i > 0 {
				repeat(append([]int{}, learned...))
			}
			i += 2
			continue
		}
		for done := teach(i); !done; done = teach(i) {
		}
		learned = append(learned, i+1)
		i++
	}
	// Closing test over everything learned, including ん/ン from the わ lesson.
	repeat(append([]int{}, learned...))
	return levels
}

// maxRowSize is how many kana a single study level introduces at most. Rows
// whose voiced series push them past this limit are split across two
// consecutive levels (see levelsFor). Fifteen covers the ha-row
// (は/ひ/ふ/へ/ほ plus ば and ぱ), so that row stays one lesson instead of a
// twelve-sign half followed by a three-sign remainder.
const maxRowSize = 15

// rowKana lists every kana of one base row in learning order: the plain signs,
// then their dakuten counterparts, then the handakuten ones. It is the single
// source of truth for the row geometry used by the level schedule, the study
// cards and the quiz pools.
func rowKana(row []string, katakana bool) []string {
	base := row
	if katakana {
		base = toKatakanaRow(row)
	}
	out := append([]string{}, base...)
	var handakuten []string
	for _, h := range base {
		d, hp := voicedPair(h)
		if d != "" {
			out = append(out, d)
		}
		if hp != "" {
			handakuten = append(handakuten, hp)
		}
	}
	return append(out, handakuten...)
}

// voicedPair returns the dakuten and handakuten kana of one base sign, or an
// empty string when a voiced form does not exist. Most rows only take dakuten:
// か→が, さ→ざ, た→だ, は→ば (and は additionally takes the handakuten ぱ).
// The mapping follows the code-point layout of the kana block, where each
// plain sign sits at base+1 from its voiced counterpart — except ふ, whose
// voiced pair lives three and four points away because of gaps in the chart.
func voicedPair(h string) (dakuten, handakuten string) {
	switch h {
	case "か":
		return "が", ""
	case "き":
		return "ぎ", ""
	case "く":
		return "ぐ", ""
	case "け":
		return "げ", ""
	case "こ":
		return "ご", ""
	case "さ":
		return "ざ", ""
	case "し":
		return "じ", ""
	case "す":
		return "ず", ""
	case "せ":
		return "ぜ", ""
	case "そ":
		return "ぞ", ""
	case "た":
		return "だ", ""
	case "ち":
		return "ぢ", ""
	case "つ":
		return "づ", ""
	case "て":
		return "で", ""
	case "と":
		return "ど", ""
	case "は":
		return "ば", "ぱ"
	case "ひ":
		return "び", "ぴ"
	case "ふ":
		return "ぶ", "ぷ"
	case "へ":
		return "べ", "ぺ"
	case "ほ":
		return "ぼ", "ぽ"
	case "\u30ab":
		return "\u30ac", ""
	case "\u30ad":
		return "\u30ae", ""
	case "\u30af":
		return "\u30b0", ""
	case "\u30b1":
		return "\u30b2", ""
	case "\u30b3":
		return "\u30b4", ""
	case "\u30b5":
		return "\u30b6", ""
	case "\u30b7":
		return "\u30b8", ""
	case "\u30b9":
		return "\u30ba", ""
	case "\u30bb":
		return "\u30bc", ""
	case "\u30bd":
		return "\u30be", ""
	case "\u30bf":
		return "\u30c0", ""
	case "\u30c1":
		return "\u30c2", ""
	case "\u30c4":
		return "\u30c5", ""
	case "\u30c6":
		return "\u30c7", ""
	case "\u30c8":
		return "\u30c9", ""
	case "\u30cf":
		return "\u30d0", "\u30d1"
	case "\u30d2":
		return "\u30d3", "\u30d4"
	case "\u30d5":
		return "\u30d6", "\u30d7"
	case "\u30d8":
		return "\u30d9", "\u30da"
	case "\u30db":
		return "\u30dc", "\u30dd"
	}
	return "", ""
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
		out = append(out, rowKana(row, katakana)...)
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
